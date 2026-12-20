package planstools

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/ajay-v11/erid/server/api"
	"github.com/ajay-v11/erid/server/plans"
)

// Reads answer in short plain lines: IDs first ("#12"), so the model can
// act on them, and no more than it needs.

func score(s api.PlansScore) string {
	if s.Committed == 0 {
		return "nothing committed"
	}
	return fmt.Sprintf("%d%% (%d/%d)", s.Percent, s.Achieved, s.Committed)
}

func taskLine(t api.PlansTask, g goals) string {
	var b strings.Builder
	fmt.Fprintf(&b, "#%d %s", t.Id, t.Title)
	if t.GoalId != nil {
		fmt.Fprintf(&b, " [%s]", g.name(*t.GoalId))
	}
	if t.Time != nil {
		b.WriteString(" " + *t.Time)
	}
	if t.Duration != nil {
		fmt.Fprintf(&b, " %dm", *t.Duration)
	}
	if t.Units > 1 {
		fmt.Fprintf(&b, " ×%d", t.Units)
	}
	switch {
	case t.DoneAt != nil:
		b.WriteString(" · done")
	case t.Skipped:
		b.WriteString(" · skipped")
	default:
		b.WriteString(" · open")
	}
	if t.MovedFromDay != nil {
		b.WriteString(" (moved from " + shortDay(*t.MovedFromDay) + ")")
	}
	return b.String()
}

func dayBlock(b *strings.Builder, label string, d api.PlansDay, g goals) {
	fmt.Fprintf(b, "%s %s · %s\n", label, shortDay(d.Day), score(d.Score))
	if len(d.Tasks) == 0 {
		b.WriteString("  no tasks\n")
	}
	for _, t := range d.Tasks {
		b.WriteString("  " + taskLine(t, g) + "\n")
	}
}

func targetsBlock(b *strings.Builder, ts []api.PlansTarget, g goals, indexed bool) {
	for i, t := range ts {
		b.WriteString("  ")
		if indexed {
			fmt.Fprintf(b, "[%d] ", i)
		}
		fmt.Fprintf(b, "%s · %s · %d/%d", t.Target.Title, g.name(t.Target.GoalId), t.Score.Achieved, t.Score.Committed)
		if t.Target.Metric != nil && *t.Target.Metric == api.RoadmapItems {
			b.WriteString(" roadmap items")
		}
		if t.Target.Unit != nil {
			b.WriteString(" " + *t.Target.Unit)
		}
		b.WriteString("\n")
	}
}

func phaseLine(p *api.PlansPhase) string {
	if p == nil {
		return "Phase: none"
	}
	if p.Day == 0 {
		return fmt.Sprintf("Phase #%d %s · starts %s · %d weeks", p.Id, p.Name, shortDay(p.Start), p.Weeks)
	}
	return fmt.Sprintf("Phase #%d %s · %s → %s · day %d of %d · %s", p.Id, p.Name, shortDay(p.Start), shortDay(p.End), p.Day, p.TotalDays, score(p.Score))
}

func goalsLine(gs []api.PlansGoal) string {
	var parts []string
	for _, g := range gs {
		if !g.Archived {
			parts = append(parts, fmt.Sprintf("#%d %s", g.Id, g.Name))
		}
	}
	if len(parts) == 0 {
		return "Goals: none yet"
	}
	return "Goals: " + strings.Join(parts, ", ")
}

func (k pack) readToday(ctx context.Context, _ json.RawMessage) (string, error) {
	t, err := k.p.Today(ctx)
	if err != nil {
		return "", err
	}
	g := goalIndex(t.Goals)
	var b strings.Builder
	dayBlock(&b, "Today", t.Day, g)
	dayBlock(&b, "Tomorrow", t.Tomorrow, g)
	fmt.Fprintf(&b, "Week %s · %s\n", t.Week.Week, score(t.Week.Score))
	targetsBlock(&b, t.Week.Targets, g, true)
	lock := "not set"
	if t.Month.SetAt != nil {
		lock = "locked"
	}
	fmt.Fprintf(&b, "Month %s · %s · targets %s\n", t.Month.Month, score(t.Month.Score), lock)
	targetsBlock(&b, t.Month.Targets, g, false)
	b.WriteString(phaseLine(t.Phase) + "\n")
	b.WriteString(goalsLine(t.Goals))
	return b.String(), nil
}

func (k pack) readDay(ctx context.Context, raw json.RawMessage) (string, error) {
	a, err := args[struct {
		Day string `json:"day"`
	}](raw)
	if err != nil {
		return "", err
	}
	d, err := k.p.Day(ctx, a.Day)
	if err != nil {
		return "", err
	}
	gs, err := k.p.Goals(ctx)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	dayBlock(&b, "Day", d, goalIndex(gs))
	return b.String(), nil
}

func (k pack) readWeek(ctx context.Context, raw json.RawMessage) (string, error) {
	a, err := args[struct {
		Week string `json:"week"`
	}](raw)
	if err != nil {
		return "", err
	}
	key, err := k.weekKey(a.Week)
	if err != nil {
		return "", err
	}
	w, err := k.p.Week(ctx, key)
	if err != nil {
		return "", err
	}
	gs, err := k.p.Goals(ctx)
	if err != nil {
		return "", err
	}
	g := goalIndex(gs)
	var b strings.Builder
	fmt.Fprintf(&b, "Week %s · %s → %s · %s\n", w.Week, shortDay(w.Start), shortDay(w.End), score(w.Score))
	if len(w.Targets) == 0 {
		b.WriteString("Targets: none set\n")
	} else {
		b.WriteString("Targets:\n")
		targetsBlock(&b, w.Targets, g, true)
	}
	placed := map[int64]int{}
	for _, p := range w.Placements {
		placed[p.TaskId] = p.TargetIndex
	}
	for _, d := range w.Days {
		fmt.Fprintf(&b, "%s · %s\n", shortDay(d.Day), score(d.Score))
		for _, t := range d.Tasks {
			line := "  " + taskLine(t, g)
			if i, ok := placed[t.Id]; ok {
				line += fmt.Sprintf(" → target [%d]", i)
			}
			b.WriteString(line + "\n")
		}
	}
	return b.String(), nil
}

func (k pack) readMonth(ctx context.Context, raw json.RawMessage) (string, error) {
	a, err := args[struct {
		Month string `json:"month"`
	}](raw)
	if err != nil {
		return "", err
	}
	if a.Month == "" {
		a.Month = k.today().Format("2006-01")
	}
	m, err := k.p.Month(ctx, a.Month)
	if err != nil {
		return "", err
	}
	gs, err := k.p.Goals(ctx)
	if err != nil {
		return "", err
	}
	lock := "not set (setting them locks them)"
	if m.SetAt != nil {
		lock = "locked"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Month %s · %s · targets %s\n", m.Month, score(m.Score), lock)
	targetsBlock(&b, m.Targets, goalIndex(gs), false)
	if m.Review != nil {
		b.WriteString("Review saved.\n")
	}
	return b.String(), nil
}

func (k pack) readPhase(ctx context.Context, raw json.RawMessage) (string, error) {
	a, err := args[struct {
		ID int64 `json:"phase_id"`
	}](raw)
	if err != nil {
		return "", err
	}
	var p *api.PlansPhase
	if a.ID > 0 {
		ph, err := k.p.Phase(ctx, a.ID)
		if err != nil {
			return "", notFound(err, "phase")
		}
		p = &ph
	} else if p, err = k.p.CurrentPhase(ctx); err != nil {
		return "", err
	}
	if p == nil {
		return "No current phase.", nil
	}
	gs, err := k.p.Goals(ctx)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	b.WriteString(phaseLine(p) + "\n")
	targetsBlock(&b, p.Targets, goalIndex(gs), false)
	if p.Day > 0 {
		b.WriteString("Started, so it can't be changed.\n")
	}
	return b.String(), nil
}

func roadmapCounts(g api.PlansGoal) (done, total int, next *api.PlansRoadmapItem) {
	for i := range g.Roadmap {
		it := &g.Roadmap[i]
		total++
		if it.DoneAt != nil {
			done++
		} else if next == nil && it.Kind != "section" {
			next = it
		}
	}
	return
}

func (k pack) readGoals(ctx context.Context, _ json.RawMessage) (string, error) {
	gs, err := k.p.Goals(ctx)
	if err != nil {
		return "", err
	}
	if len(gs) == 0 {
		return "No goals yet.", nil
	}
	var b strings.Builder
	for _, g := range gs {
		fmt.Fprintf(&b, "#%d %s (%s, %s) · %s", g.Id, g.Name, g.Colour, g.Icon, score(g.Progress))
		done, total, next := roadmapCounts(g)
		if total > 0 {
			fmt.Fprintf(&b, " · roadmap %d/%d done", done, total)
		}
		if next != nil {
			fmt.Fprintf(&b, " · next #%d %s", next.Id, next.Title)
		}
		if g.Archived {
			b.WriteString(" · archived")
		}
		b.WriteString("\n")
	}
	return b.String(), nil
}

func (k pack) readGoal(ctx context.Context, raw json.RawMessage) (string, error) {
	a, err := args[struct {
		ID plans.Ref `json:"goal_id"`
	}](raw)
	if err != nil {
		return "", err
	}
	g, err := k.p.Goal(ctx, a.ID.ID)
	if err != nil {
		return "", notFound(err, "goal")
	}
	var b strings.Builder
	fmt.Fprintf(&b, "#%d %s · %s\n", g.Id, g.Name, score(g.Progress))
	if len(g.Roadmap) == 0 {
		b.WriteString("No roadmap.\n")
	}
	depth := map[int64]int{}
	for _, it := range g.Roadmap {
		d := 0
		if it.ParentId != nil {
			d = depth[*it.ParentId] + 1
		}
		depth[it.Id] = d
		state := "open"
		if it.DoneAt != nil {
			state = "done"
		}
		fmt.Fprintf(&b, "%s#%d %s (%s) · %s", strings.Repeat("  ", d), it.Id, it.Title, it.Kind, state)
		if it.Progress.Committed > 0 {
			fmt.Fprintf(&b, " · %d/%d", it.Progress.Achieved, it.Progress.Committed)
		}
		if it.WeeklyTarget != nil {
			fmt.Fprintf(&b, " · %d a week", *it.WeeklyTarget)
		}
		b.WriteString("\n")
	}
	return b.String(), nil
}

func (k pack) window(from, to string, days int) (string, string) {
	t := k.today()
	if to == "" {
		to = t.Format(time.DateOnly)
	}
	if from == "" {
		if end, err := time.Parse(time.DateOnly, to); err == nil {
			t = end
		}
		from = t.AddDate(0, 0, -days).Format(time.DateOnly)
	}
	return from, to
}

func (k pack) readActivity(ctx context.Context, raw json.RawMessage) (string, error) {
	a, err := args[struct {
		ID   plans.Ref `json:"goal_id"`
		From string    `json:"from"`
		To   string    `json:"to"`
	}](raw)
	if err != nil {
		return "", err
	}
	from, to := k.window(a.From, a.To, 55)
	act, err := k.p.GoalActivity(ctx, a.ID.ID, from, to)
	if err != nil {
		return "", notFound(err, "goal")
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Goal %d · %s → %s\n", a.ID.ID, from, to)
	for _, w := range act.Weeks {
		fmt.Fprintf(&b, "%s: %d done, %d units\n", w.Week, w.Achieved, w.Units)
	}
	tasks := act.Tasks
	if len(tasks) > 30 {
		tasks = tasks[len(tasks)-30:]
		b.WriteString("(last 30 tasks)\n")
	}
	for _, t := range tasks {
		fmt.Fprintf(&b, "%s #%d %s · ", shortDay(t.Day), t.Id, t.Title)
		switch {
		case t.DoneAt != nil:
			b.WriteString("done\n")
		case t.Skipped:
			b.WriteString("skipped\n")
		default:
			b.WriteString("open\n")
		}
	}
	return b.String(), nil
}

func (k pack) readProgress(ctx context.Context, raw json.RawMessage) (string, error) {
	a, err := args[struct {
		From string `json:"from"`
		To   string `json:"to"`
	}](raw)
	if err != nil {
		return "", err
	}
	from, to := k.window(a.From, a.To, 27)
	h, err := k.p.History(ctx, from, to)
	if err != nil {
		return "", err
	}
	sort.SliceStable(h, func(i, j int) bool { return h[i].Start < h[j].Start })
	var b strings.Builder
	fmt.Fprintf(&b, "Scores %s → %s\n", from, to)
	for _, s := range h {
		fmt.Fprintf(&b, "%s %s (%s → %s): %s\n", s.Kind, s.Period, shortDay(s.Start), shortDay(s.End), score(s.Score))
	}
	return b.String(), nil
}

func (k pack) readTask(ctx context.Context, raw json.RawMessage) (string, error) {
	a, err := args[struct {
		ID plans.Ref `json:"task_id"`
	}](raw)
	if err != nil {
		return "", err
	}
	t, err := k.p.Task(ctx, a.ID.ID)
	if err != nil {
		return "", notFound(err, "task")
	}
	gs, err := k.p.Goals(ctx)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	b.WriteString(shortDay(t.Day) + " " + taskLine(t, goalIndex(gs)) + "\n")
	if t.RoadmapItemId != nil {
		fmt.Fprintf(&b, "Roadmap item #%d\n", *t.RoadmapItemId)
	}
	if t.Notes != "" {
		b.WriteString("Notes: " + t.Notes + "\n")
	}
	if t.Moves != nil {
		for _, m := range *t.Moves {
			raw, _ := json.Marshal(m)
			b.WriteString("Moved: " + string(raw) + "\n")
		}
	}
	return b.String(), nil
}

func (k pack) readRitual(ctx context.Context, raw json.RawMessage) (string, error) {
	a, err := args[struct {
		Kind   api.PlansRitualKind `json:"kind"`
		Period string              `json:"period"`
	}](raw)
	if err != nil {
		return "", err
	}
	r, err := k.p.Ritual(ctx, a.Kind, a.Period)
	if err != nil {
		return "", notFound(err, "ritual")
	}
	out, _ := json.Marshal(struct {
		Answers   map[string]any `json:"answers,omitempty"`
		Choice    *string        `json:"choice,omitempty"`
		Note      *string        `json:"note,omitempty"`
		Completed bool           `json:"completed"`
	}{r.Answers, r.Choice, r.Note, r.CompletedAt != nil})
	return string(out), nil
}

// Brief is the short context the Goals prompt carries every turn: the
// time, a 14-day calendar for resolving "Friday" and "next week", today
// and tomorrow with task IDs, the week and month pace, the phase and the
// goals.
func Brief(ctx context.Context, p *plans.Service, zone *time.Location, now time.Time) (string, error) {
	t, err := p.Today(ctx)
	if err != nil {
		return "", err
	}
	g := goalIndex(t.Goals)
	local := now.In(zone)
	var b strings.Builder
	fmt.Fprintf(&b, "Now: %s (%s).\n", local.Format("Mon 2 Jan 2006 15:04"), zone)
	b.WriteString("Calendar:")
	day := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, time.UTC)
	for i := -3; i <= 10; i++ {
		d := day.AddDate(0, 0, i)
		y, w := d.ISOWeek()
		mark := ""
		if i == 0 {
			mark = " today"
		}
		if i == -3 || d.Weekday() == time.Monday {
			mark += fmt.Sprintf(" W%02d/%d", w, y)
		}
		fmt.Fprintf(&b, " %s=%s%s;", d.Format("Mon 2"), d.Format(time.DateOnly), mark)
	}
	b.WriteString("\n")
	dayBlock(&b, "Today", t.Day, g)
	dayBlock(&b, "Tomorrow", t.Tomorrow, g)
	fmt.Fprintf(&b, "Week %s: %s", t.Week.Week, score(t.Week.Score))
	for i, x := range t.Week.Targets {
		fmt.Fprintf(&b, "; [%d] %s %d/%d", i, x.Target.Title, x.Score.Achieved, x.Score.Committed)
	}
	b.WriteString("\n")
	month := "not set"
	if t.Month.SetAt != nil {
		month = "locked"
	}
	fmt.Fprintf(&b, "Month %s: %s, targets %s\n", t.Month.Month, score(t.Month.Score), month)
	b.WriteString(phaseLine(t.Phase) + "\n")
	b.WriteString(goalsLine(t.Goals) + "\n")
	return b.String(), nil
}
