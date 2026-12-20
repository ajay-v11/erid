package rocky

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/ajay-v11/erid/server/agent"
	"github.com/ajay-v11/erid/server/api"
)

// publicProposal is the card the UI renders. The undo payload and the
// fingerprint never leave the server.
func publicProposal(p agent.Proposal) api.RockyProposal {
	out := api.RockyProposal{Id: p.ID, ChatId: p.ChatID, Type: api.RockyToolType(p.ToolKind), Tool: p.Kind,
		Module: api.RockyProposalModule(p.Module), Title: p.Title, Summary: p.Preview.Summary,
		Status: api.RockyProposalStatus(p.Status), CanUndo: p.CanUndo, CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt}
	out.Card = card(p.Preview.Detail)
	out.Ops = []map[string]any{}
	if err := json.Unmarshal(p.Ops, &out.Ops); err != nil || out.Ops == nil {
		out.Ops = []map[string]any{}
	}
	switch {
	case p.Status == agent.StatusStale:
		msg := "Things changed since this was proposed."
		out.Error = &msg
	case p.Error != "":
		out.Error = &p.Error
	}
	return out
}

func card(detail json.RawMessage) api.RockyCard {
	var c api.RockyCard
	_ = json.Unmarshal(detail, &c)
	if c.Lines == nil {
		c.Lines = []api.RockyCardLine{}
	}
	if c.Pace == nil {
		c.Pace = []api.RockyPace{}
	}
	if c.Checks == nil {
		c.Checks = []string{}
	}
	return c
}

func opsJSON(ops *[]map[string]any) (json.RawMessage, error) {
	if ops == nil {
		return nil, nil
	}
	if len(*ops) == 0 || len(*ops) > 100 {
		return nil, invalid
	}
	return json.Marshal(*ops)
}

// handleProposal serves the card actions. A proposal belongs to a main
// chat that isn't in the trash, or it isn't found.
func (s *Service) handleProposal(w http.ResponseWriter, r *http.Request, route string) (any, error) {
	if s == nil {
		return nil, off
	}
	ctx := r.Context()
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		return nil, invalid
	}
	p, err := s.engine.Proposal(ctx, id)
	if err != nil {
		return nil, err
	}
	c, err := s.engine.Store().Chat(ctx, p.ChatID)
	if err != nil {
		return nil, err
	}
	if c.Profile != profile || c.TrashedAt != nil {
		return nil, agent.ErrNotFound
	}
	state := func(p agent.Proposal, err error) (any, error) {
		if errors.Is(err, agent.ErrState) {
			return nil, proposalState
		}
		if err != nil {
			return nil, err
		}
		return publicProposal(p), nil
	}
	switch route {
	case "POST /proposals/{id}/apply":
		var in api.RockyApplyInput
		if !decode(w, r, &in) {
			return nil, invalid
		}
		ops, err := opsJSON(in.Ops)
		if err != nil {
			return nil, err
		}
		p, err := s.engine.Apply(ctx, id, ops)
		if err == nil && p.Status == agent.StatusStale {
			return nil, staleError{publicProposal(p)}
		}
		return state(p, err)
	case "POST /proposals/{id}/preview":
		var in api.RockyPreviewInput
		if !decode(w, r, &in) {
			return nil, invalid
		}
		ops, err := opsJSON(&in.Ops)
		if err != nil {
			return nil, err
		}
		pv, err := s.engine.PreviewOps(ctx, id, ops)
		var refused *agent.RefusedError
		switch {
		case errors.As(err, &refused):
			return api.RockyPreview{Ok: false, Summary: "", Error: &refused.Msg}, nil
		case errors.Is(err, agent.ErrState):
			return nil, proposalState
		case err != nil:
			return nil, err
		}
		c := card(pv.Detail)
		return api.RockyPreview{Ok: true, Summary: pv.Summary, CanUndo: pv.CanUndo, Card: &c}, nil
	case "POST /proposals/{id}/recheck":
		if !decode(w, r, &struct{}{}) {
			return nil, invalid
		}
		return state(s.engine.Recheck(ctx, id))
	case "POST /proposals/{id}/dismiss":
		if !decode(w, r, &struct{}{}) {
			return nil, invalid
		}
		return state(s.engine.Dismiss(ctx, id))
	case "POST /proposals/{id}/undo":
		if !decode(w, r, &struct{}{}) {
			return nil, invalid
		}
		p, err := s.engine.Undo(ctx, id)
		if errors.Is(err, agent.ErrStale) {
			return nil, staleError{publicProposal(p)}
		}
		return state(p, err)
	}
	return nil, agent.ErrNotFound
}
