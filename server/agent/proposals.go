package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
)

// Proposal lifecycle:
//
//	pending ─ Apply ─▶ applied ─ Undo ─▶ undone
//	   │          └──▶ stale (the data changed) / failed
//	   ├─ Dismiss ─▶ dismissed
//	   └─ a newer one of the same kind in the chat ─▶ superseded
//
// Logs are saved already applied, with their undo. Applying and undoing
// call the module's Applier with no transaction open; one runs at a time.

// Proposals lists a chat's proposals and logs, oldest first.
func (e *Engine) Proposals(ctx context.Context, chatID int64) ([]Proposal, error) {
	return e.store.Proposals(ctx, chatID)
}

// Apply applies a pending proposal. With edited ops (the owner's tweak)
// they are previewed again first and replace the proposed ones; a preview
// error leaves the proposal pending and is returned. A stale or failed
// apply is recorded in the proposal's status and Error, not returned.
func (e *Engine) Apply(ctx context.Context, id int64, edited json.RawMessage) (Proposal, error) {
	e.applyMu.Lock()
	defer e.applyMu.Unlock()
	p, err := e.store.Proposal(ctx, id)
	if err != nil {
		return Proposal{}, err
	}
	if p.Status != StatusPending {
		return p, ErrState
	}
	a, ok := e.tools.Applier(p.Module)
	if !ok {
		return p, fmt.Errorf("%s is switched off", p.Module)
	}
	if len(edited) > 0 {
		if !json.Valid(edited) {
			return p, errors.New("edited ops are not valid JSON")
		}
		pv, err := a.Preview(ctx, edited)
		if err != nil {
			return p, err
		}
		p.Ops, p.Preview, p.CanUndo = edited, pv, pv.CanUndo
	}
	applied, err := a.Apply(ctx, p.Ops, p.Preview.Fingerprint)
	switch {
	case errors.Is(err, ErrStale):
		p.Status, p.Error = StatusStale, err.Error()
	case err != nil:
		p.Status, p.Error = StatusFailed, err.Error()
	default:
		p.Status, p.Error, p.Undo = StatusApplied, "", applied.Undo
		p.CanUndo = applied.CanUndo && len(applied.Undo) > 0
	}
	return e.store.UpdateProposal(context.WithoutCancel(ctx), p, StatusPending)
}

// Dismiss sets a pending proposal aside.
func (e *Engine) Dismiss(ctx context.Context, id int64) (Proposal, error) {
	e.applyMu.Lock()
	defer e.applyMu.Unlock()
	p, err := e.store.Proposal(ctx, id)
	if err != nil {
		return Proposal{}, err
	}
	if p.Status != StatusPending {
		return p, ErrState
	}
	p.Status = StatusDismissed
	return e.store.UpdateProposal(ctx, p, StatusPending)
}

// Undo reverses an applied proposal or log. An Applier error leaves it
// applied and is returned.
func (e *Engine) Undo(ctx context.Context, id int64) (Proposal, error) {
	e.applyMu.Lock()
	defer e.applyMu.Unlock()
	p, err := e.store.Proposal(ctx, id)
	if err != nil {
		return Proposal{}, err
	}
	if p.Status != StatusApplied || !p.CanUndo {
		return p, ErrState
	}
	a, ok := e.tools.Applier(p.Module)
	if !ok {
		return p, fmt.Errorf("%s is switched off", p.Module)
	}
	if err := a.Undo(ctx, p.Undo); err != nil {
		return p, err
	}
	p.Status, p.Error = StatusUndone, ""
	return e.store.UpdateProposal(context.WithoutCancel(ctx), p, StatusApplied)
}
