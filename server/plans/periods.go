package plans

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/ajay-v11/erid/server/api"
)

type period struct {
	start, end time.Time
	setAt      *int64
	targets    []api.PlansTargetInput
}

func weekPeriod(start time.Time) period {
	return period{start: start, end: start.AddDate(0, 0, 6)}
}

func monthPeriod(start time.Time) period {
	return period{start: start, end: start.AddDate(0, 1, -1)}
}

func targetMetric(t api.PlansTargetInput) api.PlansTargetMetric { return value(t.Metric, api.Tasks) }

type targetKey struct {
	goal, item  int64
	metric      api.PlansTargetMetric
	title, kind string
}

func targetIdentity(t api.PlansTargetInput) targetKey {
	return targetKey{t.GoalId, value(t.RoadmapItemId, 0), targetMetric(t), t.Title, value(t.ItemKind, "")}
}

func normalizeTargets(targets []api.PlansTargetInput) ([]byte, error) {
	if targets == nil || len(targets) > 100 {
		return nil, invalid("targets must be an array with at most 100 entries")
	}
	keys := make(map[targetKey]bool, len(targets))
	for i := range targets {
		t := &targets[i]
		t.Title = strings.TrimSpace(t.Title)
		metric := targetMetric(*t)
		kind := strings.TrimSpace(value(t.ItemKind, ""))
		if t.GoalId <= 0 || value(t.RoadmapItemId, 1) <= 0 || t.Title == "" || !textOK(t.Title, 240) ||
			!textOK(value(t.Unit, ""), 40) || !textOK(value(t.Notes, ""), 1000) ||
			t.Count < 1 || t.Count > 10000 || metric != api.Tasks && metric != api.RoadmapItems ||
			!textOK(kind, 40) || kind != "" && metric != api.RoadmapItems {
			return nil, invalid("invalid target goal, title, unit, count, metric or notes")
		}
		t.Metric = &metric
		t.ItemKind = nil
		if kind != "" {
			t.ItemKind = &kind
		}
		if value(t.Unit, "") == "" {
			t.Unit = nil
		}
		if value(t.Notes, "") == "" {
			t.Notes = nil
		}
		key := targetIdentity(*t)
		if keys[key] {
			return nil, invalid("duplicate target")
		}
		keys[key] = true
	}
	return json.Marshal(targets)
}

func (w work) validateTargetRefs(encoded []byte, old []api.PlansTargetInput) error {
	// Existing references remain valid if the owner later archives the goal
	// or retires a roadmap item. A new commitment requires live references.
	existing := make(map[targetKey]bool, len(old))
	for _, t := range old {
		existing[targetIdentity(t)] = true
	}
	rows, err := w.rows(`SELECT j.value
		FROM json_each(?) j
		LEFT JOIN plans_goals g ON g.id = json_extract(j.value, '$.goal_id') AND g.archived = 0
		LEFT JOIN plans_roadmap_items i ON i.id = json_extract(j.value, '$.roadmap_item_id') AND i.goal_id = g.id AND i.retired = 0
		WHERE g.id IS NULL OR (json_extract(j.value, '$.roadmap_item_id') IS NOT NULL AND i.id IS NULL)`, string(encoded))
	invalidRefs, err := collect(rows, err, func(row scanner) (api.PlansTargetInput, error) {
		var raw string
		var t api.PlansTargetInput
		if err := row.Scan(&raw); err != nil {
			return t, err
		}
		err := json.Unmarshal([]byte(raw), &t)
		return t, err
	})
	if err != nil {
		return err
	}
	for _, t := range invalidRefs {
		if !existing[targetIdentity(t)] {
			return invalid("target must reference an active goal and its own roadmap item")
		}
	}
	return nil
}

func (w work) weeks(from, to string) (map[string]period, error) {
	rows, err := w.rows(`SELECT w.week, w.set_at, t.target FROM plans_weeks w
		LEFT JOIN plans_week_targets t ON t.week = w.week
		WHERE w.week BETWEEN ? AND ? ORDER BY w.week, t.position`, from, to)
	type entry struct {
		key string
		at  int64
		raw *string
	}
	data, err := collect(rows, err, func(row scanner) (entry, error) {
		var e entry
		err := row.Scan(&e.key, &e.at, &e.raw)
		return e, err
	})
	if err != nil {
		return nil, err
	}
	out := make(map[string]period)
	for _, e := range data {
		p := out[e.key]
		p.setAt = ptr(e.at)
		if e.raw != nil {
			var t api.PlansTargetInput
			if err := json.Unmarshal([]byte(*e.raw), &t); err != nil {
				return nil, err
			}
			p.targets = append(p.targets, t)
		}
		out[e.key] = p
	}
	return out, nil
}

func (w work) placements(from, to string) (map[string][]api.PlansPlacement, error) {
	rows, err := w.rows(`SELECT p.week, p.task_id, p.target_position, t.day
		FROM plans_week_placements p JOIN plans_tasks t ON t.id = p.task_id
		WHERE p.week BETWEEN ? AND ? ORDER BY p.week, t.day, t.position, t.id`, from, to)
	type entry struct {
		key string
		api.PlansPlacement
	}
	data, err := collect(rows, err, func(row scanner) (entry, error) {
		var e entry
		err := row.Scan(&e.key, &e.TaskId, &e.TargetIndex, &e.Day)
		return e, err
	})
	out := make(map[string][]api.PlansPlacement)
	for _, e := range data {
		out[e.key] = append(out[e.key], e.PlansPlacement)
	}
	return out, err
}

func (w work) months(from, to string) (map[string]period, error) {
	rows, err := w.rows(`SELECT month, set_at, targets FROM plans_months WHERE month BETWEEN ? AND ?`, from, to)
	type entry struct {
		key string
		p   period
	}
	data, err := collect(rows, err, func(row scanner) (entry, error) {
		var e entry
		var raw string
		if err := row.Scan(&e.key, &e.p.setAt, &raw); err != nil {
			return e, err
		}
		err := json.Unmarshal([]byte(raw), &e.p.targets)
		return e, err
	})
	out := make(map[string]period, len(data))
	for _, e := range data {
		out[e.key] = e.p
	}
	return out, err
}

func (c calendar) week(p period, places []api.PlansPlacement) api.PlansWeek {
	targets, total := c.targetScores(p, places, false)
	if places == nil {
		places = []api.PlansPlacement{}
	}
	out := api.PlansWeek{Week: weekKey(p.start), Start: dayKey(p.start), End: dayKey(p.end), SetAt: p.setAt,
		Targets: targets, Placements: places, Days: make([]api.PlansDay, 0, 7), Score: total}
	for date := p.start; !date.After(p.end); date = date.AddDate(0, 0, 1) {
		out.Days = append(out.Days, c.day(date))
	}
	return out
}

func (w work) week(start time.Time, c calendar) (api.PlansWeek, error) {
	key := weekKey(start)
	weeks, err := w.weeks(key, key)
	if err != nil {
		return api.PlansWeek{}, err
	}
	places, err := w.placements(key, key)
	if err != nil {
		return api.PlansWeek{}, err
	}
	p := weekPeriod(start)
	p.targets, p.setAt = weeks[key].targets, weeks[key].setAt
	return c.week(p, places[key]), nil
}

func (w work) getWeek(start time.Time) (api.PlansWeek, error) {
	c, err := w.calendar(monthStart(start), weekPeriod(start).end, true)
	if err != nil {
		return api.PlansWeek{}, err
	}
	return w.week(start, c)
}

// Week returns an ISO week (YYYY-Www): targets with scores, placements and
// its seven days.
func (s *Service) Week(ctx context.Context, week string) (api.PlansWeek, error) {
	start, err := parseWeek(week)
	if err != nil {
		return api.PlansWeek{}, err
	}
	return run(s, ctx, func(w work) (api.PlansWeek, error) { return w.getWeek(start) })
}

func getWeek(s *Service, r *http.Request) (any, error) {
	return s.Week(r.Context(), r.PathValue("week"))
}

func (w work) setWeek(key string, in api.PlansWeekInput) (api.PlansWeek, error) {
	start, err := parseWeek(key)
	if err != nil {
		return api.PlansWeek{}, err
	}
	encoded, err := normalizeTargets(in.Targets)
	if err != nil {
		return api.PlansWeek{}, err
	}
	before, err := w.weeks(key, key)
	if err != nil {
		return api.PlansWeek{}, err
	}
	if err := w.validateTargetRefs(encoded, before[key].targets); err != nil {
		return api.PlansWeek{}, err
	}
	p := weekPeriod(start)
	places, err := w.weekAssignments(key, before[key].targets, in)
	if err != nil {
		return api.PlansWeek{}, err
	}
	w.rec.touch("week", key)
	if err := w.exec(`INSERT INTO plans_weeks (week, set_at) VALUES (?, ?) ON CONFLICT DO NOTHING`,
		key, w.now.Unix()); err != nil {
		return api.PlansWeek{}, err
	}
	if err := w.exec(`DELETE FROM plans_week_targets WHERE week = ?`, key); err != nil {
		return api.PlansWeek{}, err
	}
	if err := w.exec(`INSERT INTO plans_week_targets (week, position, target)
		SELECT ?, j.key, j.value FROM json_each(?) j`, key, string(encoded)); err != nil {
		return api.PlansWeek{}, err
	}
	if err := w.placeWeekTasks(p, key, in.Targets, places); err != nil {
		return api.PlansWeek{}, err
	}
	return w.getWeek(start)
}

func setWeek(s *Service, r *http.Request) (any, error) {
	key := r.PathValue("week")
	if _, err := parseWeek(key); err != nil {
		return nil, err
	}
	in, err := weekInput(r)
	if err != nil {
		return nil, err
	}
	return run(s, r.Context(), func(w work) (api.PlansWeek, error) { return w.setWeek(key, in) })
}

func weekInput(r *http.Request) (api.PlansWeekInput, error) {
	raw, err := body[struct {
		Targets    []api.PlansTargetInput `json:"targets"`
		Placements *[]struct {
			TaskId      int64  `json:"task_id"`
			Day         string `json:"day"`
			TargetIndex *int   `json:"target_index"`
		} `json:"placements"`
	}](r)
	in := api.PlansWeekInput{Targets: raw.Targets}
	if err != nil || raw.Placements == nil {
		return in, err
	}
	placements := make([]api.PlansPlacement, 0, len(*raw.Placements))
	for _, p := range *raw.Placements {
		if p.TargetIndex == nil {
			return in, invalid("placement target_index is required")
		}
		placements = append(placements, api.PlansPlacement{TaskId: p.TaskId, Day: p.Day, TargetIndex: *p.TargetIndex})
	}
	in.Placements = &placements
	return in, nil
}

func (w work) weekAssignments(key string, old []api.PlansTargetInput, in api.PlansWeekInput) ([]api.PlansPlacement, error) {
	if in.Placements != nil {
		return *in.Placements, nil
	}
	before, err := w.placements(key, key)
	if err != nil {
		return nil, err
	}
	index := make(map[targetKey]int, len(in.Targets))
	for i, target := range in.Targets {
		index[targetIdentity(target)] = i
	}
	places := make([]api.PlansPlacement, 0, len(before[key]))
	for _, place := range before[key] {
		if i, ok := index[targetIdentity(old[place.TargetIndex])]; ok {
			place.TargetIndex = i
			places = append(places, place)
		}
	}
	return places, nil
}

func (w work) placeWeekTasks(p period, key string, targets []api.PlansTargetInput, places []api.PlansPlacement) error {
	if len(places) == 0 {
		return nil
	}
	encoded, err := json.Marshal(places)
	if err != nil {
		return err
	}
	rows, err := w.rows(`SELECT `+taskColumns+` FROM plans_tasks
		WHERE id IN (SELECT json_extract(value, '$.task_id') FROM json_each(?))`, string(encoded))
	current, err := collect(rows, err, scanTask)
	if err != nil {
		return err
	}
	c, err := w.calendar(p.start, p.end, true)
	if err != nil {
		return err
	}
	tasks := make(map[int64]api.PlansTask, len(current))
	for _, t := range current {
		tasks[t.Id] = t
	}
	for _, place := range places {
		t, ok := tasks[place.TaskId]
		to, err := parseDay(place.Day)
		if !ok || err != nil || to.Before(p.start) || to.After(p.end) || place.TargetIndex < 0 || place.TargetIndex >= len(targets) {
			return invalid("placements must use distinct existing tasks, targets and days in this week")
		}
		delete(tasks, place.TaskId)
		w.rec.touch("task", t.Id)
		target := targets[place.TargetIndex]
		if value(t.GoalId, 0) != target.GoalId || targetMetric(target) != api.Tasks ||
			!c.matchesItem(value(t.RoadmapItemId, 0), value(target.RoadmapItemId, 0)) {
			return invalid("placement task must match its target goal, roadmap and metric")
		}
		if err := w.move(t, to); err != nil {
			return err
		}
		if err := w.exec(`INSERT INTO plans_week_placements (task_id, week, target_position) VALUES (?, ?, ?)`,
			t.Id, key, place.TargetIndex); err != nil {
			return err
		}
	}
	return nil
}

func (w work) month(start time.Time, c calendar) (api.PlansMonth, error) {
	key := start.Format(monthLayout)
	months, err := w.months(key, key)
	if err != nil {
		return api.PlansMonth{}, err
	}
	p := monthPeriod(start)
	p.targets, p.setAt = months[key].targets, months[key].setAt
	targets, total := c.targetScores(p, nil, true)
	review, err := w.optionalRitual("month-review", key)
	return api.PlansMonth{Month: key, Start: dayKey(p.start), End: dayKey(p.end), SetAt: p.setAt,
		Targets: targets, Score: total, Review: review}, err
}

func (w work) getMonth(start time.Time) (api.PlansMonth, error) {
	c, err := w.calendar(start, monthPeriod(start).end, true)
	if err != nil {
		return api.PlansMonth{}, err
	}
	return w.month(start, c)
}

// Month returns a month (YYYY-MM): its locked targets with scores and its review.
func (s *Service) Month(ctx context.Context, month string) (api.PlansMonth, error) {
	start, err := parseMonth(month)
	if err != nil {
		return api.PlansMonth{}, err
	}
	return run(s, ctx, func(w work) (api.PlansMonth, error) { return w.getMonth(start) })
}

func getMonth(s *Service, r *http.Request) (any, error) {
	return s.Month(r.Context(), r.PathValue("month"))
}

func (w work) setMonth(key string, targets []api.PlansTargetInput) (api.PlansMonth, error) {
	start, err := parseMonth(key)
	if err != nil {
		return api.PlansMonth{}, err
	}
	encoded, err := normalizeTargets(targets)
	if err != nil {
		return api.PlansMonth{}, err
	}
	var old string
	switch err := w.row(`SELECT targets FROM plans_months WHERE month = ?`, key).Scan(&old); {
	case err == nil:
		if old != string(encoded) {
			return api.PlansMonth{}, conflict("month targets are locked")
		}
	case errors.Is(err, sql.ErrNoRows):
		if err := w.validateTargetRefs(encoded, nil); err != nil {
			return api.PlansMonth{}, err
		}
		w.rec.touch("month", key)
		if err := w.exec(`INSERT INTO plans_months (month, set_at, targets) VALUES (?, ?, ?)`,
			key, w.now.Unix(), string(encoded)); err != nil {
			return api.PlansMonth{}, err
		}
	default:
		return api.PlansMonth{}, err
	}
	return w.getMonth(start)
}

func setMonth(s *Service, r *http.Request) (any, error) {
	key := r.PathValue("month")
	if _, err := parseMonth(key); err != nil {
		return nil, err
	}
	in, err := body[api.PlansTargetsInput](r)
	if err != nil {
		return nil, err
	}
	return run(s, r.Context(), func(w work) (api.PlansMonth, error) { return w.setMonth(key, in.Targets) })
}
