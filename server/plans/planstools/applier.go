// Package planstools gives Rocky Planning's tools: reads, logs that apply
// at once, and proposals that wait for the owner. It adapts plans to the
// agent engine; plans itself never imports agent.
package planstools

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/ajay-v11/erid/server/agent"
	"github.com/ajay-v11/erid/server/api"
	"github.com/ajay-v11/erid/server/plans"
)

// Module names Planning's Applier in the registry.
const Module = "plans"

// applier runs Planning's ops for the engine. Ops are a JSON list of
// plans.Op; the fingerprint is a JSON plans.Fingerprint; the undo is the
// restore ops plus the fingerprint after the apply.
type applier struct{ p *plans.Service }

type undoPayload struct {
	Undo  []plans.Op        `json:"undo"`
	After plans.Fingerprint `json:"after"`
}

func decodeOps(raw json.RawMessage) ([]plans.Op, error) {
	var ops []plans.Op
	if err := json.Unmarshal(raw, &ops); err != nil {
		return nil, agent.Refused("ops must be a list of planning ops: %v", err)
	}
	return ops, nil
}

func (a applier) Preview(ctx context.Context, raw json.RawMessage) (agent.Preview, error) {
	ops, err := decodeOps(raw)
	if err != nil {
		return agent.Preview{}, err
	}
	pv, err := a.p.Preview(ctx, ops)
	if err != nil {
		return agent.Preview{}, err
	}
	if !pv.OK {
		return agent.Preview{}, refused(pv.Error)
	}
	card, err := a.card(ctx, ops, pv)
	if err != nil {
		return agent.Preview{}, err
	}
	fp, _ := json.Marshal(pv.Base)
	detail, _ := json.Marshal(card)
	return agent.Preview{Summary: summary(card, pv.Undoable), Detail: detail, Fingerprint: string(fp), CanUndo: pv.Undoable}, nil
}

func refused(e *plans.OpError) error {
	if e == nil {
		return agent.Refused("the plan refused this change")
	}
	if e.Op == "" {
		return agent.Refused("%s", e.Message)
	}
	return agent.Refused("op %d (%s): %s", e.Index, e.Op, e.Message)
}

func (a applier) Apply(ctx context.Context, raw json.RawMessage, fingerprint string) (agent.Applied, error) {
	ops, err := decodeOps(raw)
	if err != nil {
		return agent.Applied{}, err
	}
	var base plans.Fingerprint
	if fingerprint != "" {
		if err := json.Unmarshal([]byte(fingerprint), &base); err != nil {
			return agent.Applied{}, errors.New("bad fingerprint")
		}
	}
	res, err := a.p.Apply(ctx, ops, base)
	var opErr *plans.OpError
	switch {
	case errors.Is(err, plans.ErrStale):
		return agent.Applied{}, fmt.Errorf("%w", agent.ErrStale)
	case errors.As(err, &opErr):
		return agent.Applied{}, refused(opErr)
	case err != nil:
		return agent.Applied{}, err
	}
	if !res.Undoable {
		return agent.Applied{}, nil
	}
	undo, err := json.Marshal(undoPayload{Undo: res.Undo, After: res.After})
	return agent.Applied{Undo: undo, CanUndo: true}, err
}

func (a applier) Undo(ctx context.Context, raw json.RawMessage) error {
	var u undoPayload
	if err := json.Unmarshal(raw, &u); err != nil {
		return err
	}
	err := a.p.Undo(ctx, u.Undo, u.After)
	if errors.Is(err, plans.ErrStale) {
		return fmt.Errorf("%w", agent.ErrStale)
	}
	return err
}

// ---- the card ----

func (a applier) card(ctx context.Context, ops []plans.Op, pv plans.Preview) (api.RockyCard, error) {
	goals, err := a.p.Goals(ctx)
	if err != nil {
		return api.RockyCard{}, err
	}
	g := goalIndex(goals)
	after := map[int64]*api.PlansTask{}
	before := map[int64]*api.PlansTask{}
	for _, c := range pv.Tasks {
		if c.After != nil {
			after[c.After.Id] = c.After
		}
		if c.Before != nil {
			before[c.Before.Id] = c.Before
		}
	}
	title := func(id int64) string {
		if t := after[id]; t != nil {
			return t.Title
		}
		if t := before[id]; t != nil {
			return t.Title
		}
		return fmt.Sprintf("task %d", id)
	}
	// The task's goal, so the card can show its colour.
	goalOf := func(id int64) *int64 {
		if t := after[id]; t != nil {
			return t.GoalId
		}
		if t := before[id]; t != nil {
			return t.GoalId
		}
		return nil
	}
	ref := func(r plans.Ref) int64 {
		if r.Name != "" {
			return pv.Refs[r.Name]
		}
		return r.ID
	}
	goalName := func(r *plans.Ref) string {
		if r == nil {
			return ""
		}
		if r.Name != "" {
			for _, op := range ops {
				if op.GoalCreate != nil && op.GoalCreate.Ref == r.Name {
					return op.GoalCreate.Name
				}
			}
			return r.Name
		}
		return g.name(r.ID)
	}
	card := api.RockyCard{Lines: []api.RockyCardLine{}, Pace: []api.RockyPace{}, Checks: []string{}}
	add := func(l api.RockyCardLine) { card.Lines = append(card.Lines, l) }
	targetLines := func(ts []plans.Target) {
		for i, t := range ts {
			idx := i
			gr := t.GoalID
			l := api.RockyCardLine{Title: t.Title, Change: ptr(fmt.Sprint(t.Count)), TargetIndex: &idx}
			if m := goalName(&gr); m != "" {
				l.Meta = &m
			}
			if id := ref(gr); id != 0 {
				l.GoalId = &id
			}
			add(l)
		}
	}
	for _, op := range ops {
		switch {
		case op.TaskCreate != nil:
			o := op.TaskCreate
			l := api.RockyCardLine{Title: o.Title, Change: ptr("new · " + shortDay(o.Day)), Day: ptr(o.Day), Time: o.Time}
			if m := goalName(o.GoalID); m != "" {
				l.Meta = &m
			}
			if o.GoalID != nil {
				if id := ref(*o.GoalID); id != 0 {
					l.GoalId = &id
				}
			}
			add(l)
		case op.TaskUpdate != nil:
			id := ref(op.TaskUpdate.Task)
			l := api.RockyCardLine{Title: title(id), Change: ptr("changed"), TaskId: &id, GoalId: goalOf(id)}
			if t := after[id]; t != nil {
				l.Day, l.Time = ptr(t.Day), t.Time
			}
			add(l)
		case op.TaskMove != nil:
			id := ref(op.TaskMove.Task)
			l := api.RockyCardLine{Title: title(id), TaskId: &id, GoalId: goalOf(id), Day: ptr(op.TaskMove.Day)}
			if b := before[id]; b != nil {
				l.From = ptr(b.Day)
				l.Change = ptr(shortDay(b.Day) + " → " + shortDay(op.TaskMove.Day))
			} else {
				l.Change = ptr("→ " + shortDay(op.TaskMove.Day))
			}
			add(l)
		case op.TaskDone != nil:
			id := ref(op.TaskDone.Task)
			ch := "done"
			if op.TaskDone.Done != nil && !*op.TaskDone.Done {
				ch = "not done"
			}
			add(api.RockyCardLine{Title: title(id), Change: &ch, TaskId: &id, GoalId: goalOf(id), Meta: taskMeta(after[id], g)})
		case op.TaskSkip != nil:
			id := ref(op.TaskSkip.Task)
			ch := "skipped"
			if op.TaskSkip.Skipped != nil && !*op.TaskSkip.Skipped {
				ch = "not skipped"
			}
			add(api.RockyCardLine{Title: title(id), Change: &ch, TaskId: &id, GoalId: goalOf(id), Meta: taskMeta(after[id], g)})
		case op.DayReorder != nil:
			var names []string
			for _, r := range op.DayReorder.Tasks {
				names = append(names, title(ref(r)))
			}
			add(api.RockyCardLine{Title: "Order for " + shortDay(op.DayReorder.Day), Change: ptr(strings.Join(names, ", ")), Day: ptr(op.DayReorder.Day)})
		case op.WeekSet != nil:
			targetLines(op.WeekSet.Targets)
			if op.WeekSet.Placements != nil {
				for _, pl := range *op.WeekSet.Placements {
					id, idx := ref(pl.Task), pl.TargetIndex
					l := api.RockyCardLine{Title: title(id), Change: ptr(shortDay(pl.Day)), Day: ptr(pl.Day), TargetIndex: &idx}
					if id != 0 && pl.Task.Name == "" {
						l.TaskId = &id
					}
					if idx >= 0 && idx < len(op.WeekSet.Targets) {
						l.Meta = ptr(op.WeekSet.Targets[idx].Title)
					}
					add(l)
				}
			}
		case op.MonthSet != nil:
			targetLines(op.MonthSet.Targets)
		case op.PhaseCreate != nil:
			o := op.PhaseCreate
			end := ""
			if d, err := time.Parse(time.DateOnly, o.Start); err == nil {
				end = d.AddDate(0, 0, o.Weeks*7-1).Format(time.DateOnly)
			}
			add(api.RockyCardLine{Title: o.Name, Change: ptr(fmt.Sprintf("%d weeks", o.Weeks)),
				Meta: ptr(shortDay(o.Start) + " → " + shortDay(end)), Day: ptr(o.Start)})
			targetLines(o.Targets)
		case op.GoalCreate != nil:
			add(api.RockyCardLine{Title: op.GoalCreate.Name, Change: ptr("new goal"), Meta: ptr(op.GoalCreate.Colour + " · " + op.GoalCreate.Icon)})
		case op.RoadmapReplace != nil:
			lines := op.RoadmapReplace.Lines
			for _, rl := range lines {
				l := api.RockyCardLine{Title: rl.Title}
				meta := []string{}
				if rl.Kind != "" && rl.Kind != "topic" {
					meta = append(meta, rl.Kind)
				}
				if rl.Parent > 0 && rl.Parent <= len(lines) {
					meta = append(meta, "in "+lines[rl.Parent-1].Title)
				}
				if rl.WeeklyTarget != nil {
					meta = append(meta, fmt.Sprintf("%d a week", *rl.WeeklyTarget))
				}
				if len(meta) > 0 {
					l.Meta = ptr(strings.Join(meta, " · "))
				}
				add(l)
			}
		case op.RoadmapDone != nil:
			id := op.RoadmapDone.Item
			ch := "done"
			if op.RoadmapDone.Done != nil && !*op.RoadmapDone.Done {
				ch = "not done"
			}
			l := api.RockyCardLine{Title: fmt.Sprintf("item %d", id), Change: &ch, ItemId: &id}
			if it, goal := g.item(id); it != nil {
				l.Title, l.Meta = it.Title, ptr(goal.Name)
				l.GoalId = &goal.Id
			}
			add(l)
		}
	}
	// Task lines carry their goal, so the card can show its colour.
	for i, l := range card.Lines {
		if l.TaskId == nil || l.GoalId != nil {
			continue
		}
		t := after[*l.TaskId]
		if t == nil {
			t = before[*l.TaskId]
		}
		if t != nil && t.GoalId != nil {
			id := *t.GoalId
			card.Lines[i].GoalId = &id
		}
	}
	for _, p := range pv.Periods {
		pace := api.RockyPace{Kind: api.RockyPaceKind(p.Kind), Period: p.Period, Before: p.Before, After: p.After, Targets: []api.RockyPaceTarget{}}
		for i, t := range p.AfterTargets {
			b := api.PlansScore{}
			if i < len(p.BeforeTargets) {
				b = p.BeforeTargets[i].Score
			}
			pace.Targets = append(pace.Targets, api.RockyPaceTarget{Title: t.Target.Title, Before: b, After: t.Score})
		}
		card.Pace = append(card.Pace, pace)
	}
	for _, c := range pv.Checks {
		msg := c.Message
		if c.Task != 0 {
			msg = title(c.Task) + ": " + msg
		}
		card.Checks = append(card.Checks, msg)
	}
	return card, nil
}

// summary is one line for the model (and the card's caption).
func summary(card api.RockyCard, undoable bool) string {
	var parts []string
	for i, l := range card.Lines {
		if i == 6 {
			parts = append(parts, fmt.Sprintf("and %d more", len(card.Lines)-6))
			break
		}
		s := l.Title
		if l.Change != nil {
			s += ": " + *l.Change
		}
		parts = append(parts, s)
	}
	out := strings.Join(parts, "; ")
	for _, p := range card.Pace {
		out += fmt.Sprintf(" · %s %s %d%% → %d%%", p.Kind, p.Period, p.Before.Percent, p.After.Percent)
	}
	for _, c := range card.Checks {
		out += " · " + c
	}
	_ = undoable
	return out
}

func taskMeta(t *api.PlansTask, g goals) *string {
	if t == nil {
		return nil
	}
	var parts []string
	if t.GoalId != nil {
		parts = append(parts, g.name(*t.GoalId))
	}
	parts = append(parts, shortDay(t.Day))
	return ptr(strings.Join(parts, " · "))
}

// ---- helpers ----

type goals []api.PlansGoal

func goalIndex(gs []api.PlansGoal) goals { return goals(gs) }

func (g goals) name(id int64) string {
	for _, x := range g {
		if x.Id == id {
			return x.Name
		}
	}
	if id == 0 {
		return ""
	}
	return fmt.Sprintf("goal %d", id)
}

func (g goals) item(id int64) (*api.PlansRoadmapItem, *api.PlansGoal) {
	for i := range g {
		for j := range g[i].Roadmap {
			if g[i].Roadmap[j].Id == id {
				return &g[i].Roadmap[j], &g[i]
			}
		}
	}
	return nil, nil
}

func ptr[T any](v T) *T { return &v }

// shortDay is "Wed 16" for a date, or the input when it isn't one.
func shortDay(day string) string {
	d, err := time.Parse(time.DateOnly, day)
	if err != nil {
		return day
	}
	return d.Format("Mon 2 Jan")
}

// notFound turns a missing row into a plain message for the model.
func notFound(err error, what string) error {
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("%s not found", what)
	}
	return err
}
