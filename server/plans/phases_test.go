package plans_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/ajay-v11/erid/server/api"
)

// A phase may start on a chosen day, including a future one. Until then it
// reads as day 0, credits no work and cannot close; from its first day it
// counts as usual.
func TestFuturePhaseStart(t *testing.T) {
	h := newHarness(t, true)
	life := h.goal("Life")
	in := fmt.Sprintf(`{"name":"Winter","start":"2026-12-14","weeks":2,"targets":[{"goal_id":%d,"title":"Reading","count":2}]}`, life.Id)
	p := decode[api.PlansPhase](t, h.do("POST", "/phases", in, 201))
	if p.Start != "2026-12-14" || p.End != "2026-12-27" || p.Day != 0 || p.TotalDays != 14 {
		t.Fatalf("future phase: %+v", p)
	}
	// Work before the start does not count towards it.
	before := h.task("2026-12-08", "Read", fmt.Sprintf(`,"goal_id":%d`, life.Id))
	h.do("PUT", taskPath(before.Id)+"/done", `{"done":true}`, 200)
	today := decode[api.PlansToday](t, h.do("GET", "/today", "", 200))
	if today.Phase == nil || today.Phase.Id != p.Id || today.Phase.Day != 0 ||
		today.Phase.Score != (api.PlansScore{Committed: 2, Achieved: 0, Percent: 0}) {
		t.Fatalf("today before the phase starts: %+v", today.Phase)
	}
	h.do("PUT", fmt.Sprintf("/phases/%d/close", p.Id), `{}`, 409)
	// A second phase cannot be set while this one is waiting.
	h.do("POST", "/phases", `{"name":"Other","start":"2027-01-04","weeks":1}`, 409)

	h.now = time.Date(2026, 12, 13, 18, 30, 0, 0, time.UTC) // 14 Dec, midnight IST
	first := h.task("2026-12-14", "Read", fmt.Sprintf(`,"goal_id":%d`, life.Id))
	h.do("PUT", taskPath(first.Id)+"/done", `{"done":true}`, 200)
	started := decode[api.PlansPhase](t, h.do("GET", fmt.Sprintf("/phases/%d", p.Id), "", 200))
	if started.Day != 1 || started.Score != (api.PlansScore{Committed: 2, Achieved: 1, Percent: 50}) {
		t.Fatalf("phase on its first day: %+v", started)
	}
}

// A phase that has not started can change and be cancelled; from its first
// owner-local day it is fixed.
func TestWaitingPhaseChangeAndCancel(t *testing.T) {
	h := newHarness(t, true)
	life := h.goal("Life")
	p := decode[api.PlansPhase](t, h.do("POST", "/phases", `{"name":"Winter","start":"2026-12-14","weeks":2}`, 201))
	path := fmt.Sprintf("/phases/%d", p.Id)

	in := fmt.Sprintf(`{"name":" Deep Winter ","start":"2026-12-21","weeks":4,"targets":[{"goal_id":%d,"title":"Reading","count":4}]}`, life.Id)
	changed := decode[api.PlansPhase](t, h.do("PUT", path, in, 200))
	if changed.Id != p.Id || changed.Name != "Deep Winter" || changed.Start != "2026-12-21" || changed.End != "2027-01-17" ||
		changed.Weeks != 4 || changed.TotalDays != 28 || len(changed.Targets) != 1 || changed.Day != 0 {
		t.Fatalf("changed phase: %+v", changed)
	}
	// The same validation as create.
	h.do("PUT", path, `{"name":"","start":"2026-12-21","weeks":4}`, 400)
	h.do("PUT", path, `{"name":"X","start":"2026-12-21","weeks":53}`, 400)
	h.do("PUT", "/phases/999", `{"name":"X","start":"2026-12-21","weeks":1}`, 404)
	// A change may move the start to today; the phase then starts and is fixed.
	h.do("PUT", path, `{"name":"Now","start":"2026-12-08","weeks":1}`, 200)
	h.do("PUT", path, `{"name":"Later","start":"2026-12-21","weeks":1}`, 409)
	h.do("DELETE", path, `{}`, 409)

	// A waiting phase can be cancelled, and a new one set in its place.
	h.do("POST", "/phases", `{"name":"Spring","start":"2026-12-21","weeks":1}`, 409)
	h.now = time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC) // the 1-week phase has ended
	h.do("PUT", path+"/close", `{}`, 200)
	spring := decode[api.PlansPhase](t, h.do("POST", "/phases", `{"name":"Spring","start":"2026-12-21","weeks":1}`, 201))
	springPath := fmt.Sprintf("/phases/%d", spring.Id)
	// A closed phase stays fixed.
	h.do("PUT", path, `{"name":"Again","start":"2026-12-29","weeks":1}`, 409)
	h.do("DELETE", path, `{}`, 409)
	// A change cannot overlap a closed phase.
	h.do("PUT", springPath, `{"name":"Spring","start":"2026-12-05","weeks":1}`, 409)
	h.do("DELETE", springPath, `{}`, 204)
	h.do("GET", springPath, "", 404)
	if cur := decode[api.PlansCurrentPhase](t, h.do("GET", "/phases/current", "", 200)); cur.Phase != nil {
		t.Fatalf("cancelled phase still current: %+v", cur.Phase)
	}
	h.do("POST", "/phases", `{"name":"Summer","start":"2026-12-28","weeks":2}`, 201)

	// Owner-local: at 23:00 IST the day before, it still waits; at 00:00 IST it is fixed.
	summer := decode[api.PlansCurrentPhase](t, h.do("GET", "/phases/current", "", 200)).Phase
	summerPath := fmt.Sprintf("/phases/%d", summer.Id)
	h.now = time.Date(2026, 12, 27, 17, 30, 0, 0, time.UTC)
	h.do("PUT", summerPath, `{"name":"Summer","start":"2026-12-28","weeks":3}`, 200)
	h.now = time.Date(2026, 12, 27, 18, 30, 0, 0, time.UTC)
	h.do("PUT", summerPath, `{"name":"Summer","start":"2026-12-28","weeks":2}`, 409)
	h.do("DELETE", summerPath, `{}`, 409)
}
