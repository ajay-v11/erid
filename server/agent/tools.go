package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"

	"github.com/ajay-v11/erid/server/models/llm"
)

// Kind is what a tool does to the owner's data.
type Kind string

const (
	// KindRead changes none of the owner's data; its result goes back to
	// the model.
	KindRead Kind = "read"
	// KindLog changes something small at once (a task done, a mood) and
	// leaves a receipt with Undo.
	KindLog Kind = "log"
	// KindPropose changes nothing: it leaves a proposal card the owner
	// applies, tweaks or dismisses.
	KindPropose Kind = "propose"
)

// Tool is one function the model may call. Modules register their own
// through tool packs; the engine never knows what the ops mean.
type Tool struct {
	Def  llm.Function
	Kind Kind
	// Module names the Applier for Log and Propose tools.
	Module string
	Run    func(ctx context.Context, call ToolCall) (Result, error)
}

// ToolCall is what a tool's Run gets.
type ToolCall struct {
	ChatID int64
	Name   string
	Args   json.RawMessage
}

// Result is what a tool's Run returns.
type Result struct {
	// Text goes back to the model as the tool result. Keep it short.
	Text string
	// Ops, for Log and Propose tools: the change, in the module's own
	// format, handed to its Applier.
	Ops json.RawMessage
	// Title labels the receipt or card ("Gym marked done").
	Title string
}

// Applier is one module's hook for changes the agent makes. Ops are the
// module's own JSON; the engine stores and passes them unread.
type Applier interface {
	// Preview is a dry run: what would change, without changing it.
	Preview(ctx context.Context, ops json.RawMessage) (Preview, error)
	// Apply makes the change all-or-nothing, but only if the state still
	// matches the fingerprint Preview gave; otherwise it returns an error
	// wrapping ErrStale. It returns the ops that undo it.
	Apply(ctx context.Context, ops json.RawMessage, fingerprint string) (Applied, error)
	// Undo reverses an Apply with the ops it returned.
	Undo(ctx context.Context, undo json.RawMessage) error
}

// Preview is an Applier's dry run.
type Preview struct {
	Summary     string          `json:"summary"`          // one line for the model and the card
	Detail      json.RawMessage `json:"detail,omitempty"` // module-specific, for the card
	Fingerprint string          `json:"fingerprint"`      // the state the preview read
	CanUndo     bool            `json:"can_undo"`
	Edited      bool            `json:"edited,omitempty"` // the owner tweaked the ops, so the title may be out of date
}

// Applied is the result of an Apply.
type Applied struct {
	Undo    json.RawMessage
	CanUndo bool
}

// ErrStale: the data changed since the preview; the proposal can't apply.
var ErrStale = errors.New("the plan changed since this was proposed")

// RefusedError is a change a module refused: bad ops, an unknown ID, a
// locked month. Nothing changed, and its message is safe to show the
// owner (unlike a database error).
type RefusedError struct{ Msg string }

func (e *RefusedError) Error() string { return e.Msg }

// Refused makes a RefusedError.
func Refused(format string, a ...any) error { return &RefusedError{Msg: fmt.Sprintf(format, a...)} }

// Registry holds every tool and every module's Applier.
type Registry struct {
	mu       sync.RWMutex
	tools    map[string]Tool
	order    []string
	appliers map[string]Applier
}

func NewRegistry() *Registry {
	return &Registry{tools: map[string]Tool{}, appliers: map[string]Applier{}}
}

// Register adds a tool. Names are unique.
func (r *Registry) Register(t Tool) error {
	if t.Def.Name == "" || t.Run == nil {
		return errors.New("agent: a tool needs a name and a Run")
	}
	switch t.Kind {
	case KindRead:
	case KindLog, KindPropose:
		if t.Module == "" {
			return fmt.Errorf("agent: tool %s changes data but names no module", t.Def.Name)
		}
	default:
		return fmt.Errorf("agent: tool %s has unknown kind %q", t.Def.Name, t.Kind)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.tools[t.Def.Name]; ok {
		return fmt.Errorf("agent: tool %s registered twice", t.Def.Name)
	}
	r.tools[t.Def.Name] = t
	r.order = append(r.order, t.Def.Name)
	return nil
}

// SetApplier sets a module's Applier.
func (r *Registry) SetApplier(module string, a Applier) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.appliers[module] = a
}

// Tool returns a tool by name.
func (r *Registry) Tool(name string) (Tool, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	t, ok := r.tools[name]
	return t, ok
}

// Applier returns a module's Applier.
func (r *Registry) Applier(module string) (Applier, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	a, ok := r.appliers[module]
	return a, ok
}

// Names lists every tool in registration order.
func (r *Registry) Names() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return append([]string(nil), r.order...)
}

// Defs returns the definitions of the named tools, in the order given.
// Unknown names are an error.
func (r *Registry) Defs(names []string) ([]llm.Tool, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]llm.Tool, 0, len(names))
	for _, n := range names {
		t, ok := r.tools[n]
		if !ok {
			return nil, fmt.Errorf("agent: no tool %q", n)
		}
		out = append(out, llm.Tool{Type: "function", Function: t.Def})
	}
	return out, nil
}
