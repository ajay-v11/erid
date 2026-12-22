package rocky

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/ajay-v11/erid/server/api"
)

func TestSayingNoClosesTheCard(t *testing.T) {
	w := newWorld(t)
	move := func(task string) step {
		return use("plans_propose_reschedule", map[string]any{"moves": []map[string]any{{"task_id": w.ids[task], "day": "2026-12-18"}}})
	}
	toolResult := func() string {
		req := w.f.last()
		s, _ := req.Messages[len(req.Messages)-1].Content.(string)
		return s
	}

	w.say("move reading to Friday", move("read"), step{text: "Friday?"})
	card := w.latest()
	w.say("no, leave it", use("close_proposal", map[string]any{}), step{text: "Closed."})
	if p := w.latest(); p.Id != card.Id || p.Status != api.ProposalDismissed || w.task("read").Day != "2026-12-17" {
		t.Fatalf("card: %+v", p)
	}
	w.act(card.Id, "apply", "{}", 409)
	// Rocky closed it, so no note says the owner did.
	w.say("thanks", step{text: "Sure."})
	if got := lastText(w.f.last()); strings.Contains(got, "Since your last reply") {
		t.Fatalf("note: %q", got)
	}
	// The owner can still bring it back.
	if p := w.act(card.Id, "recheck", "{}", 200); p.Status != api.ProposalPending {
		t.Fatalf("recheck: %+v", p)
	}

	// Two open cards: Rocky must say which, and only that one closes.
	w.say("and a page", use("journal_propose_entry", map[string]any{"text": "A quiet day."}), step{text: "Here."})
	entry := w.latest()
	w.say("no", use("close_proposal", map[string]any{}), step{text: "Which one?"})
	if got := toolResult(); !strings.Contains(got, "say which card") {
		t.Fatalf("result: %q", got)
	}
	w.say("the page", use("close_proposal", map[string]any{"proposal_id": entry.Id}), step{text: "Closed."})
	ps := w.proposals()
	if ps[0].Status != api.ProposalPending || ps[1].Status != api.ProposalDismissed {
		t.Fatalf("cards: %s %s", ps[0].Status, ps[1].Status)
	}

	// Another chat can't reach this one's cards, and General has no such tool.
	var other api.RockyChat
	_ = json.Unmarshal([]byte(w.call("POST", "/chats", "{}", 201)), &other)
	w.f.add(use("close_proposal", map[string]any{"proposal_id": card.Id}), step{text: "Nothing open."})
	w.call("POST", "/chats/2/messages", `{"text":"close it"}`, 200)
	if other.Id != 2 || w.proposals()[0].Status != api.ProposalPending {
		t.Fatal("a card closed from another chat")
	}
	if slices.Contains(w.s.tools(api.General), "close_proposal") || !slices.Contains(w.s.tools(api.Goals), "close_proposal") {
		t.Fatal("close_proposal is a Goals tool")
	}
}
