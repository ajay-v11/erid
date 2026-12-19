package plans

import (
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

func (w work) task(id int64) (api.PlansTask, error) {
	t, err := scanTask(w.row(`SELECT `+taskColumns+` FROM plans_tasks WHERE id = ?`, id))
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

func getTask(w work, r *http.Request) (any, error) {
	id, err := parseID(r.PathValue("id"))
	if err != nil {
		return nil, err
	}
	return w.task(id)
}

func (w work) taskInput(r *http.Request, existing api.PlansTask) (api.PlansTaskInput, error) {
	in, err := body[api.PlansTaskInput](r)
	if err != nil {
		return in, err
	}
	if _, err := parseDay(in.Day); err != nil {
		return in, err
	}
	in.Title = strings.TrimSpace(in.Title)
	if in.Title == "" || !textOK(in.Title, 240) || !textOK(value(in.Notes, ""), 8000) || !textOK(value(in.ShortLabel, ""), 48) ||
		value(in.Units, 1) < 1 || value(in.Units, 1) > 10000 ||
		value(in.Duration, 1) < 1 || value(in.Duration, 1) > 1440 {
		return in, invalid("invalid task title, short label, notes, duration or units")
	}
	if in.Time != nil {
		at, err := time.Parse("15:04", *in.Time)
		if err != nil || at.Format("15:04") != *in.Time {
			return in, invalid("time must be HH:MM")
		}
	}
	if in.RoadmapItemId != nil {
		goalID, err := w.goalForItem(*in.RoadmapItemId, *in.RoadmapItemId == value(existing.RoadmapItemId, 0))
		if err != nil {
			return in, err
		}
		if in.GoalId != nil && *in.GoalId != goalID {
			return in, invalid("roadmap item belongs to a different goal")
		}
		in.GoalId = &goalID
	}
	if in.GoalId != nil {
		var archived bool
		err := w.row(`SELECT archived FROM plans_goals WHERE id = ?`, *in.GoalId).Scan(&archived)
		if errors.Is(err, sql.ErrNoRows) || archived && *in.GoalId != value(existing.GoalId, 0) {
			return in, invalid("unknown or archived goal")
		}
		if err != nil {
			return in, err
		}
	}
	return in, nil
}

func createTask(w work, r *http.Request) (any, error) {
	in, err := w.taskInput(r, api.PlansTask{})
	if err != nil {
		return nil, err
	}
	return scanTask(w.row(`INSERT INTO plans_tasks
		(day, title, short_label, goal_id, roadmap_item_id, time, duration, notes, units, position)
		VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?7, ?8, ?9, (SELECT coalesce(max(position)+1, 0) FROM plans_tasks WHERE day = ?1))
		RETURNING `+taskColumns, in.Day, in.Title, in.ShortLabel, in.GoalId, in.RoadmapItemId, in.Time, in.Duration,
		value(in.Notes, ""), value(in.Units, 1)))
}

func updateTask(w work, r *http.Request) (any, error) {
	id, err := parseID(r.PathValue("id"))
	if err != nil {
		return nil, err
	}
	old, err := scanTask(w.row(`SELECT `+taskColumns+` FROM plans_tasks WHERE id = ?`, id))
	if err != nil {
		return nil, err
	}
	in, err := w.taskInput(r, old)
	if err != nil {
		return nil, err
	}
	if in.Day != old.Day {
		return nil, conflict("task day changed; use move to change days")
	}
	if value(in.GoalId, 0) != value(old.GoalId, 0) || value(in.RoadmapItemId, 0) != value(old.RoadmapItemId, 0) {
		if err := w.exec(`DELETE FROM plans_week_placements WHERE task_id = ?`, id); err != nil {
			return nil, err
		}
	}
	err = w.exec(`UPDATE plans_tasks SET title = ?, short_label = ?, goal_id = ?, roadmap_item_id = ?, time = ?, duration = ?,
		notes = ?, units = ? WHERE id = ?`, in.Title, in.ShortLabel, in.GoalId, in.RoadmapItemId, in.Time, in.Duration,
		value(in.Notes, ""), value(in.Units, 1), id)
	if err != nil {
		return nil, err
	}
	return w.task(id)
}

func deleteTask(w work, r *http.Request) (any, error) {
	id, err := parseID(r.PathValue("id"))
	if err != nil {
		return nil, err
	}
	if _, err := body[api.Empty](r); err != nil {
		return nil, err
	}
	return nil, w.exec(`DELETE FROM plans_tasks WHERE id = ?`, id)
}

func setTaskDone(w work, r *http.Request) (any, error) {
	id, err := parseID(r.PathValue("id"))
	if err != nil {
		return nil, err
	}
	done, err := doneInput(r)
	if err != nil {
		return nil, err
	}
	err = w.exec(`UPDATE plans_tasks SET done_at = CASE WHEN ?1 THEN coalesce(done_at, ?2) END,
		skipped = CASE WHEN ?1 THEN 0 ELSE skipped END WHERE id = ?3`, done, w.now.Unix(), id)
	if err != nil {
		return nil, err
	}
	// Queue plans.task_done for publication after commit on a transition to done.
	return w.task(id)
}

func setTaskSkipped(w work, r *http.Request) (any, error) {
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
	err = w.exec(`UPDATE plans_tasks SET skipped = ?1,
		done_at = CASE WHEN ?1 THEN NULL ELSE done_at END WHERE id = ?2`, *in.Skipped, id)
	if err != nil {
		return nil, err
	}
	return w.task(id)
}

func (w work) move(t api.PlansTask, to time.Time) error {
	next := dayKey(to)
	if t.Day == next {
		return nil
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

func moveTask(w work, r *http.Request) (any, error) {
	id, err := parseID(r.PathValue("id"))
	if err != nil {
		return nil, err
	}
	in, err := body[api.PlansMoveInput](r)
	if err != nil {
		return nil, err
	}
	to, err := parseDay(in.Day)
	if err != nil {
		return nil, err
	}
	t, err := scanTask(w.row(`SELECT `+taskColumns+` FROM plans_tasks WHERE id = ?`, id))
	if err != nil {
		return nil, err
	}
	if err := w.move(t, to); err != nil {
		return nil, err
	}
	return w.task(id)
}

func reorderTasks(w work, r *http.Request) (any, error) {
	day, err := parseDay(r.PathValue("day"))
	if err != nil {
		return nil, err
	}
	in, err := body[api.PlansOrderInput](r)
	if err != nil {
		return nil, err
	}
	if in.Ids == nil {
		return nil, invalid("ids is required")
	}
	ids, err := collectIDs(w.rows(`SELECT id FROM plans_tasks WHERE day = ?`, dayKey(day)))
	if err != nil {
		return nil, err
	}
	if len(in.Ids) != len(ids) {
		return nil, conflict("send every current task ID on this day exactly once")
	}
	for _, id := range in.Ids {
		if !ids[id] {
			return nil, conflict("send every current task ID on this day exactly once")
		}
		delete(ids, id)
	}
	order, err := json.Marshal(in.Ids)
	if err != nil {
		return nil, err
	}
	if err := w.exec(`UPDATE plans_tasks SET position = j.key FROM json_each(?) j WHERE plans_tasks.id = j.value`,
		string(order)); err != nil {
		return nil, err
	}
	return w.day(day)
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
