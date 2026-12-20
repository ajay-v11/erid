package plans

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/ajay-v11/erid/server/api"
)

// Fingerprint names the rows a change touches and hashes their state.
// Keys look like "task:12", "day:2026-12-20", "week:2026-W51",
// "month:2026-12", "goal:3" (the goal and all its roadmap items), "item:40"
// "phases:" (every phase) and "phase:5" (a created phase).
type Fingerprint struct {
	Keys []string `json:"keys"`
	Hash string   `json:"hash"`
}

// Check is a warning about a previewed change; it doesn't block Apply.
type Check struct {
	Task    int64  `json:"task,omitempty"`
	Message string `json:"message"`
}

// TaskChange is a task before and after; Before is nil for a new task.
type TaskChange struct {
	Before *api.PlansTask `json:"before,omitempty"`
	After  *api.PlansTask `json:"after,omitempty"`
}

// PeriodChange is the pace impact on a week, month or the current phase.
type PeriodChange struct {
	Kind          string            `json:"kind"`
	Period        string            `json:"period"`
	Before        api.PlansScore    `json:"before"`
	After         api.PlansScore    `json:"after"`
	BeforeTargets []api.PlansTarget `json:"before_targets"`
	AfterTargets  []api.PlansTarget `json:"after_targets"`
}

// Preview is a dry run. When OK is false, Error says which op was refused.
type Preview struct {
	OK       bool             `json:"ok"`
	Error    *OpError         `json:"error,omitempty"`
	Undoable bool             `json:"undoable"`
	Base     Fingerprint      `json:"base"`
	Refs     map[string]int64 `json:"refs,omitempty"` // provisional IDs
	Checks   []Check          `json:"checks"`
	Tasks    []TaskChange     `json:"tasks"`
	Periods  []PeriodChange   `json:"periods"`
}

// Result is a committed apply. Undo is nil when Undoable is false; pass it
// to Undo with After.
type Result struct {
	Refs     map[string]int64 `json:"refs,omitempty"`
	Undoable bool             `json:"undoable"`
	Undo     []Op             `json:"undo,omitempty"`
	After    Fingerprint      `json:"after"`
}

// recorder notes the rows ops touch, and the rows they create.
type recorder struct {
	touched map[string]bool
	made    map[string]bool
}

func newRecorder() *recorder {
	return &recorder{touched: map[string]bool{}, made: map[string]bool{}}
}

func (r *recorder) touch(kind string, key any) {
	if r == nil {
		return
	}
	k := kind + ":" + fmt.Sprint(key)
	if !r.made[k] {
		r.touched[k] = true
	}
}

func (r *recorder) created(kind string, id int64) {
	if r != nil {
		r.made[kind+":"+strconv.FormatInt(id, 10)] = true
	}
}

// Preview applies ops in a transaction that always rolls back.
func (s *Service) Preview(ctx context.Context, ops []Op) (Preview, error) {
	if err := checkOps(ops, false); err != nil {
		return Preview{Error: err.(*OpError), Checks: []Check{}, Tasks: []TaskChange{}, Periods: []PeriodChange{}}, nil
	}
	return runTx(s, ctx, false, func(w work) (Preview, error) {
		out := Preview{Checks: []Check{}, Tasks: []TaskChange{}, Periods: []PeriodChange{}}
		if err := w.exec(`SAVEPOINT plans_preview`); err != nil {
			return out, err
		}
		rec := newRecorder()
		dry := w
		dry.rec = rec
		refs, err := dry.applyOps(ops)
		var opErr *OpError
		if errors.As(err, &opErr) {
			out.Error = opErr
			return out, nil
		}
		if err != nil {
			return out, err
		}
		keys, made := sortedKeys(rec.touched), sortedKeys(rec.made)
		after, err := w.taskRows(append(keys[:len(keys):len(keys)], made...))
		if err != nil {
			return out, err
		}
		if err := w.exec(`ROLLBACK TO plans_preview`); err != nil {
			return out, err
		}
		before, err := w.taskRows(keys)
		if err != nil {
			return out, err
		}
		base, err := w.fingerprint(keys)
		if err != nil {
			return out, err
		}
		periods := periodKeys(keys, before, after)
		beforeScores, err := w.periodScores(periods)
		if err != nil {
			return out, err
		}
		if _, err := w.applyOps(ops); err != nil {
			return out, err
		}
		afterScores, err := w.periodScores(periods)
		if err != nil {
			return out, err
		}
		out.OK, out.Base, out.Refs, out.Undoable = true, base, refs, w.undoable(ops)
		today := dayKey(w.now)
		for _, k := range append(keys, made...) {
			if !strings.HasPrefix(k, "task:") {
				continue
			}
			change := TaskChange{Before: before[k], After: after[k]}
			out.Tasks = append(out.Tasks, change)
			if b, a := change.Before, change.After; a != nil && a.Day < today && (b == nil || b.Day != a.Day) {
				out.Checks = append(out.Checks, Check{Task: a.Id, Message: "lands on a past day"})
			} else if b != nil && a != nil && b.DoneAt != nil && b.Day != a.Day {
				out.Checks = append(out.Checks, Check{Task: a.Id, Message: "already done"})
			}
		}
		for i, p := range periods {
			b, a := beforeScores[i], afterScores[i]
			out.Periods = append(out.Periods, PeriodChange{Kind: p.kind, Period: a.period,
				Before: b.score, After: a.score, BeforeTargets: b.targets, AfterTargets: a.targets})
		}
		if !out.Undoable {
			out.Checks = append(out.Checks, Check{Message: "can't be undone: a month lock or a phase that has started"})
		}
		return out, nil
	})
}

// Apply runs ops all or none. base is the Fingerprint from Preview; when the
// rows it names changed, Apply returns ErrStale. A zero base skips the check,
// for logs that apply at once without a preview. A refused op returns an
// *OpError.
func (s *Service) Apply(ctx context.Context, ops []Op, base Fingerprint) (Result, error) {
	if err := checkOps(ops, false); err != nil {
		return Result{}, err
	}
	return run(s, ctx, func(w work) (Result, error) {
		if base.Hash == "" {
			keys, err := w.dryKeys(ops)
			if err != nil {
				return Result{}, err
			}
			if base, err = w.fingerprint(keys); err != nil {
				return Result{}, err
			}
		}
		pristine, err := w.snapshot(base.Keys)
		if err != nil {
			return Result{}, err
		}
		if hash, err := hashState(pristine); err != nil || hash != base.Hash {
			return Result{}, errors.Join(ErrStale, err)
		}
		rec := newRecorder()
		live := w
		live.rec = rec
		refs, err := live.applyOps(ops)
		if err != nil {
			return Result{}, err
		}
		known := make(map[string]bool, len(base.Keys))
		for _, k := range base.Keys {
			known[k] = true
		}
		for k := range rec.touched {
			if !known[k] {
				return Result{}, ErrStale
			}
		}
		made := sortedKeys(rec.made)
		after, err := w.fingerprint(append(base.Keys[:len(base.Keys):len(base.Keys)], made...))
		if err != nil {
			return Result{}, err
		}
		out := Result{Refs: refs, Undoable: w.undoable(ops), After: after}
		if out.Undoable {
			out.Undo = []Op{{Restore: &Restore{State: pristine, Created: made}}}
		}
		return out, nil
	})
}

// Undo restores what an apply changed, when the rows still match after.
// The rows checked come from the undo ops themselves, not from after.Keys,
// so a mismatched after can't skip the check. Undo returns ErrStale when a
// row changed since the apply, when something now uses a goal, roadmap item
// or phase the apply created, or when a created phase has started.
func (s *Service) Undo(ctx context.Context, undo []Op, after Fingerprint) error {
	if err := checkOps(undo, true); err != nil {
		return err
	}
	var keys []string
	for _, op := range undo {
		keys = append(keys, op.Restore.keys()...)
	}
	_, err := run(s, ctx, func(w work) (struct{}, error) {
		now, err := w.fingerprint(keys)
		if err != nil {
			return struct{}{}, err
		}
		if now.Hash != after.Hash {
			return struct{}{}, ErrStale
		}
		for _, op := range undo {
			if err := w.restore(*op.Restore); err != nil {
				if isForeignKey(err) {
					return struct{}{}, ErrStale
				}
				return struct{}{}, err
			}
		}
		return struct{}{}, nil
	})
	return err
}

// keys names the rows r restores and deletes, in the order Apply hashed them.
func (r Restore) keys() []string {
	var out []string
	for _, t := range r.State.Tasks {
		out = append(out, "task:"+strconv.FormatInt(t.ID, 10))
	}
	for _, d := range r.State.Days {
		out = append(out, "day:"+d.Day)
	}
	for _, ws := range r.State.Weeks {
		out = append(out, "week:"+ws.Week)
	}
	for _, m := range r.State.Months {
		out = append(out, "month:"+m.Month)
	}
	for _, g := range r.State.Goals {
		out = append(out, "goal:"+strconv.FormatInt(g.ID, 10))
	}
	for _, i := range r.State.Items {
		out = append(out, "item:"+strconv.FormatInt(i.ID, 10))
	}
	if r.State.Phases != nil {
		out = append(out, "phases:")
	}
	for _, p := range r.State.Created {
		out = append(out, "phase:"+strconv.FormatInt(p.ID, 10))
	}
	return append(out, r.Created...)
}

func isForeignKey(err error) bool {
	return err != nil && strings.Contains(err.Error(), "FOREIGN KEY constraint failed")
}

// dryKeys applies ops under a savepoint to learn which rows they touch.
func (w work) dryKeys(ops []Op) ([]string, error) {
	if err := w.exec(`SAVEPOINT plans_keys`); err != nil {
		return nil, err
	}
	rec := newRecorder()
	dry := w
	dry.rec = rec
	_, err := dry.applyOps(ops)
	if rerr := w.exec(`ROLLBACK TO plans_keys`); err == nil {
		err = rerr
	}
	if rerr := w.exec(`RELEASE plans_keys`); err == nil {
		err = rerr
	}
	return sortedKeys(rec.touched), err
}

func (w work) taskRows(keys []string) (map[string]*api.PlansTask, error) {
	out := map[string]*api.PlansTask{}
	for _, k := range keys {
		kind, key, _ := strings.Cut(k, ":")
		if kind != "task" {
			continue
		}
		id, _ := strconv.ParseInt(key, 10, 64)
		t, err := w.taskRow(id)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return nil, err
		}
		out[k] = &t
	}
	return out, nil
}

type periodKey struct {
	kind  string // week, month or phase
	start time.Time
}

func periodKeys(keys []string, before, after map[string]*api.PlansTask) []periodKey {
	seen := map[periodKey]bool{}
	var out []periodKey
	add := func(p periodKey) {
		if !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	days := func(tasks map[string]*api.PlansTask) {
		for _, t := range tasks {
			if date, err := parseDay(t.Day); err == nil {
				add(periodKey{"week", monday(date)})
				add(periodKey{"month", monthStart(date)})
			}
		}
	}
	days(before)
	days(after)
	for _, k := range keys {
		kind, key, _ := strings.Cut(k, ":")
		switch kind {
		case "week":
			if start, err := parseWeek(key); err == nil {
				add(periodKey{"week", start})
			}
		case "month":
			if start, err := parseMonth(key); err == nil {
				add(periodKey{"month", start})
			}
		case "day":
			if date, err := parseDay(key); err == nil {
				add(periodKey{"week", monday(date)})
			}
		}
	}
	add(periodKey{kind: "phase"})
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].kind != out[j].kind {
			return out[i].kind > out[j].kind // week, phase, month
		}
		return out[i].start.Before(out[j].start)
	})
	return out
}

type periodScore struct {
	period  string
	score   api.PlansScore
	targets []api.PlansTarget
}

func (w work) periodScores(periods []periodKey) ([]periodScore, error) {
	out := make([]periodScore, len(periods))
	for i, p := range periods {
		switch p.kind {
		case "week":
			v, err := w.getWeek(p.start)
			if err != nil {
				return nil, err
			}
			out[i] = periodScore{v.Week, v.Score, v.Targets}
		case "month":
			v, err := w.getMonth(p.start)
			if err != nil {
				return nil, err
			}
			out[i] = periodScore{v.Month, v.Score, v.Targets}
		case "phase":
			out[i] = periodScore{period: "current", targets: []api.PlansTarget{}}
			open, err := w.openPhase()
			if err != nil {
				return nil, err
			}
			if open != nil {
				v, err := w.phaseView(*open)
				if err != nil {
					return nil, err
				}
				out[i] = periodScore{strconv.FormatInt(v.Id, 10), v.Score, v.Targets}
			}
		}
	}
	return out, nil
}

// state is the stored form of the rows a fingerprint names.
type state struct {
	Tasks   []taskState  `json:"tasks,omitempty"`
	Days    []dayState   `json:"days,omitempty"`
	Weeks   []weekState  `json:"weeks,omitempty"`
	Months  []monthState `json:"months,omitempty"`
	Goals   []goalState  `json:"goals,omitempty"`
	Items   []itemRow    `json:"items,omitempty"`
	Phases  *[]phaseRow  `json:"phases,omitempty"`
	Created []phaseRow   `json:"created_phases,omitempty"`
}

type taskState struct {
	ID        int64          `json:"id"`
	Row       *api.PlansTask `json:"row,omitempty"` // nil if missing
	Week      *string        `json:"week,omitempty"`
	Target    *int           `json:"target,omitempty"`
	LastMove  int64          `json:"last_move"`
	MoveCount int            `json:"move_count"`
}

type dayState struct {
	Day   string  `json:"day"`
	Tasks []int64 `json:"tasks"`
}

type placementRow struct {
	Task   int64 `json:"task"`
	Target int   `json:"target"`
}

type weekState struct {
	Week       string         `json:"week"`
	SetAt      *int64         `json:"set_at,omitempty"` // nil if the week was never set
	Targets    []string       `json:"targets"`
	Placements []placementRow `json:"placements"`
}

type monthState struct {
	Month   string  `json:"month"`
	SetAt   *int64  `json:"set_at,omitempty"`
	Targets *string `json:"targets,omitempty"`
}

type goalState struct {
	ID       int64     `json:"id"`
	Name     *string   `json:"name,omitempty"` // nil if missing
	Colour   string    `json:"colour"`
	Icon     string    `json:"icon"`
	Position int       `json:"position"`
	Archived bool      `json:"archived"`
	Items    []itemRow `json:"items"`
}

type itemRow struct {
	ID       int64   `json:"id"`
	GoalID   int64   `json:"goal_id"`
	ParentID *int64  `json:"parent_id,omitempty"`
	Title    string  `json:"title"`
	Kind     string  `json:"kind"`
	Notes    *string `json:"notes,omitempty"`
	Units    *int    `json:"units,omitempty"`
	Weekly   *int    `json:"weekly,omitempty"`
	Position int     `json:"position"`
	Retired  bool    `json:"retired"`
	DoneAt   *int64  `json:"done_at,omitempty"`
	DoneDay  *string `json:"done_day,omitempty"`
}

const itemRowColumns = `id, goal_id, parent_id, title, kind, notes, units, weekly_target, position, retired, done_at, done_day`

func scanItemRow(row scanner) (itemRow, error) {
	var i itemRow
	err := row.Scan(&i.ID, &i.GoalID, &i.ParentID, &i.Title, &i.Kind, &i.Notes, &i.Units, &i.Weekly, &i.Position,
		&i.Retired, &i.DoneAt, &i.DoneDay)
	return i, err
}

type phaseRow struct {
	ID       int64   `json:"id"`
	Name     string  `json:"name"`
	Start    string  `json:"start"`
	End      string  `json:"end"`
	Weeks    int     `json:"weeks"`
	Targets  string  `json:"targets"`
	ClosedAt *int64  `json:"closed_at,omitempty"`
	EndNote  *string `json:"end_note,omitempty"`
}

func (w work) fingerprint(keys []string) (Fingerprint, error) {
	st, err := w.snapshot(keys)
	if err != nil {
		return Fingerprint{}, err
	}
	hash, err := hashState(st)
	return Fingerprint{Keys: keys, Hash: hash}, err
}

func hashState(st state) (string, error) {
	raw, err := json.Marshal(st)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:16]), nil
}

// snapshot reads the rows keys name, in key order.
func (w work) snapshot(keys []string) (state, error) {
	var st state
	for _, k := range keys {
		kind, key, _ := strings.Cut(k, ":")
		id, _ := strconv.ParseInt(key, 10, 64)
		var err error
		switch kind {
		case "task":
			var t taskState
			t, err = w.taskState(id)
			st.Tasks = append(st.Tasks, t)
		case "day":
			d := dayState{Day: key}
			rows, qerr := w.rows(`SELECT id FROM plans_tasks WHERE day = ? ORDER BY position, id`, key)
			d.Tasks, err = collect(rows, qerr, func(row scanner) (int64, error) {
				var id int64
				err := row.Scan(&id)
				return id, err
			})
			st.Days = append(st.Days, d)
		case "week":
			var ws weekState
			ws, err = w.weekState(key)
			st.Weeks = append(st.Weeks, ws)
		case "month":
			m := monthState{Month: key}
			var at int64
			var targets string
			switch err = w.row(`SELECT set_at, targets FROM plans_months WHERE month = ?`, key).Scan(&at, &targets); {
			case err == nil:
				m.SetAt, m.Targets = &at, &targets
			case errors.Is(err, sql.ErrNoRows):
				err = nil
			}
			st.Months = append(st.Months, m)
		case "goal":
			var g goalState
			g, err = w.goalState(id)
			st.Goals = append(st.Goals, g)
		case "item":
			var i itemRow
			i, err = scanItemRow(w.row(`SELECT `+itemRowColumns+` FROM plans_roadmap_items WHERE id = ?`, id))
			if errors.Is(err, sql.ErrNoRows) {
				i, err = itemRow{ID: id}, nil
			}
			st.Items = append(st.Items, i)
		case "phase", "phases":
			rows, qerr := w.rows(`SELECT id, name, start, end, weeks, targets, closed_at, end_note FROM plans_phases
				WHERE ?1 = 0 OR id = ?1 ORDER BY id`, id)
			var phases []phaseRow
			phases, err = collect(rows, qerr, func(row scanner) (phaseRow, error) {
				var p phaseRow
				err := row.Scan(&p.ID, &p.Name, &p.Start, &p.End, &p.Weeks, &p.Targets, &p.ClosedAt, &p.EndNote)
				return p, err
			})
			if kind == "phases" {
				st.Phases = &phases
			} else {
				st.Created = append(st.Created, phases...)
			}
		default:
			err = fmt.Errorf("plans: unknown fingerprint key %q", k)
		}
		if err != nil {
			return st, err
		}
	}
	return st, nil
}

func (w work) taskState(id int64) (taskState, error) {
	t := taskState{ID: id}
	row, err := w.taskRow(id)
	if errors.Is(err, sql.ErrNoRows) {
		return t, nil
	}
	if err != nil {
		return t, err
	}
	t.Row = &row
	var week string
	var target int
	switch err := w.row(`SELECT week, target_position FROM plans_week_placements WHERE task_id = ?`, id).Scan(&week, &target); {
	case err == nil:
		t.Week, t.Target = &week, &target
	case !errors.Is(err, sql.ErrNoRows):
		return t, err
	}
	err = w.row(`SELECT coalesce(max(id), 0), count(*) FROM plans_task_moves WHERE task_id = ?`, id).Scan(&t.LastMove, &t.MoveCount)
	return t, err
}

func (w work) weekState(key string) (weekState, error) {
	ws := weekState{Week: key, Targets: []string{}, Placements: []placementRow{}}
	var at int64
	switch err := w.row(`SELECT set_at FROM plans_weeks WHERE week = ?`, key).Scan(&at); {
	case err == nil:
		ws.SetAt = &at
	case !errors.Is(err, sql.ErrNoRows):
		return ws, err
	}
	rows, err := w.rows(`SELECT target FROM plans_week_targets WHERE week = ? ORDER BY position`, key)
	ws.Targets, err = collect(rows, err, func(row scanner) (string, error) {
		var t string
		err := row.Scan(&t)
		return t, err
	})
	if err != nil {
		return ws, err
	}
	rows, err = w.rows(`SELECT task_id, target_position FROM plans_week_placements WHERE week = ? ORDER BY task_id`, key)
	ws.Placements, err = collect(rows, err, func(row scanner) (placementRow, error) {
		var p placementRow
		err := row.Scan(&p.Task, &p.Target)
		return p, err
	})
	return ws, err
}

func (w work) goalState(id int64) (goalState, error) {
	g := goalState{ID: id, Items: []itemRow{}}
	var name string
	switch err := w.row(`SELECT name, colour, icon, position, archived FROM plans_goals WHERE id = ?`, id).
		Scan(&name, &g.Colour, &g.Icon, &g.Position, &g.Archived); {
	case err == nil:
		g.Name = &name
	case errors.Is(err, sql.ErrNoRows):
		return g, nil
	default:
		return g, err
	}
	rows, err := w.rows(`SELECT `+itemRowColumns+` FROM plans_roadmap_items WHERE goal_id = ? ORDER BY id`, id)
	g.Items, err = collect(rows, err, scanItemRow)
	return g, err
}

// restore puts touched rows back as they were and deletes created rows.
func (w work) restore(r Restore) error {
	created := map[string][]int64{}
	for _, k := range r.Created {
		kind, key, _ := strings.Cut(k, ":")
		id, err := strconv.ParseInt(key, 10, 64)
		if err != nil {
			return fmt.Errorf("plans: bad created key %q", k)
		}
		created[kind] = append(created[kind], id)
	}
	// A created phase that has started is fixed; it can't be taken back.
	for _, id := range created["phase"] {
		var start string
		switch err := w.row(`SELECT start FROM plans_phases WHERE id = ?`, id).Scan(&start); {
		case err == nil:
			if start <= dayKey(w.now) {
				return ErrStale
			}
		case !errors.Is(err, sql.ErrNoRows):
			return err
		}
	}
	for _, id := range created["task"] {
		if err := w.exec(`DELETE FROM plans_tasks WHERE id = ?`, id); err != nil {
			return err
		}
	}
	// Clear placements first so restored ones never collide.
	for _, ws := range r.State.Weeks {
		if err := w.exec(`DELETE FROM plans_week_targets WHERE week = ?`, ws.Week); err != nil {
			return err
		}
	}
	for _, t := range r.State.Tasks {
		if err := w.exec(`DELETE FROM plans_week_placements WHERE task_id = ?`, t.ID); err != nil {
			return err
		}
	}
	for _, ws := range r.State.Weeks {
		if ws.SetAt == nil {
			if err := w.exec(`DELETE FROM plans_weeks WHERE week = ?`, ws.Week); err != nil {
				return err
			}
			continue
		}
		if err := w.exec(`INSERT INTO plans_weeks (week, set_at) VALUES (?, ?)
			ON CONFLICT (week) DO UPDATE SET set_at = excluded.set_at`, ws.Week, *ws.SetAt); err != nil {
			return err
		}
		for i, target := range ws.Targets {
			if err := w.exec(`INSERT INTO plans_week_targets (week, position, target) VALUES (?, ?, ?)`,
				ws.Week, i, target); err != nil {
				return err
			}
		}
	}
	// Roadmap items go back before tasks so task references stay valid.
	items := append([]itemRow(nil), r.State.Items...)
	for _, g := range r.State.Goals {
		if g.Name != nil {
			if err := w.exec(`UPDATE plans_goals SET name = ?, colour = ?, icon = ?, position = ?, archived = ? WHERE id = ?`,
				*g.Name, g.Colour, g.Icon, g.Position, g.Archived, g.ID); err != nil {
				return err
			}
		}
		items = append(items, g.Items...)
	}
	for _, i := range items {
		if i.GoalID == 0 {
			continue // was missing
		}
		if err := w.exec(`UPDATE plans_roadmap_items SET goal_id = ?, parent_id = ?, title = ?, kind = ?, notes = ?, units = ?,
			weekly_target = ?, position = ?, retired = ?, done_at = ?, done_day = ? WHERE id = ?`,
			i.GoalID, i.ParentID, i.Title, i.Kind, i.Notes, i.Units, i.Weekly, i.Position, i.Retired, i.DoneAt, i.DoneDay, i.ID); err != nil {
			return err
		}
	}
	for _, t := range r.State.Tasks {
		if t.Row == nil {
			continue
		}
		row := t.Row
		if err := w.exec(`UPDATE plans_tasks SET day = ?, title = ?, short_label = ?, goal_id = ?, roadmap_item_id = ?, time = ?,
			duration = ?, notes = ?, units = ?, done_at = ?, skipped = ?, moved_from_day = ?, position = ? WHERE id = ?`,
			row.Day, row.Title, row.ShortLabel, row.GoalId, row.RoadmapItemId, row.Time, row.Duration, row.Notes, row.Units,
			row.DoneAt, row.Skipped, row.MovedFromDay, row.Order, t.ID); err != nil {
			return err
		}
		if err := w.exec(`DELETE FROM plans_task_moves WHERE task_id = ? AND id > ?`, t.ID, t.LastMove); err != nil {
			return err
		}
	}
	placements := map[int64]placementRow{}
	weeks := map[int64]string{}
	for _, ws := range r.State.Weeks {
		for _, p := range ws.Placements {
			placements[p.Task], weeks[p.Task] = p, ws.Week
		}
	}
	for _, t := range r.State.Tasks {
		if t.Week != nil {
			placements[t.ID], weeks[t.ID] = placementRow{Task: t.ID, Target: *t.Target}, *t.Week
		}
	}
	ids := make([]int64, 0, len(placements))
	for id := range placements {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	for _, id := range ids {
		// The target at the old position must still be one for this task's goal.
		var match bool
		if err := w.row(`SELECT EXISTS (SELECT 1 FROM plans_week_targets wt, plans_tasks t
			WHERE wt.week = ? AND wt.position = ? AND t.id = ? AND json_extract(wt.target, '$.goal_id') IS t.goal_id)`,
			weeks[id], placements[id].Target, id).Scan(&match); err != nil {
			return err
		}
		if !match {
			return ErrStale
		}
		if err := w.exec(`INSERT INTO plans_week_placements (task_id, week, target_position) VALUES (?, ?, ?)
			ON CONFLICT (task_id) DO UPDATE SET week = excluded.week, target_position = excluded.target_position`,
			id, weeks[id], placements[id].Target); err != nil {
			return err
		}
	}
	for _, m := range r.State.Months {
		if m.SetAt == nil {
			if err := w.exec(`DELETE FROM plans_months WHERE month = ?`, m.Month); err != nil {
				return err
			}
		}
	}
	// Phases go before goals so their targets no longer count as uses.
	for _, id := range created["phase"] {
		if err := w.exec(`DELETE FROM plans_rituals WHERE kind = 'phase-end' AND period = ?`, strconv.FormatInt(id, 10)); err != nil {
			return err
		}
		if err := w.exec(`DELETE FROM plans_phases WHERE id = ?`, id); err != nil {
			return err
		}
	}
	madeItems := created["item"]
	sort.Slice(madeItems, func(i, j int) bool { return madeItems[i] > madeItems[j] })
	for _, id := range madeItems {
		if err := w.refuseInUse("roadmap_item_id", id); err != nil {
			return err
		}
		if err := w.exec(`DELETE FROM plans_roadmap_items WHERE id = ?`, id); err != nil {
			return err
		}
	}
	for _, id := range created["goal"] {
		if err := w.refuseInUse("goal_id", id); err != nil {
			return err
		}
		if err := w.exec(`DELETE FROM plans_roadmap_items WHERE goal_id = ?`, id); err != nil {
			return err
		}
		if err := w.exec(`DELETE FROM plans_goals WHERE id = ?`, id); err != nil {
			return err
		}
	}
	return nil
}

// refuseInUse returns ErrStale when a task or a week, month or phase target
// still names the goal or roadmap item (field is goal_id or roadmap_item_id).
// Targets hold these IDs in JSON, so no foreign key guards them.
func (w work) refuseInUse(field string, id int64) error {
	path := "$." + field
	var used bool
	err := w.row(`SELECT EXISTS (SELECT 1 FROM plans_tasks WHERE `+field+` = ?1)
		OR EXISTS (SELECT 1 FROM plans_week_targets WHERE json_extract(target, ?2) = ?1)
		OR EXISTS (SELECT 1 FROM plans_months m, json_each(m.targets) j WHERE json_extract(j.value, ?2) = ?1)
		OR EXISTS (SELECT 1 FROM plans_phases p, json_each(p.targets) j WHERE json_extract(j.value, ?2) = ?1)`,
		id, path).Scan(&used)
	if err != nil {
		return err
	}
	if used {
		return ErrStale
	}
	return nil
}

func isNoRows(err error) bool { return errors.Is(err, sql.ErrNoRows) }
