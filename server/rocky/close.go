package rocky

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/ajay-v11/erid/server/agent"
	"github.com/ajay-v11/erid/server/models/llm"
)

// closeTool lets Rocky set its own card aside when the owner says no in
// chat. It only touches cards in the same chat that still wait for the
// owner; plans and the journal don't change, and Show brings a card back.
func closeTool(e *agent.Engine) agent.Tool {
	return agent.Tool{
		Kind: agent.KindRead,
		Def: llm.Function{Name: "close_proposal",
			Description: "Close a card the owner said no to.",
			Parameters: map[string]any{"type": "object", "additionalProperties": false, "properties": map[string]any{
				"proposal_id": map[string]any{"type": "integer"}}}},
		Run: func(ctx context.Context, call agent.ToolCall) (agent.Result, error) {
			var in struct {
				ID int64 `json:"proposal_id"`
			}
			if err := json.Unmarshal(call.Args, &in); err != nil {
				return agent.Result{}, errors.New("proposal_id must be a number")
			}
			all, err := e.Proposals(ctx, call.ChatID)
			if err != nil {
				return agent.Result{}, errors.New("couldn't read the cards")
			}
			var open []agent.Proposal
			var names []string
			for _, p := range all {
				if p.Open() {
					open = append(open, p)
					names = append(names, fmt.Sprintf("#%d %s", p.ID, p.Title))
				}
			}
			if len(open) == 0 {
				return agent.Result{Text: "No card is open; nothing to close."}, nil
			}
			if in.ID == 0 && len(open) == 1 {
				in.ID = open[0].ID
			}
			for _, p := range open {
				if p.ID != in.ID {
					continue
				}
				if _, err := e.Withdraw(ctx, p.ID); err != nil {
					return agent.Result{}, errors.New("the card couldn't be closed; the owner may have just used it")
				}
				return agent.Result{Text: fmt.Sprintf("Closed #%d %q. Nothing changed in the plans.", p.ID, p.Title), Title: p.Title}, nil
			}
			return agent.Result{}, fmt.Errorf("say which card with proposal_id. Open: %s", strings.Join(names, "; "))
		},
	}
}
