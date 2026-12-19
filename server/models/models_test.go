package models_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ajay-v11/erid/server/api"
	"github.com/ajay-v11/erid/server/core"
	"github.com/ajay-v11/erid/server/models"
	"github.com/ajay-v11/erid/server/models/llm"
)

// ---- a fake OpenAI-compatible provider ----

type fakeProvider struct {
	*httptest.Server
	mu     sync.Mutex
	auths  []string
	bodies []map[string]any
}

// newFakeProvider answers by model name:
//
//	ok      streams "hi there" and usage
//	tools   streams one tool call
//	fail    500 before anything
//	partial streams text, then an error
func newFakeProvider(t *testing.T) *fakeProvider {
	f := &fakeProvider{}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.auths = append(f.auths, r.Header.Get("Authorization"))
		f.mu.Unlock()
		if r.URL.Path == "/v1/models" {
			fmt.Fprint(w, `{"data":[{"id":"ok"},{"id":"tools"}]}`)
			return
		}
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		f.mu.Lock()
		f.bodies = append(f.bodies, body)
		f.mu.Unlock()
		switch body["model"] {
		case "ok":
			fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"hi \"}}]}\n\n")
			fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"there\"}}]}\n\n")
			fmt.Fprint(w, "data: {\"choices\":[],\"usage\":{\"prompt_tokens\":1000,\"completion_tokens\":200,\"prompt_tokens_details\":{\"cached_tokens\":400}}}\n\n")
			fmt.Fprint(w, "data: [DONE]\n\n")
		case "tools":
			fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"tool_calls\":[{\"index\":0,\"id\":\"c1\",\"type\":\"function\",\"function\":{\"name\":\"add_task\",\"arguments\":\"{}\"}}]}}]}\n\n")
			fmt.Fprint(w, "data: [DONE]\n\n")
		case "partial":
			fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"half\"}}]}\n\n")
			fmt.Fprint(w, "data: {\"error\":{\"message\":\"overloaded\"}}\n\n")
		default:
			http.Error(w, `{"error":"boom"}`, http.StatusInternalServerError)
		}
	}))
	t.Cleanup(f.Close)
	return f
}

func (f *fakeProvider) lastBody() map[string]any {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.bodies[len(f.bodies)-1]
}

// ---- harness ----

type harness struct {
	t       *testing.T
	db      *sql.DB
	svc     *models.Service
	handler http.Handler
	logs    *bytes.Buffer
	now     time.Time
	key     string // a fake API key, made up per run
}

type passSessions struct{}

func (passSessions) RequireSession(h http.Handler) http.Handler { return h }

var india, _ = time.LoadLocation("Asia/Kolkata")

func newHarness(t *testing.T) *harness {
	t.Helper()
	h := &harness{
		t: t, logs: &bytes.Buffer{},
		now: time.Date(2026, 12, 19, 6, 30, 0, 0, time.UTC), // 12:00 in India
		key: "test-" + rand.Text(),
	}
	var err error
	h.db, err = core.OpenDB(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { h.db.Close() })
	if err := core.Migrate(context.Background(), h.db, models.Migrations()); err != nil {
		t.Fatal(err)
	}
	h.svc = h.service(newBox(t))
	mux := http.NewServeMux()
	h.svc.Routes(mux, passSessions{})
	h.handler = mux
	return h
}

func (h *harness) service(box *core.Box) *models.Service {
	log := slog.New(slog.NewTextHandler(h.logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	s, err := models.New(h.db, models.Options{Box: box, Timezone: india, Now: func() time.Time { return h.now }, Log: log})
	if err != nil {
		h.t.Fatal(err)
	}
	return s
}

func newBox(t *testing.T) *core.Box {
	key := make([]byte, 32)
	rand.Read(key)
	b, err := core.NewBox(key)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func (h *harness) do(method, path, body string, status int) []byte {
	h.t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.handler.ServeHTTP(rec, req)
	if rec.Code != status {
		h.t.Fatalf("%s %s: got %d %s, want %d", method, path, rec.Code, rec.Body, status)
	}
	return rec.Body.Bytes()
}

func decode[T any](t *testing.T, b []byte) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatalf("decode %s: %v", b, err)
	}
	return v
}

func (h *harness) provider(f *fakeProvider, name string) api.ModelProvider {
	h.t.Helper()
	body := fmt.Sprintf(`{"name":%q,"base_url":%q,"api_key":%q}`, name, f.URL+"/v1/", h.key)
	return decode[api.ModelProvider](h.t, h.do("POST", "/api/models/providers", body, 201))
}

func (h *harness) model(providerID int64, model, extra string) api.CatalogueModel {
	h.t.Helper()
	body := fmt.Sprintf(`{"provider_id":%d,"model":%q%s}`, providerID, model, extra)
	return decode[api.CatalogueModel](h.t, h.do("POST", "/api/models/catalogue", body, 201))
}

type streamResult struct {
	text     string
	calls    []llm.ToolCall
	err      error
	fallback bool
}

func collect(ch <-chan models.Event) streamResult {
	var r streamResult
	for ev := range ch {
		r.text += ev.Delta
		if len(ev.ToolCalls) > 0 {
			r.calls = ev.ToolCalls
		}
		if ev.Err != nil {
			r.err = ev.Err
		}
		if ev.Fallback {
			r.fallback = true
		}
	}
	return r
}

type usageRow struct {
	profile, model, source string
	chat, errText          sql.NullString
	in, out, cached        int
	cost                   float64 // rupees; -1 when unconverted
	amount                 float64
	currency               string
}

func (h *harness) usage() []usageRow {
	h.t.Helper()
	rows, err := h.db.Query(`SELECT profile, model, cost_source, chat_id, error, tokens_in, tokens_out, tokens_cached,
		coalesce(cost_inr, -1), cost_amount, cost_currency FROM usage ORDER BY id`)
	if err != nil {
		h.t.Fatal(err)
	}
	defer rows.Close()
	var out []usageRow
	for rows.Next() {
		var u usageRow
		if err := rows.Scan(&u.profile, &u.model, &u.source, &u.chat, &u.errText, &u.in, &u.out, &u.cached, &u.cost, &u.amount, &u.currency); err != nil {
			h.t.Fatal(err)
		}
		out = append(out, u)
	}
	return out
}

// ---- tests ----

func TestAPIKeyIsSealedAndNeverReturnedOrLogged(t *testing.T) {
	h := newHarness(t)
	f := newFakeProvider(t)
	var seen [][]byte
	created := h.do("POST", "/api/models/providers", fmt.Sprintf(`{"name":"xAI","base_url":%q,"api_key":%q}`, f.URL+"/v1", h.key), 201)
	seen = append(seen, created)
	p := decode[api.ModelProvider](t, created)
	if !p.HasKey || p.KeyHint != "••••"+h.key[len(h.key)-4:] {
		t.Fatalf("hint %q", p.KeyHint)
	}
	id := p.Id
	m := h.model(id, "ok", `,"price_input":1,"price_output":2`)
	seen = append(seen,
		h.do("GET", "/api/models/providers", "", 200),
		h.do("PATCH", fmt.Sprintf("/api/models/providers/%d", id), `{"name":"Grok"}`, 200),
		h.do("POST", fmt.Sprintf("/api/models/providers/%d/test", id), `{}`, 200),
		h.do("POST", fmt.Sprintf("/api/models/providers/%d/test", id), fmt.Sprintf(`{"model_id":%d}`, m.Id), 200),
		h.do("GET", "/api/models/catalogue", "", 200),
		h.do("GET", "/api/models/usage", "", 200),
	)
	// The key reached the provider, so it decrypts.
	f.mu.Lock()
	for _, a := range f.auths {
		if a != "Bearer "+h.key {
			t.Fatalf("provider got %q", a)
		}
	}
	f.mu.Unlock()
	for _, b := range seen {
		if strings.Contains(string(b), h.key) {
			t.Fatalf("key in response %s", b)
		}
	}
	var sealed []byte
	if err := h.db.QueryRow(`SELECT api_key FROM providers WHERE id = ?`, id).Scan(&sealed); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(sealed, []byte(h.key)) {
		t.Fatal("key stored in plain text")
	}
	// A provider error that echoes the key is scrubbed before it is stored or shown.
	echo := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "bad key "+strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "), 401)
	}))
	defer echo.Close()
	bad := decode[api.ModelProvider](t, h.do("POST", "/api/models/providers", fmt.Sprintf(`{"name":"echo","base_url":%q,"api_key":%q}`, echo.URL, h.key), 201))
	res := decode[api.ModelProviderTest](t, h.do("POST", fmt.Sprintf("/api/models/providers/%d/test", bad.Id), `{}`, 200))
	if res.Ok || res.Error == nil || strings.Contains(*res.Error, h.key) || !strings.Contains(*res.Error, "401") {
		t.Fatalf("test result %+v", res)
	}
	if strings.Contains(string(h.do("GET", "/api/models/providers", "", 200)), h.key) {
		t.Fatal("key in stored test error")
	}
	if strings.Contains(h.logs.String(), h.key) {
		t.Fatalf("key in logs: %s", h.logs)
	}
	// A different master key can't open it: the test fails cleanly.
	other := h.service(newBox(t))
	r, err := other.TestProvider(context.Background(), id, 0)
	if err != nil || r.OK || !strings.Contains(r.Error, "master key") {
		t.Fatalf("wrong master key: %+v %v", r, err)
	}
}

func TestProviderTestResults(t *testing.T) {
	h := newHarness(t)
	f := newFakeProvider(t)
	p := h.provider(f, "fake")
	res := decode[api.ModelProviderTest](t, h.do("POST", fmt.Sprintf("/api/models/providers/%d/test", p.Id), `{}`, 200))
	if !res.Ok || res.ModelsFound == nil || *res.ModelsFound != 2 {
		t.Fatalf("list test %+v", res)
	}
	list := decode[[]api.ModelProvider](t, h.do("GET", "/api/models/providers", "", 200))
	if list[0].LastTest == nil || !list[0].LastTest.Ok {
		t.Fatalf("saved test %+v", list[0].LastTest)
	}
	// A new key clears the last test.
	upd := decode[api.ModelProvider](t, h.do("PATCH", fmt.Sprintf("/api/models/providers/%d", p.Id), `{"api_key":"another-made-up-key-xyz9"}`, 200))
	if upd.LastTest != nil || upd.KeyHint != "••••xyz9" {
		t.Fatalf("after key change %+v", upd)
	}
	failing := h.model(p.Id, "fail", "")
	res = decode[api.ModelProviderTest](t, h.do("POST", fmt.Sprintf("/api/models/providers/%d/test", p.Id), fmt.Sprintf(`{"model_id":%d}`, failing.Id), 200))
	if res.Ok || res.Error == nil || !strings.Contains(*res.Error, "500") {
		t.Fatalf("chat test %+v", res)
	}
	if u := h.usage(); len(u) != 1 || u[0].profile != "test" || !u[0].errText.Valid {
		t.Fatalf("test usage %+v", u)
	}
	other := h.provider(f, "other")
	h.do("POST", fmt.Sprintf("/api/models/providers/%d/test", other.Id), fmt.Sprintf(`{"model_id":%d}`, failing.Id), 400)
}

func TestClientStreamsWithCatalogueSettingsAndRecordsUsage(t *testing.T) {
	h := newHarness(t)
	f := newFakeProvider(t)
	p := h.provider(f, "fake")
	m := h.model(p.Id, "ok", `,"name":"OK","temperature":0.7,"max_output_tokens":512,"request":{"thinking":{"type":"disabled"}},"price_input":2,"price_output":10,"price_cached":0.5`)
	h.do("PUT", "/api/models/defaults/main", fmt.Sprintf(`{"model_id":%d,"fallback_id":null}`, m.Id), 200)

	c, err := h.svc.Client(context.Background(), "main")
	if err != nil {
		t.Fatal(err)
	}
	if c.Model().Name != "OK" || !c.Model().Tools {
		t.Fatalf("model %+v", c.Model())
	}
	req := llm.Request{
		Messages: []llm.Message{{Role: "user", Content: "hi"}},
		Tools:    []llm.Tool{{Type: "function", Function: llm.Function{Name: "add_task"}}},
	}
	r := collect(c.Stream(context.Background(), req, models.Call{ChatID: "chat-1"}))
	if r.err != nil || r.text != "hi there" || r.fallback {
		t.Fatalf("stream %+v", r)
	}
	body := f.lastBody()
	if body["model"] != "ok" || body["temperature"] != 0.7 || body["max_tokens"] != float64(512) || body["tools"] == nil {
		t.Fatalf("body %v", body)
	}
	if th, _ := body["thinking"].(map[string]any); th["type"] != "disabled" {
		t.Fatalf("extras %v", body["thinking"])
	}
	u := h.usage()
	if len(u) != 1 || u[0].profile != "main" || u[0].chat.String != "chat-1" || u[0].in != 1000 || u[0].out != 200 || u[0].cached != 400 || u[0].source != "prices" {
		t.Fatalf("usage %+v", u)
	}
	// 600 uncached × $2 + 400 cached × $0.5 + 200 out × $10, per million.
	// No USD→INR rate yet: the dollar cost is kept, the rupee cost is unknown.
	want := (600*2 + 400*0.5 + 200*10) / 1e6
	if math.Abs(u[0].amount-want) > 1e-12 || u[0].currency != "USD" || u[0].cost != -1 {
		t.Fatalf("cost %+v, want $%v unconverted", u[0], want)
	}
	if sum, _ := h.svc.Summary(context.Background()); sum.Today.Unconverted != 1 || sum.Today.CostINR != 0 {
		t.Fatalf("unconverted %+v", sum.Today)
	}
	// With a rate, USD costs are logged in rupees.
	h.do("PUT", "/api/models/usd-inr", `{"usd_inr":90}`, 200)
	h.do("PUT", "/api/models/usd-inr", `{"usd_inr":0}`, 400)
	collect(c.Stream(context.Background(), req, models.Call{ChatID: "chat-1"}))
	if u = h.usage(); math.Abs(u[1].cost-want*90) > 1e-9 || math.Abs(u[1].amount-want) > 1e-12 {
		t.Fatalf("converted %+v", u[1])
	}
	// A model priced in rupees (Sarvam) needs no rate.
	inr := h.model(h.provider(f, "fake-inr").Id, "ok", `,"name":"OK in rupees","price_currency":"INR","price_input":14,"price_output":55,"price_cached":0.25`)
	if inr.PriceCurrency != api.INR {
		t.Fatalf("currency %v", inr.PriceCurrency)
	}
	ci, err := h.svc.ClientFor(context.Background(), inr.Id, "main")
	if err != nil {
		t.Fatal(err)
	}
	collect(ci.Stream(context.Background(), llm.Request{Messages: req.Messages}, models.Call{}))
	wantINR := (600*14 + 400*0.25 + 200*55) / 1e6
	if u = h.usage(); u[2].currency != "INR" || math.Abs(u[2].cost-wantINR) > 1e-12 || u[2].amount != u[2].cost {
		t.Fatalf("rupee cost %+v, want ₹%v", u[2], wantINR)
	}

	// A request's own temperature wins; a model without tools gets none.
	h.do("PATCH", fmt.Sprintf("/api/models/catalogue/%d", m.Id), `{"tools":false,"temperature":null}`, 200)
	c, _ = h.svc.Client(context.Background(), "main")
	temp := 0.2
	req.Temperature = &temp
	collect(c.Stream(context.Background(), req, models.Call{}))
	body = f.lastBody()
	if body["tools"] != nil || body["temperature"] != 0.2 {
		t.Fatalf("body %v", body)
	}
}

func TestClientToolCalls(t *testing.T) {
	h := newHarness(t)
	f := newFakeProvider(t)
	m := h.model(h.provider(f, "fake").Id, "tools", "")
	c, err := h.svc.ClientFor(context.Background(), m.Id, "main")
	if err != nil {
		t.Fatal(err)
	}
	r := collect(c.Stream(context.Background(), llm.Request{}, models.Call{}))
	if r.err != nil || len(r.calls) != 1 || r.calls[0].Function.Name != "add_task" {
		t.Fatalf("stream %+v", r)
	}
	if u := h.usage(); len(u) != 1 || u[0].source != "none" {
		t.Fatalf("usage %+v", u)
	}
}

func TestFallbackOnErrorBeforeOutput(t *testing.T) {
	h := newHarness(t)
	f := newFakeProvider(t)
	p := h.provider(f, "fake")
	bad := h.model(p.Id, "fail", "")
	good := h.model(p.Id, "ok", "")
	partial := h.model(p.Id, "partial", "")
	h.do("PUT", "/api/models/defaults/nightly_plan", fmt.Sprintf(`{"model_id":%d,"fallback_id":%d}`, bad.Id, good.Id), 200)

	c, _ := h.svc.Client(context.Background(), "nightly_plan")
	r := collect(c.Stream(context.Background(), llm.Request{}, models.Call{ChatID: "c"}))
	if r.err != nil || r.text != "hi there" || !r.fallback {
		t.Fatalf("stream %+v", r)
	}
	u := h.usage()
	if len(u) != 2 || u[0].model != "fail" || !u[0].errText.Valid || u[1].model != "ok" || u[1].errText.Valid {
		t.Fatalf("usage %+v", u)
	}

	// Once text has been streamed, an error is final: no fallback.
	h.do("PUT", "/api/models/defaults/nightly_plan", fmt.Sprintf(`{"model_id":%d,"fallback_id":%d}`, partial.Id, good.Id), 200)
	c, _ = h.svc.Client(context.Background(), "nightly_plan")
	r = collect(c.Stream(context.Background(), llm.Request{}, models.Call{}))
	if r.err == nil || r.text != "half" || r.fallback {
		t.Fatalf("partial %+v", r)
	}
	if n := len(h.usage()); n != 3 {
		t.Fatalf("usage rows %d", n)
	}

	// No fallback: the error comes through.
	h.do("PUT", "/api/models/defaults/nightly_plan", fmt.Sprintf(`{"model_id":%d,"fallback_id":null}`, bad.Id), 200)
	c, _ = h.svc.Client(context.Background(), "nightly_plan")
	if r = collect(c.Stream(context.Background(), llm.Request{}, models.Call{})); r.err == nil {
		t.Fatal("want an error")
	}
	var he *llm.HTTPError
	if !errors.As(r.err, &he) || he.Status != 500 {
		t.Fatalf("err %v", r.err)
	}
}

func TestClientNeedsAModel(t *testing.T) {
	h := newHarness(t)
	if _, err := h.svc.Client(context.Background(), "summaries"); !errors.Is(err, models.ErrNoModel) {
		t.Fatalf("err %v", err)
	}
	if _, err := h.svc.Client(context.Background(), "nope"); !errors.Is(err, models.ErrNotFound) {
		t.Fatalf("err %v", err)
	}
}

func TestCost(t *testing.T) {
	p := func(v float64) *float64 { return &v }
	ticks := llm.Usage{PromptTokens: 10, CostTicks: 25_000_000}
	cached := llm.Usage{PromptTokens: 1_000_000, CompletionTokens: 1_000_000, PromptCacheHitTokens: 250_000}
	for _, tc := range []struct {
		name   string
		m      models.Model
		u      llm.Usage
		want   float64
		source string
	}{
		{"provider cost wins", models.Model{PriceInput: p(100), PriceOutput: p(100)}, ticks, 0.0025, "provider"},
		{"cached price", models.Model{PriceInput: p(2), PriceOutput: p(8), PriceCached: p(0.2)}, cached, 0.75*2 + 0.25*0.2 + 8, "prices"},
		{"no cached price means input price", models.Model{PriceInput: p(2), PriceOutput: p(8)}, cached, 2 + 8, "prices"},
		{"no prices", models.Model{PriceInput: p(2)}, cached, 0, "none"},
	} {
		got, currency, source := models.Cost(tc.m, tc.u)
		if math.Abs(got-tc.want) > 1e-9 || source != tc.source || currency != "USD" {
			t.Errorf("%s: %v %s %s, want %v USD %s", tc.name, got, currency, source, tc.want, tc.source)
		}
	}
	// Sarvam bills in rupees; a provider-reported cost is always dollars.
	rupees := models.Model{PriceCurrency: "INR", PriceInput: p(14), PriceOutput: p(55), PriceCached: p(0.25)}
	if got, currency, _ := models.Cost(rupees, cached); currency != "INR" || math.Abs(got-(0.75*14+0.25*0.25+55)) > 1e-9 {
		t.Errorf("rupees: %v %s", got, currency)
	}
	if _, currency, source := models.Cost(rupees, ticks); currency != "USD" || source != "provider" {
		t.Errorf("reported: %s %s", currency, source)
	}
}

func TestUsageSummaryAndBudget(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	rec := func(at time.Time, profile, chat, model string, cost float64, failed bool) {
		u := models.Usage{At: at, Profile: profile, ChatID: chat, Provider: "p", ModelID: 0, Model: model,
			TokensIn: 100, TokensOut: 10, TokensCached: 5, CostAmount: cost, CostCurrency: "INR", CostSource: "prices"}
		if failed {
			u.Error = "boom"
		}
		if err := h.svc.Record(ctx, u); err != nil {
			t.Fatal(err)
		}
	}
	today := h.now
	// 23:45 India on the 18th: yesterday locally, though the 18th in UTC too.
	yesterday := time.Date(2026, 12, 18, 18, 15, 0, 0, time.UTC)
	lastMonth := time.Date(2026, 11, 30, 18, 0, 0, 0, time.UTC) // 23:30 India, 30 Nov
	rec(today, "main", "a", "big", 3, false)
	rec(today, "main", "b", "small", 1, true)
	rec(yesterday, "main", "a", "big", 2, false)
	rec(yesterday, models.ProfilePrivate, "secret-chat", "big", 1.5, false)
	rec(lastMonth, "main", "z", "big", 50, false)

	sum := decode[api.ModelUsageSummary](t, h.do("GET", "/api/models/usage", "", 200))
	if sum.Day != "2026-12-19" || sum.Month != "2026-12" {
		t.Fatalf("period %s %s", sum.Day, sum.Month)
	}
	if sum.Today.Requests != 2 || sum.Today.Errors != 1 || sum.Today.CostInr != 4 || sum.Today.TokensIn != 200 {
		t.Fatalf("today %+v", sum.Today)
	}
	if sum.ThisMonth.Requests != 4 || sum.ThisMonth.CostInr != 7.5 {
		t.Fatalf("month %+v", sum.ThisMonth)
	}
	if len(sum.PerModel) != 2 || sum.PerModel[0].Model != "big" || sum.PerModel[0].CostInr != 6.5 || sum.PerModel[0].ModelId != nil {
		t.Fatalf("per model %+v", sum.PerModel)
	}
	if len(sum.TopChats) != 2 || sum.TopChats[0].ChatId != "a" || sum.TopChats[0].CostInr != 5 {
		t.Fatalf("top chats %+v", sum.TopChats)
	}
	if strings.Contains(string(h.do("GET", "/api/models/usage", "", 200)), "secret-chat") {
		t.Fatal("private chat ID stored")
	}
	if sum.Budget.MonthlyInr != nil || sum.Budget.Warn || sum.Budget.SpentInr != 7.5 || sum.Budget.UsdInr != nil {
		t.Fatalf("no budget %+v", sum.Budget)
	}

	for _, tc := range []struct {
		limit      float64
		warn, over bool
	}{{10, false, false}, {9.375, true, false}, {7.5, true, true}, {5, true, true}} {
		b := decode[api.ModelBudget](t, h.do("PUT", "/api/models/budget", fmt.Sprintf(`{"monthly_inr":%v}`, tc.limit), 200))
		if b.Warn != tc.warn || b.Over != tc.over || b.MonthlyInr == nil || *b.MonthlyInr != tc.limit || b.Fraction == nil {
			t.Fatalf("budget %v: %+v", tc.limit, b)
		}
	}
	// The rate and the budget are separate settings.
	h.do("PUT", "/api/models/usd-inr", `{"usd_inr":88.5}`, 200)
	b := decode[api.ModelBudget](t, h.do("PUT", "/api/models/budget", `{"monthly_inr":null}`, 200))
	if b.MonthlyInr != nil || b.Warn || b.UsdInr == nil || *b.UsdInr != 88.5 {
		t.Fatalf("cleared %+v", b)
	}
	h.do("PUT", "/api/models/budget", `{"monthly_inr":-1}`, 400)
}

func TestValidationAndConflicts(t *testing.T) {
	h := newHarness(t)
	f := newFakeProvider(t)
	k := h.key
	h.do("POST", "/api/models/providers", fmt.Sprintf(`{"name":"x","base_url":"http://api.example.com/v1","api_key":%q}`, k), 400)
	h.do("POST", "/api/models/providers", fmt.Sprintf(`{"name":"x","base_url":"https://u:p@api.example.com/v1","api_key":%q}`, k), 400)
	h.do("POST", "/api/models/providers", `{"name":"x","base_url":"https://api.example.com/v1"}`, 400)
	h.do("POST", "/api/models/providers", `{"name":"x","base_url":"https://api.example.com/v1","api_key":"has space"}`, 400)
	p := h.provider(f, "fake")
	h.do("POST", "/api/models/providers", fmt.Sprintf(`{"name":"fake","base_url":"https://api.example.com/v1","api_key":%q}`, k), 409)

	h.do("POST", "/api/models/catalogue", fmt.Sprintf(`{"provider_id":%d,"model":"m","request":{"messages":[]}}`, p.Id), 400)
	h.do("POST", "/api/models/catalogue", fmt.Sprintf(`{"provider_id":%d,"model":"m","temperature":3}`, p.Id), 400)
	h.do("POST", "/api/models/catalogue", `{"provider_id":999,"model":"m"}`, 400)
	m := h.model(p.Id, "ok", "")
	if m.Name != "ok" || !m.Tools || m.Vision {
		t.Fatalf("defaults %+v", m)
	}
	h.do("POST", "/api/models/catalogue", fmt.Sprintf(`{"provider_id":%d,"model":"ok"}`, p.Id), 409)
	m2 := h.model(p.Id, "ok-2", `,"price_input":1`)
	upd := decode[api.CatalogueModel](t, h.do("PATCH", fmt.Sprintf("/api/models/catalogue/%d", m2.Id), `{"price_input":null,"name":"Two"}`, 200))
	if upd.PriceInput != nil || upd.Name != "Two" {
		t.Fatalf("patch %+v", upd)
	}

	h.do("PUT", "/api/models/defaults/main", fmt.Sprintf(`{"model_id":%d,"fallback_id":%d}`, m.Id, m.Id), 400)
	h.do("PUT", "/api/models/defaults/main", fmt.Sprintf(`{"model_id":null,"fallback_id":%d}`, m.Id), 400)
	h.do("PUT", "/api/models/defaults/main", `{"model_id":999,"fallback_id":null}`, 400)
	h.do("PUT", "/api/models/defaults/nope", `{"model_id":null,"fallback_id":null}`, 404)
	h.do("PUT", "/api/models/defaults/main", fmt.Sprintf(`{"model_id":%d,"fallback_id":%d}`, m.Id, m2.Id), 200)
	ds := decode[[]api.ModelDefault](t, h.do("GET", "/api/models/defaults", "", 200))
	if len(ds) != 4 || ds[0].Profile != "main" || *ds[0].ModelId != m.Id || ds[1].ModelId != nil {
		t.Fatalf("defaults %+v", ds)
	}

	h.do("DELETE", fmt.Sprintf("/api/models/catalogue/%d", m2.Id), `{}`, 409) // a fallback
	h.do("DELETE", fmt.Sprintf("/api/models/providers/%d", p.Id), `{}`, 409)  // has models
	h.do("PUT", "/api/models/defaults/main", `{"model_id":null,"fallback_id":null}`, 200)
	h.do("DELETE", fmt.Sprintf("/api/models/catalogue/%d", m.Id), `{}`, 204)
	h.do("DELETE", fmt.Sprintf("/api/models/catalogue/%d", m2.Id), `{}`, 204)
	h.do("DELETE", fmt.Sprintf("/api/models/providers/%d", p.Id), `{}`, 204)
	h.do("DELETE", fmt.Sprintf("/api/models/providers/%d", p.Id), `{}`, 404)
	h.do("GET", "/api/models/elsewhere", "", 404)
}

func TestProviderKinds(t *testing.T) {
	h := newHarness(t)
	var gotKey, gotVersion string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotKey, gotVersion = r.Header.Get("x-api-key"), r.Header.Get("anthropic-version")
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"type\":\"message_start\",\"message\":{\"usage\":{\"input_tokens\":1000,\"output_tokens\":1}}}\n\n")
		fmt.Fprint(w, "data: {\"type\":\"content_block_start\",\"index\":0,\"content_block\":{\"type\":\"text\",\"text\":\"\"}}\n\n")
		fmt.Fprint(w, "data: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"text_delta\",\"text\":\"hello\"}}\n\n")
		fmt.Fprint(w, "data: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"end_turn\"},\"usage\":{\"output_tokens\":100}}\n\n")
		fmt.Fprint(w, "data: {\"type\":\"message_stop\"}\n\n")
	}))
	defer srv.Close()

	body := fmt.Sprintf(`{"name":"claude","kind":"anthropic","base_url":%q,"api_key":%q}`, srv.URL+"/v1", h.key)
	p := decode[api.ModelProvider](t, h.do("POST", "/api/models/providers", body, 201))
	if p.Kind != api.Anthropic {
		t.Fatalf("kind %v", p.Kind)
	}
	h.do("PATCH", fmt.Sprintf("/api/models/providers/%d", p.Id), `{"kind":"openai"}`, 400)
	h.do("POST", "/api/models/providers", fmt.Sprintf(`{"name":"x","kind":"gemini","base_url":%q,"api_key":"k"}`, srv.URL), 400)

	m := h.model(p.Id, "claude-haiku-5-5", `,"price_input":0.1,"price_output":0.5,"price_cached":0.01`)
	h.do("PUT", "/api/models/usd-inr", `{"usd_inr":90}`, 200)
	c, err := h.svc.ClientFor(context.Background(), m.Id, "main")
	if err != nil {
		t.Fatal(err)
	}
	r := collect(c.Stream(context.Background(), llm.Request{Messages: []llm.Message{{Role: "user", Content: "hi"}}}, models.Call{}))
	if r.err != nil || r.text != "hello" || gotKey != h.key || gotVersion == "" {
		t.Fatalf("stream %+v key ok %v version %q", r, gotKey == h.key, gotVersion)
	}
	u := h.usage()
	if want := (1000*0.1 + 100*0.5) / 1e6 * 90; len(u) != 1 || math.Abs(u[0].cost-want) > 1e-12 {
		t.Fatalf("usage %+v, want ₹%v", u, want)
	}
}

// Fallback is per call: the agent calls Stream once per round, so every
// round tries the primary first and falls back on its own.
func TestFallbackIsPerCall(t *testing.T) {
	h := newHarness(t)
	f := newFakeProvider(t)
	p := h.provider(f, "fake")
	bad := h.model(p.Id, "fail", "")
	good := h.model(p.Id, "ok", "")
	h.do("PUT", "/api/models/defaults/main", fmt.Sprintf(`{"model_id":%d,"fallback_id":%d}`, bad.Id, good.Id), 200)
	c, _ := h.svc.Client(context.Background(), "main")
	for round := 1; round <= 2; round++ {
		if r := collect(c.Stream(context.Background(), llm.Request{}, models.Call{ChatID: "c"})); r.err != nil || !r.fallback || r.text != "hi there" {
			t.Fatalf("round %d: %+v", round, r)
		}
	}
	u := h.usage()
	if len(u) != 4 || u[0].model != "fail" || u[1].model != "ok" || u[2].model != "fail" || u[3].model != "ok" {
		t.Fatalf("usage %+v", u)
	}
}
