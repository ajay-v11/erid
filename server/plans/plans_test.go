package plans_test

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"

	"github.com/ajay-v11/erid/server/api"
	"github.com/ajay-v11/erid/server/auth"
	"github.com/ajay-v11/erid/server/core"
	"github.com/ajay-v11/erid/server/plans"
)

const (
	origin = "https://erid.test"
	prefix = "/api/plans"
)

type harness struct {
	t       *testing.T
	now     time.Time
	handler http.Handler
	cookies map[string]*http.Cookie
	svc     *plans.Service
}

func newHarness(t *testing.T, signIn bool) *harness {
	t.Helper()
	tz, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		t.Fatal(err)
	}
	h := &harness{t: t, now: time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC), cookies: map[string]*http.Cookie{}}
	db, err := core.OpenDB(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := core.Migrate(t.Context(), db, auth.Migrations(), plans.Migrations()); err != nil {
		t.Fatal(err)
	}
	a, err := auth.New(db, auth.Options{Origin: origin, Now: func() time.Time { return h.now }})
	if err != nil {
		t.Fatal(err)
	}
	p, err := plans.New(db, plans.Options{Timezone: tz, Now: func() time.Time { return h.now }})
	if err != nil {
		t.Fatal(err)
	}
	h.svc = p
	mux := http.NewServeMux()
	a.Routes(mux)
	p.Routes(mux, a)
	h.handler = auth.CSRF(origin)(mux)
	if signIn {
		device := decode[api.DeviceState](t, h.request("POST", "/api/auth/device", `{}`, origin, 200))
		if err := a.ApproveDevice(t.Context(), device.Id, device.Pairing.Code); err != nil {
			t.Fatal(err)
		}
		code, _, err := a.CreateSetupCode(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		h.request("POST", "/api/auth/setup/redeem", fmt.Sprintf(`{"code":%q}`, code), origin, 200)
		password := fmt.Sprintf("test-pw-%x", rand.Text())
		h.request("POST", "/api/auth/setup/password", fmt.Sprintf(`{"password":%q}`, password), origin, 200)
		totpInfo := decode[api.TotpEnrollment](t, h.request("POST", "/api/auth/setup/totp", `{}`, origin, 200))
		code, err = totp.GenerateCodeCustom(totpInfo.Secret, h.now, totp.ValidateOpts{
			Period: 30, Digits: otp.DigitsSix, Algorithm: otp.AlgorithmSHA1,
		})
		if err != nil {
			t.Fatal(err)
		}
		h.request("POST", "/api/auth/setup/confirm", fmt.Sprintf(`{"code":%q}`, code), origin, 200)
	}
	return h
}

func (h *harness) request(method, path, body, from string, status int) *httptest.ResponseRecorder {
	h.t.Helper()
	req := httptest.NewRequest(method, origin+path, strings.NewReader(body))
	req.Header.Set("Origin", from)
	req.Header.Set("Content-Type", "application/json")
	for _, c := range h.cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	h.handler.ServeHTTP(rec, req)
	for _, c := range rec.Result().Cookies() {
		h.cookies[c.Name] = c
	}
	if rec.Code != status {
		h.t.Fatalf("%s %s: got %d, want %d: %s", method, path, rec.Code, status, rec.Body)
	}
	return rec
}

func (h *harness) do(method, path, body string, status int) *httptest.ResponseRecorder {
	h.t.Helper()
	return h.request(method, prefix+path, body, origin, status)
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var out T
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode %s: %v", rec.Body, err)
	}
	return out
}

func (h *harness) goal(name string) api.PlansGoal {
	h.t.Helper()
	return decode[api.PlansGoal](h.t, h.do("POST", "/goals",
		fmt.Sprintf(`{"name":%q,"colour":"#8577db","icon":"code"}`, name), 201))
}

func (h *harness) task(day, title, fields string) api.PlansTask {
	h.t.Helper()
	return decode[api.PlansTask](h.t, h.do("POST", "/tasks", fmt.Sprintf(`{"day":%q,"title":%q%s}`, day, title, fields), 201))
}

func taskPath(id int64) string { return fmt.Sprintf("/tasks/%d", id) }
func goalPath(id int64) string { return fmt.Sprintf("/goals/%d", id) }

func TestAllRoutesRequireSession(t *testing.T) {
	h := newHarness(t, false)
	for _, route := range [][2]string{
		{"GET", "/today"}, {"GET", "/goals"}, {"POST", "/goals"}, {"GET", "/goals/1"},
		{"PUT", "/goals/1"}, {"DELETE", "/goals/1"}, {"PUT", "/goals/1/roadmap"},
		{"GET", "/goals/1/activity?from=2026-12-08&to=2026-12-09"}, {"PUT", "/roadmap-items/1/done"},
		{"POST", "/tasks"}, {"GET", "/tasks/1"}, {"PUT", "/tasks/1"}, {"DELETE", "/tasks/1"},
		{"PUT", "/tasks/1/done"}, {"PUT", "/tasks/1/skip"}, {"PUT", "/tasks/1/move"},
		{"GET", "/days/2026-12-08"}, {"PUT", "/days/2026-12-08/order"},
		{"GET", "/weeks/2026-W50"}, {"PUT", "/weeks/2026-W50"},
		{"GET", "/months/2026-12"}, {"PUT", "/months/2026-12"},
		{"POST", "/phases"}, {"GET", "/phases/current"}, {"GET", "/phases/1"}, {"PUT", "/phases/1"}, {"DELETE", "/phases/1"}, {"PUT", "/phases/1/close"},
		{"GET", "/rituals/evening/2026-12-08"}, {"POST", "/rituals/evening/2026-12-08"},
		{"GET", "/history"},
	} {
		t.Run(route[0]+" "+route[1], func(t *testing.T) {
			rec := h.request(route[0], prefix+route[1], `{}`, origin, 401)
			if got := decode[api.Error](t, rec); got.Error != api.Unauthorized {
				t.Fatalf("auth: %+v", got)
			}
		})
	}
	if got := decode[api.Error](t, h.request("POST", prefix+"/goals", `{}`, "", 403)); got.Error != api.ForbiddenOrigin {
		t.Fatalf("CSRF: %+v", got)
	}
}

func TestGoalsRoadmapAndActivity(t *testing.T) {
	h := newHarness(t, true)
	g := h.goal("DSA prep")
	path := goalPath(g.Id)
	h.do("PUT", path, `{"name":"DSA","colour":"indigo","icon":"code","order":3}`, 200)
	list := decode[[]api.PlansGoal](t, h.do("GET", "/goals", "", 200))
	if len(list) != 1 || list[0].Order != 3 || list[0].Colour != "indigo" || list[0].Name != "DSA" {
		t.Fatalf("goal list: %+v", list)
	}
	roadmap := decode[api.PlansGoal](t, h.do("PUT", path+"/roadmap",
		`{"text":"Graphs\n BFS \n\n DFS\nStacks","kinds":["section","topic","topic","section"],"parents":[0,1,1,0],
			"notes":["Graph basics","","",""],"units":[0,2,1,0],"weekly_targets":[10,0,0,0]}`, 200))
	graphs, bfs := roadmap.Roadmap[0], roadmap.Roadmap[1]
	donePath := fmt.Sprintf("/roadmap-items/%d/done", bfs.Id)
	done := decode[api.PlansRoadmapItem](t, h.do("PUT", donePath, `{"done":true}`, 200))
	h.now = h.now.Add(10 * time.Second)
	retry := decode[api.PlansRoadmapItem](t, h.do("PUT", donePath, `{"done":true}`, 200))
	if done.DoneAt == nil || !reflect.DeepEqual(done, retry) {
		t.Fatalf("done retries: first=%+v second=%+v", done, retry)
	}
	got := decode[api.PlansGoal](t, h.do("GET", path, "", 200))
	if got.Progress.Committed != 2 || got.Roadmap[0].Progress.Percent != 50 {
		t.Fatalf("roadmap counts: %+v", got)
	}
	reordered := decode[api.PlansGoal](t, h.do("PUT", path+"/roadmap",
		`{"text":"Graphs\nDFS\nBFS\nDynamic programming","kinds":["section","topic","topic","section"],"parents":[0,1,1,0]}`, 200))
	graphAfter, bfsAfter := reordered.Roadmap[0], reordered.Roadmap[2]
	if graphAfter.Id != graphs.Id || graphAfter.Notes == nil || graphAfter.WeeklyTarget == nil ||
		*graphAfter.WeeklyTarget != 10 || bfsAfter.Id != bfs.Id || bfsAfter.DoneAt == nil ||
		bfsAfter.Units == nil || *bfsAfter.Units != 2 {
		t.Fatalf("matching items lost state: %+v", reordered.Roadmap)
	}
	task := h.task("2026-12-08", "Three graph problems", fmt.Sprintf(`,"roadmap_item_id":%d,"units":3`, bfs.Id))
	h.do("PUT", taskPath(task.Id)+"/done", `{"done":true}`, 200)
	activity := decode[api.PlansGoalActivity](t, h.do("GET", path+"/activity?from=2026-12-01&to=2026-12-13", "", 200))
	if len(activity.Tasks) != 1 || len(activity.Weeks) != 2 || activity.Weeks[1].Achieved != 1 || activity.Weeks[1].Units != 3 {
		t.Fatalf("goal activity: %+v", activity)
	}
	h.do("PUT", donePath, `{"done":false}`, 200)
	h.do("PUT", path+"/roadmap", `{"text":"Graphs","kinds":["section"]}`, 200)
	retiredTask := decode[api.PlansTask](t, h.do("GET", taskPath(task.Id), "", 200))
	if retiredTask.RoadmapItemId == nil || *retiredTask.RoadmapItemId != bfs.Id {
		t.Fatalf("removed roadmap item broke task reference: %+v", retiredTask)
	}
	h.do("DELETE", path, `{}`, 204)
	h.do("DELETE", path, `{}`, 204)
	h.do("POST", "/tasks", fmt.Sprintf(`{"day":"2026-12-08","title":"New","goal_id":%d}`, g.Id), 400)
	unarchived := decode[api.PlansGoal](t, h.do("PUT", path, `{"name":"DSA","colour":"indigo","icon":"code","archived":false}`, 200))
	if unarchived.Archived || unarchived.Order != 3 {
		t.Fatalf("unarchive: %+v", unarchived)
	}
}

func TestTaskLifecycleHomeAndDayScore(t *testing.T) {
	h := newHarness(t, true)
	prior := h.task("2026-12-01", "Earlier Tuesday", "")
	a := h.task("2026-12-08", "Morning", `,"time":"07:30"`)
	b := h.task("2026-12-08", "Evening", `,"time":"18:00","duration":45,"notes":"Go easy"`)
	tomorrow := h.task("2026-12-09", "Tomorrow", "")
	h.do("PUT", taskPath(b.Id),
		`{"day":"2026-12-08","title":"Push day","short_label":"Push","time":"19:15","duration":50,"notes":"Bench and dips"}`, 200)
	today := decode[api.PlansToday](t, h.do("GET", "/today", "", 200))
	if today.Timezone != "Asia/Kolkata" || today.UpNext == nil || today.UpNext.Id != b.Id ||
		today.UpNext.Notes != "Bench and dips" || today.UpNext.ShortLabel == nil || *today.UpNext.ShortLabel != "Push" ||
		today.UpNext.Duration == nil || *today.UpNext.Duration != 50 || today.Tomorrow.Tasks[0].Id != tomorrow.Id {
		t.Fatalf("Home: %+v", today)
	}
	h.do("PUT", taskPath(a.Id)+"/done", `{}`, 400)
	h.do("PUT", taskPath(a.Id)+"/skip", `{"skipped":true}`, 200)
	complete := decode[api.PlansTask](t, h.do("PUT", taskPath(a.Id)+"/done", `{"done":true}`, 200))
	if complete.Skipped || complete.DoneAt == nil {
		t.Fatalf("complete skipped task: %+v", complete)
	}
	day := decode[api.PlansDay](t, h.do("GET", "/days/2026-12-08", "", 200))
	if day.Score != (api.PlansScore{Committed: 2, Achieved: 1, Percent: 50}) || !day.BestWeekdayThisMonth {
		t.Fatalf("day score: %+v", day)
	}
	h.do("PUT", taskPath(a.Id)+"/done", `{"done":false}`, 200)
	h.do("PUT", taskPath(a.Id)+"/skip", `{"skipped":true}`, 200)
	h.do("PUT", taskPath(a.Id)+"/skip", `{"skipped":false}`, 200)
	h.do("PUT", "/days/2026-12-08/order", fmt.Sprintf(`{"ids":[%d,%d]}`, b.Id, b.Id), 409)
	order := decode[api.PlansDay](t, h.do("PUT", "/days/2026-12-08/order", fmt.Sprintf(`{"ids":[%d,%d]}`, b.Id, a.Id), 200))
	if order.Tasks[0].Id != b.Id || order.Tasks[1].Id != a.Id {
		t.Fatalf("reorder: %+v", order.Tasks)
	}
	h.do("PUT", taskPath(a.Id), `{"day":"2026-12-09","title":"Stale edit"}`, 409)
	moved := decode[api.PlansTask](t, h.do("PUT", taskPath(a.Id)+"/move", `{"day":"2026-12-09"}`, 200))
	retry := decode[api.PlansTask](t, h.do("PUT", taskPath(a.Id)+"/move", `{"day":"2026-12-09"}`, 200))
	if moved.Moves == nil || len(*moved.Moves) != 1 || moved.Order != 1 ||
		moved.MovedFromDay == nil || *moved.MovedFromDay != "2026-12-08" || !reflect.DeepEqual(moved, retry) {
		t.Fatalf("move: %+v / %+v", moved, retry)
	}
	h.do("DELETE", taskPath(prior.Id), `{}`, 204)
	h.do("DELETE", taskPath(prior.Id), `{}`, 204)
	h.do("GET", taskPath(prior.Id), "", 404)
}

func TestISTCalendarAndISOWeek53(t *testing.T) {
	h := newHarness(t, true)
	h.now = time.Date(2026, 12, 13, 18, 29, 59, 0, time.UTC)
	for _, tc := range []struct {
		at               time.Time
		day, week, month string
	}{
		{h.now, "2026-12-13", "2026-W50", "2026-12"},
		{h.now.Add(time.Second), "2026-12-14", "2026-W51", "2026-12"},
		{time.Date(2026, 12, 31, 18, 29, 59, 0, time.UTC), "2026-12-31", "2026-W53", "2026-12"},
		{time.Date(2026, 12, 31, 18, 30, 0, 0, time.UTC), "2027-01-01", "2026-W53", "2027-01"},
		{time.Date(2027, 1, 3, 18, 30, 0, 0, time.UTC), "2027-01-04", "2027-W01", "2027-01"},
	} {
		t.Run(tc.day, func(t *testing.T) {
			h.now = tc.at
			out := decode[api.PlansToday](t, h.do("GET", "/today", "", 200))
			if out.Day.Day != tc.day || out.Week.Week != tc.week || out.Month.Month != tc.month {
				t.Fatalf("local period: day %s week %s month %s", out.Day.Day, out.Week.Week, out.Month.Month)
			}
		})
	}
	week := decode[api.PlansWeek](t, h.do("GET", "/weeks/2026-W53", "", 200))
	if week.Start != "2026-12-28" || week.End != "2027-01-03" || len(week.Days) != 7 || week.Days[4].Day != "2027-01-01" {
		t.Fatalf("ISO week 53: %+v", week)
	}
	h.do("GET", "/weeks/2027-W53", "", 400)
	h.do("GET", "/weeks/2026-W00", "", 400)
	h.do("GET", "/days/2026-02-29", "", 400)
	h.do("GET", "/months/2026-13", "", 400)
}

func TestWeekPlacementSpillAndAverage(t *testing.T) {
	h := newHarness(t, true)
	dsa, gym := h.goal("DSA"), h.goal("Fitness")
	a := h.task("2026-12-08", "Three problems", fmt.Sprintf(`,"goal_id":%d,"units":3`, dsa.Id))
	b := h.task("2026-12-09", "Gym", fmt.Sprintf(`,"goal_id":%d`, gym.Id))
	dsaTarget := fmt.Sprintf(`{"goal_id":%d,"title":"Graph problems","count":10}`, dsa.Id)
	gymTarget := fmt.Sprintf(`{"goal_id":%d,"title":"Gym sessions","count":1}`, gym.Id)
	h.do("PUT", "/weeks/2026-W50",
		fmt.Sprintf(`{"targets":[%s],"placements":[{"task_id":%d,"day":"2026-12-11"}]}`, dsaTarget, a.Id), 400)
	input := fmt.Sprintf(`{"targets":[%s,%s],"placements":[{"task_id":%d,"day":"2026-12-11","target_index":0},{"task_id":%d,"day":"2026-12-11","target_index":1}]}`,
		dsaTarget, gymTarget, a.Id, b.Id)
	week := decode[api.PlansWeek](t, h.do("PUT", "/weeks/2026-W50", input, 200))
	if len(week.Placements) != 2 || len(week.Days[4].Tasks) != 2 || week.SetAt == nil {
		t.Fatalf("placements: %+v", week)
	}
	h.do("PUT", taskPath(a.Id)+"/done", `{"done":true}`, 200)
	h.do("PUT", taskPath(b.Id)+"/done", `{"done":true}`, 200)
	week = decode[api.PlansWeek](t, h.do("GET", "/weeks/2026-W50", "", 200))
	if week.Score != (api.PlansScore{Committed: 11, Achieved: 4, Percent: 65}) || week.Targets[0].Score.Achieved != 3 {
		t.Fatalf("weekly score should average 30%% and 100%%: %+v", week)
	}
	reordered := decode[api.PlansWeek](t, h.do("PUT", "/weeks/2026-W50", `{"targets":[`+gymTarget+`,`+dsaTarget+`]}`, 200))
	if reordered.Placements[0].TargetIndex != 1 || reordered.Placements[1].TargetIndex != 0 {
		t.Fatalf("assignments were not remapped: %+v", reordered.Placements)
	}
	bad := fmt.Sprintf(`{"targets":[%s],"placements":[{"task_id":%d,"day":"2026-12-12","target_index":0},{"task_id":%d,"day":"2026-12-12","target_index":0}]}`,
		dsaTarget, a.Id, b.Id)
	h.do("PUT", "/weeks/2026-W50", bad, 400)
	rollback := decode[api.PlansWeek](t, h.do("GET", "/weeks/2026-W50", "", 200))
	if !reflect.DeepEqual(reordered, rollback) {
		t.Fatalf("failed placement changed week: %+v", rollback)
	}
	h.do("PUT", taskPath(a.Id)+"/move", `{"day":"2026-12-13"}`, 200)
	same := decode[api.PlansWeek](t, h.do("GET", "/weeks/2026-W50", "", 200))
	if len(same.Placements) != 2 || same.Placements[1].Day != "2026-12-13" {
		t.Fatalf("move inside week lost placement: %+v", same.Placements)
	}
	h.do("PUT", taskPath(a.Id)+"/move", `{"day":"2026-12-14"}`, 200)
	old := decode[api.PlansWeek](t, h.do("GET", "/weeks/2026-W50", "", 200))
	next := decode[api.PlansWeek](t, h.do("PUT", "/weeks/2026-W51", `{"targets":[`+dsaTarget+`]}`, 200))
	if old.Targets[1].Score.Achieved != 0 || len(old.Placements) != 1 ||
		next.Targets[0].Score.Achieved != 3 || next.Days[0].Tasks[0].Id != a.Id {
		t.Fatalf("spilled task: old %v next %v", old.Targets, next.Targets)
	}
}

func TestFixedTargetsPhaseClosureAndHistory(t *testing.T) {
	h := newHarness(t, true)
	dsa, life := h.goal("DSA"), h.goal("Life")
	roadmap := decode[api.PlansGoal](t, h.do("PUT", goalPath(dsa.Id)+"/roadmap",
		`{"text":"Graphs\nBFS\nDP","kinds":["section","topic","section"],"parents":[0,1,0]}`, 200))
	roadmapTarget := fmt.Sprintf(`{"goal_id":%d,"title":"Sections","count":2,"metric":"roadmap_items","item_kind":"section"}`, dsa.Id)
	lifeTarget := fmt.Sprintf(`{"goal_id":%d,"title":"Reading","count":1}`, life.Id)
	targets := fmt.Sprintf("[%s,%s]", roadmapTarget, lifeTarget)
	in := `{"targets":` + targets + `}`
	month := decode[api.PlansMonth](t, h.do("PUT", "/months/2026-12", in, 200))
	h.now = h.now.Add(time.Minute)
	retry := decode[api.PlansMonth](t, h.do("PUT", "/months/2026-12", in, 200))
	if !reflect.DeepEqual(month, retry) || month.SetAt == nil {
		t.Fatalf("month retry: %+v / %+v", month, retry)
	}
	h.do("PUT", "/months/2026-12", `{"targets":[]}`, 409)
	noPhase := decode[api.PlansCurrentPhase](t, h.do("GET", "/phases/current", "", 200))
	if noPhase.Phase != nil {
		t.Fatalf("new account has a phase: %+v", noPhase)
	}
	phaseInput := `{"name":"DSA Sprint","start":"2026-11-03","weeks":12,"targets":` + targets + `}`
	p := decode[api.PlansPhase](t, h.do("POST", "/phases", phaseInput, 201))
	phasePath := fmt.Sprintf("/phases/%d", p.Id)
	current := decode[api.PlansCurrentPhase](t, h.do("GET", "/phases/current", "", 200))
	if p.Day != 36 || p.TotalDays != 84 || p.End != "2027-01-25" || current.Phase == nil || current.Phase.Id != p.Id {
		t.Fatalf("current phase: %+v / %+v", p, current)
	}
	repeated := decode[api.PlansPhase](t, h.do("POST", "/phases", phaseInput, 201))
	if repeated.Id != p.Id {
		t.Fatalf("idempotent phase create made a duplicate: %+v", repeated)
	}
	h.do("POST", "/phases", `{"name":"Different","start":"2026-11-03","weeks":20}`, 409)
	h.do("PUT", phasePath+"/close", `{"note":"Too early"}`, 409)
	for _, i := range roadmap.Roadmap[:2] {
		h.do("PUT", fmt.Sprintf("/roadmap-items/%d/done", i.Id), `{"done":true}`, 200)
	}
	book := h.task("2026-12-08", "Book", fmt.Sprintf(`,"goal_id":%d`, life.Id))
	h.do("PUT", taskPath(book.Id)+"/done", `{"done":true}`, 200)
	scored := decode[api.PlansMonth](t, h.do("GET", "/months/2026-12", "", 200))
	if scored.Score != (api.PlansScore{Committed: 3, Achieved: 2, Percent: 75}) || scored.Targets[0].Score.Achieved != 1 {
		t.Fatalf("month should average 50%% and 100%% and credit only sections: %+v", scored)
	}
	history := decode[[]api.PlansHistoryScore](t, h.do("GET", "/history?from=2026-12-08&to=2026-12-08", "", 200))
	if len(history) != 4 || history[0].Score.Percent != 100 || history[1].Start != "2026-12-07" ||
		history[2].Score.Percent != 75 || history[3].Score.Percent != 75 {
		t.Fatalf("history: %+v", history)
	}
	h.now = time.Date(2027, 1, 24, 18, 30, 0, 0, time.UTC) // last day starts in IST
	closed := decode[api.PlansPhase](t, h.do("PUT", phasePath+"/close", `{"note":"A good season."}`, 200))
	if closed.ClosedAt == nil || closed.EndNote == nil || *closed.EndNote != "A good season." || closed.Day != 84 {
		t.Fatalf("closed phase: %+v", closed)
	}
	h.do("PUT", phasePath+"/close", `{"note":"A good season."}`, 200)
	h.do("PUT", phasePath+"/close", `{"note":"Changed"}`, 409)
	h.do("POST", "/phases", `{"name":"Overlapping","start":"2027-01-25","weeks":1}`, 409)
	h.do("POST", "/phases", `{"name":"Next season","start":"2027-01-26","weeks":1}`, 201)
	past := decode[api.PlansPhase](t, h.do("GET", phasePath, "", 200))
	if past.Score.Percent != 75 || past.End != p.End {
		t.Fatalf("closed phase changed: %+v", past)
	}
}

func TestRitualsAndValidation(t *testing.T) {
	h := newHarness(t, true)
	p := decode[api.PlansPhase](t, h.do("POST", "/phases", `{"name":"Season","start":"2026-12-02","weeks":1}`, 201))
	for _, path := range []string{"evening/2026-12-08", "week-checkin/2026-W50", "week-review/2026-W50",
		"month-review/2026-12", fmt.Sprintf("phase-end/%d", p.Id)} {
		t.Run(path, func(t *testing.T) {
			path = "/rituals/" + path
			h.do("GET", path, "", 404)
			draft := decode[api.PlansRitual](t, h.do("POST", path, `{"answers":{},"completed":false}`, 200))
			if draft.CompletedAt != nil {
				t.Fatalf("draft completed: %+v", draft)
			}
			payload := `{"answers":{"reflection":["Went well",{"count":9876543210123456789}]},"choice":"spill","note":"Keep it light"}`
			h.now = h.now.Add(time.Second)
			saved := h.do("POST", path, payload, 200)
			if !strings.Contains(saved.Body.String(), "9876543210123456789") {
				t.Fatalf("ritual answer lost precision: %s", saved.Body)
			}
			first := decode[api.PlansRitual](t, saved)
			h.now = h.now.Add(time.Second)
			h.do("POST", path, payload, 200)
			read := decode[api.PlansRitual](t, h.do("GET", path, "", 200))
			if first.CompletedAt == nil || first.Choice == nil || *first.Choice != "spill" || !reflect.DeepEqual(first, read) {
				t.Fatalf("saved ritual: %+v / %+v", first, read)
			}
		})
	}
	month := decode[api.PlansMonth](t, h.do("GET", "/months/2026-12", "", 200))
	today := decode[api.PlansToday](t, h.do("GET", "/today", "", 200))
	if month.Review == nil || today.Evening == nil {
		t.Fatalf("composite ritual data missing: %+v / %+v", month.Review, today.Evening)
	}
	for _, tc := range []struct{ method, path, body string }{
		{"POST", "/tasks", `{"title":"Invalid date","day":"2026-02-30"}`},
		{"POST", "/tasks", `{"title":"Invalid time","day":"2026-12-08","time":"24:00"}`},
		{"POST", "/tasks", `{"title":"Invalid duration","day":"2026-12-08","duration":0}`},
		{"POST", "/goals", `{"name":"Bad"}`},
		{"POST", "/goals", `{}` + `{}`},
		{"PUT", "/months/2026-12", `{"targets":null}`},
		{"POST", "/rituals/week-checkin/2027-W53", `{"answers":{}}`},
		{"POST", "/rituals/evening/2026-12-08", `{"answers":[]}`},
		{"GET", "/rituals/nope/2026-12-08", ""},
		{"GET", "/tasks/0", ""},
		{"GET", "/history?from=2025-01-01&to=2026-12-08", ""},
	} {
		if got := decode[api.Error](t, h.do(tc.method, tc.path, tc.body, 400)); got.Error != api.BadRequest {
			t.Fatalf("validation: %+v", got)
		}
	}
	h.do("POST", "/rituals/phase-end/99999", `{"answers":{}}`, 404)
	h.do("POST", "/goals", `{"name":"`+strings.Repeat("a", 65536)+`"}`, 413)
}
