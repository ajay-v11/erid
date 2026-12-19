package plans

import (
	"context"
	"math"
	"net/http"
	"sort"
	"time"

	"github.com/ajay-v11/erid/server/api"
)

func boolCount(v bool) int {
	if v {
		return 1
	}
	return 0
}

func score(committed, achieved int) api.PlansScore {
	out := api.PlansScore{Committed: committed, Achieved: achieved}
	if committed > 0 {
		out.Percent = (min(achieved, committed)*100 + committed/2) / committed
		if achieved > 0 && achieved < committed {
			out.Percent = min(99, max(1, out.Percent))
		}
	}
	return out
}

type calendar struct {
	tasks    map[string][]api.PlansTask
	items    map[int64]roadmapFact
	finished map[string][]roadmapFact
}

type roadmapFact struct {
	id, goal, parent int64
	day, kind        string
}

func (w work) calendar(start, end time.Time, roadmaps bool) (calendar, error) {
	c := calendar{tasks: map[string][]api.PlansTask{}}
	rows, err := w.rows(`SELECT `+taskColumns+` FROM plans_tasks WHERE day BETWEEN ? AND ? ORDER BY day, position, id`,
		dayKey(start), dayKey(end))
	tasks, err := collect(rows, err, scanTask)
	if err != nil {
		return c, err
	}
	for _, t := range tasks {
		c.tasks[t.Day] = append(c.tasks[t.Day], t)
	}
	if !roadmaps {
		return c, nil
	}
	rows, err = w.rows(`SELECT id, goal_id, coalesce(parent_id, 0), kind,
		CASE WHEN done_day BETWEEN ? AND ? THEN done_day ELSE '' END FROM plans_roadmap_items`, dayKey(start), dayKey(end))
	items, err := collect(rows, err, func(row scanner) (roadmapFact, error) {
		var i roadmapFact
		err := row.Scan(&i.id, &i.goal, &i.parent, &i.kind, &i.day)
		return i, err
	})
	if err != nil {
		return c, err
	}
	c.items, c.finished = make(map[int64]roadmapFact, len(items)), map[string][]roadmapFact{}
	for _, i := range items {
		c.items[i.id] = i
		if i.day != "" {
			c.finished[i.day] = append(c.finished[i.day], i)
		}
	}
	return c, nil
}

func (c calendar) day(date time.Time) api.PlansDay {
	key := dayKey(date)
	tasks := c.tasks[key]
	if tasks == nil {
		tasks = []api.PlansTask{}
	}
	s := taskScore(tasks)
	best := false
	for earlier := date.AddDate(0, 0, -7); earlier.Month() == date.Month(); earlier = earlier.AddDate(0, 0, -7) {
		prior := taskScore(c.tasks[dayKey(earlier)])
		if prior.Committed == 0 {
			continue
		}
		if prior.Percent >= s.Percent {
			best = false
			break
		}
		best = s.Committed > 0
	}
	return api.PlansDay{Day: key, Tasks: tasks, Score: s, BestWeekdayThisMonth: best}
}

func taskScore(tasks []api.PlansTask) api.PlansScore {
	done := 0
	for _, task := range tasks {
		done += boolCount(task.DoneAt != nil)
	}
	return score(len(tasks), done)
}

func monthStart(date time.Time) time.Time {
	return date.AddDate(0, 0, 1-date.Day())
}

func (w work) day(date time.Time) (api.PlansDay, error) {
	c, err := w.calendar(monthStart(date), date, false)
	return c.day(date), err
}

// Day returns one day's ordered tasks and score (YYYY-MM-DD).
func (s *Service) Day(ctx context.Context, day string) (api.PlansDay, error) {
	date, err := parseDay(day)
	if err != nil {
		return api.PlansDay{}, err
	}
	return run(s, ctx, func(w work) (api.PlansDay, error) { return w.day(date) })
}

func getDay(s *Service, r *http.Request) (any, error) { return s.Day(r.Context(), r.PathValue("day")) }

func (c calendar) matchesItem(item, scope int64) bool {
	if scope == 0 {
		return true
	}
	for item != 0 {
		if item == scope {
			return true
		}
		item = c.items[item].parent
	}
	return false
}

// Unassigned work counts toward the most specific matching target. Equal
// scopes are considered in display order so one action is never counted twice.
// Explicit weekly placements override matching for tasks in that week.
func (c calendar) targetScores(p period, placements []api.PlansPlacement, perGoal bool) ([]api.PlansTarget, api.PlansScore) {
	out := make([]api.PlansTarget, len(p.targets))
	for i, t := range p.targets {
		out[i] = api.PlansTarget{Target: t, Score: score(t.Count, 0)}
	}
	if len(out) == 0 {
		return out, api.PlansScore{}
	}
	assigned := make(map[int64]int, len(placements))
	for _, placement := range placements {
		assigned[placement.TaskId] = placement.TargetIndex
	}
	// Sort by scope depth, retaining input order among equally specific targets.
	order := make([]int, len(out))
	depths := make([]int, len(out))
	for i, t := range p.targets {
		order[i] = i
		for item := value(t.RoadmapItemId, 0); item != 0; item = c.items[item].parent {
			depths[i]++
		}
	}
	sort.SliceStable(order, func(i, j int) bool {
		a, b := order[i], order[j]
		if depths[a] != depths[b] {
			return depths[a] > depths[b]
		}
		return p.targets[a].ItemKind != nil && p.targets[b].ItemKind == nil
	})
	match := func(goal, item int64, metric api.PlansTargetMetric, kind string) int {
		for _, i := range order {
			t := p.targets[i]
			if t.GoalId == goal && targetMetric(t) == metric && (t.ItemKind == nil || *t.ItemKind == kind) &&
				c.matchesItem(item, value(t.RoadmapItemId, 0)) {
				return i
			}
		}
		return -1
	}
	for date := p.start; !date.After(p.end); date = date.AddDate(0, 0, 1) {
		key := dayKey(date)
		for _, task := range c.tasks[key] {
			if task.DoneAt == nil || task.GoalId == nil {
				continue
			}
			i, found := assigned[task.Id]
			if !found {
				i = match(*task.GoalId, value(task.RoadmapItemId, 0), api.Tasks, "")
			}
			if i >= 0 {
				out[i].Score.Achieved += task.Units
			}
		}
		for _, item := range c.finished[key] {
			if i := match(item.goal, item.id, api.RoadmapItems, item.kind); i >= 0 {
				out[i].Score.Achieved++
			}
		}
	}
	var overall api.PlansScore
	var sum float64
	type subtotal struct {
		sum   float64
		count int
	}
	goals := map[int64]subtotal{}
	for i, t := range out {
		out[i].Score = score(t.Score.Committed, t.Score.Achieved)
		overall.Committed += t.Score.Committed
		overall.Achieved += t.Score.Achieved
		progress := 100 * float64(min(t.Score.Achieved, t.Score.Committed)) / float64(t.Score.Committed)
		sum += progress
		g := goals[t.Target.GoalId]
		goals[t.Target.GoalId] = subtotal{g.sum + progress, g.count + 1}
	}
	mean := sum / float64(len(out))
	if perGoal {
		// Iterate in display order for deterministic floating-point summation.
		var goalsSum float64
		n := len(goals)
		for _, target := range p.targets {
			id := target.GoalId
			g, ok := goals[id]
			if ok {
				goalsSum += g.sum / float64(g.count)
				delete(goals, id)
			}
		}
		mean = goalsSum / float64(n)
	}
	overall.Percent = int(math.Round(mean))
	return out, overall
}

// Match the arc to the next scheduled task, falling back to the first open
// task in display order when nothing upcoming has a time.
func upNext(tasks []api.PlansTask, now string) *api.PlansTask {
	var upcoming, first *api.PlansTask
	for i := range tasks {
		t := &tasks[i]
		if t.DoneAt != nil || t.Skipped {
			continue
		}
		if first == nil {
			first = t
		}
		if t.Time != nil && *t.Time >= now && (upcoming == nil || *t.Time < *upcoming.Time) {
			upcoming = t
		}
	}
	if upcoming != nil {
		return upcoming
	}
	return first
}
