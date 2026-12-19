package models

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/ajay-v11/erid/server/api"
)

// Sessions is what Routes needs from auth: only signed-in requests pass.
type Sessions interface {
	RequireSession(http.Handler) http.Handler
}

// Routes registers the web-only management endpoints. The mux must be
// wrapped by the global CSRF middleware.
func (s *Service) Routes(mux *http.ServeMux, a Sessions) {
	route := func(pattern string, h http.HandlerFunc) { mux.Handle(pattern, a.RequireSession(h)) }
	route("GET /api/models/providers", s.handleProviders)
	route("POST /api/models/providers", s.handleCreateProvider)
	route("PATCH /api/models/providers/{id}", s.handleUpdateProvider)
	route("DELETE /api/models/providers/{id}", s.handleDeleteProvider)
	route("POST /api/models/providers/{id}/test", s.handleTestProvider)
	route("GET /api/models/catalogue", s.handleModels)
	route("POST /api/models/catalogue", s.handleCreateModel)
	route("PATCH /api/models/catalogue/{id}", s.handleUpdateModel)
	route("DELETE /api/models/catalogue/{id}", s.handleDeleteModel)
	route("GET /api/models/defaults", s.handleDefaults)
	route("PUT /api/models/defaults/{profile}", s.handleSetDefault)
	route("GET /api/models/usage", s.handleUsage)
	route("PUT /api/models/budget", s.handleSetBudget)
	route("PUT /api/models/usd-inr", s.handleSetUSDINR)
	mux.HandleFunc("/api/models/", func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusNotFound, api.NotFound, "not found")
	})
}

// ---- providers ----

func (s *Service) handleProviders(w http.ResponseWriter, r *http.Request) {
	ps, err := s.Providers(r.Context())
	if err != nil {
		s.respondErr(w, "list providers", err)
		return
	}
	out := make([]api.ModelProvider, 0, len(ps))
	for _, p := range ps {
		out = append(out, toAPIProvider(p))
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Service) handleCreateProvider(w http.ResponseWriter, r *http.Request) {
	var in api.ModelProviderInput
	if !decodeJSON(w, r, &in) {
		return
	}
	p, err := s.CreateProvider(r.Context(), ProviderInput{Name: in.Name, Kind: (*string)(in.Kind), BaseURL: in.BaseUrl, APIKey: in.ApiKey})
	if err != nil {
		s.respondErr(w, "create provider", err)
		return
	}
	writeJSON(w, http.StatusCreated, toAPIProvider(p))
}

func (s *Service) handleUpdateProvider(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in api.ModelProviderInput
	if !decodeJSON(w, r, &in) {
		return
	}
	p, err := s.UpdateProvider(r.Context(), id, ProviderInput{Name: in.Name, Kind: (*string)(in.Kind), BaseURL: in.BaseUrl, APIKey: in.ApiKey})
	if err != nil {
		s.respondErr(w, "update provider", err)
		return
	}
	writeJSON(w, http.StatusOK, toAPIProvider(p))
}

func (s *Service) handleDeleteProvider(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := s.DeleteProvider(r.Context(), id); err != nil {
		s.respondErr(w, "delete provider", err)
		return
	}
	noContent(w)
}

func (s *Service) handleTestProvider(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in api.TestModelProviderJSONBody
	if !decodeJSON(w, r, &in) {
		return
	}
	var modelID int64
	if in.ModelId != nil {
		modelID = *in.ModelId
	}
	res, err := s.TestProvider(r.Context(), id, modelID)
	if err != nil {
		s.respondErr(w, "test provider", err)
		return
	}
	writeJSON(w, http.StatusOK, toAPITest(res))
}

func toAPIProvider(p Provider) api.ModelProvider {
	out := api.ModelProvider{
		Id: p.ID, Name: p.Name, Kind: api.ModelProviderKind(p.Kind), BaseUrl: p.BaseURL,
		HasKey: p.HasKey, KeyHint: p.KeyHint, CreatedAt: p.CreatedAt.Unix(), UpdatedAt: p.UpdatedAt.Unix(),
	}
	if p.Test != nil {
		t := toAPITest(*p.Test)
		out.LastTest = &t
	}
	return out
}

func toAPITest(t TestResult) api.ModelProviderTest {
	out := api.ModelProviderTest{Ok: t.OK, At: t.At.Unix()}
	if t.Error != "" {
		out.Error = &t.Error
	}
	if t.LatencyMS > 0 {
		out.LatencyMs = &t.LatencyMS
	}
	if t.ModelsFound > 0 {
		out.ModelsFound = &t.ModelsFound
	}
	return out
}

// ---- catalogue ----

func (s *Service) handleModels(w http.ResponseWriter, r *http.Request) {
	ms, err := s.Models(r.Context())
	if err != nil {
		s.respondErr(w, "list models", err)
		return
	}
	out := make([]api.CatalogueModel, 0, len(ms))
	for _, m := range ms {
		out = append(out, toAPIModel(m))
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Service) handleCreateModel(w http.ResponseWriter, r *http.Request) {
	in, ok := decodeModelInput(w, r)
	if !ok {
		return
	}
	m, err := s.CreateModel(r.Context(), in)
	if err != nil {
		s.respondErr(w, "create model", err)
		return
	}
	writeJSON(w, http.StatusCreated, toAPIModel(m))
}

func (s *Service) handleUpdateModel(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	in, ok := decodeModelInput(w, r)
	if !ok {
		return
	}
	m, err := s.UpdateModel(r.Context(), id, in)
	if err != nil {
		s.respondErr(w, "update model", err)
		return
	}
	writeJSON(w, http.StatusOK, toAPIModel(m))
}

func (s *Service) handleDeleteModel(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := s.DeleteModel(r.Context(), id); err != nil {
		s.respondErr(w, "delete model", err)
		return
	}
	noContent(w)
}

// decodeModelInput tells an explicit null (clear) from an omitted field.
func decodeModelInput(w http.ResponseWriter, r *http.Request) (ModelInput, bool) {
	var raw map[string]json.RawMessage
	b, ok := readJSON(w, r)
	if !ok {
		return ModelInput{}, false
	}
	var in api.CatalogueModelInput
	if json.Unmarshal(b, &raw) != nil || json.Unmarshal(b, &in) != nil {
		writeError(w, http.StatusBadRequest, api.BadRequest, "malformed JSON object")
		return ModelInput{}, false
	}
	isNull := func(k string) bool { v, ok := raw[k]; return ok && string(v) == "null" }
	out := ModelInput{
		ProviderID: in.ProviderId, Model: in.Model, Name: in.Name,
		ContextWindow: in.ContextWindow, MaxOutputTokens: in.MaxOutputTokens,
		Temperature: in.Temperature, Tools: in.Tools, Vision: in.Vision,
		PriceCurrency: (*string)(in.PriceCurrency),
		PriceInput:    in.PriceInput, PriceOutput: in.PriceOutput, PriceCached: in.PriceCached,
		ClearTemperature: isNull("temperature"), ClearPriceInput: isNull("price_input"),
		ClearPriceOutput: isNull("price_output"), ClearPriceCached: isNull("price_cached"),
	}
	if _, ok := raw["request"]; ok {
		if in.Request == nil {
			writeError(w, http.StatusBadRequest, api.BadRequest, "request must be a JSON object")
			return ModelInput{}, false
		}
		out.Request = *in.Request
	}
	return out, true
}

func toAPIModel(m Model) api.CatalogueModel {
	return api.CatalogueModel{
		Id: m.ID, ProviderId: m.ProviderID, Provider: m.ProviderName, Model: m.Model, Name: m.Name,
		ContextWindow: m.ContextWindow, MaxOutputTokens: m.MaxOutputTokens, Temperature: m.Temperature,
		Tools: m.Tools, Vision: m.Vision, Request: m.Request, PriceCurrency: api.ModelPriceCurrency(m.PriceCurrency),
		PriceInput: m.PriceInput, PriceOutput: m.PriceOutput, PriceCached: m.PriceCached,
		CreatedAt: m.CreatedAt.Unix(), UpdatedAt: m.UpdatedAt.Unix(),
	}
}

// ---- defaults ----

func (s *Service) handleDefaults(w http.ResponseWriter, r *http.Request) {
	ds, err := s.Defaults(r.Context())
	if err != nil {
		s.respondErr(w, "list defaults", err)
		return
	}
	out := make([]api.ModelDefault, 0, len(ds))
	for _, d := range ds {
		out = append(out, toAPIDefault(d))
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Service) handleSetDefault(w http.ResponseWriter, r *http.Request) {
	var in api.SetModelDefaultJSONBody
	if !decodeJSON(w, r, &in) {
		return
	}
	d, err := s.SetDefault(r.Context(), r.PathValue("profile"), in.ModelId, in.FallbackId)
	if err != nil {
		s.respondErr(w, "set default", err)
		return
	}
	writeJSON(w, http.StatusOK, toAPIDefault(d))
}

func toAPIDefault(d Default) api.ModelDefault {
	return api.ModelDefault{Profile: api.ModelProfile(d.Profile), ModelId: d.ModelID, FallbackId: d.FallbackID}
}

// ---- usage and budget ----

func (s *Service) handleUsage(w http.ResponseWriter, r *http.Request) {
	sum, err := s.Summary(r.Context())
	if err != nil {
		s.respondErr(w, "usage summary", err)
		return
	}
	out := api.ModelUsageSummary{
		Day: sum.Day, Month: sum.Month, Today: toAPITotals(sum.Today), ThisMonth: toAPITotals(sum.ThisMonth),
		PerModel: make([]api.ModelUsageByModel, 0, len(sum.PerModel)),
		TopChats: make([]api.ModelUsageByChat, 0, len(sum.TopChats)),
		Budget:   toAPIBudget(sum.Budget),
	}
	for _, m := range sum.PerModel {
		t := toAPITotals(m.Totals)
		out.PerModel = append(out.PerModel, api.ModelUsageByModel{
			ModelId: m.ModelID, Provider: m.Provider, Model: m.Model,
			Requests: t.Requests, Errors: t.Errors, TokensIn: t.TokensIn, TokensOut: t.TokensOut,
			TokensCached: t.TokensCached, CostInr: t.CostInr, Unconverted: t.Unconverted,
		})
	}
	for _, c := range sum.TopChats {
		t := toAPITotals(c.Totals)
		out.TopChats = append(out.TopChats, api.ModelUsageByChat{
			ChatId: c.ChatID, Requests: t.Requests, Errors: t.Errors, TokensIn: t.TokensIn,
			TokensOut: t.TokensOut, TokensCached: t.TokensCached, CostInr: t.CostInr, Unconverted: t.Unconverted,
		})
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Service) handleSetBudget(w http.ResponseWriter, r *http.Request) {
	var in api.SetModelBudgetJSONBody
	if !decodeJSON(w, r, &in) {
		return
	}
	if err := s.SetBudget(r.Context(), in.MonthlyInr); err != nil {
		s.respondErr(w, "set budget", err)
		return
	}
	sum, err := s.Summary(r.Context())
	if err != nil {
		s.respondErr(w, "budget", err)
		return
	}
	writeJSON(w, http.StatusOK, toAPIBudget(sum.Budget))
}

func (s *Service) handleSetUSDINR(w http.ResponseWriter, r *http.Request) {
	var in api.SetModelUsdInrJSONBody
	if !decodeJSON(w, r, &in) {
		return
	}
	if err := s.SetUSDINR(r.Context(), in.UsdInr); err != nil {
		s.respondErr(w, "set usd-inr", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]float64{"usd_inr": in.UsdInr})
}

func toAPITotals(t Totals) api.ModelUsageTotals {
	return api.ModelUsageTotals{
		Requests: t.Requests, Errors: t.Errors, TokensIn: t.TokensIn, TokensOut: t.TokensOut,
		TokensCached: t.TokensCached, CostInr: t.CostINR, Unconverted: t.Unconverted,
	}
}

func toAPIBudget(b Budget) api.ModelBudget {
	return api.ModelBudget{MonthlyInr: b.MonthlyINR, SpentInr: b.SpentINR, UsdInr: b.USDINR, Fraction: b.Fraction, Warn: b.Warn, Over: b.Over}
}

// ---- plumbing ----

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, code api.ErrorCode, msg string) {
	writeJSON(w, status, api.Error{Error: code, Message: msg})
}

func noContent(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusNoContent)
}

func (s *Service) respondErr(w http.ResponseWriter, op string, err error) {
	var inv *InvalidError
	switch {
	case errors.As(err, &inv):
		writeError(w, http.StatusBadRequest, api.BadRequest, inv.Msg)
	case errors.Is(err, ErrNotFound):
		writeError(w, http.StatusNotFound, api.NotFound, "not found")
	case errors.Is(err, ErrInUse):
		writeError(w, http.StatusConflict, api.InUse, "still in use")
	case errors.Is(err, ErrExists):
		writeError(w, http.StatusConflict, api.AlreadyExists, "already exists")
	default:
		// Never log request bodies: they may hold an API key.
		s.log.Error("models: request failed", "operation", op)
		writeError(w, http.StatusInternalServerError, api.Internal, "something went wrong")
	}
}

func readJSON(w http.ResponseWriter, r *http.Request) ([]byte, bool) {
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 64<<10))
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		writeError(w, http.StatusRequestEntityTooLarge, api.PayloadTooLarge, "JSON body exceeds 64 KiB")
		return nil, false
	}
	if err != nil || !utf8.Valid(b) || !strings.HasPrefix(strings.TrimSpace(string(b)), "{") {
		writeError(w, http.StatusBadRequest, api.BadRequest, "malformed JSON object")
		return nil, false
	}
	return b, true
}

func decodeJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	b, ok := readJSON(w, r)
	if !ok {
		return false
	}
	if json.Unmarshal(b, v) != nil {
		writeError(w, http.StatusBadRequest, api.BadRequest, "malformed JSON object")
		return false
	}
	return true
}

func pathID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, api.BadRequest, "invalid ID")
		return 0, false
	}
	return id, true
}
