package models

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ajay-v11/erid/server/models/llm"
)

// Model is one catalogue entry: a provider plus the provider's model ID.
// The same model on two providers is two entries.
type Model struct {
	ID              int64
	ProviderID      int64
	ProviderName    string
	Model           string
	Name            string
	ContextWindow   int
	MaxOutputTokens int
	Temperature     *float64
	Tools           bool
	Vision          bool
	Request         map[string]any // merged into every request, e.g. DeepSeek's thinking switch
	PriceCurrency   string         // USD or INR: what the provider bills in
	PriceInput      *float64       // per million tokens, in PriceCurrency
	PriceOutput     *float64
	PriceCached     *float64
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

// ModelInput: nil fields stay unchanged on update. Set the Clear* flags to
// null a nullable field.
type ModelInput struct {
	ProviderID      *int64
	Model           *string
	Name            *string
	ContextWindow   *int
	MaxOutputTokens *int
	Temperature     *float64
	Tools           *bool
	Vision          *bool
	Request         map[string]any
	PriceCurrency   *string
	PriceInput      *float64
	PriceOutput     *float64
	PriceCached     *float64

	ClearTemperature, ClearPriceInput, ClearPriceOutput, ClearPriceCached bool
}

const modelCols = `m.id, m.provider_id, p.name, m.model, m.name, m.context_window, m.max_output_tokens,
	m.temperature, m.tools, m.vision, m.request, m.price_currency, m.price_input, m.price_output, m.price_cached,
	m.created_at, m.updated_at`

func scanModel(sc interface{ Scan(...any) error }) (Model, error) {
	var m Model
	var temp, pin, pout, pcached sql.NullFloat64
	var req string
	var created, updated int64
	err := sc.Scan(&m.ID, &m.ProviderID, &m.ProviderName, &m.Model, &m.Name, &m.ContextWindow, &m.MaxOutputTokens,
		&temp, &m.Tools, &m.Vision, &req, &m.PriceCurrency, &pin, &pout, &pcached, &created, &updated)
	if err != nil {
		return m, err
	}
	m.Temperature, m.PriceInput, m.PriceOutput, m.PriceCached = nf(temp), nf(pin), nf(pout), nf(pcached)
	m.CreatedAt, m.UpdatedAt = time.Unix(created, 0), time.Unix(updated, 0)
	m.Request = map[string]any{}
	_ = json.Unmarshal([]byte(req), &m.Request)
	return m, nil
}

func nf(v sql.NullFloat64) *float64 {
	if !v.Valid {
		return nil
	}
	return &v.Float64
}

func (s *Service) Models(ctx context.Context) ([]Model, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+modelCols+` FROM models m JOIN providers p ON p.id = m.provider_id ORDER BY p.name, m.name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Model{}
	for rows.Next() {
		m, err := scanModel(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Service) Model(ctx context.Context, id int64) (Model, error) {
	m, err := scanModel(s.db.QueryRowContext(ctx, `SELECT `+modelCols+` FROM models m JOIN providers p ON p.id = m.provider_id WHERE m.id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return m, ErrNotFound
	}
	return m, err
}

func (s *Service) CreateModel(ctx context.Context, in ModelInput) (Model, error) {
	if in.ProviderID == nil || in.Model == nil {
		return Model{}, invalid("provider_id and model are required")
	}
	m := Model{Tools: true, Request: map[string]any{}, PriceCurrency: CurrencyUSD}
	if err := apply(&m, in); err != nil {
		return m, err
	}
	if _, err := s.Provider(ctx, m.ProviderID); errors.Is(err, ErrNotFound) {
		return m, invalid("provider_id: no such provider")
	} else if err != nil {
		return m, err
	}
	req, _ := json.Marshal(m.Request)
	now := s.now().Unix()
	res, err := s.db.ExecContext(ctx, `INSERT INTO models (provider_id, model, name, context_window, max_output_tokens,
		temperature, tools, vision, request, price_currency, price_input, price_output, price_cached, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		m.ProviderID, m.Model, m.Name, m.ContextWindow, m.MaxOutputTokens, m.Temperature, m.Tools, m.Vision,
		string(req), m.PriceCurrency, m.PriceInput, m.PriceOutput, m.PriceCached, now, now)
	if err != nil {
		return m, constraintErr(err)
	}
	id, _ := res.LastInsertId()
	return s.Model(ctx, id)
}

func (s *Service) UpdateModel(ctx context.Context, id int64, in ModelInput) (Model, error) {
	m, err := s.Model(ctx, id)
	if err != nil {
		return m, err
	}
	if in.ProviderID != nil && *in.ProviderID != m.ProviderID {
		return m, invalid("provider_id can't change; add a new entry instead")
	}
	if err := apply(&m, in); err != nil {
		return m, err
	}
	req, _ := json.Marshal(m.Request)
	_, err = s.db.ExecContext(ctx, `UPDATE models SET model = ?, name = ?, context_window = ?, max_output_tokens = ?,
		temperature = ?, tools = ?, vision = ?, request = ?, price_currency = ?, price_input = ?, price_output = ?,
		price_cached = ?, updated_at = ? WHERE id = ?`,
		m.Model, m.Name, m.ContextWindow, m.MaxOutputTokens, m.Temperature, m.Tools, m.Vision, string(req),
		m.PriceCurrency, m.PriceInput, m.PriceOutput, m.PriceCached, s.now().Unix(), id)
	if err != nil {
		return m, constraintErr(err)
	}
	return s.Model(ctx, id)
}

func (s *Service) DeleteModel(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM models WHERE id = ?`, id)
	if err != nil {
		return constraintErr(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// apply validates in and copies it onto m.
func apply(m *Model, in ModelInput) error {
	if in.ProviderID != nil {
		m.ProviderID = *in.ProviderID
	}
	if in.Model != nil {
		m.Model = strings.TrimSpace(*in.Model)
	}
	if m.Model == "" || len(m.Model) > 200 || !printable(m.Model) {
		return invalid("model must be 1 to 200 printable characters")
	}
	if in.Name != nil {
		m.Name = strings.TrimSpace(*in.Name)
	}
	if m.Name == "" {
		m.Name = m.Model
	}
	if utf8.RuneCountInString(m.Name) > 80 || !printable(m.Name) {
		return invalid("name must be at most 80 printable characters")
	}
	if in.ContextWindow != nil {
		m.ContextWindow = *in.ContextWindow
	}
	if in.MaxOutputTokens != nil {
		m.MaxOutputTokens = *in.MaxOutputTokens
	}
	if m.ContextWindow < 0 || m.ContextWindow > 100_000_000 || m.MaxOutputTokens < 0 || m.MaxOutputTokens > 10_000_000 {
		return invalid("context_window and max_output_tokens must be 0 (unknown) or positive")
	}
	setF := func(dst **float64, v *float64, clear bool) {
		if clear {
			*dst = nil
		} else if v != nil {
			x := *v
			*dst = &x
		}
	}
	setF(&m.Temperature, in.Temperature, in.ClearTemperature)
	setF(&m.PriceInput, in.PriceInput, in.ClearPriceInput)
	setF(&m.PriceOutput, in.PriceOutput, in.ClearPriceOutput)
	setF(&m.PriceCached, in.PriceCached, in.ClearPriceCached)
	if t := m.Temperature; t != nil && (math.IsNaN(*t) || *t < 0 || *t > 2) {
		return invalid("temperature must be between 0 and 2")
	}
	if in.PriceCurrency != nil {
		m.PriceCurrency = strings.ToUpper(strings.TrimSpace(*in.PriceCurrency))
	}
	if m.PriceCurrency != CurrencyUSD && m.PriceCurrency != CurrencyINR {
		return invalid("price_currency must be USD or INR")
	}
	for _, p := range []*float64{m.PriceInput, m.PriceOutput, m.PriceCached} {
		if p != nil && (math.IsNaN(*p) || *p < 0 || *p > 100_000) {
			return invalid("prices must be between 0 and 100000 per million tokens")
		}
	}
	if in.Tools != nil {
		m.Tools = *in.Tools
	}
	if in.Vision != nil {
		m.Vision = *in.Vision
	}
	if in.Request != nil {
		for k := range in.Request {
			if llm.Reserved[k] {
				return invalid("request can't set %q", k)
			}
		}
		b, err := json.Marshal(in.Request)
		if err != nil || len(b) > 8<<10 {
			return invalid("request must be a JSON object of at most 8 KiB")
		}
		m.Request = in.Request
	}
	return nil
}

// ---- defaults ----

// Default is the model a profile uses, and the one it falls back to when
// that model fails before answering.
type Default struct {
	Profile    string
	ModelID    *int64
	FallbackID *int64
}

func validProfile(p string) bool {
	for _, q := range Profiles {
		if p == q {
			return true
		}
	}
	return false
}

// Defaults lists every profile, set or not, in Profiles order.
func (s *Service) Defaults(ctx context.Context) ([]Default, error) {
	out := make([]Default, 0, len(Profiles))
	for _, p := range Profiles {
		d, err := s.Default(ctx, p)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, nil
}

func (s *Service) Default(ctx context.Context, profile string) (Default, error) {
	d := Default{Profile: profile}
	if !validProfile(profile) {
		return d, ErrNotFound
	}
	var model, fallback sql.NullInt64
	err := s.db.QueryRowContext(ctx, `SELECT model_id, fallback_id FROM model_defaults WHERE profile = ?`, profile).Scan(&model, &fallback)
	if errors.Is(err, sql.ErrNoRows) {
		return d, nil
	}
	if err != nil {
		return d, err
	}
	if model.Valid {
		d.ModelID = &model.Int64
	}
	if fallback.Valid {
		d.FallbackID = &fallback.Int64
	}
	return d, nil
}

// SetDefault replaces a profile's model and fallback; nil clears either.
func (s *Service) SetDefault(ctx context.Context, profile string, modelID, fallbackID *int64) (Default, error) {
	if !validProfile(profile) {
		return Default{}, ErrNotFound
	}
	if fallbackID != nil && modelID == nil {
		return Default{}, invalid("set a model before its fallback")
	}
	if fallbackID != nil && *fallbackID == *modelID {
		return Default{}, invalid("the fallback must be a different model")
	}
	for _, id := range []*int64{modelID, fallbackID} {
		if id == nil {
			continue
		}
		if _, err := s.Model(ctx, *id); errors.Is(err, ErrNotFound) {
			return Default{}, invalid("no such model: %d", *id)
		} else if err != nil {
			return Default{}, err
		}
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO model_defaults (profile, model_id, fallback_id, updated_at) VALUES (?, ?, ?, ?)
		ON CONFLICT (profile) DO UPDATE SET model_id = excluded.model_id, fallback_id = excluded.fallback_id, updated_at = excluded.updated_at`,
		profile, modelID, fallbackID, s.now().Unix())
	if err != nil {
		return Default{}, err
	}
	return s.Default(ctx, profile)
}
