package plans

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/ajay-v11/erid/server/api"
)

// Ops are typed planning changes that Rocky proposes and the owner applies.
// Preview runs them inside a transaction and rolls back; Apply runs them all
// or none, after checking that nothing they touch changed since the preview;
// Undo restores the rows they touched, if nothing changed them since.
//
// JSON: {"op":"task.move","task":12,"day":"2026-12-20"}. A task or goal may be
// named by ID (a number) or by the ref given to a task.create or goal.create
// earlier in the same list (a string that is not all digits).

// ErrStale means a row the change reads or restores has changed since the
// preview (Apply) or since the apply (Undo). Preview again.
var ErrStale = errors.New("plans: the plan changed since this was proposed")

// OpError is an op the plan refused: invalid input, an unknown ID, or a
// conflict such as a locked month. Nothing was applied.
type OpError struct {
	Index    int    `json:"index"`
	Op       string `json:"op"`
	Message  string `json:"message"`
	NotFound bool   `json:"not_found,omitempty"`
	Conflict bool   `json:"conflict,omitempty"`
}

func (e *OpError) Error() string {
	return fmt.Sprintf("plans: op %d (%s): %s", e.Index, e.Op, e.Message)
}

// Ref names a task or goal by ID, or by a ref set earlier in the same ops.
type Ref struct {
	ID   int64
	Name string
}

func ID(id int64) Ref       { return Ref{ID: id} }
func Named(name string) Ref { return Ref{Name: name} }

func (r Ref) MarshalJSON() ([]byte, error) {
	if r.Name != "" {
		return json.Marshal(r.Name)
	}
	return json.Marshal(r.ID)
}

func (r *Ref) UnmarshalJSON(b []byte) error {
	*r = Ref{}
	if bytes.HasPrefix(bytes.TrimSpace(b), []byte(`"`)) {
		var name string
		if err := json.Unmarshal(b, &name); err != nil {
			return err
		}
		if id, err := strconv.ParseInt(name, 10, 64); err == nil {
			r.ID = id
		} else {
			r.Name = name
		}
		return nil
	}
	return json.Unmarshal(b, &r.ID)
}

type TaskCreate struct {
	Ref           string  `json:"ref,omitempty"`
	Day           string  `json:"day"`
	Title         string  `json:"title"`
	ShortLabel    *string `json:"short_label,omitempty"`
	GoalID        *Ref    `json:"goal_id,omitempty"`
	RoadmapItemID *int64  `json:"roadmap_item_id,omitempty"`
	Time          *string `json:"time,omitempty"`
	Duration      *int    `json:"duration,omitempty"`
	Notes         *string `json:"notes,omitempty"`
	Units         *int    `json:"units,omitempty"`
}

// TaskUpdate changes only the fields given. An empty short_label or time,
// and a zero goal_id, roadmap_item_id or duration, clear the field. Changing
// the goal clears the roadmap item unless one is given. The day changes only
// with task.move.
type TaskUpdate struct {
	Task          Ref     `json:"task"`
	Title         *string `json:"title,omitempty"`
	ShortLabel    *string `json:"short_label,omitempty"`
	GoalID        *Ref    `json:"goal_id,omitempty"`
	RoadmapItemID *int64  `json:"roadmap_item_id,omitempty"`
	Time          *string `json:"time,omitempty"`
	Duration      *int    `json:"duration,omitempty"`
	Notes         *string `json:"notes,omitempty"`
	Units         *int    `json:"units,omitempty"`
}

type TaskMove struct {
	Task Ref    `json:"task"`
	Day  string `json:"day"`
}

// TaskDone ticks a task off; done defaults to true.
type TaskDone struct {
	Task Ref   `json:"task"`
	Done *bool `json:"done,omitempty"`
}

// TaskSkip marks a task skipped on its day; skipped defaults to true.
type TaskSkip struct {
	Task    Ref   `json:"task"`
	Skipped *bool `json:"skipped,omitempty"`
}

// DayReorder lists every task on the day, in the new order.
type DayReorder struct {
	Day   string `json:"day"`
	Tasks []Ref  `json:"tasks"`
}

// Target is a week, month or phase target; goal_id may be a ref.
type Target struct {
	GoalID        Ref                    `json:"goal_id"`
	Title         string                 `json:"title"`
	Count         int                    `json:"count"`
	Metric        *api.PlansTargetMetric `json:"metric,omitempty"`
	ItemKind      *string                `json:"item_kind,omitempty"`
	RoadmapItemID *int64                 `json:"roadmap_item_id,omitempty"`
	Unit          *string                `json:"unit,omitempty"`
	Notes         *string                `json:"notes,omitempty"`
}

type Placement struct {
	Task        Ref    `json:"task"`
	Day         string `json:"day"`
	TargetIndex int    `json:"target_index"`
}

// WeekSet replaces a week's targets. Omit placements to keep matching
// assignments; an empty list clears them. Placed tasks move to their day.
type WeekSet struct {
	Week       string       `json:"week"`
	Targets    []Target     `json:"targets"`
	Placements *[]Placement `json:"placements,omitempty"`
}

// MonthSet locks a month's targets. It can't be undone.
type MonthSet struct {
	Month   string   `json:"month"`
	Targets []Target `json:"targets"`
}

// PhaseCreate starts a phase. One that starts today or earlier can't be undone.
type PhaseCreate struct {
	Name    string   `json:"name"`
	Start   string   `json:"start"`
	Weeks   int      `json:"weeks"`
	Targets []Target `json:"targets,omitempty"`
}

type GoalCreate struct {
	Ref    string `json:"ref,omitempty"`
	Name   string `json:"name"`
	Colour string `json:"colour"`
	Icon   string `json:"icon"`
}

// RoadmapLine is one roadmap row. Parent is the 1-based index of an earlier
// line, or 0 for none. Kind defaults to "topic"; omitted notes, units and
// weekly_target keep a matching item's values.
type RoadmapLine struct {
	Title        string  `json:"title"`
	Kind         string  `json:"kind,omitempty"`
	Parent       int     `json:"parent,omitempty"`
	Notes        *string `json:"notes,omitempty"`
	Units        *int    `json:"units,omitempty"`
	WeeklyTarget *int    `json:"weekly_target,omitempty"`
}

// RoadmapReplace replaces a goal's roadmap; matching titles keep their IDs
// and completion.
type RoadmapReplace struct {
	Goal  Ref           `json:"goal"`
	Lines []RoadmapLine `json:"lines"`
}

// RoadmapDone ticks a roadmap item; done defaults to true.
type RoadmapDone struct {
	Item int64 `json:"item"`
	Done *bool `json:"done,omitempty"`
}

// Restore is the undo of an apply: the touched rows as they were, and the
// rows the apply created. Only Apply makes one and only Undo accepts it.
type Restore struct {
	State   state    `json:"state"`
	Created []string `json:"created,omitempty"`
}

// Op is exactly one planning change.
type Op struct {
	TaskCreate     *TaskCreate
	TaskUpdate     *TaskUpdate
	TaskMove       *TaskMove
	TaskDone       *TaskDone
	TaskSkip       *TaskSkip
	DayReorder     *DayReorder
	WeekSet        *WeekSet
	MonthSet       *MonthSet
	PhaseCreate    *PhaseCreate
	GoalCreate     *GoalCreate
	RoadmapReplace *RoadmapReplace
	RoadmapDone    *RoadmapDone
	Restore        *Restore
}

// opKinds maps each op name to its field.
var opKinds = []struct {
	name string
	get  func(*Op) any
	make func(*Op) any
}{
	{"task.create", func(o *Op) any { return o.TaskCreate }, func(o *Op) any { o.TaskCreate = &TaskCreate{}; return o.TaskCreate }},
	{"task.update", func(o *Op) any { return o.TaskUpdate }, func(o *Op) any { o.TaskUpdate = &TaskUpdate{}; return o.TaskUpdate }},
	{"task.move", func(o *Op) any { return o.TaskMove }, func(o *Op) any { o.TaskMove = &TaskMove{}; return o.TaskMove }},
	{"task.done", func(o *Op) any { return o.TaskDone }, func(o *Op) any { o.TaskDone = &TaskDone{}; return o.TaskDone }},
	{"task.skip", func(o *Op) any { return o.TaskSkip }, func(o *Op) any { o.TaskSkip = &TaskSkip{}; return o.TaskSkip }},
	{"day.reorder", func(o *Op) any { return o.DayReorder }, func(o *Op) any { o.DayReorder = &DayReorder{}; return o.DayReorder }},
	{"week.set", func(o *Op) any { return o.WeekSet }, func(o *Op) any { o.WeekSet = &WeekSet{}; return o.WeekSet }},
	{"month.set", func(o *Op) any { return o.MonthSet }, func(o *Op) any { o.MonthSet = &MonthSet{}; return o.MonthSet }},
	{"phase.create", func(o *Op) any { return o.PhaseCreate }, func(o *Op) any { o.PhaseCreate = &PhaseCreate{}; return o.PhaseCreate }},
	{"goal.create", func(o *Op) any { return o.GoalCreate }, func(o *Op) any { o.GoalCreate = &GoalCreate{}; return o.GoalCreate }},
	{"roadmap.replace", func(o *Op) any { return o.RoadmapReplace }, func(o *Op) any { o.RoadmapReplace = &RoadmapReplace{}; return o.RoadmapReplace }},
	{"roadmap.done", func(o *Op) any { return o.RoadmapDone }, func(o *Op) any { o.RoadmapDone = &RoadmapDone{}; return o.RoadmapDone }},
	{"restore", func(o *Op) any { return o.Restore }, func(o *Op) any { o.Restore = &Restore{}; return o.Restore }},
}

// Kind returns the op's name, such as "task.move", or "" if it is empty or
// sets more than one change.
func (o Op) Kind() string {
	kind := ""
	for _, k := range opKinds {
		if v := k.get(&o); v != nil && !isNil(v) {
			if kind != "" {
				return ""
			}
			kind = k.name
		}
	}
	return kind
}

func isNil(v any) bool {
	switch p := v.(type) {
	case *TaskCreate:
		return p == nil
	case *TaskUpdate:
		return p == nil
	case *TaskMove:
		return p == nil
	case *TaskDone:
		return p == nil
	case *TaskSkip:
		return p == nil
	case *DayReorder:
		return p == nil
	case *WeekSet:
		return p == nil
	case *MonthSet:
		return p == nil
	case *PhaseCreate:
		return p == nil
	case *GoalCreate:
		return p == nil
	case *RoadmapReplace:
		return p == nil
	case *RoadmapDone:
		return p == nil
	case *Restore:
		return p == nil
	}
	return true
}

func (o Op) MarshalJSON() ([]byte, error) {
	kind := o.Kind()
	if kind == "" {
		return nil, errors.New("plans: an op must set exactly one change")
	}
	for _, k := range opKinds {
		if k.name != kind {
			continue
		}
		raw, err := json.Marshal(k.get(&o))
		if err != nil {
			return nil, err
		}
		fields := map[string]json.RawMessage{}
		if err := json.Unmarshal(raw, &fields); err != nil {
			return nil, err
		}
		fields["op"], _ = json.Marshal(kind)
		return json.Marshal(fields)
	}
	return nil, errors.New("plans: unknown op")
}

func (o *Op) UnmarshalJSON(b []byte) error {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(b, &fields); err != nil || fields == nil {
		return errors.New("an op must be a JSON object")
	}
	var kind string
	if err := json.Unmarshal(fields["op"], &kind); err != nil {
		return errors.New(`an op needs an "op" name`)
	}
	delete(fields, "op")
	*o = Op{}
	for _, k := range opKinds {
		if k.name != kind {
			continue
		}
		raw, err := json.Marshal(fields)
		if err != nil {
			return err
		}
		decoder := json.NewDecoder(bytes.NewReader(raw))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(k.make(o)); err != nil {
			return fmt.Errorf("%s: %w", kind, err)
		}
		return nil
	}
	return fmt.Errorf("unknown op %q", kind)
}

type refEntry struct {
	kind string
	id   int64
}

type refs map[string]refEntry

func (r refs) resolve(ref Ref, kind string) (int64, error) {
	if ref.Name != "" {
		e, ok := r[ref.Name]
		if !ok || e.kind != kind {
			return 0, invalid(fmt.Sprintf("unknown %s ref %q", kind, ref.Name))
		}
		return e.id, nil
	}
	if ref.ID <= 0 {
		return 0, invalid("a " + kind + " ID or ref is required")
	}
	return ref.ID, nil
}

func (r refs) add(name, kind string, id int64) {
	if name != "" {
		r[name] = refEntry{kind, id}
	}
}

func (r refs) checkNew(name string) error {
	if name == "" {
		return nil
	}
	if _, err := strconv.ParseInt(name, 10, 64); err == nil || !textOK(name, 64) {
		return invalid("a ref must be a short name that is not a number")
	}
	if _, ok := r[name]; ok {
		return invalid(fmt.Sprintf("ref %q is used twice", name))
	}
	return nil
}

func (r refs) ids() map[string]int64 {
	out := make(map[string]int64, len(r))
	for name, e := range r {
		out[name] = e.id
	}
	return out
}

func (r refs) targets(in []Target) ([]api.PlansTargetInput, error) {
	if in == nil {
		return nil, nil
	}
	out := make([]api.PlansTargetInput, len(in))
	for i, t := range in {
		goal, err := r.resolve(t.GoalID, "goal")
		if err != nil {
			return nil, err
		}
		out[i] = api.PlansTargetInput{GoalId: goal, Title: t.Title, Count: t.Count, Metric: t.Metric, ItemKind: t.ItemKind,
			RoadmapItemId: t.RoadmapItemID, Unit: t.Unit, Notes: t.Notes}
	}
	return out, nil
}

// checkOps rejects empty lists, malformed ops, and restores outside Undo.
func checkOps(ops []Op, restore bool) error {
	if len(ops) == 0 || len(ops) > 100 {
		return &OpError{Index: 0, Message: "send between 1 and 100 ops"}
	}
	for i, op := range ops {
		kind := op.Kind()
		if kind == "" {
			return &OpError{Index: i, Message: "an op must set exactly one change"}
		}
		if (kind == "restore") != restore {
			return &OpError{Index: i, Op: kind, Message: "restore ops are only for undo"}
		}
	}
	return nil
}

// applyOps runs ops in order in w's transaction. A refused op returns an
// *OpError; the caller rolls back.
func (w work) applyOps(ops []Op) (map[string]int64, error) {
	r := refs{}
	for i, op := range ops {
		if err := w.applyOp(op, r); err != nil {
			var re *requestError
			switch {
			case errors.As(err, &re):
				return nil, &OpError{Index: i, Op: op.Kind(), Message: re.msg, Conflict: re.status == 409}
			case errors.Is(err, errNotFound):
				return nil, &OpError{Index: i, Op: op.Kind(), Message: "not found", NotFound: true}
			}
			return nil, err
		}
	}
	return r.ids(), nil
}

var errNotFound = errors.New("not found")

func (w work) applyOp(op Op, r refs) error {
	err := w.applyOne(op, r)
	if isNoRows(err) {
		return errNotFound
	}
	return err
}

func (w work) applyOne(op Op, r refs) error {
	switch {
	case op.TaskCreate != nil:
		o := op.TaskCreate
		if err := r.checkNew(o.Ref); err != nil {
			return err
		}
		in := api.PlansTaskInput{Day: o.Day, Title: o.Title, ShortLabel: o.ShortLabel, RoadmapItemId: o.RoadmapItemID,
			Time: o.Time, Duration: o.Duration, Notes: o.Notes, Units: o.Units}
		if o.GoalID != nil && (o.GoalID.ID != 0 || o.GoalID.Name != "") {
			goal, err := r.resolve(*o.GoalID, "goal")
			if err != nil {
				return err
			}
			in.GoalId = &goal
		}
		t, err := w.createTask(in)
		r.add(o.Ref, "task", t.Id)
		return err
	case op.TaskUpdate != nil:
		return w.patchTask(op.TaskUpdate, r)
	case op.TaskMove != nil:
		id, err := r.resolve(op.TaskMove.Task, "task")
		if err != nil {
			return err
		}
		_, err = w.moveTask(id, op.TaskMove.Day)
		return err
	case op.TaskDone != nil:
		id, err := r.resolve(op.TaskDone.Task, "task")
		if err != nil {
			return err
		}
		_, err = w.setTaskDone(id, value(op.TaskDone.Done, true))
		return err
	case op.TaskSkip != nil:
		id, err := r.resolve(op.TaskSkip.Task, "task")
		if err != nil {
			return err
		}
		_, err = w.setTaskSkipped(id, value(op.TaskSkip.Skipped, true))
		return err
	case op.DayReorder != nil:
		day, err := parseDay(op.DayReorder.Day)
		if err != nil {
			return err
		}
		if op.DayReorder.Tasks == nil {
			return invalid("tasks is required")
		}
		ids := make([]int64, len(op.DayReorder.Tasks))
		for i, ref := range op.DayReorder.Tasks {
			if ids[i], err = r.resolve(ref, "task"); err != nil {
				return err
			}
		}
		_, err = w.reorder(day, ids)
		return err
	case op.WeekSet != nil:
		o := op.WeekSet
		targets, err := r.targets(o.Targets)
		if err != nil {
			return err
		}
		in := api.PlansWeekInput{Targets: targets}
		if o.Placements != nil {
			places := make([]api.PlansPlacement, len(*o.Placements))
			for i, p := range *o.Placements {
				id, err := r.resolve(p.Task, "task")
				if err != nil {
					return err
				}
				places[i] = api.PlansPlacement{TaskId: id, Day: p.Day, TargetIndex: p.TargetIndex}
			}
			in.Placements = &places
		}
		_, err = w.setWeek(o.Week, in)
		return err
	case op.MonthSet != nil:
		targets, err := r.targets(op.MonthSet.Targets)
		if err != nil {
			return err
		}
		_, err = w.setMonth(op.MonthSet.Month, targets)
		return err
	case op.PhaseCreate != nil:
		o := op.PhaseCreate
		targets, err := r.targets(o.Targets)
		if err != nil {
			return err
		}
		in := api.PlansPhaseInput{Name: o.Name, Start: o.Start, Weeks: o.Weeks}
		if targets != nil {
			in.Targets = &targets
		}
		_, err = w.createPhase(in)
		return err
	case op.GoalCreate != nil:
		o := op.GoalCreate
		if err := r.checkNew(o.Ref); err != nil {
			return err
		}
		g, err := w.createGoal(api.PlansGoalInput{Name: o.Name, Colour: o.Colour, Icon: o.Icon})
		r.add(o.Ref, "goal", g.Id)
		return err
	case op.RoadmapReplace != nil:
		o := op.RoadmapReplace
		id, err := r.resolve(o.Goal, "goal")
		if err != nil {
			return err
		}
		if o.Lines == nil {
			return invalid("lines is required")
		}
		lines := make([]roadmapLine, len(o.Lines))
		for i, l := range o.Lines {
			kind := l.Kind
			if strings.TrimSpace(kind) == "" {
				kind = "topic"
			}
			lines[i] = roadmapLine{title: l.Title, kind: kind, parent: l.Parent, notes: l.Notes, units: l.Units, weekly: l.WeeklyTarget}
		}
		_, err = w.replaceRoadmap(id, lines)
		return err
	case op.RoadmapDone != nil:
		if op.RoadmapDone.Item <= 0 {
			return invalid("a roadmap item ID is required")
		}
		_, err := w.setRoadmapDone(op.RoadmapDone.Item, value(op.RoadmapDone.Done, true))
		return err
	}
	return invalid("an op must set exactly one change")
}

func (w work) patchTask(o *TaskUpdate, r refs) error {
	id, err := r.resolve(o.Task, "task")
	if err != nil {
		return err
	}
	old, err := w.taskRow(id)
	if err != nil {
		return err
	}
	in := api.PlansTaskInput{Day: old.Day, Title: old.Title, ShortLabel: old.ShortLabel, GoalId: old.GoalId,
		RoadmapItemId: old.RoadmapItemId, Time: old.Time, Duration: old.Duration, Notes: &old.Notes, Units: &old.Units}
	if o.Title != nil {
		in.Title = *o.Title
	}
	if o.ShortLabel != nil {
		in.ShortLabel = nilIfZero(*o.ShortLabel)
	}
	if o.GoalID != nil {
		in.GoalId = nil
		if o.GoalID.Name != "" || o.GoalID.ID != 0 {
			goal, err := r.resolve(*o.GoalID, "goal")
			if err != nil {
				return err
			}
			in.GoalId = &goal
		}
		if value(in.GoalId, 0) != value(old.GoalId, 0) && o.RoadmapItemID == nil {
			in.RoadmapItemId = nil
		}
	}
	if o.RoadmapItemID != nil {
		in.RoadmapItemId = nilIfZero(*o.RoadmapItemID)
	}
	if o.Time != nil {
		in.Time = nilIfZero(*o.Time)
	}
	if o.Duration != nil {
		in.Duration = nilIfZero(*o.Duration)
	}
	if o.Notes != nil {
		in.Notes = o.Notes
	}
	if o.Units != nil {
		in.Units = o.Units
	}
	_, err = w.updateTask(id, in)
	return err
}

func nilIfZero[T comparable](v T) *T {
	var zero T
	if v == zero {
		return nil
	}
	return &v
}

// undoable reports whether ops can be undone: a month lock can't, nor a
// phase that has already started.
func (w work) undoable(ops []Op) bool {
	for _, op := range ops {
		if op.MonthSet != nil || op.PhaseCreate != nil && op.PhaseCreate.Start <= dayKey(w.now) {
			return false
		}
	}
	return true
}

func sortedKeys(set map[string]bool) []string {
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
