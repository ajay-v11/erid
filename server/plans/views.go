package plans

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/ajay-v11/erid/server/api"
)

// Today returns Home: today, tomorrow, goals, this week, month and phase,
// and tonight's evening ritual.
func (s *Service) Today(ctx context.Context) (api.PlansToday, error) {
	return run(s, ctx, func(w work) (api.PlansToday, error) { return w.today() })
}

func getToday(s *Service, r *http.Request) (any, error) { return s.Today(r.Context()) }

func (w work) today() (api.PlansToday, error) {
	today, _ := parseDay(dayKey(w.now))
	tomorrow := today.AddDate(0, 0, 1)
	week := weekPeriod(monday(today))
	month := monthPeriod(monthStart(today))
	start, end := earlier(monthStart(week.start), month.start), later(month.end, later(week.end, tomorrow))
	p, err := w.openPhase()
	if err != nil {
		return api.PlansToday{}, err
	}
	if p != nil {
		start, end = earlier(start, p.start), later(end, p.end)
	}
	c, err := w.calendar(start, end, true)
	if err != nil {
		return api.PlansToday{}, err
	}
	out := api.PlansToday{Timezone: w.now.Location().String(), Day: c.day(today), Tomorrow: c.day(tomorrow)}
	out.UpNext = upNext(out.Day.Tasks, w.now.Format("15:04"))
	out.Goals, err = w.goals(0)
	if err != nil {
		return api.PlansToday{}, err
	}
	out.Week, err = w.week(week.start, c)
	if err != nil {
		return api.PlansToday{}, err
	}
	out.Month, err = w.month(month.start, c)
	if err != nil {
		return api.PlansToday{}, err
	}
	if p != nil {
		out.Phase = ptr(c.phase(*p, today))
	}
	out.Evening, err = w.optionalRitual("evening", out.Day.Day)
	return out, err
}

func earlier(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}

func later(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

// History returns day, week, month and phase scores for periods that overlap
// from–to (YYYY-MM-DD, inclusive, at most 366 days).
func (s *Service) History(ctx context.Context, from, to string) ([]api.PlansHistoryScore, error) {
	start, end, err := dateWindow(from, to)
	if err != nil {
		return nil, err
	}
	return run(s, ctx, func(w work) ([]api.PlansHistoryScore, error) { return w.history(start, end) })
}

func getHistory(s *Service, r *http.Request) (any, error) {
	q := r.URL.Query()
	return s.History(r.Context(), q.Get("from"), q.Get("to"))
}

func (w work) history(from, to time.Time) ([]api.PlansHistoryScore, error) {
	rows, err := w.rows(`SELECT `+phaseColumns+` FROM plans_phases WHERE start <= ? AND end >= ? ORDER BY start, id`,
		dayKey(to), dayKey(from))
	phases, err := collect(rows, err, scanPhase)
	if err != nil {
		return nil, err
	}
	firstWeek, lastWeek := monday(from), monday(to)
	firstMonth, lastMonth := monthStart(from), monthStart(to)
	start := earlier(firstWeek, firstMonth)
	end := later(weekPeriod(lastWeek).end, monthPeriod(lastMonth).end)
	for _, p := range phases {
		start, end = earlier(start, p.start), later(end, p.end)
	}
	c, err := w.calendar(start, end, true)
	if err != nil {
		return nil, err
	}
	weeks, err := w.weeks(weekKey(firstWeek), weekKey(lastWeek))
	if err != nil {
		return nil, err
	}
	places, err := w.placements(weekKey(firstWeek), weekKey(lastWeek))
	if err != nil {
		return nil, err
	}
	months, err := w.months(firstMonth.Format(monthLayout), lastMonth.Format(monthLayout))
	if err != nil {
		return nil, err
	}
	out := []api.PlansHistoryScore{}
	add := func(kind api.PlansHistoryScoreKind, key string, p period, score api.PlansScore) {
		out = append(out, api.PlansHistoryScore{Kind: kind, Period: key, Start: dayKey(p.start), End: dayKey(p.end), Score: score})
	}
	for date := from; !date.After(to); date = date.AddDate(0, 0, 1) {
		key := dayKey(date)
		add("day", key, period{start: date, end: date}, taskScore(c.tasks[key]))
	}
	for date := firstWeek; !date.After(lastWeek); date = date.AddDate(0, 0, 7) {
		key, p := weekKey(date), weekPeriod(date)
		p.targets = weeks[key].targets
		_, total := c.targetScores(p, places[key], false)
		add("week", key, p, total)
	}
	for date := firstMonth; !date.After(lastMonth); date = date.AddDate(0, 1, 0) {
		key, p := date.Format(monthLayout), monthPeriod(date)
		p.targets = months[key].targets
		_, total := c.targetScores(p, nil, true)
		add("month", key, p, total)
	}
	for _, p := range phases {
		_, total := c.targetScores(p.period, nil, true)
		add("phase", strconv.FormatInt(p.Id, 10), p.period, total)
	}
	return out, nil
}

func dateWindow(fromKey, toKey string) (time.Time, time.Time, error) {
	from, err := parseDay(fromKey)
	if err != nil {
		return time.Time{}, time.Time{}, err
	}
	to, err := parseDay(toKey)
	if err != nil {
		return time.Time{}, time.Time{}, err
	}
	if to.Before(from) || to.After(from.AddDate(0, 0, 365)) {
		return time.Time{}, time.Time{}, invalid("requires an ordered date window of at most 366 days")
	}
	return from, to, nil
}

// GoalActivity returns a goal's tasks in from–to and its done sessions and
// units per ISO week.
func (s *Service) GoalActivity(ctx context.Context, id int64, from, to string) (api.PlansGoalActivity, error) {
	start, end, err := dateWindow(from, to)
	if err != nil {
		return api.PlansGoalActivity{}, err
	}
	return run(s, ctx, func(w work) (api.PlansGoalActivity, error) { return w.goalActivity(id, start, end) })
}

func getGoalActivity(s *Service, r *http.Request) (any, error) {
	id, err := parseID(r.PathValue("id"))
	if err != nil {
		return nil, err
	}
	q := r.URL.Query()
	return s.GoalActivity(r.Context(), id, q.Get("from"), q.Get("to"))
}

func (w work) goalActivity(id int64, from, to time.Time) (api.PlansGoalActivity, error) {
	if err := w.row(`SELECT id FROM plans_goals WHERE id = ?`, id).Scan(&id); err != nil {
		return api.PlansGoalActivity{}, err
	}
	rows, err := w.rows(`SELECT `+taskColumns+` FROM plans_tasks WHERE goal_id = ? AND day BETWEEN ? AND ?
		ORDER BY day DESC, position, id`, id, dayKey(from), dayKey(to))
	tasks, err := collect(rows, err, scanTask)
	if err != nil {
		return api.PlansGoalActivity{}, err
	}
	out := api.PlansGoalActivity{Tasks: tasks, Weeks: []api.PlansActivityWeek{}}
	weekIndex := make(map[string]int)
	for start := monday(from); !start.After(to); start = start.AddDate(0, 0, 7) {
		key := weekKey(start)
		weekIndex[key] = len(out.Weeks)
		out.Weeks = append(out.Weeks, api.PlansActivityWeek{Week: key})
	}
	for _, t := range tasks {
		if t.DoneAt != nil {
			day, _ := parseDay(t.Day)
			bucket := &out.Weeks[weekIndex[weekKey(day)]]
			bucket.Achieved++
			bucket.Units += t.Units
		}
	}
	return out, nil
}
