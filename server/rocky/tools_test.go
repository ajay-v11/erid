package rocky

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ajay-v11/erid/server/agent"
	"github.com/ajay-v11/erid/server/api"
	"github.com/ajay-v11/erid/server/core"
	"github.com/ajay-v11/erid/server/journal"
	"github.com/ajay-v11/erid/server/models"
	"github.com/ajay-v11/erid/server/models/llm"
	"github.com/ajay-v11/erid/server/plans"
)

// ---- a model that follows a script: each call answers the next step ----

type step struct {
	text  string
	calls []llm.ToolCall
}

type script struct {
	mu    sync.Mutex
	steps []step
	reqs  []llm.Request
}

func (f *script) Model() models.Model {
	return models.Model{ID: 1, Name: "Scripted", Tools: true, ContextWindow: 64000}
}

func (f *script) add(s ...step) { f.mu.Lock(); f.steps = append(f.steps, s...); f.mu.Unlock() }

func (f *script) last() llm.Request {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.reqs[len(f.reqs)-1]
}

func (f *script) Stream(_ context.Context, req llm.Request, _ models.Call) <-chan models.Event {
	f.mu.Lock()
	f.reqs = append(f.reqs, req)
	s := step{text: "ok"}
	if len(f.steps) > 0 {
		s, f.steps = f.steps[0], f.steps[1:]
	}
	f.mu.Unlock()
	ch := make(chan models.Event, 4)
	m := f.Model()
	if s.text != "" {
		ch <- models.Event{Model: m, Event: llm.Event{Delta: s.text}}
	}
	if len(s.calls) > 0 {
		ch <- models.Event{Model: m, Event: llm.Event{ToolCalls: s.calls}}
	}
	ch <- models.Event{Model: m, Event: llm.Event{Done: true}}
	close(ch)
	return ch
}

var callN int

func use(name string, args any) step {
	callN++
	raw, _ := json.Marshal(args)
	return step{calls: []llm.ToolCall{{ID: fmt.Sprintf("c%d", callN), Type: "function",
		Function: llm.ToolCallFunction{Name: name, Arguments: string(raw)}}}}
}

// ---- a Rocky with real Planning and Journal on Wed 16 Dec 2026 ----

type world struct {
	t     *testing.T
	s     *Service
	f     *script
	p     *plans.Service
	j     *journal.Service
	ids   map[string]int64 // task and goal IDs by name
	today string
}

var wed = time.Date(2026, 12, 16, 20, 0, 0, 0, time.UTC)

func newWorld(t *testing.T) *world {
	t.Helper()
	dir := t.TempDir()
	db, err := core.OpenDB(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	ctx := t.Context()
	if err := core.Migrate(ctx, db, journal.Migrations(), plans.Migrations(), agent.Migrations(), Migrations()); err != nil {
		t.Fatal(err)
	}
	now := func() time.Time { return wed }
	p, err := plans.New(db, plans.Options{Timezone: time.UTC, Now: now})
	if err != nil {
		t.Fatal(err)
	}
	j, err := journal.New(db, journal.Options{DataDir: dir, Timezone: time.UTC, Now: now})
	if err != nil {
		t.Fatal(err)
	}
	s, err := New(db, dir, time.UTC, &models.Service{}, nil, Modules{Plans: p, Journal: j, Now: now})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Shutdown(context.Background()) })
	f := &script{}
	s.client = func(context.Context) (agent.LLM, error) { return f, nil }
	w := &world{t: t, s: s, f: f, p: p, j: j, ids: map[string]int64{}, today: "2026-12-16"}

	// Two goals; three tasks today, two tomorrow.
	g := func(ref, name, colour, icon string) plans.Op {
		return plans.Op{GoalCreate: &plans.GoalCreate{Ref: ref, Name: name, Colour: colour, Icon: icon}}
	}
	task := func(ref, day, title, goal string) plans.Op {
		r := plans.Named(goal)
		return plans.Op{TaskCreate: &plans.TaskCreate{Ref: ref, Day: day, Title: title, GoalID: &r}}
	}
	res, err := p.Apply(ctx, []plans.Op{
		g("dsa", "DSA", "dsa", "graph"), g("fit", "Fitness", "fit", "dumbbell"),
		task("push", "2026-12-16", "Push day", "fit"), task("graphs", "2026-12-16", "Graph problems", "dsa"),
		task("gym", "2026-12-16", "Gym", "fit"),
		task("read", "2026-12-17", "Read 20 pages", "dsa"), task("mock", "2026-12-17", "Mock interview", "dsa"),
	}, plans.Fingerprint{})
	if err != nil {
		t.Fatal(err)
	}
	w.ids = res.Refs
	w.call("POST", "/chats", "{}", 201)
	return w
}

func (w *world) call(method, path, body string, status int) string {
	w.t.Helper()
	return call(w.t, w.s, method, path, body, status)
}

// say sends a message and waits for the reply's done event.
func (w *world) say(text string, steps ...step) {
	w.t.Helper()
	w.f.add(steps...)
	body, _ := json.Marshal(map[string]string{"text": text})
	out := w.call("POST", "/chats/1/messages", string(body), 200)
	if !strings.Contains(out, `"type":"done"`) || strings.Contains(out, `"error"`) {
		w.t.Fatalf("turn for %q: %s", text, out)
	}
}

func (w *world) proposals() []api.RockyProposal {
	w.t.Helper()
	var out []api.RockyProposal
	if err := json.Unmarshal([]byte(w.call("GET", "/chats/1/proposals", "", 200)), &out); err != nil {
		w.t.Fatal(err)
	}
	return out
}

func (w *world) latest() api.RockyProposal {
	w.t.Helper()
	ps := w.proposals()
	if len(ps) == 0 {
		w.t.Fatal("no proposals")
	}
	return ps[len(ps)-1]
}

func (w *world) act(id int64, action, body string, status int) api.RockyProposal {
	w.t.Helper()
	out := w.call("POST", fmt.Sprintf("/proposals/%d/%s", id, action), body, status)
	var p api.RockyProposal
	if status == 409 {
		var e api.Error
		if err := json.Unmarshal([]byte(out), &e); err != nil {
			w.t.Fatal(err)
		}
		if e.Proposal != nil {
			p = *e.Proposal
		}
		return p
	}
	if err := json.Unmarshal([]byte(out), &p); err != nil {
		w.t.Fatal(out, err)
	}
	return p
}

func (w *world) task(name string) api.PlansTask {
	w.t.Helper()
	t, err := w.p.Task(w.t.Context(), w.ids[name])
	if err != nil {
		w.t.Fatal(err)
	}
	return t
}

func lastText(req llm.Request) string {
	for i := len(req.Messages) - 1; i >= 0; i-- {
		if req.Messages[i].Role == "user" {
			s, _ := req.Messages[i].Content.(string)
			return s
		}
	}
	return ""
}

func toolNames(req llm.Request) []string {
	var out []string
	for _, t := range req.Tools {
		out = append(out, t.Function.Name)
	}
	return out
}

// The owner's seven example sentences, scripted end to end through the
// HTTP API: tool calls, receipts, cards, apply and undo.
func TestSevenSentences(t *testing.T) {
	w := newWorld(t)
	ctx := t.Context()

	// 1. "did push day and 2 graph problems": a log, applied at once.
	w.say("did push day and 2 graph problems",
		use("plans_log_done", map[string]any{"task_ids": []int64{w.ids["push"], w.ids["graphs"]}}),
		step{text: "Logged both. Good evening's work."})
	if w.task("push").DoneAt == nil || w.task("graphs").DoneAt == nil {
		t.Fatal("both tasks must be done")
	}
	first := w.f.reqs[0]
	if sys := first.Messages[0].Content.(string); !strings.HasPrefix(sys, eridBlock) || !strings.Contains(sys, "Mode: Goals") || !strings.HasSuffix(sys, warm) {
		t.Fatalf("system prompt: %q", sys)
	}
	if brief := lastText(first); !strings.Contains(brief, "Wed 16=2026-12-16 today") || !strings.Contains(brief, fmt.Sprintf("#%d Push day [Fitness]", w.ids["push"])) {
		t.Fatalf("brief: %s", brief)
	}
	logged := w.latest()
	if logged.Type != api.Log || logged.Status != api.ProposalApplied || !logged.CanUndo || logged.Title != "Push day and Graph problems done" ||
		len(logged.Card.Lines) != 2 || *logged.Card.Lines[0].Change != "done" {
		t.Fatalf("log receipt: %+v", logged)
	}
	var tr api.RockyTranscript
	_ = json.Unmarshal([]byte(w.call("GET", "/chats/1", "", 200)), &tr)
	reply := tr.Messages[len(tr.Messages)-1]
	if reply.Text != "Logged both. Good evening's work." || reply.Receipts == nil || *(*reply.Receipts)[0].ProposalId != logged.Id {
		t.Fatalf("reply: %+v", reply)
	}
	for _, m := range tr.Messages {
		if m.Role == "tool" {
			t.Fatal("tool exchanges stay hidden")
		}
	}
	// Undo the log from its receipt.
	if p := w.act(logged.Id, "undo", "{}", 200); p.Status != api.ProposalUndone || w.task("push").DoneAt != nil {
		t.Fatalf("undo: %+v", p)
	}
	w.act(logged.Id, "undo", "{}", 409)

	// 2. "skip today's gym".
	w.say("skip today's gym", use("plans_log_skip", map[string]any{"task_ids": []int64{w.ids["gym"]}}), step{text: "Skipped."})
	if !w.task("gym").Skipped {
		t.Fatal("gym must be skipped")
	}
	// Rocky hears that the owner undid the first log.
	if got := lastText(w.f.reqs[2]); !strings.HasPrefix(got, `[Since your last reply the owner undid "Push day and Graph problems done"`) {
		t.Fatalf("feedback note: %q", got)
	}

	// 3. "move tomorrow's tasks to Friday": a proposal; nothing moves yet.
	w.say("move tomorrow's tasks to Friday", use("plans_propose_reschedule", map[string]any{"moves": []map[string]any{
		{"task_id": w.ids["read"], "day": "2026-12-18"}, {"task_id": w.ids["mock"], "day": "2026-12-18"}}}),
		step{text: "Both to Friday?"})
	move := w.latest()
	if move.Status != api.ProposalPending || move.Type != api.Propose || w.task("read").Day != "2026-12-17" ||
		*move.Card.Lines[0].Change != "Thu 17 Dec → Fri 18 Dec" || *move.Card.Lines[0].From != "2026-12-17" || len(move.Card.Pace) == 0 {
		t.Fatalf("reschedule card: %+v", move)
	}
	if p := w.act(move.Id, "apply", "{}", 200); p.Status != api.ProposalApplied || w.task("read").Day != "2026-12-18" || w.task("mock").Day != "2026-12-18" {
		t.Fatalf("apply: %+v", p)
	}

	// 4. "plan next week": a week proposal, then a lighter one supersedes it.
	fit := w.ids["fit"]
	weekArgs := func(count int) map[string]any {
		return map[string]any{"week": "2026-W52",
			"targets":   []map[string]any{{"goal_id": fit, "title": "Gym sessions", "count": count}},
			"new_tasks": []map[string]any{{"title": "Gym", "day": "2026-12-21", "goal_id": fit, "target_index": 0}, {"title": "Gym", "day": "2026-12-23", "goal_id": fit, "target_index": 0}}}
	}
	w.say("plan next week", use("plans_propose_week", weekArgs(3)), step{text: "Here's next week."})
	heavy := w.latest()
	w.say("make it lighter", use("plans_propose_week", weekArgs(2)), step{text: "Lighter."})
	light := w.latest()
	if w.proposals()[len(w.proposals())-2].Status != api.ProposalSuperseded || light.Status != api.ProposalPending {
		t.Fatal("a newer week proposal must supersede the older one")
	}
	w.act(heavy.Id, "apply", "{}", 409)
	if got := lastText(w.f.reqs[len(w.f.reqs)-4]); !strings.HasPrefix(got, `[Since your last reply the owner applied "Move 2 tasks"`) {
		t.Fatalf("feedback note: %q", got)
	}
	if p := w.act(light.Id, "apply", "{}", 200); p.Status != api.ProposalApplied {
		t.Fatalf("week: %+v", p)
	}
	week, _ := w.p.Week(ctx, "2026-W52")
	if len(week.Targets) != 1 || week.Targets[0].Target.Count != 2 || len(week.Placements) != 2 {
		t.Fatalf("week set: %+v", week)
	}

	// 5. "make system design a goal with a roadmap".
	w.say("make system design a goal with a roadmap", use("plans_propose_goal", map[string]any{
		"name": "System design", "colour": "life", "icon": "book",
		"roadmap": []map[string]any{{"title": "Caching and CDNs"}, {"title": "Load balancers, queues"}, {"title": "Databases and sharding"},
			{"title": "Design a URL shortener"}, {"title": "Two mock rounds"}}}), step{text: "A new goal."})
	goal := w.latest()
	if len(goal.Card.Lines) != 6 || *goal.Card.Lines[0].Change != "new goal" || !goal.CanUndo {
		t.Fatalf("goal card: %+v", goal.Card)
	}
	w.act(goal.Id, "apply", "{}", 200)
	gs, _ := w.p.Goals(ctx)
	if len(gs) != 3 || gs[2].Name != "System design" || len(gs[2].Roadmap) != 5 {
		t.Fatalf("goals: %+v", gs)
	}

	// 6. "feeling good today, tired but good": the mood, logged at once.
	w.say("feeling good today, tired but good", use("journal_log_mood", map[string]any{"value": 3, "word": "tired but good"}), step{text: "Noted."})
	mood := w.latest()
	day, _ := w.j.Day(ctx, w.today)
	if day.Mood == nil || day.Mood.Value != 3 || mood.Title != "Mood: Good" || mood.Card.Mood == nil || mood.Card.Mood.Word != "tired but good" {
		t.Fatalf("mood: %+v %+v", day.Mood, mood)
	}

	// 7. "write that on today's page": a journal draft, added on apply.
	text := "Push day felt heavy but I finished it. Two graph problems before dinner."
	w.say("write that on today's page", use("journal_propose_entry", map[string]any{"text": text}), step{text: "Want it on the page?"})
	draft := w.latest()
	if draft.Module != api.Journal || draft.Card.Text == nil || *draft.Card.Text != text || draft.Title != "A line for today's page" {
		t.Fatalf("draft: %+v", draft)
	}
	if day, _ := w.j.Day(ctx, w.today); day.Entry != nil {
		t.Fatal("a draft must not write")
	}
	w.act(draft.Id, "apply", "{}", 200)
	if day, _ := w.j.Day(ctx, w.today); day.Entry == nil || !strings.Contains(day.Entry.Text, text) {
		t.Fatalf("entry: %+v", day.Entry)
	}
}

func TestStaleTweakAndRecheck(t *testing.T) {
	w := newWorld(t)
	ctx := t.Context()
	w.say("move the mock to Saturday", use("plans_propose_reschedule", map[string]any{"moves": []map[string]any{
		{"task_id": w.ids["mock"], "day": "2026-12-19"}}}), step{text: "Saturday?"})
	p := w.latest()
	if p.Title != "Mock interview to Sat 19 Dec" {
		t.Fatalf("title %q", p.Title)
	}

	// The owner moves it by hand first: the proposal is stale.
	if _, err := w.p.Apply(ctx, []plans.Op{{TaskMove: &plans.TaskMove{Task: plans.ID(w.ids["mock"]), Day: "2026-12-20"}}}, plans.Fingerprint{}); err != nil {
		t.Fatal(err)
	}
	stale := w.act(p.Id, "apply", "{}", 409)
	if stale.Status != api.ProposalStale || stale.Error == nil || w.task("mock").Day != "2026-12-20" {
		t.Fatalf("stale: %+v", stale)
	}
	// Check again: a fresh preview from where it is now.
	fresh := w.act(p.Id, "recheck", "{}", 200)
	if fresh.Status != api.ProposalPending || *fresh.Card.Lines[0].Change != "Sun 20 Dec → Sat 19 Dec" {
		t.Fatalf("recheck: %+v", fresh)
	}

	// Tweak: Friday instead. The tweak is previewed, then previewed again
	// on apply.
	ops := fresh.Ops
	ops[0]["day"] = "2026-12-18"
	body, _ := json.Marshal(map[string]any{"ops": ops})
	var pv api.RockyPreview
	_ = json.Unmarshal([]byte(w.call("POST", fmt.Sprintf("/proposals/%d/preview", p.Id), string(body), 200)), &pv)
	if !pv.Ok || pv.Card == nil || *pv.Card.Lines[0].Change != "Sun 20 Dec → Fri 18 Dec" {
		t.Fatalf("preview: %+v", pv)
	}
	if got := w.latest(); got.Ops[0]["day"] != "2026-12-19" {
		t.Fatal("a preview must not save the tweak")
	}
	bad, _ := json.Marshal(map[string]any{"ops": []map[string]any{{"op": "task.move", "task": 99999, "day": "2026-12-18"}}})
	_ = json.Unmarshal([]byte(w.call("POST", fmt.Sprintf("/proposals/%d/preview", p.Id), string(bad), 200)), &pv)
	if pv.Ok || pv.Error == nil {
		t.Fatalf("refused preview: %+v", pv)
	}
	w.call("POST", fmt.Sprintf("/proposals/%d/apply", p.Id), string(bad), 400)
	if got := w.latest(); got.Status != api.ProposalPending {
		t.Fatal("refused tweak must leave it pending")
	}
	w.call("POST", fmt.Sprintf("/proposals/%d/apply", p.Id), `{"ops":[{"op":"restore","state":{}}]}`, 400)
	applied := w.act(p.Id, "apply", string(body), 200)
	if applied.Status != api.ProposalApplied || w.task("mock").Day != "2026-12-18" || applied.Ops[0]["day"] != "2026-12-18" {
		t.Fatalf("tweaked apply: %+v", applied)
	}

	// Changed again since the apply: Undo stops working and says so.
	if _, err := w.p.Apply(ctx, []plans.Op{{TaskMove: &plans.TaskMove{Task: plans.ID(w.ids["mock"]), Day: "2026-12-21"}}}, plans.Fingerprint{}); err != nil {
		t.Fatal(err)
	}
	if u := w.act(p.Id, "undo", "{}", 409); u.Status != api.ProposalApplied || u.CanUndo || w.task("mock").Day != "2026-12-21" {
		t.Fatalf("stale undo: %+v", u)
	}

	// Dismiss a pending one; it can't then be applied.
	w.say("and the reading?", use("plans_propose_reschedule", map[string]any{"moves": []map[string]any{
		{"task_id": w.ids["read"], "day": "2026-12-19"}}}), step{text: "Saturday?"})
	d := w.latest()
	if p := w.act(d.Id, "dismiss", "{}", 200); p.Status != api.ProposalDismissed {
		t.Fatalf("dismiss: %+v", p)
	}
	w.act(d.Id, "apply", "{}", 409)
	w.call("POST", "/proposals/999/apply", "{}", 404)
}

func TestCantUndoFlags(t *testing.T) {
	w := newWorld(t)
	dsa := w.ids["dsa"]
	target := []map[string]any{{"goal_id": dsa, "title": "Graph problems", "count": 40}}
	w.say("set january", use("plans_propose_month", map[string]any{"month": "2027-01", "targets": target}), step{text: "January?"})
	month := w.latest()
	if month.CanUndo || month.Title != "January 2027 targets" || !strings.Contains(strings.Join(month.Card.Checks, " "), "can't be undone") {
		t.Fatalf("month: %+v", month)
	}
	w.say("a phase from today", use("plans_propose_phase", map[string]any{"name": "Sprint", "start": "2026-12-16", "weeks": 8, "targets": target}), step{text: "ok"})
	if now := w.latest(); now.CanUndo {
		t.Fatalf("a phase starting today can't be undone: %+v", now)
	}
	w.say("no, from January", use("plans_propose_phase", map[string]any{"name": "Winter Build", "start": "2027-01-04", "weeks": 12}), step{text: "ok"})
	later := w.latest()
	if !later.CanUndo || *later.Card.Lines[0].Meta != "Mon 4 Jan → Sun 28 Mar" {
		t.Fatalf("a future phase can be undone: %+v", later)
	}
	applied := w.act(month.Id, "apply", "{}", 200)
	if applied.Status != api.ProposalApplied || applied.CanUndo {
		t.Fatalf("month applied: %+v", applied)
	}
	w.act(month.Id, "undo", "{}", 409)
}

func TestGeneralModeHasNoChanges(t *testing.T) {
	w := newWorld(t)
	got := w.call("POST", "/chats", `{"mode":"general"}`, 201)
	if !strings.Contains(got, `"mode":"general"`) {
		t.Fatal(got)
	}
	w.call("POST", "/chats", `{"mode":"finance"}`, 400)
	w.call("PATCH", "/chats/1", `{"mode":"general"}`, 200)
	w.call("PATCH", "/chats/1", `{"mode":"nope"}`, 400)
	w.say("hello")
	req := w.f.last()
	if names := strings.Join(toolNames(req), ","); names != "plans_today,plans_progress,journal_days" {
		t.Fatalf("general tools: %s", names)
	}
	if sys := req.Messages[0].Content.(string); !strings.Contains(sys, "Mode: General") {
		t.Fatal(sys)
	}
	if brief := lastText(req); strings.Contains(brief, "Calendar") || !strings.Contains(brief, "Now: Wed 16 Dec 2026 20:00") {
		t.Fatalf("general brief: %q", brief)
	}
	// A propose call it wasn't offered ends the turn; nothing is proposed.
	w.f.add(use("plans_propose_day", map[string]any{"day": "2026-12-17", "add": []map[string]any{{"title": "x"}}}))
	w.call("POST", "/chats/1/messages", `{"text":"plan tomorrow"}`, 200)
	if ps := w.proposals(); len(ps) != 0 {
		t.Fatalf("general mode proposed: %+v", ps)
	}

	w.call("PATCH", "/chats/1", `{"mode":"goals"}`, 200)
	w.say("and now?")
	names := toolNames(w.f.last())
	if len(names) != 27 {
		t.Fatalf("goals mode offers every tool, got %d: %v", len(names), names)
	}
}

// Each call stays near 8k input tokens: the fixed prompt, the tools and
// the brief leave the history its cap.
func TestPromptBudget(t *testing.T) {
	w := newWorld(t)
	w.say("hi")
	req := w.f.last()
	tools, _ := json.Marshal(req.Tools)
	fixed := len(req.Messages[0].Content.(string)) + len(tools) + len(lastText(req))
	if tokens := fixed / 3; tokens+HistoryCap > 8200 {
		t.Fatalf("prompt, tools and brief are ~%d tokens; with the %d history cap that is over 8k", tokens, HistoryCap)
	}
}

// Planning and Journal must never import the agent engine: tool packs
// adapt them.
func TestModulesDontImportAgent(t *testing.T) {
	gobin, err := exec.LookPath("go")
	if err != nil {
		t.Skip("go not on PATH")
	}
	out, err := exec.Command(gobin, "list", "-deps", "github.com/ajay-v11/erid/server/plans", "github.com/ajay-v11/erid/server/journal").CombinedOutput()
	if err != nil {
		t.Fatalf("go list: %v\n%s", err, out)
	}
	if strings.Contains(string(out), "github.com/ajay-v11/erid/server/agent") {
		t.Fatal("plans or journal imports agent")
	}
}
