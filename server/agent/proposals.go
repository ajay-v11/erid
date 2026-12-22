package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// Proposal lifecycle:
//
//	pending ─ Apply ─▶ applied ─ Undo ─▶ undone
//	   │          └──▶ stale (the data changed) / failed
//	   ├─ Dismiss ─▶ dismissed
//	   └─ a newer one of the same kind in the chat ─▶ superseded
//	stale, failed ─ Dismiss ─▶ dismissed
//	stale, failed, undone, dismissed ─ Recheck ─▶ pending (a fresh preview)
//
// Logs are saved already applied, with their undo. Applying and undoing
// call the module's Applier with no transaction open; one runs at a time.
// Every owner action flags the proposal so the next message tells the
// model what happened (Feedback).

// Proposals lists a chat's proposals and logs, oldest first.
func (e *Engine) Proposals(ctx context.Context, chatID int64) ([]Proposal, error) {
	return e.store.Proposals(ctx, chatID)
}

// Proposal returns one proposal or log.
func (e *Engine) Proposal(ctx context.Context, id int64) (Proposal, error) {
	return e.store.Proposal(ctx, id)
}

// PreviewOps dry-runs edited ops for a proposal (the owner's tweak)
// without saving anything. The proposal must still be pending.
func (e *Engine) PreviewOps(ctx context.Context, id int64, ops json.RawMessage) (Preview, error) {
	p, err := e.store.Proposal(ctx, id)
	if err != nil {
		return Preview{}, err
	}
	if p.Status != StatusPending || p.ToolKind != KindPropose {
		return Preview{}, ErrState
	}
	a, ok := e.tools.Applier(p.Module)
	if !ok {
		return Preview{}, fmt.Errorf("%s is switched off", p.Module)
	}
	if len(ops) == 0 || !json.Valid(ops) {
		return Preview{}, ErrInvalidOps
	}
	return a.Preview(ctx, ops)
}

// ErrInvalidOps: edited ops are missing or not JSON.
var ErrInvalidOps = errors.New("edited ops are not valid JSON")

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
			return p, ErrInvalidOps
		}
		pv, err := a.Preview(ctx, edited)
		if err != nil {
			return p, err
		}
		pv.Edited = true
		p.Ops, p.Preview, p.CanUndo = edited, pv, pv.CanUndo
	}
	applied, err := a.Apply(ctx, p.Ops, p.Preview.Fingerprint)
	switch {
	case errors.Is(err, ErrStale):
		p.Status, p.Error = StatusStale, ErrStale.Error()
	case err != nil:
		p.Status, p.Error = StatusFailed, failure(err)
		var r *RefusedError
		if !errors.As(err, &r) {
			e.log.Error("agent: apply failed", "proposal", p.ID, "module", p.Module, "err", err)
		}
	default:
		p.Status, p.Error, p.Undo = StatusApplied, "", applied.Undo
		p.CanUndo = applied.CanUndo && len(applied.Undo) > 0
	}
	p.Notify = true
	return e.store.UpdateProposal(context.WithoutCancel(ctx), p, StatusPending)
}

// Recheck previews a stale, failed, undone or dismissed proposal again
// with its ops and makes it pending, so it can be applied ("Check again",
// "Try again", "Apply again"). A preview error leaves it as it was and is
// returned. Logs can be rechecked too once undone: they come back as a
// pending card.
func (e *Engine) Recheck(ctx context.Context, id int64) (Proposal, error) {
	e.applyMu.Lock()
	defer e.applyMu.Unlock()
	p, err := e.store.Proposal(ctx, id)
	if err != nil {
		return Proposal{}, err
	}
	switch p.Status {
	case StatusStale, StatusFailed, StatusUndone, StatusDismissed:
	default:
		return p, ErrState
	}
	a, ok := e.tools.Applier(p.Module)
	if !ok {
		return p, fmt.Errorf("%s is switched off", p.Module)
	}
	pv, err := a.Preview(ctx, p.Ops)
	if err != nil {
		return p, err
	}
	pv.Edited = p.Preview.Edited
	from := p.Status
	p.Preview, p.CanUndo, p.Status, p.Error, p.Undo = pv, pv.CanUndo, StatusPending, "", nil
	return e.store.UpdateProposal(context.WithoutCancel(ctx), p, from)
}

// Dismiss sets a pending, stale or failed proposal aside. The model hears
// of it with the next message.
func (e *Engine) Dismiss(ctx context.Context, id int64) (Proposal, error) {
	return e.dismiss(ctx, id, true)
}

// Withdraw is Dismiss from inside a turn, when the owner said no in chat:
// the model made the call, so it needs no note about it.
func (e *Engine) Withdraw(ctx context.Context, id int64) (Proposal, error) {
	return e.dismiss(context.WithoutCancel(ctx), id, false)
}

func (e *Engine) dismiss(ctx context.Context, id int64, notify bool) (Proposal, error) {
	e.applyMu.Lock()
	defer e.applyMu.Unlock()
	p, err := e.store.Proposal(ctx, id)
	if err != nil {
		return Proposal{}, err
	}
	if !p.Open() {
		return p, ErrState
	}
	from := p.Status
	p.Status, p.Error, p.Notify = StatusDismissed, "", notify
	return e.store.UpdateProposal(ctx, p, from)
}

// Open reports whether a proposal still waits for the owner.
func (p Proposal) Open() bool {
	return p.ToolKind == KindPropose && (p.Status == StatusPending || p.Status == StatusStale || p.Status == StatusFailed)
}

// Undo reverses an applied proposal or log. When the data changed since
// the apply (ErrStale) it can't be undone any more: CanUndo turns off and
// the error is returned with the saved proposal. Any other Applier error
// leaves it applied and is returned.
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
		if !errors.Is(err, ErrStale) {
			return p, err
		}
		p.CanUndo, p.Error = false, "changed since it was applied, so it can't be undone"
		saved, serr := e.store.UpdateProposal(context.WithoutCancel(ctx), p, StatusApplied)
		if serr != nil {
			return p, serr
		}
		return saved, err
	}
	p.Status, p.Error, p.Notify = StatusUndone, "", true
	return e.store.UpdateProposal(context.WithoutCancel(ctx), p, StatusApplied)
}

// failure is what a failed apply records: a module's refusal as it is,
// anything else (a database error) as a plain note.
func failure(err error) string {
	var r *RefusedError
	if errors.As(err, &r) {
		return r.Msg
	}
	return "couldn't apply; nothing changed"
}

// feedbackNote tells the model what the owner did with its proposals and
// logs since the last message. Empty when nothing happened.
func feedbackNote(ps []Proposal) string {
	var parts []string
	for _, p := range ps {
		title := p.Title
		if title == "" {
			title = p.Kind
		}
		var did string
		switch p.Status {
		case StatusApplied:
			if p.ToolKind == KindLog {
				continue // Rocky applied it; nothing new
			}
			did = "applied"
			if p.Preview.Edited {
				parts = append(parts, fmt.Sprintf("changed and applied %q (#%d), now %q", title, p.ID, p.Preview.Summary))
				continue
			}
		case StatusDismissed:
			did = "dismissed"
		case StatusUndone:
			did = "undid"
		case StatusStale:
			did = "tried to apply (the plan had changed since, so nothing changed)"
		case StatusFailed:
			did = "tried to apply (it failed, nothing changed)"
		default:
			continue
		}
		parts = append(parts, fmt.Sprintf("%s %q (#%d)", did, title, p.ID))
	}
	if len(parts) == 0 {
		return ""
	}
	return "[Since your last reply the owner " + strings.Join(parts, "; ") + ".]"
}
