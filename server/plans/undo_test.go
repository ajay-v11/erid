package plans_test

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/ajay-v11/erid/server/api"
	"github.com/ajay-v11/erid/server/plans"
)

func mustApply(t *testing.T, h *harness, raw string) plans.Result {
	t.Helper()
	res, err := h.svc.Apply(t.Context(), decodeOps(t, raw), plans.Fingerprint{})
	if err != nil || !res.Undoable {
		t.Fatalf("apply %s: %+v %v", raw, res, err)
	}
	return res
}

func wantStale(t *testing.T, err error, what string) {
	t.Helper()
	if !errors.Is(err, plans.ErrStale) {
		t.Fatalf("%s: got %v, want ErrStale", what, err)
	}
}

// Undo of a move out of a week doesn't put the task back on a target the
// owner has since replaced, nor hit a foreign key on a removed one.
func TestUndoMoveAfterWeekRewritten(t *testing.T) {
	h := newHarness(t, true)
	g := h.goal("DSA")
	g2 := h.goal("Gym")
	a := h.task("2026-12-08", "A", fmt.Sprintf(`,"goal_id":%d`, g.Id))
	h.do("PUT", "/weeks/2026-W50", fmt.Sprintf(`{"targets":[{"goal_id":%d,"title":"P","count":3}],
		"placements":[{"task_id":%d,"day":"2026-12-08","target_index":0}]}`, g.Id, a.Id), 200)
	res := mustApply(t, h, fmt.Sprintf(`[{"op":"task.move","task":%d,"day":"2026-12-15"}]`, a.Id))
	h.do("PUT", "/weeks/2026-W50", fmt.Sprintf(`{"targets":[{"goal_id":%d,"title":"Lift","count":2}],"placements":[]}`, g2.Id), 200)
	before := h.view(a.Id)
	wantStale(t, h.svc.Undo(t.Context(), res.Undo, res.After), "undo after the week's target changed goal")
	if after := h.view(a.Id); after != before {
		t.Fatalf("a refused undo changed rows:\n%s\n---\n%s", before, after)
	}

	// The week shrinks so the old target position is gone.
	b := h.task("2026-12-09", "B", fmt.Sprintf(`,"goal_id":%d`, g2.Id))
	h.do("PUT", "/weeks/2026-W50", fmt.Sprintf(`{"targets":[{"goal_id":%[1]d,"title":"Lift","count":2},{"goal_id":%[1]d,"title":"Lift2","count":2}],
		"placements":[{"task_id":%[2]d,"day":"2026-12-09","target_index":1}]}`, g2.Id, b.Id), 200)
	res = mustApply(t, h, fmt.Sprintf(`[{"op":"task.move","task":%d,"day":"2026-12-16"}]`, b.Id))
	h.do("PUT", "/weeks/2026-W50", fmt.Sprintf(`{"targets":[{"goal_id":%d,"title":"Lift","count":2}]}`, g2.Id), 200)
	wantStale(t, h.svc.Undo(t.Context(), res.Undo, res.After), "undo after the week shrank")
}

// The same holds when task.update drops a placement by changing the goal.
func TestUndoGoalChangeAfterWeekRewritten(t *testing.T) {
	h := newHarness(t, true)
	g := h.goal("DSA")
	g2 := h.goal("Gym")
	a := h.task("2026-12-08", "A", fmt.Sprintf(`,"goal_id":%d`, g.Id))
	h.do("PUT", "/weeks/2026-W50", fmt.Sprintf(`{"targets":[{"goal_id":%d,"title":"P","count":3}],
		"placements":[{"task_id":%d,"day":"2026-12-08","target_index":0}]}`, g.Id, a.Id), 200)
	before := h.view(a.Id)
	res := mustApply(t, h, fmt.Sprintf(`[{"op":"task.update","task":%d,"goal_id":%d}]`, a.Id, g2.Id))
	if err := h.svc.Undo(t.Context(), res.Undo, res.After); err != nil {
		t.Fatalf("plain undo: %v", err)
	}
	if after := h.view(a.Id); after != before {
		t.Fatalf("undo did not restore the placement:\n%s\n---\n%s", before, after)
	}

	res = mustApply(t, h, fmt.Sprintf(`[{"op":"task.update","task":%d,"goal_id":%d}]`, a.Id, g2.Id))
	h.do("PUT", "/weeks/2026-W50", fmt.Sprintf(`{"targets":[{"goal_id":%d,"title":"Lift","count":2}]}`, g2.Id), 200)
	wantStale(t, h.svc.Undo(t.Context(), res.Undo, res.After), "undo after the week changed")
}

// Undo won't delete a created goal or roadmap item that something now uses,
// and says so with ErrStale rather than a foreign key error.
func TestUndoCreatedGoalInUse(t *testing.T) {
	h := newHarness(t, true)
	create := `[{"op":"goal.create","ref":"g","name":"Guitar","colour":"amber","icon":"music"}]`

	res := mustApply(t, h, create)
	h.do("PUT", "/weeks/2026-W50", fmt.Sprintf(`{"targets":[{"goal_id":%d,"title":"P","count":3}]}`, res.Refs["g"]), 200)
	wantStale(t, h.svc.Undo(t.Context(), res.Undo, res.After), "undo with a week target on the goal")
	h.do("GET", goalPath(res.Refs["g"]), "", 200)
	h.do("GET", "/weeks/2026-W50", "", 200)
	h.do("GET", "/today", "", 200)

	res = mustApply(t, h, create)
	h.do("POST", "/phases", fmt.Sprintf(`{"name":"Later","start":"2026-12-21","weeks":2,
		"targets":[{"goal_id":%d,"title":"P","count":3}]}`, res.Refs["g"]), 201)
	wantStale(t, h.svc.Undo(t.Context(), res.Undo, res.After), "undo with a phase target on the goal")

	res = mustApply(t, h, create)
	h.task("2026-12-08", "Play", fmt.Sprintf(`,"goal_id":%d`, res.Refs["g"]))
	wantStale(t, h.svc.Undo(t.Context(), res.Undo, res.After), "undo with a task on the goal")
	h.do("GET", goalPath(res.Refs["g"]), "", 200)

	g := h.goal("DSA")
	res = mustApply(t, h, fmt.Sprintf(`[{"op":"roadmap.replace","goal":%d,"lines":[{"title":"Graphs"}]}]`, g.Id))
	item := decode[api.PlansGoal](t, h.do("GET", goalPath(g.Id), "", 200)).Roadmap[0].Id
	h.task("2026-12-08", "Practice", fmt.Sprintf(`,"roadmap_item_id":%d`, item))
	wantStale(t, h.svc.Undo(t.Context(), res.Undo, res.After), "undo with a task on the item")
}

// A created phase that has started since the apply can't be undone.
func TestUndoStartedPhase(t *testing.T) {
	h := newHarness(t, true)
	res := mustApply(t, h, `[{"op":"phase.create","name":"Later","start":"2026-12-14","weeks":4}]`)
	h.now = h.now.Add(10 * 24 * time.Hour)
	wantStale(t, h.svc.Undo(t.Context(), res.Undo, res.After), "undo of a started phase")
	if cur := decode[api.PlansCurrentPhase](t, h.do("GET", "/phases/current", "", 200)); cur.Phase == nil || cur.Phase.Name != "Later" {
		t.Fatalf("phase removed: %+v", cur)
	}
}

// Undo checks the rows its own payload names, whatever after.Keys says.
func TestUndoIgnoresCallerKeys(t *testing.T) {
	h := newHarness(t, true)
	a := h.task("2026-12-08", "Run", "")
	// A change that touches no existing rows fingerprints the empty state.
	empty, err := h.svc.Preview(t.Context(), decodeOps(t, `[{"op":"task.create","day":"2026-12-09","title":"X"}]`))
	if err != nil || !empty.OK || len(empty.Base.Keys) != 0 {
		t.Fatalf("preview: %+v %v", empty, err)
	}
	res := mustApply(t, h, fmt.Sprintf(`[{"op":"task.skip","task":%d}]`, a.Id))
	h.do("PUT", taskPath(a.Id)+"/skip", `{"skipped":false}`, 200)
	wantStale(t, h.svc.Undo(t.Context(), res.Undo, empty.Base), "undo with an empty after")
	wantStale(t, h.svc.Undo(t.Context(), res.Undo, plans.Fingerprint{}), "undo with a zero after")

	res = mustApply(t, h, fmt.Sprintf(`[{"op":"task.skip","task":%d}]`, a.Id))
	if err := h.svc.Undo(t.Context(), res.Undo, plans.Fingerprint{Hash: res.After.Hash}); err != nil {
		t.Fatalf("undo without keys: %v", err)
	}
	if got := decode[api.PlansTask](t, h.do("GET", taskPath(a.Id), "", 200)); got.Skipped {
		t.Fatalf("undo left the task skipped: %+v", got)
	}
}
