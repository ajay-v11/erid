package agent

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ajay-v11/erid/server/core"
	"github.com/ajay-v11/erid/server/models"
	"github.com/ajay-v11/erid/server/models/llm"
)

// ---- a scripted llm.Backend ----

type reply struct {
	text    string
	calls   []llm.ToolCall
	err     error         // sent after text
	block   chan struct{} // wait for this (or the context) before answering
	usage   *llm.Usage
	started chan struct{} // closed when the call begins
}

type fakeBackend struct {
	mu      sync.Mutex
	replies []reply
	reqs    []llm.Request
	// always, when set, answers every call past the script.
	always *reply
}

func (f *fakeBackend) script(r ...reply) {
	f.mu.Lock()
	f.replies = append(f.replies, r...)
	f.mu.Unlock()
}

func (f *fakeBackend) requests() []llm.Request {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]llm.Request(nil), f.reqs...)
}

func (f *fakeBackend) Stream(ctx context.Context, req llm.Request) <-chan llm.Event {
	f.mu.Lock()
	f.reqs = append(f.reqs, req)
	r := reply{text: "ok"}
	switch {
	case len(f.replies) > 0:
		r, f.replies = f.replies[0], f.replies[1:]
	case f.always != nil:
		r = *f.always
	}
	f.mu.Unlock()
	ch := make(chan llm.Event, 64)
	go func() {
		defer close(ch)
		if r.started != nil {
			close(r.started)
		}
		send := func(e llm.Event) bool {
			select {
			case ch <- e:
				return true
			case <-ctx.Done():
				return false
			}
		}
		for i, w := range strings.SplitAfter(r.text, " ") {
			if w == "" {
				continue
			}
			if !send(llm.Event{Delta: w}) {
				return
			}
			if i == 0 && r.block != nil {
				// Text first, then wait: lets a test stop mid-reply.
				select {
				case <-r.block:
				case <-ctx.Done():
					send(llm.Event{Err: ctx.Err()})
					return
				}
			}
		}
		if r.text == "" && r.block != nil {
			select {
			case <-r.block:
			case <-ctx.Done():
				send(llm.Event{Err: ctx.Err()})
				return
			}
		}
		if r.err != nil {
			send(llm.Event{Err: r.err})
			return
		}
		if len(r.calls) > 0 {
			send(llm.Event{ToolCalls: r.calls})
		}
		if r.usage != nil {
			send(llm.Event{Usage: r.usage})
		}
		send(llm.Event{Done: true})
	}()
	return ch
}

func (f *fakeBackend) Models(context.Context) ([]string, error) { return nil, nil }
func (f *fakeBackend) Scrub(s string) string                    { return s }

// backendLLM puts a raw llm.Backend behind the engine's LLM interface.
type backendLLM struct {
	b llm.Backend
	m models.Model
}

func (l backendLLM) Model() models.Model { return l.m }
func (l backendLLM) Stream(ctx context.Context, req llm.Request, _ models.Call) <-chan models.Event {
	out := make(chan models.Event, 64)
	go func() {
		defer close(out)
		for ev := range l.b.Stream(ctx, req) {
			out <- models.Event{Event: ev, Model: l.m}
		}
	}()
	return out
}

func call(id, name, args string) llm.ToolCall {
	return llm.ToolCall{ID: id, Type: "function", Function: llm.ToolCallFunction{Name: name, Arguments: args}}
}

// ---- a fake module Applier: a key-value store with a version ----

type fakeApplier struct {
	mu      sync.Mutex
	state   map[string]string
	version int
	applies int
	// staleUndo makes Undo report that the data changed since the apply.
	staleUndo bool
}

type kvOp struct {
	Key string `json:"key"`
	To  string `json:"to"`
}

func newFakeApplier() *fakeApplier { return &fakeApplier{state: map[string]string{}} }

func (a *fakeApplier) get(k string) string { a.mu.Lock(); defer a.mu.Unlock(); return a.state[k] }

// touch changes the state behind the agent's back.
func (a *fakeApplier) touch() { a.mu.Lock(); a.version++; a.mu.Unlock() }

func (a *fakeApplier) Preview(_ context.Context, ops json.RawMessage) (Preview, error) {
	var op kvOp
	if err := json.Unmarshal(ops, &op); err != nil || op.Key == "" {
		return Preview{}, errors.New("bad ops")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return Preview{Summary: op.Key + " → " + op.To, Fingerprint: strconv.Itoa(a.version), CanUndo: op.Key != "locked"}, nil
}

func (a *fakeApplier) Apply(_ context.Context, ops json.RawMessage, fp string) (Applied, error) {
	var op kvOp
	if err := json.Unmarshal(ops, &op); err != nil {
		return Applied{}, err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if fp != strconv.Itoa(a.version) {
		return Applied{}, ErrStale
	}
	if op.To == "boom" {
		return Applied{}, Refused("the module refused")
	}
	undo, _ := json.Marshal(kvOp{Key: op.Key, To: a.state[op.Key]})
	a.state[op.Key] = op.To
	a.version++
	a.applies++
	if op.Key == "locked" {
		return Applied{}, nil
	}
	return Applied{Undo: undo, CanUndo: true}, nil
}

func (a *fakeApplier) Undo(_ context.Context, undo json.RawMessage) error {
	var op kvOp
	if err := json.Unmarshal(undo, &op); err != nil {
		return err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.staleUndo {
		return ErrStale
	}
	a.state[op.Key] = op.To
	a.version++
	return nil
}

// ---- harness ----

type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) now() time.Time      { c.mu.Lock(); defer c.mu.Unlock(); return c.t }
func (c *clock) add(d time.Duration) { c.mu.Lock(); c.t = c.t.Add(d); c.mu.Unlock() }

type harness struct {
	t       *testing.T
	db      *sql.DB
	dir     string
	eng     *Engine
	store   *SQLiteStore
	fake    *fakeBackend
	llm     backendLLM
	applier *fakeApplier
	clock   *clock
	// release unblocks the "slow" tool.
	slowRelease chan struct{}
	slowStarted chan struct{}
}

func newHarness(t *testing.T, mod func(*Options)) *harness {
	t.Helper()
	dir := t.TempDir()
	db, err := core.OpenDB(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := core.Migrate(t.Context(), db, Migrations()); err != nil {
		t.Fatal(err)
	}
	h := &harness{t: t, db: db, dir: dir, fake: &fakeBackend{}, applier: newFakeApplier(),
		clock: &clock{t: time.Date(2026, 12, 19, 9, 0, 0, 0, time.UTC)}, slowRelease: make(chan struct{}), slowStarted: make(chan struct{}, 8)}
	h.store, err = NewSQLiteStore(db, filepath.Join(dir, "attachments"), h.clock.now)
	if err != nil {
		t.Fatal(err)
	}
	h.llm = backendLLM{b: h.fake, m: models.Model{ID: 1, Model: "fake-1", Name: "Fake", ContextWindow: 64000, Tools: true, Vision: true}}
	reg := NewRegistry()
	reg.SetApplier("kv", h.applier)
	obj := map[string]any{"type": "object"}
	must := func(err error) {
		if err != nil {
			t.Fatal(err)
		}
	}
	must(reg.Register(Tool{Def: llm.Function{Name: "read_x", Parameters: obj}, Kind: KindRead,
		Run: func(_ context.Context, c ToolCall) (Result, error) {
			if strings.Contains(string(c.Args), "fail") {
				return Result{}, errors.New("read failed")
			}
			return Result{Text: `{"x":"value of x"}`}, nil
		}}))
	must(reg.Register(Tool{Def: llm.Function{Name: "slow", Parameters: obj}, Kind: KindRead,
		Run: func(ctx context.Context, _ ToolCall) (Result, error) {
			h.slowStarted <- struct{}{}
			select {
			case <-h.slowRelease:
				return Result{Text: "slow done"}, nil
			case <-ctx.Done():
				return Result{}, ctx.Err()
			}
		}}))
	kv := func(_ context.Context, c ToolCall) (Result, error) {
		var op kvOp
		if err := json.Unmarshal(c.Args, &op); err != nil {
			return Result{}, err
		}
		return Result{Ops: c.Args, Title: "set " + op.Key}, nil
	}
	must(reg.Register(Tool{Def: llm.Function{Name: "log_kv", Parameters: obj}, Kind: KindLog, Module: "kv", Run: kv}))
	must(reg.Register(Tool{Def: llm.Function{Name: "propose_kv", Parameters: obj}, Kind: KindPropose, Module: "kv", Run: kv}))
	must(reg.Register(Tool{Def: llm.Function{Name: "propose_other", Parameters: obj}, Kind: KindPropose, Module: "kv", Run: kv}))

	o := Options{Store: h.store, Registry: reg, Now: h.clock.now}
	if mod != nil {
		mod(&o)
	}
	h.eng, err = New(o)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = h.eng.Shutdown(ctx)
	})
	return h
}

var allTools = []string{"read_x", "slow", "log_kv", "propose_kv", "propose_other"}

func (h *harness) cfg() TurnConfig {
	return TurnConfig{LLM: h.llm, System: "You are Rocky.", Tools: allTools}
}

func (h *harness) chat() Chat {
	h.t.Helper()
	c, err := h.eng.NewChat(h.t.Context(), "main", "test")
	if err != nil {
		h.t.Fatal(err)
	}
	return c
}

// send runs one turn to the end and returns its events.
func (h *harness) send(chatID int64, text string, cfg TurnConfig) []Event {
	h.t.Helper()
	_, _, err := h.eng.Start(h.t.Context(), chatID, Input{Text: text}, cfg)
	if err != nil {
		h.t.Fatal(err)
	}
	return h.finish(chatID)
}

// finish waits for the running turn and returns all its events.
func (h *harness) finish(chatID int64) []Event {
	h.t.Helper()
	ctx, cancel := context.WithTimeout(h.t.Context(), 5*time.Second)
	defer cancel()
	if err := h.eng.Wait(ctx, chatID); err != nil {
		h.t.Fatal("turn didn't finish: ", err)
	}
	evs, _, stop := h.eng.Subscribe(chatID, 0)
	stop()
	if len(evs) == 0 || evs[len(evs)-1].Type != EvDone {
		h.t.Fatalf("turn didn't end with done: %+v", evs)
	}
	return evs
}

func (h *harness) messages(chatID int64) []Message {
	h.t.Helper()
	msgs, err := h.store.Messages(h.t.Context(), chatID)
	if err != nil {
		h.t.Fatal(err)
	}
	return msgs
}

// valid checks the history is sendable: every tool call answered.
func (h *harness) valid(chatID int64) []Message {
	h.t.Helper()
	msgs := h.messages(chatID)
	if err := CheckExchanges(msgs); err != nil {
		h.t.Fatalf("history invalid: %v\n%s", err, dump(msgs))
	}
	return msgs
}

func dump(msgs []Message) string {
	var b strings.Builder
	for _, m := range msgs {
		b.WriteString(m.Role)
		if len(m.ToolCalls) > 0 {
			b.WriteString(" calls")
			for _, c := range m.ToolCalls {
				b.WriteString(" " + c.ID + ":" + c.Function.Name)
			}
		}
		if m.ToolCallID != "" {
			b.WriteString(" result " + m.ToolCallID)
		}
		b.WriteString(" " + strconv.Quote(m.Text))
		if m.Error != "" {
			b.WriteString(" error=" + strconv.Quote(m.Error))
		}
		b.WriteString("\n")
	}
	return b.String()
}

func last(evs []Event) Event { return evs[len(evs)-1] }
