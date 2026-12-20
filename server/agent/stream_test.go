package agent

import (
	"context"
	"errors"
	"testing"
)

// A reader that falls behind is cut off rather than silently skipped; it
// resumes from its last seq and the kept turn log covers the gap.
func TestSlowSubscriberIsCutAndResumes(t *testing.T) {
	b := newBus()
	b.begin(1, 1)
	_, live, cancel := b.subscribe(1, 0)
	defer cancel()
	const n = 600
	for i := 0; i < n; i++ {
		b.publish(Event{ChatID: 1, Type: EvDelta, Text: "x"})
	}
	b.publish(Event{ChatID: 1, Type: EvDone})
	var last int64
	for e := range live {
		if e.Seq != last+1 {
			t.Fatalf("gap: %d after %d", e.Seq, last)
		}
		last = e.Seq
	}
	if last == 0 || last >= n+1 {
		t.Fatalf("expected a cut stream, read up to %d", last)
	}
	replay, _, stop := b.subscribe(1, last)
	stop()
	if len(replay) != n+1-int(last) || replay[0].Seq != last+1 || replay[len(replay)-1].Type != EvDone {
		t.Fatalf("replay %d events from %d", len(replay), last)
	}
}

type failingStore struct {
	Store
	fail bool
}

func (s *failingStore) AddMessages(ctx context.Context, chatID int64, msgs ...Message) ([]Message, error) {
	for _, m := range msgs {
		if s.fail && m.Role == "assistant" {
			return nil, errors.New("disk full")
		}
	}
	return s.Store.AddMessages(ctx, chatID, msgs...)
}

// If the reply can't be saved the turn still ends with done, carrying the
// error, so a follower never waits on a turn that is over.
func TestReplySaveFailureEndsWithError(t *testing.T) {
	fs := &failingStore{fail: true}
	h := newHarness(t, func(o *Options) { fs.Store = o.Store; o.Store = fs })
	c := h.chat()
	h.fake.script(reply{text: "hello"})
	evs := h.send(c.ID, "go", h.cfg())
	if e := last(evs); e.Type != EvDone || e.Error == "" {
		t.Fatalf("done %+v", e)
	}
}
