package agent

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/ajay-v11/erid/server/models/llm"
)

func TestFeedbackNoteReachesTheNextMessageOnce(t *testing.T) {
	h := newHarness(t, nil)
	c := h.chat()
	ctx := t.Context()
	h.fake.script(
		reply{calls: []llm.ToolCall{call("1", "log_kv", `{"key":"mood","to":"good"}`), call("2", "propose_kv", `{"key":"day","to":"gym"}`), call("3", "propose_other", `{"key":"week","to":"light"}`)}},
		reply{text: "Two ideas, and I logged your mood."},
	)
	h.send(c.ID, "plan", h.cfg())
	props, _ := h.eng.Proposals(ctx, c.ID)
	if _, err := h.eng.Apply(ctx, props[1].ID, nil); err != nil {
		t.Fatal(err)
	}
	h.clock.add(time.Second)
	if _, err := h.eng.Undo(ctx, props[0].ID); err != nil {
		t.Fatal(err)
	}
	h.clock.add(time.Second)
	if _, err := h.eng.Dismiss(ctx, props[2].ID); err != nil {
		t.Fatal(err)
	}
	h.send(c.ID, "thanks", h.cfg())
	msgs := h.messages(c.ID)
	var user Message
	for _, m := range msgs {
		if m.Role == "user" {
			user = m
		}
	}
	want := `[Since your last reply the owner applied "set day" (#2); undid "set mood" (#1); dismissed "set week" (#3).]`
	if !strings.HasPrefix(user.Text, want+"\n\nthanks") || user.Display() != "thanks" {
		t.Fatalf("note %q shown %q", user.Text, user.Display())
	}
	reqs := h.fake.requests()
	if got := reqs[len(reqs)-1].Messages; !strings.Contains(got[len(got)-1].Content.(string), want) {
		t.Fatalf("the model must see the note: %+v", got[len(got)-1])
	}
	// Told once.
	h.send(c.ID, "and again", h.cfg())
	msgs = h.messages(c.ID)
	if m := msgs[len(msgs)-2]; m.Role != "user" || m.Text != "and again" {
		t.Fatalf("note repeated: %+v", m)
	}
}

func TestBriefGoesWithTheNewestMessageOnly(t *testing.T) {
	h := newHarness(t, nil)
	c := h.chat()
	cfg := h.cfg()
	cfg.Brief = "Today brief: gym at 7."
	h.send(c.ID, "first", cfg)
	cfg.Brief = "Today brief: gym done."
	h.send(c.ID, "second", cfg)
	reqs := h.fake.requests()
	msgs := reqs[len(reqs)-1].Messages
	if msgs[0].Role != "system" || msgs[0].Content != "You are Rocky." {
		t.Fatalf("system must stay exactly as given: %+v", msgs[0])
	}
	if first := msgs[1].Content.(string); first != "first" {
		t.Fatalf("an old message must not keep a brief: %q", first)
	}
	if lastMsg := msgs[len(msgs)-1].Content.(string); lastMsg != "second\n\nToday brief: gym done." {
		t.Fatalf("newest message %q", lastMsg)
	}
	for _, m := range h.messages(c.ID) {
		if strings.Contains(m.Text, "brief") {
			t.Fatalf("the brief must never be saved: %+v", m)
		}
	}
}

func TestRecheckPreviewOpsAndStaleUndo(t *testing.T) {
	h := newHarness(t, nil)
	c := h.chat()
	ctx := t.Context()
	h.fake.script(reply{calls: []llm.ToolCall{call("1", "propose_kv", `{"key":"day","to":"gym"}`)}}, reply{text: "ok"})
	h.send(c.ID, "plan", h.cfg())
	props, _ := h.eng.Proposals(ctx, c.ID)
	id := props[0].ID

	// A tweak previews without saving.
	pv, err := h.eng.PreviewOps(ctx, id, json.RawMessage(`{"key":"day","to":"swim"}`))
	if err != nil || pv.Summary != "day → swim" {
		t.Fatalf("preview %+v %v", pv, err)
	}
	if _, err := h.eng.PreviewOps(ctx, id, json.RawMessage(`{"nope":1}`)); err == nil {
		t.Fatal("bad ops must fail the preview")
	}
	if p, _ := h.eng.Proposal(ctx, id); !strings.Contains(string(p.Ops), "gym") {
		t.Fatal("a preview must not save the tweak")
	}

	// Stale, then checked again, then applied.
	h.applier.touch()
	p, _ := h.eng.Apply(ctx, id, nil)
	if p.Status != StatusStale {
		t.Fatalf("want stale: %+v", p)
	}
	if _, err := h.eng.Recheck(ctx, id); err != nil {
		t.Fatal(err)
	}
	if p, err = h.eng.Apply(ctx, id, nil); err != nil || p.Status != StatusApplied {
		t.Fatalf("apply after recheck %+v %v", p, err)
	}
	if _, err := h.eng.Recheck(ctx, id); !errors.Is(err, ErrState) {
		t.Fatal("an applied proposal can't be rechecked")
	}

	// Changed since the apply: Undo turns off and says so.
	h.applier.staleUndo = true
	p, err = h.eng.Undo(ctx, id)
	if !errors.Is(err, ErrStale) || p.Status != StatusApplied || p.CanUndo || p.Error == "" {
		t.Fatalf("stale undo %+v %v", p, err)
	}
	if h.applier.get("day") != "gym" {
		t.Fatal("a stale undo must change nothing")
	}
}
