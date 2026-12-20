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

const taskColumns = `id, day, title, short_label, goal_id, roadmap_item_id, time, duration, notes, units, done_at, skipped, moved_from_day, position`

func taskFields(t *api.PlansTask) []any {
	return []any{&t.Id, &t.Day, &t.Title, &t.ShortLabel, &t.GoalId, &t.RoadmapItemId, &t.Time, &t.Duration,
		&t.Notes, &t.Units, &t.DoneAt, &t.Skipped, &t.MovedFromDay, &t.Order}
}

func scanTask(row scanner) (api.PlansTask, error) {
	var t api.PlansTask
	err := row.Scan(taskFields(&t)...)
	return t, err
}

func (w work) taskRow(id int64) (api.PlansTask, error) {
	return scanTask(w.row(`SELECT `+taskColumns+` FROM plans_tasks WHERE id = ?`, id))
}

func (w work) task(id int64) (api.PlansTask, error) {
	t, err := w.taskRow(id)
	if err != nil {
		return t, err
	}
	rows, err := w.rows(`SELECT from_day, to_day, moved_at FROM plans_task_moves WHERE task_id = ? ORDER BY id`, id)
	moves, err := collect(rows, err, func(row scanner) (api.PlansMove, error) {
		var m api.PlansMove
		err := row.Scan(&m.From, &m.To, &m.At)
		return m, err
	})
	t.Moves = &moves
	return t, err
}

// Task returns one task with its move history.
func (s *Service) Task(ctx context.Context, id int64) (api.PlansTask, error) {
	return run(s, ctx, func(w work) (api.PlansTask, error) { return w.task(id) })
}

func getTask(s *Service, r *http.Request) (any, error) {
	id, err := parseID(r.PathValue("id"))
	if err != nil {
		return nil, err
	}
	return s.Task(r.Context(), id)
}

// checkTask validates and normalizes a task write. existing is the stored
// task for an update; it keeps references that were valid when set.
func (w work) checkTask(in *api.PlansTaskInput, existing api.PlansTask) error {
	if _, err := parseDay(in.Day); err != nil {
		return err
	}
	in.Title = strings.TrimSpace(in.Title)
	if in.Title == "" || !textOK(in.Title, 240) || !textOK(value(in.Notes, ""), 8000) || !textOK(value(in.ShortLabel, ""), 48) ||
		value(in.Units, 1) < 1 || value(in.Units, 1) > 10000 ||
		value(in.Duration, 1) < 1 || value(in.Duration, 1) > 1440 {
		return invalid("invalid task title, short label, notes, duration or units")
	}
	if in.Time != nil {
		at, err := time.Parse("15:04", *in.Time)
		if err != nil || at.Format("15:04") != *in.Time {
			return invalid("time must be HH:MM")
		}
	}
	if in.RoadmapItemId != nil {
		goalID, err := w.goalForItem(*in.RoadmapItemId, *in.RoadmapItemId == value(existing.RoadmapItemId, 0))
		if err != nil {
			return err
		}
		if in.GoalId != nil && *in.GoalId != goalID {
			return invalid("roadmap item belongs to a different goal")
		}
		in.GoalId = &goalID
	}
	if in.GoalId != nil {
		var archived bool
		err := w.row(`SELECT archived FROM plans_goals WHERE id = ?`, *in.GoalId).Scan(&archived)
		if errors.Is(err, sql.ErrNoRows) || archived && *in.GoalId != value(existing.GoalId, 0) {
			return invalid("unknown or archived goal")
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func (w work) createTask(in api.PlansTaskInput) (api.PlansTask, error) {
	if err := w.checkTask(&in, api.PlansTask{}); err != nil {
		return api.PlansTask{}, err
	}
	t, err := scanTask(w.row(`INSERT INTO plans_tasks
		(day, title, short_label, goal_id, roadmap_item_id, time, duration, notes, units, position)
		VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?7, ?8, ?9, (SELECT coalesce(max(position)+1, 0) FROM plans_tasks WHERE day = ?1))
		RETURNING `+taskColumns, in.Day, in.Title, in.ShortLabel, in.GoalId, in.RoadmapItemId, in.Time, in.Duration,
		value(in.Notes, ""), value(in.Units, 1)))
	if err == nil {
		w.rec.created("task", t.Id)
	}
	return t, err
}

func createTask(s *Service, r *http.Request) (any, error) {
	in, err := body[api.PlansTaskInput](r)
	if err != nil {
		return nil, err
	}
	return run(s, r.Context(), func(w work) (api.PlansTask, error) { return w.createTask(in) })
}

func (w work) updateTask(id int64, in api.PlansTaskInput) (api.PlansTask, error) {
	old, err := w.taskRow(id)
	if err != nil {
		return old, err
	}
	if err := w.checkTask(&in, old); err != nil {
		return old, err
	}
	if in.Day != old.Day {
		return old, conflict("task day changed; use move to change days")
	}
	w.rec.touch("task", id)
	if value(in.GoalId, 0) != value(old.GoalId, 0) || value(in.RoadmapItemId, 0) != value(old.RoadmapItemId, 0) {
		if err := w.touchPlacedWeek(id, ""); err != nil {
			return old, err
		}
		if err := w.exec(`DELETE FROM plans_week_placements WHERE task_id = ?`, id); err != nil {
			return old, err
		}
	}
	err = w.exec(`UPDATE plans_tasks SET title = ?, short_label = ?, goal_id = ?, roadmap_item_id = ?, time = ?, duration = ?,
		notes = ?, units = ? WHERE id = ?`, in.Title, in.ShortLabel, in.GoalId, in.RoadmapItemId, in.Time, in.Duration,
		value(in.Notes, ""), value(in.Units, 1), id)
	if err != nil {
		return old, err
	}
	return w.task(id)
}

func updateTask(s *Service, r *http.Request) (any, error) {
	id, err := parseID(r.PathValue("id"))
	if err != nil {
		return nil, err
	}
	return run(s, r.Context(), func(w work) (api.PlansTask, error) {
		// A missing task answers 404 before its body is read.
		if _, err := w.taskRow(id); err != nil {
			return api.PlansTask{}, err
		}
		in, err := body[api.PlansTaskInput](r)
		if err != nil {
			return api.PlansTask{}, err
		}
		return w.updateTask(id, in)
	})
}

func deleteTask(s *Service, r *http.Request) (any, error) {
	id, err := parseID(r.PathValue("id"))
	if err != nil {
		return nil, err
	}
	if _, err := body[api.Empty](r); err != nil {
		return nil, err
	}
	return run(s, r.Context(), func(w work) (any, error) {
		return nil, w.exec(`DELETE FROM plans_tasks WHERE id = ?`, id)
	})
}

func (w work) setTaskDone(id int64, done bool) (api.PlansTask, error) {
	w.rec.touch("task", id)
	err := w.exec(`UPDATE plans_tasks SET done_at = CASE WHEN ?1 THEN coalesce(done_at, ?2) END,
		skipped = CASE WHEN ?1 THEN 0 ELSE skipped END WHERE id = ?3`, done, w.now.Unix(), id)
	if err != nil {
		return api.PlansTask{}, err
	}
	// Queue plans.task_done for publication after commit on a transition to done.
	return w.task(id)
}

func setTaskDone(s *Service, r *http.Request) (any, error) {
	id, err := parseID(r.PathValue("id"))
	if err != nil {
		return nil, err
	}
	done, err := doneInput(r)
	if err != nil {
		return nil, err
	}
	return run(s, r.Context(), func(w work) (api.PlansTask, error) { return w.setTaskDone(id, done) })
}

func (w work) setTaskSkipped(id int64, skipped bool) (api.PlansTask, error) {
	w.rec.touch("task", id)
	err := w.exec(`UPDATE plans_tasks SET skipped = ?1,
		done_at = CASE WHEN ?1 THEN NULL ELSE done_at END WHERE id = ?2`, skipped, id)
	if err != nil {
		return api.PlansTask{}, err
	}
	return w.task(id)
}

func setTaskSkipped(s *Service, r *http.Request) (any, error) {
	id, err := parseID(r.PathValue("id"))
	if err != nil {
		return nil, err
	}
	in, err := body[struct {
		Skipped *bool `json:"skipped"`
	}](r)
	if err != nil {
		return nil, err
	}
	if in.Skipped == nil {
		return nil, invalid("skipped is required")
	}
	return run(s, r.Context(), func(w work) (api.PlansTask, error) { return w.setTaskSkipped(id, *in.Skipped) })
}

func (w work) move(t api.PlansTask, to time.Time) error {
	next := dayKey(to)
	if t.Day == next {
		return nil
	}
	w.rec.touch("task", t.Id)
	if err := w.touchPlacedWeek(t.Id, weekKey(to)); err != nil {
		return err
	}
	if err := w.exec(`UPDATE plans_tasks SET day = ?1, moved_from_day = day,
		position = (SELECT coalesce(max(position)+1, 0) FROM plans_tasks WHERE day = ?1) WHERE id = ?2`,
		next, t.Id); err != nil {
		return err
	}
	if err := w.exec(`INSERT INTO plans_task_moves (task_id, from_day, to_day, moved_at) VALUES (?, ?, ?, ?)`,
		t.Id, t.Day, next, w.now.Unix()); err != nil {
		return err
	}
	return w.exec(`DELETE FROM plans_week_placements WHERE task_id = ? AND week <> ?`, t.Id, weekKey(to))
}

// touchPlacedWeek records the week a task is placed in, unless it is keep,
// before the placement is dropped. Undo restores the placement only if that
// week's targets are unchanged.
func (w work) touchPlacedWeek(id int64, keep string) error {
	if w.rec == nil {
		return nil
	}
	var week string
	switch err := w.row(`SELECT week FROM plans_week_placements WHERE task_id = ?`, id).Scan(&week); {
	case errors.Is(err, sql.ErrNoRows):
		return nil
	case err != nil:
		return err
	}
	if week != keep {
		w.rec.touch("week", week)
	}
	return nil
}

func (w work) moveTask(id int64, day string) (api.PlansTask, error) {
	to, err := parseDay(day)
	if err != nil {
		return api.PlansTask{}, err
	}
	t, err := w.taskRow(id)
	if err != nil {
		return t, err
	}
	if err := w.move(t, to); err != nil {
		return t, err
	}
	return w.task(id)
}

func moveTask(s *Service, r *http.Request) (any, error) {
	id, err := parseID(r.PathValue("id"))
	if err != nil {
		return nil, err
	}
	in, err := body[api.PlansMoveInput](r)
	if err != nil {
		return nil, err
	}
	return run(s, r.Context(), func(w work) (api.PlansTask, error) { return w.moveTask(id, in.Day) })
}

func (w work) reorder(day time.Time, order []int64) (api.PlansDay, error) {
	if order == nil {
		return api.PlansDay{}, invalid("ids is required")
	}
	ids, err := collectIDs(w.rows(`SELECT id FROM plans_tasks WHERE day = ?`, dayKey(day)))
	if err != nil {
		return api.PlansDay{}, err
	}
	if len(order) != len(ids) {
		return api.PlansDay{}, conflict("send every current task ID on this day exactly once")
	}
	for _, id := range order {
		if !ids[id] {
			return api.PlansDay{}, conflict("send every current task ID on this day exactly once")
		}
		delete(ids, id)
		w.rec.touch("task", id)
	}
	w.rec.touch("day", dayKey(day))
	encoded, err := json.Marshal(order)
	if err != nil {
		return api.PlansDay{}, err
	}
	if err := w.exec(`UPDATE plans_tasks SET position = j.key FROM json_each(?) j WHERE plans_tasks.id = j.value`,
		string(encoded)); err != nil {
		return api.PlansDay{}, err
	}
	return w.day(day)
}

func reorderTasks(s *Service, r *http.Request) (any, error) {
	day, err := parseDay(r.PathValue("day"))
	if err != nil {
		return nil, err
	}
	in, err := body[api.PlansOrderInput](r)
	if err != nil {
		return nil, err
	}
	return run(s, r.Context(), func(w work) (api.PlansDay, error) { return w.reorder(day, in.Ids) })
}

func collectIDs(rows *sql.Rows, err error) (map[int64]bool, error) {
	ids, err := collect(rows, err, func(row scanner) (int64, error) {
		var id int64
		err := row.Scan(&id)
		return id, err
	})
	out := make(map[int64]bool, len(ids))
	for _, id := range ids {
		out[id] = true
	}
	return out, err
}
