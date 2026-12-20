package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/ajay-v11/erid/server/models"
	"github.com/ajay-v11/erid/server/models/llm"
)

// Input is one message from the owner.
type Input struct {
	Text  string // what the model sees
	Shown string // what the transcript shows, when different
	// Attachments are IDs of this chat's unsent attachments (Attach).
	Attachments []string
}

// TurnConfig is everything a turn needs that the engine doesn't own: the
// profile decides the prompt, model and tools.
type TurnConfig struct {
	LLM LLM
	// System is sent exactly as given, as the single system message.
	System string
	// Tools names the registry tools offered this turn.
	Tools       []string
	Call        models.Call // ChatID is filled in when empty
	Temperature *float64
	MaxTokens   int
	Extra       map[string]any
	// Summarize, when set, turns on auto-compaction: once the history
	// passes CompactAt of the cap, older turns are summarised first.
	Summarize Summarizer
	// Brief is fresh context for this turn only (today's plan, the time).
	// It goes after the newest owner message in the request and is never
	// saved, so the system prompt and the history before it stay the same
	// from call to call and can be cached.
	Brief string
}

var (
	ErrEmpty      = errors.New("empty message")
	errEmptyReply = errors.New("empty reply")
)

// Start saves the owner's message and runs the turn in the background,
// detached from ctx (a phone that sleeps still gets the saved reply).
// Follow it with Subscribe; stop it with Stop. It returns the saved
// message and the turn number. One turn runs at a time per chat (ErrBusy).
func (e *Engine) Start(ctx context.Context, chatID int64, in Input, cfg TurnConfig) (Message, int64, error) {
	if cfg.LLM == nil {
		return Message{}, 0, errors.New("agent: no model")
	}
	if strings.TrimSpace(in.Text) == "" && len(in.Attachments) == 0 {
		return Message{}, 0, ErrEmpty
	}
	if _, err := e.tools.Defs(cfg.Tools); err != nil {
		return Message{}, 0, err
	}
	if cfg.Call.ChatID == "" {
		cfg.Call.ChatID = strconv.FormatInt(chatID, 10)
	}
	chat, err := e.store.Chat(ctx, chatID)
	if err != nil {
		return Message{}, 0, err
	}
	if chat.TrashedAt != nil {
		return Message{}, 0, fmt.Errorf("chat is in the trash: %w", ErrState)
	}
	if cfg.Temperature == nil {
		cfg.Temperature = chat.Temperature
	}

	// Reserve the chat before saving anything.
	runCtx, cancel := context.WithCancel(context.Background())
	e.mu.Lock()
	if e.runs[chatID] != nil {
		e.mu.Unlock()
		cancel()
		return Message{}, 0, ErrBusy
	}
	e.turnSeq++
	r := &run{turn: e.turnSeq, cancel: cancel, done: make(chan struct{})}
	e.runs[chatID] = r
	e.wg.Add(1)
	e.mu.Unlock()
	release := func() {
		e.mu.Lock()
		delete(e.runs, chatID)
		e.mu.Unlock()
		cancel()
		close(r.done)
		e.wg.Done()
	}

	// Tell the model what the owner did with its cards since last time.
	if acted, err := e.store.TakeFeedback(ctx, chatID); err != nil {
		e.log.Error("agent: reading proposal feedback failed", "chat", chatID, "err", err)
	} else if note := feedbackNote(acted); note != "" {
		if in.Shown == "" {
			in.Shown = in.Text
		}
		in.Text = note + "\n\n" + in.Text
	}
	user, err := e.saveInput(ctx, chatID, in)
	if err != nil {
		release()
		return Message{}, 0, err
	}
	e.bus.begin(chatID, r.turn)
	e.bus.publish(Event{ChatID: chatID, Type: EvStart})
	e.publishMessage(chatID, user)
	go func() {
		defer release()
		e.runTurn(runCtx, chatID, user, cfg)
	}()
	return user, r.turn, nil
}

// saveInput closes any tool exchange a crash left open, then saves the
// owner's message.
func (e *Engine) saveInput(ctx context.Context, chatID int64, in Input) (Message, error) {
	msgs, err := e.store.Messages(ctx, chatID)
	if err != nil {
		return Message{}, err
	}
	var repair []Message
	for _, c := range openCalls(msgs) {
		repair = append(repair, toolMessage(c.ID, errorJSON("interrupted before the tool finished")))
	}
	user := Message{Role: "user", Text: in.Text, Shown: in.Shown}
	if user.Shown == user.Text {
		user.Shown = ""
	}
	for _, id := range in.Attachments {
		a, err := e.store.Attachment(ctx, id)
		if err != nil || a.ChatID != chatID || a.MessageID != 0 {
			return Message{}, fmt.Errorf("attachment %s: %w", id, ErrNotFound)
		}
		user.Attachments = append(user.Attachments, a)
	}
	saved, err := e.store.AddMessages(ctx, chatID, append(repair, user)...)
	if err != nil {
		return Message{}, err
	}
	return saved[len(saved)-1], nil
}

func toolMessage(callID, text string) Message {
	return Message{Role: "tool", ToolCallID: callID, Text: text, Hidden: true}
}

func errorJSON(msg string) string {
	b, _ := json.Marshal(map[string]string{"error": msg})
	return string(b)
}

func (e *Engine) publishMessage(chatID int64, m Message) {
	cp := m
	e.bus.publish(Event{ChatID: chatID, Type: EvMessage, Message: &cp})
}

// turnState is what one turn has gathered so far.
type turnState struct {
	chatID   int64
	user     Message
	msgs     []Message // the whole chat, kept in step with what is saved
	receipts []Receipt
	rounds   int // tool rounds taken
}

func (e *Engine) runTurn(ctx context.Context, chatID int64, user Message, cfg TurnConfig) {
	// Saves outlive a stop: a stopped turn still records what it has.
	db := context.WithoutCancel(ctx)
	st := &turnState{chatID: chatID, user: user}
	msgs, err := e.store.Messages(db, chatID)
	if err != nil {
		e.finish(st, err, false)
		return
	}
	st.msgs = msgs
	if cfg.Summarize != nil {
		e.autoCompact(ctx, st, cfg)
	}

	defs, _ := e.tools.Defs(cfg.Tools)
	model := cfg.LLM.Model()
	offered := map[string]bool{}
	if model.Tools {
		for _, n := range cfg.Tools {
			offered[n] = true
		}
	} else {
		defs = nil
	}

	for round := 1; ; round++ {
		active, summary := activeHistory(st.msgs)
		e.inlineText(db, active)
		req, _ := BuildRequest(cfg.System, active, RequestOptions{
			Summary: summary, Temperature: cfg.Temperature, MaxTokens: cfg.MaxTokens,
			ContextSize: model.ContextWindow, HistoryCap: e.o.HistoryCap, Tools: defs, Extra: cfg.Extra,
			Vision: model.Vision, Image: e.imageURI(db), Brief: cfg.Brief,
		})
		e.mu.Lock()
		e.debug[chatID] = DebugJSON(req)
		e.mu.Unlock()

		res := e.stream(ctx, chatID, round, cfg, req)
		meta := res.meta(e, st, cfg.System)

		if res.err == nil && len(res.calls) > 0 {
			for _, c := range res.calls {
				if !offered[c.Function.Name] {
					res.err = fmt.Errorf("the model called %q, which it wasn't offered", c.Function.Name)
					break
				}
			}
		}
		if res.err != nil {
			stopped := ctx.Err() != nil
			switch {
			case strings.TrimSpace(res.text) != "":
				m := meta
				m.Role, m.Text, m.Partial = "assistant", res.text, true
				e.finishWith(st, m, res.err, stopped)
			case st.rounds == 0:
				e.restore(db, st, res.err, stopped)
			default:
				e.finish(st, res.err, stopped)
			}
			return
		}

		if len(res.calls) > 0 {
			call := meta
			call.Role, call.Text, call.Hidden, call.ToolCalls, call.Blocks = "assistant", res.text, true, res.calls, res.blocks
			if !e.save(db, st, call) {
				return
			}
			if st.rounds >= e.o.MaxRounds {
				limit := fmt.Errorf("tool round limit reached (%d rounds); send another message to continue", e.o.MaxRounds)
				var closing []Message
				for _, c := range res.calls {
					closing = append(closing, toolMessage(c.ID, errorJSON("tool round limit reached for this message")))
				}
				if e.save(db, st, closing...) {
					e.finish(st, limit, false)
				}
				return
			}
			st.rounds++
			results := make([]Message, 0, len(res.calls))
			for _, c := range res.calls {
				if ctx.Err() != nil {
					results = append(results, toolMessage(c.ID, errorJSON("cancelled by the user")))
					continue
				}
				results = append(results, e.runTool(ctx, db, st, c))
			}
			if !e.save(db, st, results...) {
				return
			}
			if ctx.Err() != nil {
				e.finish(st, context.Canceled, true)
				return
			}
			continue
		}

		if strings.TrimSpace(res.text) == "" {
			if st.rounds == 0 {
				e.restore(db, st, errEmptyReply, false)
			} else {
				e.finish(st, errEmptyReply, false)
			}
			return
		}
		m := meta
		m.Role, m.Text, m.Blocks = "assistant", res.text, res.blocks
		e.finishWith(st, m, nil, false)
		return
	}
}

// save appends messages to the chat; on failure it ends the turn.
func (e *Engine) save(ctx context.Context, st *turnState, msgs ...Message) bool {
	saved, err := e.store.AddMessages(ctx, st.chatID, msgs...)
	if err != nil {
		e.log.Error("agent: saving a message failed", "chat", st.chatID, "err", err)
		e.done(st.chatID, err, false)
		return false
	}
	st.msgs = append(st.msgs, saved...)
	for _, m := range saved {
		e.publishMessage(st.chatID, m)
	}
	return true
}

// finish ends a turn that has no reply text. A visible note is saved when
// there is something to show (receipts or an error); the model never sees
// it.
func (e *Engine) finish(st *turnState, err error, stopped bool) {
	if len(st.receipts) == 0 && (err == nil || stopped) {
		e.done(st.chatID, err, stopped)
		return
	}
	e.finishWith(st, Message{Role: "assistant"}, err, stopped)
}

// finishWith saves the turn's visible reply with its receipts and ends it.
func (e *Engine) finishWith(st *turnState, m Message, err error, stopped bool) {
	m.Receipts = append(m.Receipts, st.receipts...)
	if err != nil && !stopped {
		m.Error = errText(err)
	}
	if e.save(context.Background(), st, m) {
		e.done(st.chatID, err, stopped)
	}
}

// restore takes the owner's message back when nothing came of it, so it
// can be sent again; its attachments become unsent again.
func (e *Engine) restore(ctx context.Context, st *turnState, err error, stopped bool) {
	if derr := e.store.DeleteMessage(ctx, st.user.ID); derr != nil {
		e.log.Error("agent: taking back a message failed", "chat", st.chatID, "err", derr)
	} else {
		u := st.user
		e.bus.publish(Event{ChatID: st.chatID, Type: EvRestored, Message: &u})
	}
	e.done(st.chatID, err, stopped)
}

func (e *Engine) done(chatID int64, err error, stopped bool) {
	ev := Event{ChatID: chatID, Type: EvDone, Stopped: stopped}
	if err != nil && !stopped {
		ev.Error = errText(err)
	}
	e.bus.publish(ev)
}

func errText(err error) string {
	if errors.Is(err, context.Canceled) {
		return "stopped"
	}
	return err.Error()
}

// ---- one model call ----

type streamResult struct {
	text     string
	calls    []llm.ToolCall
	blocks   []json.RawMessage
	usage    *llm.Usage
	model    models.Model
	fallback bool
	deltas   int
	elapsed  time.Duration
	err      error
}

func (e *Engine) stream(ctx context.Context, chatID int64, round int, cfg TurnConfig, req llm.Request) streamResult {
	var r streamResult
	start := e.now()
	announced := false
	var text strings.Builder
	for ev := range cfg.LLM.Stream(ctx, req, cfg.Call) {
		if !announced || ev.Fallback != r.fallback {
			announced = true
			r.model, r.fallback = ev.Model, ev.Fallback
			e.bus.publish(Event{ChatID: chatID, Type: EvRound, Round: round, Model: modelName(ev.Model), Fallback: ev.Fallback})
		}
		if ev.Err != nil {
			r.err = ev.Err
			continue
		}
		if ev.Delta != "" {
			text.WriteString(ev.Delta)
			r.deltas++
			e.bus.publish(Event{ChatID: chatID, Type: EvDelta, Text: ev.Delta})
		}
		if ev.Reasoning != "" {
			e.bus.publish(Event{ChatID: chatID, Type: EvReasoning, Text: ev.Reasoning})
		}
		if len(ev.ToolCalls) > 0 {
			r.calls = ev.ToolCalls
		}
		if ev.Usage != nil {
			r.usage = ev.Usage
		}
		if ev.Done {
			r.blocks = ev.Blocks
		}
	}
	if r.err == nil && ctx.Err() != nil {
		r.err = ctx.Err()
	}
	r.text, r.elapsed = text.String(), e.now().Sub(start)
	return r
}

func modelName(m models.Model) string {
	if m.Name != "" {
		return m.Name
	}
	return m.Model
}

// meta fills an assistant message's model, context, speed and cost.
func (r streamResult) meta(e *Engine, st *turnState, system string) Message {
	m := Message{Model: modelName(r.model), Fallback: r.fallback, Millis: r.elapsed.Milliseconds(), Gen: r.deltas}
	if u := r.usage; u != nil {
		m.Context, m.Exact = u.PromptTokens+u.CompletionTokens, true
		if u.CompletionTokens > 0 {
			m.Gen = u.CompletionTokens
		}
		m.Cost, m.Currency, _ = models.Cost(r.model, *u)
	} else {
		active, _ := activeHistory(st.msgs)
		n, _ := ContextUsed(system, active)
		m.Context = n + r.deltas
	}
	return m
}

// ---- tools ----

func (e *Engine) runTool(ctx, db context.Context, st *turnState, c llm.ToolCall) Message {
	name := c.Function.Name
	t, ok := e.tools.Tool(name)
	if !ok {
		return toolMessage(c.ID, errorJSON("no tool named "+name))
	}
	e.bus.publish(Event{ChatID: st.chatID, Type: EvTool, Tool: name})
	rc := Receipt{Tool: name, Kind: t.Kind}
	fail := func(err error) Message {
		rc.Error = err.Error()
		st.receipts = append(st.receipts, rc)
		r := rc
		e.bus.publish(Event{ChatID: st.chatID, Type: EvReceipt, Tool: name, Receipt: &r})
		return toolMessage(c.ID, errorJSON(err.Error()))
	}
	args := json.RawMessage(c.Function.Arguments)
	if strings.TrimSpace(c.Function.Arguments) == "" {
		args = json.RawMessage("{}")
	}
	if !json.Valid(args) {
		return fail(errors.New("arguments are not valid JSON"))
	}
	res, err := t.Run(ctx, ToolCall{ChatID: st.chatID, Name: name, Args: args})
	if err != nil && ctx.Err() != nil {
		err = errors.New("cancelled by the user")
	}
	if err != nil {
		return fail(err)
	}
	rc.Title = res.Title

	var p *Proposal
	text := res.Text
	switch t.Kind {
	case KindLog, KindPropose:
		a, ok := e.tools.Applier(t.Module)
		if !ok {
			return fail(fmt.Errorf("%s is switched off", t.Module))
		}
		if len(res.Ops) == 0 {
			return fail(errors.New("the tool made no change"))
		}
		pv, err := a.Preview(ctx, res.Ops)
		if err != nil {
			return fail(err)
		}
		prop := Proposal{ChatID: st.chatID, ToolKind: t.Kind, Module: t.Module, Kind: name, Title: res.Title,
			Ops: res.Ops, Preview: pv, CanUndo: pv.CanUndo, Status: StatusPending}
		if t.Kind == KindLog {
			e.applyMu.Lock()
			applied, err := a.Apply(ctx, res.Ops, pv.Fingerprint)
			e.applyMu.Unlock()
			if err != nil {
				return fail(err)
			}
			prop.Status, prop.Undo = StatusApplied, applied.Undo
			prop.CanUndo = applied.CanUndo && len(applied.Undo) > 0
		}
		saved, err := e.store.CreateProposal(db, prop)
		if err != nil {
			return fail(err)
		}
		p = &saved
		rc.ProposalID = saved.ID
		out := map[string]any{"summary": pv.Summary}
		if t.Kind == KindLog {
			out["done"], out["receipt_id"] = true, saved.ID
		} else {
			out["proposal_id"], out["status"] = saved.ID, "pending: shown to the owner as a card; nothing changes until they apply it"
		}
		if res.Text != "" {
			out["note"] = res.Text
		}
		b, _ := json.Marshal(out)
		text = string(b)
	}
	if len(text) > e.o.MaxToolResult {
		text = text[:e.o.MaxToolResult] + fmt.Sprintf(" …[result cut at %d bytes]", e.o.MaxToolResult)
	}
	if text == "" {
		text = `{"ok":true}`
	}
	st.receipts = append(st.receipts, rc)
	r := rc
	e.bus.publish(Event{ChatID: st.chatID, Type: EvReceipt, Tool: name, Receipt: &r, Proposal: p})
	return toolMessage(c.ID, text)
}

// ---- attachments in requests ----

// inlineText loads short text attachments so they go to the model whole.
func (e *Engine) inlineText(ctx context.Context, msgs []Message) {
	for i := range msgs {
		if len(msgs[i].Attachments) > 0 {
			msgs[i].Attachments = append([]Attachment(nil), msgs[i].Attachments...)
		}
		for j, a := range msgs[i].Attachments {
			if a.Kind != KindText || a.Bytes > e.o.InlineText {
				continue
			}
			if b, err := e.store.AttachmentData(ctx, a.ID); err == nil {
				msgs[i].Attachments[j].inline = string(b)
			}
		}
	}
}

// imageURI turns image attachments into data URIs, cached by ID.
func (e *Engine) imageURI(ctx context.Context) func(Attachment) (string, error) {
	return func(a Attachment) (string, error) {
		e.imgMu.Lock()
		uri, ok := e.imgCache[a.ID]
		e.imgMu.Unlock()
		if ok {
			return uri, nil
		}
		data, err := e.store.AttachmentData(ctx, a.ID)
		if err != nil {
			return "", err
		}
		uri, err = DataURI(data, e.o.MaxImagePx)
		if err != nil {
			return "", err
		}
		e.imgMu.Lock()
		if len(e.imgCache) >= 32 {
			clear(e.imgCache)
		}
		e.imgCache[a.ID] = uri
		e.imgMu.Unlock()
		return uri, nil
	}
}
