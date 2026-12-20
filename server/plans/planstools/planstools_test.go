package planstools

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/ajay-v11/erid/server/agent"
	"github.com/ajay-v11/erid/server/core"
	"github.com/ajay-v11/erid/server/plans"
)

func setup(t *testing.T) (*agent.Registry, *plans.Service, map[string]int64) {
	t.Helper()
	db, err := core.OpenDB(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := core.Migrate(t.Context(), db, plans.Migrations()); err != nil {
		t.Fatal(err)
	}
	now := func() time.Time { return time.Date(2026, 12, 16, 9, 0, 0, 0, time.UTC) }
	p, err := plans.New(db, plans.Options{Timezone: time.UTC, Now: now})
	if err != nil {
		t.Fatal(err)
	}
	goal := plans.Named("dsa")
	res, err := p.Apply(t.Context(), []plans.Op{
		{GoalCreate: &plans.GoalCreate{Ref: "dsa", Name: "DSA", Colour: "dsa", Icon: "graph"}},
		{RoadmapReplace: &plans.RoadmapReplace{Goal: goal, Lines: []plans.RoadmapLine{{Title: "Graphs", Kind: "section"}, {Title: "Topological sort", Parent: 1}}}},
		{TaskCreate: &plans.TaskCreate{Ref: "bfs", Day: "2026-12-16", Title: "BFS problems", GoalID: &goal}},
	}, plans.Fingerprint{})
	if err != nil {
		t.Fatal(err)
	}
	r := agent.NewRegistry()
	if err := Register(r, p, Options{Zone: time.UTC, Now: now}); err != nil {
		t.Fatal(err)
	}
	return r, p, res.Refs
}

func run(t *testing.T, r *agent.Registry, name, args string) (agent.Result, error) {
	t.Helper()
	tool, ok := r.Tool(name)
	if !ok {
		t.Fatalf("no tool %s", name)
	}
	return tool.Run(context.Background(), agent.ToolCall{Name: name, Args: json.RawMessage(args)})
}

func TestReads(t *testing.T) {
	r, _, ids := setup(t)
	for name, want := range map[string]string{
		"plans_today":    "BFS problems [DSA]",
		"plans_week":     "Week 2026-W51",
		"plans_goals":    "#1 DSA (dsa, graph)",
		"plans_goal":     "Topological sort (topic) · open",
		"plans_progress": "Scores 2026-11-19 → 2026-12-16",
		"plans_month":    "Month 2026-12",
		"plans_phase":    "No current phase.",
	} {
		args := "{}"
		if name == "plans_goal" {
			args = `{"goal_id":1}`
		}
		res, err := run(t, r, name, args)
		if err != nil || !strings.Contains(res.Text, want) {
			t.Fatalf("%s: %q %v", name, res.Text, err)
		}
	}
	if res, _ := run(t, r, "plans_day", `{"day":"2026-12-16"}`); !strings.Contains(res.Text, "BFS problems") {
		t.Fatal(res.Text)
	}
	if _, err := run(t, r, "plans_task", `{"task_id":999}`); err == nil || err.Error() != "task not found" {
		t.Fatalf("missing task: %v", err)
	}
	if res, _ := run(t, r, "plans_task", `{"task_id":"`+itoa(ids["bfs"])+`"}`); !strings.Contains(res.Text, "BFS problems") {
		t.Fatal("IDs may come as strings: ", res.Text)
	}
}

func itoa(n int64) string { b, _ := json.Marshal(n); return string(b) }

func TestApplierRoundTrip(t *testing.T) {
	r, p, ids := setup(t)
	ctx := t.Context()
	a, _ := r.Applier(Module)
	res, err := run(t, r, "plans_propose_reschedule", `{"moves":[{"task_id":`+itoa(ids["bfs"])+`,"day":"2026-12-18"}]}`)
	if err != nil || res.Title != "BFS problems to Fri 18 Dec" {
		t.Fatalf("%+v %v", res, err)
	}
	pv, err := a.Preview(ctx, res.Ops)
	if err != nil || !pv.CanUndo || !strings.Contains(pv.Summary, "BFS problems: Wed 16 Dec → Fri 18 Dec") {
		t.Fatalf("preview %+v %v", pv, err)
	}
	applied, err := a.Apply(ctx, res.Ops, pv.Fingerprint)
	if err != nil || !applied.CanUndo {
		t.Fatal(err)
	}
	if task, _ := p.Task(ctx, ids["bfs"]); task.Day != "2026-12-18" {
		t.Fatal("not moved")
	}
	if err := a.Undo(ctx, applied.Undo); err != nil {
		t.Fatal(err)
	}
	if task, _ := p.Task(ctx, ids["bfs"]); task.Day != "2026-12-16" {
		t.Fatal("not undone")
	}
	// The old fingerprint no longer matches: stale, as the engine knows it.
	if _, err := a.Apply(ctx, res.Ops, `{"keys":["task:1"],"hash":"x"}`); !errors.Is(err, agent.ErrStale) {
		t.Fatalf("stale: %v", err)
	}
	// A refused op is a RefusedError; restore ops never come from outside.
	var refused *agent.RefusedError
	if _, err := a.Preview(ctx, json.RawMessage(`[{"op":"task.move","task":99,"day":"2026-12-18"}]`)); !errors.As(err, &refused) {
		t.Fatalf("refused: %v", err)
	}
	if _, err := a.Preview(ctx, json.RawMessage(`[{"op":"restore","state":{}}]`)); !errors.As(err, &refused) {
		t.Fatalf("restore: %v", err)
	}
	// A roadmap tick names the item.
	res, err = run(t, r, "plans_tick_roadmap", `{"item_ids":[2]}`)
	if err != nil || res.Title != "Topological sort done" {
		t.Fatalf("%+v %v", res, err)
	}
}

func TestBriefCalendar(t *testing.T) {
	_, p, _ := setup(t)
	b, err := Brief(t.Context(), p, time.UTC, time.Date(2026, 12, 16, 20, 5, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Now: Wed 16 Dec 2026 20:05", "Fri 18=2026-12-18;", "Mon 21=2026-12-21 W52/2026", "Goals: #1 DSA"} {
		if !strings.Contains(b, want) {
			t.Fatalf("brief lacks %q:\n%s", want, b)
		}
	}
}
