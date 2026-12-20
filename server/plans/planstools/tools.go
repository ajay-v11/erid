package planstools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/ajay-v11/erid/server/agent"
	"github.com/ajay-v11/erid/server/api"
	"github.com/ajay-v11/erid/server/models/llm"
	"github.com/ajay-v11/erid/server/plans"
)

// Options: the owner's timezone and clock, for "today" and defaults.
type Options struct {
	Zone *time.Location
	Now  func() time.Time
}

type pack struct {
	p    *plans.Service
	zone *time.Location
	now  func() time.Time
}

func (k pack) today() time.Time {
	n := k.now().In(k.zone)
	return time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, time.UTC)
}

// Register adds Planning's tools and its Applier to r.
func Register(r *agent.Registry, p *plans.Service, o Options) error {
	if o.Zone == nil {
		o.Zone = time.UTC
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	k := pack{p: p, zone: o.Zone, now: o.Now}
	r.SetApplier(Module, applier{p})
	for _, t := range k.tools() {
		if err := r.Register(t); err != nil {
			return err
		}
	}
	return nil
}

// ---- JSON schema helpers ----

type props = map[string]any

func obj(p props, required ...string) map[string]any {
	o := map[string]any{"type": "object", "properties": p}
	if len(required) > 0 {
		o["required"] = required
	}
	return o
}

// Empty descriptions are left out: every byte of the tool list is sent
// with every call.
func typed(t, desc string) map[string]any {
	m := map[string]any{"type": t}
	if desc != "" {
		m["description"] = desc
	}
	return m
}
func str(desc string) map[string]any     { return typed("string", desc) }
func num(desc string) map[string]any     { return typed("integer", desc) }
func boolean(desc string) map[string]any { return typed("boolean", desc) }
func list(items any, desc string) map[string]any {
	m := typed("array", desc)
	m["items"] = items
	return m
}

var (
	dayArg  = str("YYYY-MM-DD")
	newTask = obj(props{
		"title": str(""), "goal_id": num(""), "roadmap_item_id": num(""), "time": str("HH:MM"),
		"duration": num("minutes"), "units": num(""), "notes": str(""),
	}, "title")
	target = obj(props{
		"goal_id": num(""), "title": str(""), "count": num(""),
		"metric":          map[string]any{"type": "string", "enum": []string{"tasks", "roadmap_items"}},
		"roadmap_item_id": num("only this section"), "unit": str(""),
	}, "goal_id", "title", "count")
	roadmapLine = obj(props{
		"title": str(""), "kind": str("default topic"), "parent": num("1-based index of its parent line"),
		"notes": str(""), "units": num(""), "weekly_target": num(""),
	}, "title")
)

func def(name, desc string, params map[string]any) llm.Function {
	return llm.Function{Name: name, Description: desc, Parameters: params}
}

func args[T any](raw json.RawMessage) (T, error) {
	var v T
	if err := json.Unmarshal(raw, &v); err != nil {
		return v, fmt.Errorf("arguments: %w", err)
	}
	return v, nil
}

func read(f llm.Function, run func(context.Context, json.RawMessage) (string, error)) agent.Tool {
	return agent.Tool{Def: f, Kind: agent.KindRead, Run: func(ctx context.Context, c agent.ToolCall) (agent.Result, error) {
		text, err := run(ctx, c.Args)
		return agent.Result{Text: text}, err
	}}
}

func change(kind agent.Kind, f llm.Function, run func(context.Context, json.RawMessage) ([]plans.Op, string, error)) agent.Tool {
	return agent.Tool{Def: f, Kind: kind, Module: Module, Run: func(ctx context.Context, c agent.ToolCall) (agent.Result, error) {
		ops, title, err := run(ctx, c.Args)
		if err != nil {
			return agent.Result{}, err
		}
		raw, err := json.Marshal(ops)
		return agent.Result{Ops: raw, Title: title}, err
	}}
}

// ---- the tools ----

func (k pack) tools() []agent.Tool {
	return []agent.Tool{
		read(def("plans_today", "Today, tomorrow, week and month targets, phase, goals.", obj(props{})), k.readToday),
		read(def("plans_day", "One day's tasks with IDs and its score.", obj(props{"day": dayArg}, "day")), k.readDay),
		read(def("plans_week", "A week's targets, placements and tasks by day. Default this week.", obj(props{"week": str("YYYY-Www")})), k.readWeek),
		read(def("plans_month", "A month's targets and pace. Default this month.", obj(props{"month": str("YYYY-MM")})), k.readMonth),
		read(def("plans_phase", "A phase's dates, targets and pace. Default the current phase.", obj(props{"phase_id": num("")})), k.readPhase),
		read(def("plans_goals", "All goals with progress and roadmap counts.", obj(props{})), k.readGoals),
		read(def("plans_goal", "One goal's roadmap items with IDs and done state.", obj(props{"goal_id": num("")}, "goal_id")), k.readGoal),
		read(def("plans_goal_activity", "A goal's tasks and weekly done counts. Default the last 8 weeks.", obj(props{"goal_id": num(""), "from": dayArg, "to": dayArg}, "goal_id")), k.readActivity),
		read(def("plans_progress", "Week, month and phase scores. Default the last 4 weeks.", obj(props{"from": dayArg, "to": dayArg})), k.readProgress),
		read(def("plans_task", "One task with notes and move history.", obj(props{"task_id": num("")}, "task_id")), k.readTask),
		read(def("plans_ritual", "A saved ritual's answers.", obj(props{
			"kind":   map[string]any{"type": "string", "enum": []string{"evening", "week-checkin", "week-review", "month-review", "phase-end"}},
			"period": str("day, week, month or phase ID"),
		}, "kind", "period")), k.readRitual),

		change(agent.KindLog, def("plans_log_done", "Log tasks the owner says they did. Applies at once with Undo.", obj(props{
			"task_ids": list(num(""), ""), "done": boolean("false to reopen; default true"),
		}, "task_ids")), k.logDone),
		change(agent.KindLog, def("plans_log_skip", "Mark tasks skipped (they stay on their day). Applies at once with Undo.", obj(props{
			"task_ids": list(num(""), ""),
		}, "task_ids")), k.logSkip),
		change(agent.KindLog, def("plans_tick_roadmap", "Tick roadmap items done. Applies at once with Undo.", obj(props{
			"item_ids": list(num(""), ""), "done": boolean("false to untick; default true"),
		}, "item_ids")), k.tickRoadmap),

		change(agent.KindPropose, def("plans_propose_day", "Propose a day's plan: add, change or move tasks onto it.", obj(props{
			"day": dayArg, "add": list(newTask, ""),
			"change":    list(obj(props{"task_id": num(""), "title": str(""), "time": str("HH:MM"), "duration": num("minutes"), "notes": str(""), "goal_id": num("")}, "task_id"), ""),
			"move_here": list(num(""), "task IDs"),
		}, "day")), k.proposeDay),
		change(agent.KindPropose, def("plans_propose_reschedule", "Propose moving tasks to other days.", obj(props{
			"moves": list(obj(props{"task_id": num(""), "day": dayArg}, "task_id", "day"), ""),
		}, "moves")), k.proposeReschedule),
		change(agent.KindPropose, def("plans_propose_week", "Propose a week's full target list and place work on days.", obj(props{
			"week": str("YYYY-Www"), "targets": list(target, ""),
			"new_tasks":  list(obj(props{"title": str(""), "day": dayArg, "goal_id": num(""), "roadmap_item_id": num(""), "time": str("HH:MM"), "units": num(""), "target_index": num("")}, "title", "day"), ""),
			"placements": list(obj(props{"task_id": num(""), "day": dayArg, "target_index": num("")}, "task_id", "day", "target_index"), "omit to keep current"),
		}, "week", "targets")), k.proposeWeek),
		change(agent.KindPropose, def("plans_propose_goal", "Propose a new goal, optionally with its roadmap.", obj(props{
			"name":    str(""),
			"colour":  map[string]any{"type": "string", "enum": []string{"dsa", "fit", "life", "gold", "muted"}},
			"icon":    map[string]any{"type": "string", "enum": []string{"graph", "dumbbell", "book", "pen", "spark"}},
			"roadmap": list(roadmapLine, ""),
		}, "name", "colour", "icon")), k.proposeGoal),
		change(agent.KindPropose, def("plans_propose_roadmap", "Propose a goal's whole roadmap; matching titles keep progress.", obj(props{
			"goal_id": num(""), "lines": list(roadmapLine, ""),
		}, "goal_id", "lines")), k.proposeRoadmap),
		change(agent.KindPropose, def("plans_propose_phase", "Propose a new phase. Can't undo once it starts.", obj(props{
			"name": str(""), "start": dayArg, "weeks": num(""), "targets": list(target, ""),
		}, "name", "start", "weeks")), k.proposePhase),
		change(agent.KindPropose, def("plans_propose_month", "Propose a month's targets. They lock: can't undo.", obj(props{
			"month": str("YYYY-MM"), "targets": list(target, ""),
		}, "month", "targets")), k.proposeMonth),
	}
}

// ---- logs ----

type idList struct {
	TaskIDs []plans.Ref `json:"task_ids"`
	ItemIDs []plans.Ref `json:"item_ids"`
	Done    *bool       `json:"done"`
}

func (k pack) taskNames(ctx context.Context, refs []plans.Ref) ([]string, error) {
	if len(refs) == 0 || len(refs) > 20 {
		return nil, errors.New("give between 1 and 20 task IDs")
	}
	var names []string
	for _, r := range refs {
		t, err := k.p.Task(ctx, r.ID)
		if err != nil {
			return nil, notFound(err, fmt.Sprintf("task %d", r.ID))
		}
		names = append(names, t.Title)
	}
	return names, nil
}

func joinNames(names []string, suffix string) string {
	switch len(names) {
	case 1:
		return names[0] + " " + suffix
	case 2:
		return names[0] + " and " + names[1] + " " + suffix
	}
	return fmt.Sprintf("%d tasks %s", len(names), suffix)
}

func (k pack) logDone(ctx context.Context, raw json.RawMessage) ([]plans.Op, string, error) {
	a, err := args[idList](raw)
	if err != nil {
		return nil, "", err
	}
	names, err := k.taskNames(ctx, a.TaskIDs)
	if err != nil {
		return nil, "", err
	}
	var ops []plans.Op
	for _, r := range a.TaskIDs {
		ops = append(ops, plans.Op{TaskDone: &plans.TaskDone{Task: r, Done: a.Done}})
	}
	word := "done"
	if a.Done != nil && !*a.Done {
		word = "reopened"
	}
	return ops, joinNames(names, word), nil
}

func (k pack) logSkip(ctx context.Context, raw json.RawMessage) ([]plans.Op, string, error) {
	a, err := args[idList](raw)
	if err != nil {
		return nil, "", err
	}
	names, err := k.taskNames(ctx, a.TaskIDs)
	if err != nil {
		return nil, "", err
	}
	var ops []plans.Op
	for _, r := range a.TaskIDs {
		ops = append(ops, plans.Op{TaskSkip: &plans.TaskSkip{Task: r}})
	}
	return ops, joinNames(names, "skipped"), nil
}

func (k pack) tickRoadmap(ctx context.Context, raw json.RawMessage) ([]plans.Op, string, error) {
	a, err := args[idList](raw)
	if err != nil {
		return nil, "", err
	}
	if len(a.ItemIDs) == 0 || len(a.ItemIDs) > 20 {
		return nil, "", errors.New("give between 1 and 20 roadmap item IDs")
	}
	gs, err := k.p.Goals(ctx)
	if err != nil {
		return nil, "", err
	}
	var ops []plans.Op
	var names []string
	for _, r := range a.ItemIDs {
		it, _ := goalIndex(gs).item(r.ID)
		if it == nil {
			return nil, "", fmt.Errorf("roadmap item %d not found", r.ID)
		}
		names = append(names, it.Title)
		ops = append(ops, plans.Op{RoadmapDone: &plans.RoadmapDone{Item: r.ID, Done: a.Done}})
	}
	word := "done"
	if a.Done != nil && !*a.Done {
		word = "reopened"
	}
	return ops, joinNames(names, word), nil
}

// ---- proposals ----

type taskArgs struct {
	Task          plans.Ref  `json:"task_id"`
	Title         string     `json:"title"`
	Day           string     `json:"day"`
	GoalID        *plans.Ref `json:"goal_id"`
	RoadmapItemID *int64     `json:"roadmap_item_id"`
	Time          *string    `json:"time"`
	Duration      *int       `json:"duration"`
	Units         *int       `json:"units"`
	Notes         *string    `json:"notes"`
	TargetIndex   *int       `json:"target_index"`
}

func (t taskArgs) create(ref, day string) plans.Op {
	if t.GoalID != nil && t.GoalID.ID == 0 && t.GoalID.Name == "" {
		t.GoalID = nil
	}
	if t.RoadmapItemID != nil && *t.RoadmapItemID == 0 {
		t.RoadmapItemID = nil
	}
	if t.Time != nil && *t.Time == "" {
		t.Time = nil
	}
	return plans.Op{TaskCreate: &plans.TaskCreate{Ref: ref, Day: day, Title: t.Title, GoalID: t.GoalID,
		RoadmapItemID: t.RoadmapItemID, Time: t.Time, Duration: t.Duration, Notes: t.Notes, Units: t.Units}}
}

func (k pack) proposeDay(_ context.Context, raw json.RawMessage) ([]plans.Op, string, error) {
	a, err := args[struct {
		Day      string      `json:"day"`
		Add      []taskArgs  `json:"add"`
		Change   []taskArgs  `json:"change"`
		MoveHere []plans.Ref `json:"move_here"`
	}](raw)
	if err != nil {
		return nil, "", err
	}
	var ops []plans.Op
	for _, r := range a.MoveHere {
		ops = append(ops, plans.Op{TaskMove: &plans.TaskMove{Task: r, Day: a.Day}})
	}
	for _, c := range a.Change {
		u := &plans.TaskUpdate{Task: c.Task, Time: c.Time, Duration: c.Duration, Notes: c.Notes, GoalID: c.GoalID}
		if c.Title != "" {
			u.Title = &c.Title
		}
		ops = append(ops, plans.Op{TaskUpdate: u})
	}
	for _, t := range a.Add {
		ops = append(ops, t.create("", a.Day))
	}
	if len(ops) == 0 {
		return nil, "", errors.New("add, change or move at least one task")
	}
	return ops, "Plan for " + shortDay(a.Day), nil
}

func (k pack) proposeReschedule(ctx context.Context, raw json.RawMessage) ([]plans.Op, string, error) {
	a, err := args[struct {
		Moves []taskArgs `json:"moves"`
	}](raw)
	if err != nil {
		return nil, "", err
	}
	if len(a.Moves) == 0 {
		return nil, "", errors.New("give at least one move")
	}
	var ops []plans.Op
	for _, m := range a.Moves {
		ops = append(ops, plans.Op{TaskMove: &plans.TaskMove{Task: m.Task, Day: m.Day}})
	}
	if len(a.Moves) == 1 {
		if t, err := k.p.Task(ctx, a.Moves[0].Task.ID); err == nil {
			return ops, t.Title + " to " + shortDay(a.Moves[0].Day), nil
		}
	}
	return ops, fmt.Sprintf("Move %d tasks", len(a.Moves)), nil
}

func (k pack) proposeWeek(ctx context.Context, raw json.RawMessage) ([]plans.Op, string, error) {
	a, err := args[struct {
		Week       string         `json:"week"`
		Targets    []plans.Target `json:"targets"`
		NewTasks   []taskArgs     `json:"new_tasks"`
		Placements []taskArgs     `json:"placements"`
	}](raw)
	if err != nil {
		return nil, "", err
	}
	week, err := k.weekKey(a.Week)
	if err != nil {
		return nil, "", err
	}
	var ops []plans.Op
	set := &plans.WeekSet{Week: week, Targets: a.Targets}
	if set.Targets == nil {
		set.Targets = []plans.Target{}
	}
	if len(a.NewTasks) > 0 || len(a.Placements) > 0 {
		places := []plans.Placement{}
		for _, p := range a.Placements {
			places = append(places, plans.Placement{Task: p.Task, Day: p.Day, TargetIndex: value(p.TargetIndex)})
		}
		for i, t := range a.NewTasks {
			ref := fmt.Sprintf("new%d", i+1)
			ops = append(ops, t.create(ref, t.Day))
			if t.TargetIndex != nil {
				places = append(places, plans.Placement{Task: plans.Named(ref), Day: t.Day, TargetIndex: *t.TargetIndex})
			}
		}
		// Keep the week's current placements that the proposal doesn't
		// mention, so placing new work doesn't unplace the old.
		if cur, err := k.p.Week(ctx, week); err == nil {
			seen := map[int64]bool{}
			for _, p := range a.Placements {
				seen[p.Task.ID] = true
			}
			for _, p := range cur.Placements {
				if !seen[p.TaskId] && p.TargetIndex < len(set.Targets) {
					places = append(places, plans.Placement{Task: plans.ID(p.TaskId), Day: p.Day, TargetIndex: p.TargetIndex})
				}
			}
		}
		set.Placements = &places
	}
	ops = append(ops, plans.Op{WeekSet: set})
	return ops, "Week " + week, nil
}

func value(p *int) int {
	if p == nil {
		return 0
	}
	return *p
}

func (k pack) proposeGoal(_ context.Context, raw json.RawMessage) ([]plans.Op, string, error) {
	a, err := args[struct {
		Name    string              `json:"name"`
		Colour  string              `json:"colour"`
		Icon    string              `json:"icon"`
		Roadmap []plans.RoadmapLine `json:"roadmap"`
	}](raw)
	if err != nil {
		return nil, "", err
	}
	ops := []plans.Op{{GoalCreate: &plans.GoalCreate{Ref: "goal", Name: a.Name, Colour: a.Colour, Icon: a.Icon}}}
	if len(a.Roadmap) > 0 {
		ops = append(ops, plans.Op{RoadmapReplace: &plans.RoadmapReplace{Goal: plans.Named("goal"), Lines: a.Roadmap}})
	}
	return ops, "New goal: " + a.Name, nil
}

func (k pack) proposeRoadmap(ctx context.Context, raw json.RawMessage) ([]plans.Op, string, error) {
	a, err := args[struct {
		Goal  plans.Ref           `json:"goal_id"`
		Lines []plans.RoadmapLine `json:"lines"`
	}](raw)
	if err != nil {
		return nil, "", err
	}
	if a.Lines == nil {
		return nil, "", errors.New("lines is required")
	}
	g, err := k.p.Goal(ctx, a.Goal.ID)
	if err != nil {
		return nil, "", notFound(err, fmt.Sprintf("goal %d", a.Goal.ID))
	}
	return []plans.Op{{RoadmapReplace: &plans.RoadmapReplace{Goal: a.Goal, Lines: a.Lines}}}, "Roadmap for " + g.Name, nil
}

func (k pack) proposePhase(_ context.Context, raw json.RawMessage) ([]plans.Op, string, error) {
	a, err := args[plans.PhaseCreate](raw)
	if err != nil {
		return nil, "", err
	}
	return []plans.Op{{PhaseCreate: &a}}, "Phase: " + a.Name, nil
}

func (k pack) proposeMonth(_ context.Context, raw json.RawMessage) ([]plans.Op, string, error) {
	a, err := args[plans.MonthSet](raw)
	if err != nil {
		return nil, "", err
	}
	title := a.Month + " targets"
	if m, err := time.Parse("2006-01", a.Month); err == nil {
		title = m.Format("January 2006") + " targets"
	}
	return []plans.Op{{MonthSet: &a}}, title, nil
}

// weekKey accepts YYYY-Www or a date; empty is this week.
func (k pack) weekKey(in string) (string, error) {
	in = strings.TrimSpace(in)
	d := k.today()
	if in != "" {
		if strings.Contains(in, "W") {
			return in, nil
		}
		var err error
		if d, err = time.Parse(time.DateOnly, in); err != nil {
			return "", errors.New("week must be YYYY-Www or a YYYY-MM-DD date")
		}
	}
	y, w := d.ISOWeek()
	return fmt.Sprintf("%d-W%02d", y, w), nil
}

var _ = api.PlansTask{}
