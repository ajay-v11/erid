package plans_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"testing"

	"github.com/ajay-v11/erid/server/api"
	"github.com/ajay-v11/erid/server/plans"
)

func decodeOps(t *testing.T, raw string) []plans.Op {
	t.Helper()
	var ops []plans.Op
	if err := json.Unmarshal([]byte(raw), &ops); err != nil {
		t.Fatalf("decode ops: %v", err)
	}
	return ops
}

// view is everything a change might show: the week, its days, goals and
// task detail with move history.
func (h *harness) view(tasks ...int64) string {
	h.t.Helper()
	out := map[string]any{
		"week":  decode[api.PlansWeek](h.t, h.do("GET", "/weeks/2026-W50", "", 200)),
		"next":  decode[api.PlansWeek](h.t, h.do("GET", "/weeks/2026-W51", "", 200)),
		"goals": decode[[]api.PlansGoal](h.t, h.do("GET", "/goals", "", 200)),
		"phase": decode[api.PlansCurrentPhase](h.t, h.do("GET", "/phases/current", "", 200)),
		"today": decode[api.PlansToday](h.t, h.do("GET", "/today", "", 200)),
	}
	for _, id := range tasks {
		out[fmt.Sprint(id)] = decode[api.PlansTask](h.t, h.do("GET", taskPath(id), "", 200))
	}
	raw, err := json.MarshalIndent(out, "", " ")
	if err != nil {
		h.t.Fatal(err)
	}
	return string(raw)
}

func TestOpsJSONRoundTrip(t *testing.T) {
	raw := `[{"op":"goal.create","ref":"g","name":"Guitar","colour":"amber","icon":"music"},
		{"op":"task.create","ref":"t1","day":"2026-12-09","title":"Scales","goal_id":"g"},
		{"op":"task.move","task":"t1","day":"2026-12-10"},
		{"op":"task.done","task":"12"},
		{"op":"week.set","week":"2026-W50","targets":[{"goal_id":"g","title":"Practice","count":3}],
			"placements":[{"task":"t1","day":"2026-12-10","target_index":0}]}]`
	ops := decodeOps(t, raw)
	if ops[1].TaskCreate.GoalID.Name != "g" || ops[3].TaskDone.Task.ID != 12 || ops[2].Kind() != "task.move" {
		t.Fatalf("decoded: %+v", ops)
	}
	again, err := json.Marshal(ops)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(decodeOps(t, string(again)), ops) {
		t.Fatalf("round trip changed ops: %s", again)
	}
	for _, bad := range []string{`[{"op":"task.fly"}]`, `[{"op":"task.move","task":1,"day":"2026-12-10","extra":1}]`, `[{"task":1}]`} {
		var ops []plans.Op
		if json.Unmarshal([]byte(bad), &ops) == nil {
			t.Fatalf("accepted %s", bad)
		}
	}
}

func TestOpsAllOrNothing(t *testing.T) {
	h := newHarness(t, true)
	a := h.task("2026-12-08", "Morning run", "")
	before := h.view(a.Id)
	ops := decodeOps(t, fmt.Sprintf(`[{"op":"task.move","task":%d,"day":"2026-12-09"},
		{"op":"task.create","day":"2026-12-09","title":"Second"},
		{"op":"task.create","day":"2026-02-30","title":"Bad day"}]`, a.Id))
	preview, err := h.svc.Preview(t.Context(), ops)
	if err != nil || preview.OK || preview.Error == nil || preview.Error.Index != 2 {
		t.Fatalf("preview of a bad op: %+v %v", preview, err)
	}
	_, err = h.svc.Apply(t.Context(), ops, plans.Fingerprint{})
	var opErr *plans.OpError
	if !errors.As(err, &opErr) || opErr.Index != 2 || opErr.Op != "task.create" {
		t.Fatalf("apply: %v", err)
	}
	if after := h.view(a.Id); after != before {
		t.Fatalf("a refused apply changed rows:\n%s\n%s", before, after)
	}
	_, err = h.svc.Apply(t.Context(), decodeOps(t, `[{"op":"task.done","task":999}]`), plans.Fingerprint{})
	if !errors.As(err, &opErr) || !opErr.NotFound {
		t.Fatalf("unknown task: %v", err)
	}
	_, err = h.svc.Apply(t.Context(), decodeOps(t, `[{"op":"task.move","task":"nope","day":"2026-12-09"}]`), plans.Fingerprint{})
	if !errors.As(err, &opErr) {
		t.Fatalf("unknown ref: %v", err)
	}
}

func TestOpsPreviewApplyUndo(t *testing.T) {
	h := newHarness(t, true)
	dsa := h.goal("DSA")
	a := h.task("2026-12-08", "Graphs", fmt.Sprintf(`,"goal_id":%d,"units":2`, dsa.Id))
	b := h.task("2026-12-08", "Read", "")
	c := h.task("2026-12-08", "Stretch", "")
	target := fmt.Sprintf(`{"goal_id":%d,"title":"Problems","count":6}`, dsa.Id)
	h.do("PUT", "/weeks/2026-W50", fmt.Sprintf(`{"targets":[%s],"placements":[{"task_id":%d,"day":"2026-12-09","target_index":0}]}`,
		target, a.Id), 200)
	before := h.view(a.Id, b.Id, c.Id)

	ops := decodeOps(t, fmt.Sprintf(`[
		{"op":"goal.create","ref":"g","name":"Guitar","colour":"amber","icon":"music"},
		{"op":"roadmap.replace","goal":"g","lines":[{"title":"Chords","kind":"section"},{"title":"C major","parent":1}]},
		{"op":"task.create","ref":"t1","day":"2026-12-10","title":"Scales","goal_id":"g","units":1},
		{"op":"task.move","task":%[1]d,"day":"2026-12-14"},
		{"op":"task.done","task":%[2]d},
		{"op":"task.update","task":%[3]d,"title":"Long stretch","time":"07:00"},
		{"op":"day.reorder","day":"2026-12-08","tasks":[%[3]d,%[2]d]},
		{"op":"week.set","week":"2026-W50","targets":[%[4]s,{"goal_id":"g","title":"Practice","count":2}],
			"placements":[{"task":"t1","day":"2026-12-11","target_index":1}]}
	]`, a.Id, b.Id, c.Id, target))
	preview, err := h.svc.Preview(t.Context(), ops)
	if err != nil || !preview.OK || !preview.Undoable {
		t.Fatalf("preview: %+v %v", preview, err)
	}
	if len(preview.Tasks) != 4 || preview.Tasks[3].Before != nil || preview.Tasks[3].After.Day != "2026-12-11" {
		t.Fatalf("preview tasks: %+v", preview.Tasks)
	}
	var week *plans.PeriodChange
	for i, p := range preview.Periods {
		if p.Kind == "week" && p.Period == "2026-W50" {
			week = &preview.Periods[i]
		}
	}
	if week == nil || len(week.BeforeTargets) != 1 || len(week.AfterTargets) != 2 {
		t.Fatalf("preview periods: %+v", preview.Periods)
	}
	if after := h.view(a.Id, b.Id, c.Id); after != before {
		t.Fatalf("preview left rows:\n%s", after)
	}

	res, err := h.svc.Apply(t.Context(), ops, preview.Base)
	if err != nil || !res.Undoable || res.Refs["t1"] == 0 || res.Refs["g"] == 0 {
		t.Fatalf("apply: %+v %v", res, err)
	}
	applied := decode[api.PlansWeek](t, h.do("GET", "/weeks/2026-W50", "", 200))
	if len(applied.Targets) != 2 || len(applied.Placements) != 1 || applied.Placements[0].TaskId != res.Refs["t1"] ||
		applied.Days[1].Tasks[0].Id != c.Id || applied.Days[1].Tasks[1].DoneAt == nil {
		t.Fatalf("applied week: %+v", applied)
	}
	moved := decode[api.PlansTask](t, h.do("GET", taskPath(a.Id), "", 200))
	if moved.Day != "2026-12-14" || len(*moved.Moves) != 2 {
		t.Fatalf("moved task: %+v", moved)
	}

	// The undo survives a JSON round trip, as the agent stores it.
	raw, err := json.Marshal(res)
	if err != nil {
		t.Fatal(err)
	}
	var stored plans.Result
	if err := json.Unmarshal(raw, &stored); err != nil {
		t.Fatal(err)
	}
	if err := h.svc.Undo(t.Context(), stored.Undo, stored.After); err != nil {
		t.Fatalf("undo: %v", err)
	}
	if after := h.view(a.Id, b.Id, c.Id); after != before {
		t.Fatalf("undo did not restore:\n%s\n---\n%s", before, after)
	}
	h.do("GET", taskPath(res.Refs["t1"]), "", 404)
	h.do("GET", goalPath(res.Refs["g"]), "", 404)
	if err := h.svc.Undo(t.Context(), stored.Undo, stored.After); !errors.Is(err, plans.ErrStale) {
		t.Fatalf("second undo: %v", err)
	}
}

func TestOpsStale(t *testing.T) {
	h := newHarness(t, true)
	a := h.task("2026-12-08", "Run", "")
	b := h.task("2026-12-08", "Read", "")
	ops := decodeOps(t, fmt.Sprintf(`[{"op":"task.move","task":%d,"day":"2026-12-09"}]`, a.Id))
	preview, err := h.svc.Preview(t.Context(), ops)
	if err != nil || !preview.OK {
		t.Fatalf("preview: %+v %v", preview, err)
	}
	h.do("PUT", taskPath(a.Id)+"/done", `{"done":true}`, 200)
	if _, err := h.svc.Apply(t.Context(), ops, preview.Base); !errors.Is(err, plans.ErrStale) {
		t.Fatalf("apply after a change: %v", err)
	}

	reorder := decodeOps(t, fmt.Sprintf(`[{"op":"day.reorder","day":"2026-12-08","tasks":[%d,%d]}]`, b.Id, a.Id))
	preview, err = h.svc.Preview(t.Context(), reorder)
	if err != nil || !preview.OK {
		t.Fatalf("preview reorder: %+v %v", preview, err)
	}
	h.task("2026-12-08", "Added meanwhile", "")
	if _, err := h.svc.Apply(t.Context(), reorder, preview.Base); !errors.Is(err, plans.ErrStale) {
		t.Fatalf("reorder after a new task: %v", err)
	}

	// Undo refuses once the owner has changed what the apply touched.
	res, err := h.svc.Apply(t.Context(), decodeOps(t, fmt.Sprintf(`[{"op":"task.skip","task":%d}]`, b.Id)), plans.Fingerprint{})
	if err != nil || !res.Undoable {
		t.Fatalf("apply skip: %+v %v", res, err)
	}
	h.do("PUT", taskPath(b.Id)+"/skip", `{"skipped":false}`, 200)
	if err := h.svc.Undo(t.Context(), res.Undo, res.After); !errors.Is(err, plans.ErrStale) {
		t.Fatalf("undo after a change: %v", err)
	}
	if _, err := h.svc.Apply(t.Context(), res.Undo, plans.Fingerprint{}); err == nil {
		t.Fatal("apply accepted a restore op")
	}
}

func TestOpsNotUndoable(t *testing.T) {
	h := newHarness(t, true)
	g := h.goal("DSA")
	target := fmt.Sprintf(`{"goal_id":%d,"title":"Problems","count":20}`, g.Id)
	month := decodeOps(t, `[{"op":"month.set","month":"2026-12","targets":[`+target+`]}]`)
	preview, err := h.svc.Preview(t.Context(), month)
	if err != nil || !preview.OK || preview.Undoable {
		t.Fatalf("month preview: %+v %v", preview, err)
	}
	res, err := h.svc.Apply(t.Context(), month, preview.Base)
	if err != nil || res.Undoable || res.Undo != nil {
		t.Fatalf("month apply: %+v %v", res, err)
	}
	if got := decode[api.PlansMonth](t, h.do("GET", "/months/2026-12", "", 200)); got.SetAt == nil {
		t.Fatalf("month not set: %+v", got)
	}

	started := decodeOps(t, `[{"op":"phase.create","name":"Now","start":"2026-12-08","weeks":4}]`)
	preview, err = h.svc.Preview(t.Context(), started)
	if err != nil || !preview.OK || preview.Undoable {
		t.Fatalf("started phase preview: %+v %v", preview, err)
	}
	future := decodeOps(t, `[{"op":"phase.create","name":"Later","start":"2026-12-14","weeks":4,"targets":[`+target+`]}]`)
	before := h.view()
	res, err = h.svc.Apply(t.Context(), future, plans.Fingerprint{})
	if err != nil || !res.Undoable {
		t.Fatalf("future phase: %+v %v", res, err)
	}
	if cur := decode[api.PlansCurrentPhase](t, h.do("GET", "/phases/current", "", 200)); cur.Phase == nil || cur.Phase.Name != "Later" {
		t.Fatalf("phase not created: %+v", cur)
	}
	if err := h.svc.Undo(t.Context(), res.Undo, res.After); err != nil {
		t.Fatal(err)
	}
	if after := h.view(); after != before {
		t.Fatalf("phase undo:\n%s\n%s", before, after)
	}
}

func TestTypedReads(t *testing.T) {
	h := newHarness(t, true)
	g := h.goal("DSA")
	task := h.task("2026-12-08", "Graphs", fmt.Sprintf(`,"goal_id":%d`, g.Id))
	ctx := t.Context()
	today, err := h.svc.Today(ctx)
	if err != nil || today.Day.Day != "2026-12-08" || len(today.Day.Tasks) != 1 {
		t.Fatalf("Today: %+v %v", today, err)
	}
	if day, err := h.svc.Day(ctx, "2026-12-08"); err != nil || day.Tasks[0].Id != task.Id {
		t.Fatalf("Day: %+v %v", day, err)
	}
	if _, err := h.svc.Day(ctx, "2026-02-30"); err == nil {
		t.Fatal("Day accepted a bad date")
	}
	if week, err := h.svc.Week(ctx, "2026-W50"); err != nil || len(week.Days) != 7 {
		t.Fatalf("Week: %+v %v", week, err)
	}
	if month, err := h.svc.Month(ctx, "2026-12"); err != nil || month.Month != "2026-12" {
		t.Fatalf("Month: %+v %v", month, err)
	}
	if p, err := h.svc.CurrentPhase(ctx); err != nil || p != nil {
		t.Fatalf("CurrentPhase: %+v %v", p, err)
	}
	if goals, err := h.svc.Goals(ctx); err != nil || len(goals) != 1 {
		t.Fatalf("Goals: %+v %v", goals, err)
	}
	if goal, err := h.svc.Goal(ctx, g.Id); err != nil || goal.Name != "DSA" {
		t.Fatalf("Goal: %+v %v", goal, err)
	}
	if act, err := h.svc.GoalActivity(ctx, g.Id, "2026-12-01", "2026-12-08"); err != nil || len(act.Tasks) != 1 {
		t.Fatalf("GoalActivity: %+v %v", act, err)
	}
	if hist, err := h.svc.History(ctx, "2026-12-08", "2026-12-08"); err != nil || len(hist) != 3 {
		t.Fatalf("History: %+v %v", hist, err)
	}
	if got, err := h.svc.Task(ctx, task.Id); err != nil || got.Moves == nil {
		t.Fatalf("Task: %+v %v", got, err)
	}
	if _, err := h.svc.Ritual(ctx, "evening", "2026-12-08"); err == nil {
		t.Fatal("Ritual found a missing ritual")
	}
}
