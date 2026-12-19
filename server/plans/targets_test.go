package plans_test

import (
	"fmt"
	"testing"

	"github.com/ajay-v11/erid/server/api"
)

// The month set screen commits to whole sections. A section target filtered
// by the section's own kind must not be met by the first topic inside it.
func TestSectionTargetCountsTheSectionOnly(t *testing.T) {
	h := newHarness(t, true)
	dsa := h.goal("DSA")
	g := decode[api.PlansGoal](t, h.do("PUT", goalPath(dsa.Id)+"/roadmap",
		`{"text":"Graphs\nBFS\nDFS","kinds":["section","topic","topic"],"parents":[0,1,1]}`, 200))
	section, bfs, dfs := g.Roadmap[0].Id, g.Roadmap[1].Id, g.Roadmap[2].Id
	h.do("PUT", "/months/2026-12", fmt.Sprintf(`{"targets":[{"goal_id":%d,"title":"Graphs","roadmap_item_id":%d,
		"count":1,"metric":"roadmap_items","item_kind":"section"}]}`, dsa.Id, section), 200)
	score := func() api.PlansScore {
		return decode[api.PlansMonth](t, h.do("GET", "/months/2026-12", "", 200)).Targets[0].Score
	}
	h.do("PUT", fmt.Sprintf("/roadmap-items/%d/done", bfs), `{"done":true}`, 200)
	h.do("PUT", fmt.Sprintf("/roadmap-items/%d/done", dfs), `{"done":true}`, 200)
	if s := score(); s.Achieved != 0 || s.Percent != 0 {
		t.Fatalf("topics alone met the section target: %+v", s)
	}
	h.do("PUT", fmt.Sprintf("/roadmap-items/%d/done", section), `{"done":true}`, 200)
	if s := score(); s != (api.PlansScore{Committed: 1, Achieved: 1, Percent: 100}) {
		t.Fatalf("finished section: %+v", s)
	}
}
