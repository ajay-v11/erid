package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ajay-v11/erid/server/models/llm"
)

// ---- request building ----

func long(n int) string { return strings.Repeat("word ", n) }

func TestTrimmingNeverSplitsAToolExchange(t *testing.T) {
	var hist []Message
	for i := range 6 {
		hist = append(hist,
			Message{Role: "user", Text: fmt.Sprintf("q%d %s", i, long(200))},
			Message{Role: "assistant", Hidden: true, ToolCalls: []llm.ToolCall{call(fmt.Sprintf("a%d", i), "read_x", "{}"), call(fmt.Sprintf("b%d", i), "read_x", "{}")}},
			Message{Role: "tool", ToolCallID: fmt.Sprintf("a%d", i), Text: long(300)},
			Message{Role: "tool", ToolCallID: fmt.Sprintf("b%d", i), Text: long(300)},
			Message{Role: "assistant", Text: fmt.Sprintf("answer %d %s", i, long(100))},
		)
	}
	// The last turn is all tool exchange, no user after it.
	hist = append(hist, Message{Role: "user", Text: "last"},
		Message{Role: "assistant", ToolCalls: []llm.ToolCall{call("z", "read_x", "{}")}},
		Message{Role: "tool", ToolCallID: "z", Text: long(2000)})
	for limit := 100; limit < 8000; limit += 97 {
		req, dropped := BuildRequest("sys", hist, RequestOptions{HistoryCap: limit, ContextSize: 100000})
		msgs := req.Messages[1:]
		if msgs[0].Role != "user" {
			t.Fatalf("cap %d: starts with %s", limit, msgs[0].Role)
		}
		seen := map[string]bool{}
		for i, m := range msgs {
			for _, c := range m.ToolCalls {
				seen[c.ID] = true
			}
			if m.Role == "tool" && !seen[m.ToolCallID] {
				t.Fatalf("cap %d: result %s at %d has no call (dropped %d)", limit, m.ToolCallID, i, dropped)
			}
		}
	}
}

func TestOldToolResultsAreStubbed(t *testing.T) {
	var hist []Message
	for i := range 4 {
		id := fmt.Sprintf("c%d", i)
		hist = append(hist,
			Message{Role: "user", Text: fmt.Sprintf("q%d", i)},
			Message{Role: "assistant", ToolCalls: []llm.ToolCall{call(id, "plans_week", "{}")}},
			Message{Role: "tool", ToolCallID: id, Text: "FULL RESULT " + id},
			Message{Role: "assistant", Text: "a"})
	}
	req, _ := BuildRequest("", hist, RequestOptions{})
	var full, stub int
	for _, m := range req.Messages {
		if m.Role != "tool" {
			continue
		}
		s := m.Content.(string)
		switch {
		case strings.HasPrefix(s, "FULL"):
			full++
		case strings.Contains(s, "old plans_week result left out"):
			stub++
		default:
			t.Fatalf("tool content %q", s)
		}
	}
	if full != 2 || stub != 2 {
		t.Fatalf("full %d stub %d", full, stub)
	}
}

func TestSystemPromptSentExactly(t *testing.T) {
	sys := "  exact\n prompt  "
	req, _ := BuildRequest(sys, []Message{{Role: "user", Text: "hi"}}, RequestOptions{})
	if req.Messages[0].Role != "system" || req.Messages[0].Content != sys || len(req.Messages) != 2 {
		t.Fatalf("%+v", req.Messages)
	}
	req, _ = BuildRequest("", []Message{{Role: "user", Text: "hi"}}, RequestOptions{})
	if req.Messages[0].Role != "user" {
		t.Fatal("empty system prompt must not be sent")
	}
}

// ---- turns ----

func TestToolRoundsThenReply(t *testing.T) {
	h := newHarness(t, nil)
	c := h.chat()
	h.fake.script(
		reply{text: "Let me look. ", calls: []llm.ToolCall{call("1", "read_x", "{}"), call("2", "read_x", `{"fail":1}`)}},
		reply{text: "x is value of x", usage: &llm.Usage{PromptTokens: 900, CompletionTokens: 12}},
	)
	evs := h.send(c.ID, "what is x?", h.cfg())
	if e := last(evs); e.Error != "" || e.Stopped {
		t.Fatalf("done %+v", e)
	}
	msgs := h.valid(c.ID)
	if len(msgs) != 5 {
		t.Fatalf("messages:\n%s", dump(msgs))
	}
	final := msgs[4]
	if final.Text != "x is value of x" || final.Hidden || final.Context != 912 || !final.Exact || final.Model != "Fake" {
		t.Fatalf("final %+v", final)
	}
	if len(final.Receipts) != 2 || final.Receipts[0].Error != "" || final.Receipts[1].Error != "read failed" {
		t.Fatalf("receipts %+v", final.Receipts)
	}
	if !msgs[1].Hidden || msgs[2].Text != `{"x":"value of x"}` || !strings.Contains(msgs[3].Text, "read failed") {
		t.Fatalf("exchange:\n%s", dump(msgs))
	}
	// The second request carried the exchange.
	reqs := h.fake.requests()
	if len(reqs) != 2 || len(reqs[1].Messages) != 5 || reqs[1].Messages[0].Content != "You are Rocky." {
		t.Fatalf("second request %+v", reqs[1].Messages)
	}
	if len(reqs[0].Tools) != len(allTools) {
		t.Fatalf("tools offered %d", len(reqs[0].Tools))
	}
}

func TestRoundLimitClosesTheExchange(t *testing.T) {
	h := newHarness(t, func(o *Options) { o.MaxRounds = 2 })
	c := h.chat()
	h.fake.always = &reply{calls: []llm.ToolCall{call("again", "read_x", "{}")}}
	evs := h.send(c.ID, "loop", h.cfg())
	if e := last(evs); !strings.Contains(e.Error, "tool round limit") {
		t.Fatalf("done %+v", e)
	}
	msgs := h.messages(c.ID)
	// IDs repeat across rounds here, so check each round's pair directly.
	if len(h.fake.requests()) != 3 {
		t.Fatalf("model calls %d", len(h.fake.requests()))
	}
	lastTool := msgs[len(msgs)-2]
	if lastTool.Role != "tool" || !strings.Contains(lastTool.Text, "limit") {
		t.Fatalf("history:\n%s", dump(msgs))
	}
	note := msgs[len(msgs)-1]
	if note.Role != "assistant" || note.Text != "" || !strings.Contains(note.Error, "limit") {
		t.Fatalf("note %+v", note)
	}
	// The next turn's request is valid and doesn't include the note.
	h.fake.always = nil
	h.send(c.ID, "go on", h.cfg())
	req := h.fake.requests()[3]
	for _, m := range req.Messages {
		if m.Role == "assistant" && m.Content == "" && len(m.ToolCalls) == 0 {
			t.Fatal("empty note sent to the model")
		}
	}
}

func TestStopDuringToolClosesTheExchange(t *testing.T) {
	h := newHarness(t, nil)
	c := h.chat()
	h.fake.script(reply{calls: []llm.ToolCall{call("s1", "slow", "{}"), call("s2", "read_x", "{}")}})
	if _, _, err := h.eng.Start(t.Context(), c.ID, Input{Text: "go"}, h.cfg()); err != nil {
		t.Fatal(err)
	}
	<-h.slowStarted
	h.eng.Stop(c.ID)
	evs := h.finish(c.ID)
	if e := last(evs); !e.Stopped || e.Error != "" {
		t.Fatalf("done %+v", e)
	}
	msgs := h.valid(c.ID)
	if len(msgs) != 5 || !strings.Contains(msgs[2].Text, "cancelled by the user") || !strings.Contains(msgs[3].Text, "cancelled by the user") ||
		msgs[4].Error != "" || len(msgs[4].Receipts) != 1 {
		t.Fatalf("history:\n%s", dump(msgs))
	}
	if msgs[0].Role != "user" {
		t.Fatal("the user message must stay after a tool round")
	}
}

func TestStopMidReplyKeepsPartialText(t *testing.T) {
	h := newHarness(t, nil)
	c := h.chat()
	started := make(chan struct{})
	h.fake.script(reply{text: "half of an answer", block: make(chan struct{}), started: started})
	_, _, err := h.eng.Start(t.Context(), c.ID, Input{Text: "go"}, h.cfg())
	if err != nil {
		t.Fatal(err)
	}
	<-started
	waitFor(t, func() bool {
		evs, _, stop := h.eng.Subscribe(c.ID, 0)
		stop()
		for _, e := range evs {
			if e.Type == EvDelta {
				return true
			}
		}
		return false
	})
	h.eng.Stop(c.ID)
	evs := h.finish(c.ID)
	if !last(evs).Stopped {
		t.Fatalf("done %+v", last(evs))
	}
	msgs := h.valid(c.ID)
	if len(msgs) != 2 || !msgs[1].Partial || msgs[1].Text != "half " || msgs[1].Error != "" {
		t.Fatalf("history:\n%s", dump(msgs))
	}
}

func TestStopBeforeAnyTextRestoresTheMessage(t *testing.T) {
	h := newHarness(t, nil)
	c := h.chat()
	started := make(chan struct{})
	h.fake.script(reply{block: make(chan struct{}), started: started})
	if _, _, err := h.eng.Start(t.Context(), c.ID, Input{Text: "take me back"}, h.cfg()); err != nil {
		t.Fatal(err)
	}
	<-started
	h.eng.Stop(c.ID)
	evs := h.finish(c.ID)
	if len(h.messages(c.ID)) != 0 {
		t.Fatalf("history:\n%s", dump(h.messages(c.ID)))
	}
	var restored *Message
	for _, e := range evs {
		if e.Type == EvRestored {
			restored = e.Message
		}
	}
	if restored == nil || restored.Text != "take me back" || !last(evs).Stopped {
		t.Fatalf("events %+v", evs)
	}
}

func TestEmptyReplyRestoresTheMessage(t *testing.T) {
	h := newHarness(t, nil)
	c := h.chat()
	a, err := h.eng.Attach(t.Context(), c.ID, "notes.txt", []byte("some notes"))
	if err != nil {
		t.Fatal(err)
	}
	h.fake.script(reply{text: ""})
	if _, _, err := h.eng.Start(t.Context(), c.ID, Input{Text: "hello", Attachments: []string{a.ID}}, h.cfg()); err != nil {
		t.Fatal(err)
	}
	evs := h.finish(c.ID)
	if e := last(evs); e.Error != "empty reply" {
		t.Fatalf("done %+v", e)
	}
	if n := len(h.messages(c.ID)); n != 0 {
		t.Fatalf("%d messages left", n)
	}
	// The attachment is unsent again and can go with the retry.
	got, _ := h.store.Attachment(t.Context(), a.ID)
	if got.MessageID != 0 {
		t.Fatalf("attachment still linked: %+v", got)
	}
	h.fake.script(reply{text: "read it"})
	if _, _, err := h.eng.Start(t.Context(), c.ID, Input{Text: "hello", Attachments: []string{a.ID}}, h.cfg()); err != nil {
		t.Fatal(err)
	}
	h.finish(c.ID)
	msgs := h.valid(c.ID)
	if len(msgs) != 2 || len(msgs[0].Attachments) != 1 {
		t.Fatalf("history:\n%s", dump(msgs))
	}
	// Short text files go inline.
	if s := h.fake.requests()[1].Messages[1].Content.(string); !strings.Contains(s, "some notes") || !strings.Contains(s, "hello") {
		t.Fatalf("user content %q", s)
	}
}

func TestModelErrorKeepsPartialTextWithError(t *testing.T) {
	h := newHarness(t, nil)
	c := h.chat()
	h.fake.script(reply{text: "partial answer", err: errors.New("provider: overloaded")})
	evs := h.send(c.ID, "go", h.cfg())
	if e := last(evs); e.Error != "provider: overloaded" {
		t.Fatalf("done %+v", e)
	}
	msgs := h.valid(c.ID)
	if len(msgs) != 2 || !msgs[1].Partial || msgs[1].Error != "provider: overloaded" {
		t.Fatalf("history:\n%s", dump(msgs))
	}
}

func TestUnofferedToolCallIsRefused(t *testing.T) {
	h := newHarness(t, nil)
	c := h.chat()
	h.fake.script(reply{calls: []llm.ToolCall{call("1", "propose_kv", `{"key":"a","to":"b"}`)}})
	cfg := h.cfg()
	cfg.Tools = []string{"read_x"}
	evs := h.send(c.ID, "go", cfg)
	if e := last(evs); !strings.Contains(e.Error, "wasn't offered") {
		t.Fatalf("done %+v", e)
	}
	if len(h.messages(c.ID)) != 0 || h.applier.get("a") != "" {
		t.Fatal("an unoffered tool must not run")
	}
}

func TestOneTurnPerChat(t *testing.T) {
	h := newHarness(t, nil)
	c := h.chat()
	release := make(chan struct{})
	h.fake.script(reply{text: "slow reply", block: release})
	if _, _, err := h.eng.Start(t.Context(), c.ID, Input{Text: "one"}, h.cfg()); err != nil {
		t.Fatal(err)
	}
	if _, _, err := h.eng.Start(t.Context(), c.ID, Input{Text: "two"}, h.cfg()); !errors.Is(err, ErrBusy) {
		t.Fatalf("second start: %v", err)
	}
	// Another chat is free.
	other := h.chat()
	h.send(other.ID, "hi", h.cfg())
	close(release)
	h.finish(c.ID)
}

func TestCrashLeftOpenExchangeIsClosed(t *testing.T) {
	h := newHarness(t, nil)
	c := h.chat()
	if _, err := h.store.AddMessages(t.Context(), c.ID,
		Message{Role: "user", Text: "q"},
		Message{Role: "assistant", Hidden: true, ToolCalls: []llm.ToolCall{call("dangling", "read_x", "{}")}}); err != nil {
		t.Fatal(err)
	}
	h.send(c.ID, "again", h.cfg())
	msgs := h.valid(c.ID)
	if !strings.Contains(msgs[2].Text, "interrupted") {
		t.Fatalf("history:\n%s", dump(msgs))
	}
}

// ---- the one SQLite connection ----

func TestTurnHoldsNoTransactionWhileWaiting(t *testing.T) {
	h := newHarness(t, nil)
	c := h.chat()
	if _, err := h.db.Exec(`CREATE TABLE probe (v INTEGER) STRICT`); err != nil {
		t.Fatal(err)
	}
	write := func(stage string) {
		t.Helper()
		ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
		defer cancel()
		tx, err := h.db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatalf("%s: a write had to wait: %v", stage, err)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO probe VALUES (1)`); err != nil {
			t.Fatalf("%s: %v", stage, err)
		}
		if err := tx.Commit(); err != nil {
			t.Fatalf("%s: %v", stage, err)
		}
		if _, err := h.eng.NewChat(ctx, "main", stage); err != nil {
			t.Fatalf("%s: %v", stage, err)
		}
	}
	modelWait := make(chan struct{})
	started := make(chan struct{})
	h.fake.script(
		reply{block: modelWait, started: started, calls: []llm.ToolCall{call("s", "slow", "{}")}},
		reply{text: "done"},
	)
	if _, _, err := h.eng.Start(t.Context(), c.ID, Input{Text: "go"}, h.cfg()); err != nil {
		t.Fatal(err)
	}
	<-started
	write("during the model call")
	close(modelWait)
	<-h.slowStarted
	write("during a tool")
	close(h.slowRelease)
	h.finish(c.ID)
	h.valid(c.ID)
}

// ---- events ----

func TestEventsReplayAfterReconnect(t *testing.T) {
	h := newHarness(t, nil)
	c := h.chat()
	release := make(chan struct{})
	started := make(chan struct{})
	h.fake.script(reply{text: "one two three four", block: release, started: started})
	if _, _, err := h.eng.Start(t.Context(), c.ID, Input{Text: "go"}, h.cfg()); err != nil {
		t.Fatal(err)
	}
	<-started
	// First connection: read what's there, then "lose" the connection.
	first, _, drop := h.eng.Subscribe(c.ID, 0)
	drop()
	if len(first) == 0 || first[0].Type != EvStart {
		t.Fatalf("first %+v", first)
	}
	seen := first[len(first)-1].Seq
	close(release)
	// Reconnect with the last seq: get the rest, nothing twice.
	replay, live, stop := h.eng.Subscribe(c.ID, seen)
	defer stop()
	got := append([]Event(nil), replay...)
	for len(got) == 0 || got[len(got)-1].Type != EvDone {
		select {
		case e, ok := <-live:
			if !ok {
				t.Fatal("live closed early")
			}
			got = append(got, e)
		case <-time.After(5 * time.Second):
			t.Fatalf("no done; got %+v", got)
		}
	}
	text := ""
	for _, e := range first {
		text += e.Text
	}
	prev := seen
	for _, e := range got {
		if e.Seq <= prev {
			t.Fatalf("seq %d after %d", e.Seq, prev)
		}
		prev = e.Seq
		if e.Type == EvDelta {
			text += e.Text
		}
	}
	if text != "one two three four" {
		t.Fatalf("text %q", text)
	}
	// After the turn the log is still there for a late reader.
	all, _, stop2 := h.eng.Subscribe(c.ID, 0)
	stop2()
	if all[len(all)-1].Type != EvDone {
		t.Fatal("late reader missed the end")
	}
}

// ---- compaction ----

func TestCompactionAndUndo(t *testing.T) {
	h := newHarness(t, nil)
	c := h.chat()
	for i := range 4 {
		h.fake.script(reply{text: fmt.Sprintf("answer %d", i)})
		h.send(c.ID, fmt.Sprintf("question %d", i), h.cfg())
	}
	var got string
	sum := func(_ context.Context, transcript string) (string, error) {
		got = transcript
		return "they asked four questions", nil
	}
	if _, err := h.eng.Compact(t.Context(), c.ID, sum); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "user: question 0") || !strings.Contains(got, "assistant: answer 1") || strings.Contains(got, "question 2") {
		t.Fatalf("transcript %q", got)
	}
	if s, _ := h.eng.Summary(t.Context(), c.ID); s != "they asked four questions" {
		t.Fatalf("summary %q", s)
	}
	h.fake.script(reply{text: "fifth"})
	h.send(c.ID, "question 4", h.cfg())
	req := h.fake.requests()[4]
	body, _ := json.Marshal(req.Messages)
	if strings.Contains(string(body), "question 0") || !strings.Contains(string(body), "they asked four questions") || !strings.Contains(string(body), "question 2") {
		t.Fatalf("request after compaction: %s", body)
	}
	if err := h.eng.UndoCompact(t.Context(), c.ID); err != nil {
		t.Fatal(err)
	}
	h.fake.script(reply{text: "sixth"})
	h.send(c.ID, "question 5", h.cfg())
	body, _ = json.Marshal(h.fake.requests()[5].Messages)
	if !strings.Contains(string(body), "question 0") || strings.Contains(string(body), "four questions") {
		t.Fatalf("request after undo: %s", body)
	}
	if len(h.messages(c.ID)) != 12 {
		t.Fatal("compaction must keep the original messages")
	}
}

func TestAutoCompaction(t *testing.T) {
	h := newHarness(t, func(o *Options) { o.HistoryCap = 400 })
	c := h.chat()
	calls := 0
	cfg := h.cfg()
	cfg.Summarize = func(context.Context, string) (string, error) { calls++; return "short summary", nil }
	for i := range 4 {
		h.fake.script(reply{text: long(60)})
		evs := h.send(c.ID, fmt.Sprintf("q%d %s", i, long(60)), cfg)
		if i == 3 {
			found := false
			for _, e := range evs {
				found = found || (e.Type == EvCompacted && e.Text == "short summary")
			}
			if !found {
				t.Fatalf("no compaction event: %+v", evs)
			}
		}
	}
	if calls == 0 {
		t.Fatal("auto-compaction never ran")
	}
	body, _ := json.Marshal(h.fake.requests()[3].Messages)
	if !strings.Contains(string(body), "short summary") {
		t.Fatalf("request %s", body)
	}
	// A failing summarizer is reported and the turn still runs.
	cfg.Summarize = func(context.Context, string) (string, error) { return "", errors.New("summary model down") }
	h.fake.script(reply{text: "fine"})
	evs := h.send(c.ID, "q4 "+long(200), cfg)
	if last(evs).Error != "" {
		t.Fatalf("turn failed: %+v", last(evs))
	}
}

// ---- proposals and logs ----

func TestProposalLifecycle(t *testing.T) {
	h := newHarness(t, nil)
	c := h.chat()
	ctx := t.Context()
	h.fake.script(
		reply{calls: []llm.ToolCall{call("1", "propose_kv", `{"key":"day","to":"gym first"}`)}},
		reply{text: "Here's a plan."},
		reply{calls: []llm.ToolCall{call("2", "propose_kv", `{"key":"day","to":"reading first"}`), call("3", "propose_other", `{"key":"week","to":"light"}`)}},
		reply{text: "Updated."},
	)
	evs := h.send(c.ID, "plan my day", h.cfg())
	var card *Proposal
	for _, e := range evs {
		if e.Proposal != nil {
			card = e.Proposal
		}
	}
	if card == nil || card.Status != StatusPending || card.Preview.Summary != "day → gym first" {
		t.Fatalf("card %+v", card)
	}
	if h.applier.get("day") != "" {
		t.Fatal("a proposal must not change anything")
	}
	if res := h.messages(c.ID)[2].Text; !strings.Contains(res, `"proposal_id":1`) || !strings.Contains(res, "pending") {
		t.Fatalf("tool result %q", res)
	}
	h.send(c.ID, "reading first instead", h.cfg())
	props, _ := h.eng.Proposals(ctx, c.ID)
	if len(props) != 3 || props[0].Status != StatusSuperseded || props[1].Status != StatusPending || props[2].Status != StatusPending {
		t.Fatalf("proposals %+v", props)
	}
	if _, err := h.eng.Apply(ctx, props[0].ID, nil); !errors.Is(err, ErrState) {
		t.Fatalf("applying a superseded proposal: %v", err)
	}

	// Apply, then undo.
	p, err := h.eng.Apply(ctx, props[1].ID, nil)
	if err != nil || p.Status != StatusApplied || !p.CanUndo || h.applier.get("day") != "reading first" {
		t.Fatalf("apply %+v %v", p, err)
	}
	if _, err := h.eng.Apply(ctx, p.ID, nil); !errors.Is(err, ErrState) {
		t.Fatal("applied twice")
	}
	p, err = h.eng.Undo(ctx, p.ID)
	if err != nil || p.Status != StatusUndone || h.applier.get("day") != "" {
		t.Fatalf("undo %+v %v", p, err)
	}

	// The data changed since the preview: stale, nothing applied.
	h.applier.touch()
	p, err = h.eng.Apply(ctx, props[2].ID, nil)
	if err != nil || p.Status != StatusStale || h.applier.get("week") != "" {
		t.Fatalf("stale %+v %v", p, err)
	}
}

func TestApplyEditedOpsIsPreviewedAgain(t *testing.T) {
	h := newHarness(t, nil)
	c := h.chat()
	ctx := t.Context()
	h.fake.script(reply{calls: []llm.ToolCall{call("1", "propose_kv", `{"key":"day","to":"gym"}`)}}, reply{text: "ok"})
	h.send(c.ID, "plan", h.cfg())
	props, _ := h.eng.Proposals(ctx, c.ID)
	// Something else changed the data; the tweak is previewed afresh, so
	// it applies against the current state.
	h.applier.touch()
	if _, err := h.eng.Apply(ctx, props[0].ID, json.RawMessage(`{"nope":1}`)); err == nil {
		t.Fatal("bad edited ops must fail the preview")
	}
	if p, _ := h.store.Proposal(ctx, props[0].ID); p.Status != StatusPending {
		t.Fatalf("a failed preview must leave it pending: %+v", p)
	}
	p, err := h.eng.Apply(ctx, props[0].ID, json.RawMessage(`{"key":"day","to":"swim"}`))
	if err != nil || p.Status != StatusApplied || h.applier.get("day") != "swim" || !strings.Contains(string(p.Ops), "swim") {
		t.Fatalf("edited apply %+v %v", p, err)
	}

	// A module error: failed, with the reason.
	h.fake.script(reply{calls: []llm.ToolCall{call("2", "propose_kv", `{"key":"day","to":"boom"}`)}}, reply{text: "ok"})
	h.send(c.ID, "again", h.cfg())
	props, _ = h.eng.Proposals(ctx, c.ID)
	p, err = h.eng.Apply(ctx, props[1].ID, nil)
	if err != nil || p.Status != StatusFailed || p.Error != "the module refused" {
		t.Fatalf("failed %+v %v", p, err)
	}
	// Not now, on the failed card.
	if p, err = h.eng.Dismiss(ctx, p.ID); err != nil || p.Status != StatusDismissed || p.Error != "" {
		t.Fatalf("dismiss failed %+v %v", p, err)
	}
	if _, err = h.eng.Dismiss(ctx, props[0].ID); !errors.Is(err, ErrState) {
		t.Fatalf("an applied card can't be dismissed: %v", err)
	}
	// The next message says what a tweak changed.
	if note := feedbackNote([]Proposal{{ID: 1, Title: "gym", Status: StatusApplied, Preview: Preview{Summary: "swim", Edited: true}}}); !strings.Contains(note, `changed and applied "gym" (#1), now "swim"`) {
		t.Fatal(note)
	}
	// Dismiss.
	h.fake.script(reply{calls: []llm.ToolCall{call("3", "propose_kv", `{"key":"day","to":"rest"}`)}}, reply{text: "ok"})
	h.send(c.ID, "once more", h.cfg())
	props, _ = h.eng.Proposals(ctx, c.ID)
	if p, err = h.eng.Dismiss(ctx, props[2].ID); err != nil || p.Status != StatusDismissed {
		t.Fatalf("dismiss %+v %v", p, err)
	}
}

func TestLogAppliesAtOnceWithUndo(t *testing.T) {
	h := newHarness(t, nil)
	c := h.chat()
	ctx := t.Context()
	h.fake.script(
		reply{calls: []llm.ToolCall{call("1", "log_kv", `{"key":"gym","to":"done"}`), call("2", "log_kv", `{"key":"locked","to":"set"}`)}},
		reply{text: "Logged."},
	)
	h.send(c.ID, "did the gym", h.cfg())
	if h.applier.get("gym") != "done" {
		t.Fatal("a log applies at once")
	}
	msgs := h.valid(c.ID)
	final := msgs[len(msgs)-1]
	if len(final.Receipts) != 2 || final.Receipts[0].ProposalID == 0 || final.Receipts[0].Kind != KindLog || final.Receipts[0].Title != "set gym" {
		t.Fatalf("receipts %+v", final.Receipts)
	}
	p, err := h.eng.Undo(ctx, final.Receipts[0].ProposalID)
	if err != nil || p.Status != StatusUndone || h.applier.get("gym") != "" {
		t.Fatalf("undo %+v %v", p, err)
	}
	// One that can't be undone says so.
	if _, err := h.eng.Undo(ctx, final.Receipts[1].ProposalID); !errors.Is(err, ErrState) {
		t.Fatalf("undo of a can't-undo log: %v", err)
	}
}

// ---- trash and attachments ----

func pngBytes(t *testing.T, w, hgt int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, hgt))
	for y := range hgt {
		for x := range w {
			img.Set(x, y, color.RGBA{200, 30, 30, 255})
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestTrashPurgeAndOrphanCleanup(t *testing.T) {
	h := newHarness(t, nil)
	ctx := t.Context()
	keep, gone := h.chat(), h.chat()
	sent, err := h.eng.Attach(ctx, gone.ID, "photo.png", pngBytes(t, 8, 8))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := h.eng.Start(ctx, gone.ID, Input{Text: "look", Attachments: []string{sent.ID}}, h.cfg()); err != nil {
		t.Fatal(err)
	}
	h.finish(gone.ID)
	kept, _ := h.eng.Attach(ctx, keep.ID, "kept.png", pngBytes(t, 8, 8))
	if _, _, err := h.eng.Start(ctx, keep.ID, Input{Text: "look", Attachments: []string{kept.ID}}, h.cfg()); err != nil {
		t.Fatal(err)
	}
	h.finish(keep.ID)
	unsent, _ := h.eng.Attach(ctx, keep.ID, "draft.csv", []byte("a,b\n1,2\n"))
	stray := filepath.Join(h.dir, "attachments", strings.Repeat("ab", 16))
	if err := os.WriteFile(stray, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-48 * time.Hour)
	_ = os.Chtimes(stray, old, old)

	if err := h.eng.Trash(ctx, gone.ID); err != nil {
		t.Fatal(err)
	}
	if list, _ := h.store.Chats(ctx, "main", true); len(list) != 1 || list[0].ID != gone.ID {
		t.Fatalf("trash %+v", list)
	}
	if _, _, err := h.eng.Start(ctx, gone.ID, Input{Text: "x"}, h.cfg()); !errors.Is(err, ErrState) {
		t.Fatalf("a trashed chat must not take messages: %v", err)
	}
	// Not yet 30 days: nothing purged.
	h.clock.add(29 * 24 * time.Hour)
	if n, _ := h.eng.PurgeTrash(ctx); n != 0 {
		t.Fatalf("purged %d early", n)
	}
	h.clock.add(2 * 24 * time.Hour)
	if n, err := h.eng.PurgeTrash(ctx); n != 1 || err != nil {
		t.Fatalf("purged %d %v", n, err)
	}
	if _, err := h.store.Chat(ctx, gone.ID); !errors.Is(err, ErrNotFound) {
		t.Fatal("purged chat still there")
	}
	if _, err := h.store.AttachmentData(ctx, sent.ID); !errors.Is(err, ErrNotFound) {
		t.Fatal("a purged chat's attachment file is still there")
	}
	// Cleanup: the unsent one (past the grace) and the stray file go; the
	// sent one stays.
	n, err := h.eng.CleanAttachments(ctx)
	if err != nil || n != 2 {
		t.Fatalf("cleaned %d %v", n, err)
	}
	if _, err := h.store.Attachment(ctx, unsent.ID); !errors.Is(err, ErrNotFound) {
		t.Fatal("unsent attachment kept")
	}
	if _, err := os.Stat(stray); !os.IsNotExist(err) {
		t.Fatal("stray file kept")
	}
	if _, err := h.store.AttachmentData(ctx, kept.ID); err != nil {
		t.Fatalf("sent attachment lost: %v", err)
	}
	// Restore works for a chat still in the trash.
	if err := h.eng.Trash(ctx, keep.ID); err != nil {
		t.Fatal(err)
	}
	if err := h.eng.Restore(ctx, keep.ID); err != nil {
		t.Fatal(err)
	}
	if c, _ := h.store.Chat(ctx, keep.ID); c.TrashedAt != nil {
		t.Fatal("not restored")
	}
}

func TestAttachmentsInRequests(t *testing.T) {
	h := newHarness(t, func(o *Options) { o.MaxImagePx = 64; o.InlineText = 20 })
	ctx := t.Context()
	c := h.chat()
	img, err := h.eng.Attach(ctx, c.ID, "big.png", pngBytes(t, 400, 200))
	if err != nil || img.Kind != KindImage || img.Mime != "image/png" {
		t.Fatalf("%+v %v", img, err)
	}
	csv, err := h.eng.Attach(ctx, c.ID, "dsa.csv", []byte(strings.Repeat("topic,done\n", 10)))
	if err != nil || csv.Kind != KindText {
		t.Fatalf("%+v %v", csv, err)
	}
	if _, err := h.eng.Attach(ctx, c.ID, "x.png", []byte("not really a png")); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("fake png: %v", err)
	}
	if _, err := h.eng.Attach(ctx, c.ID, "a.exe", []byte{0, 1, 2}); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("binary: %v", err)
	}
	if _, _, err := h.eng.Start(ctx, c.ID, Input{Text: "see", Attachments: []string{img.ID, csv.ID}}, h.cfg()); err != nil {
		t.Fatal(err)
	}
	h.finish(c.ID)
	parts, ok := h.fake.requests()[0].Messages[1].Content.([]llm.Part)
	if !ok || len(parts) != 2 || parts[0].Type != "image_url" || !strings.HasPrefix(parts[0].ImageURL.URL, "data:image/jpeg;base64,") {
		t.Fatalf("content %+v", h.fake.requests()[0].Messages[1].Content)
	}
	if !strings.Contains(parts[1].Text, "too long to include") || !strings.Contains(parts[1].Text, csv.ID) {
		t.Fatalf("text part %q", parts[1].Text)
	}
	// Downscaled to 64 px on the long side.
	uri := parts[0].ImageURL.URL
	if len(uri) > 20000 {
		t.Fatalf("image not downscaled: %d bytes", len(uri))
	}
	// A model without vision gets a note instead.
	h.llm.m.Vision = false
	cfg := h.cfg()
	cfg.LLM = h.llm
	h.send(c.ID, "again", cfg)
	s, _ := json.Marshal(h.fake.requests()[1].Messages[1].Content)
	if !strings.Contains(string(s), "can't see images") {
		t.Fatalf("no-vision content %s", s)
	}
	_, text, err := h.eng.ReadAttachment(ctx, c.ID, csv.ID)
	if err != nil || !strings.HasPrefix(text, "topic,done") {
		t.Fatalf("read %q %v", text, err)
	}
	if _, _, err := h.eng.ReadAttachment(ctx, c.ID+1, csv.ID); !errors.Is(err, ErrNotFound) {
		t.Fatal("another chat's attachment must not be readable")
	}
}

func waitFor(t *testing.T, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatal("timed out")
		}
		time.Sleep(5 * time.Millisecond)
	}
}
