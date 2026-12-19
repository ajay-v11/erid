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
