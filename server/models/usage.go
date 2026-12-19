package models

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"strings"
	"time"
	"unicode/utf8"
)

// Usage is one request in the usage log.
type Usage struct {
	At           time.Time
	Profile      string
	ChatID       string
	Provider     string
	ModelID      int64 // 0 if not from the catalogue
	Model        string
	TokensIn     int // the whole prompt, cached tokens included
	TokensOut    int
	TokensCached int
	CostUSD      float64
	CostSource   string // provider, prices or none
	Latency      time.Duration
	Error        string
}

// Record writes one usage row. The private profile's chat ID is never
// stored, and errors are cut to 300 characters.
func (s *Service) Record(ctx context.Context, u Usage) error {
	if u.At.IsZero() {
		u.At = s.now()
	}
	if u.Profile == "" {
		return errors.New("models: usage needs a profile")
	}
	if u.Profile == ProfilePrivate {
		u.ChatID = ""
	}
	switch u.CostSource {
	case "provider", "prices":
	default:
		u.CostSource = "none"
	}
	if math.IsNaN(u.CostUSD) || u.CostUSD < 0 {
		u.CostUSD = 0
	}
	var chat, modelID, errText any
	if u.ChatID != "" {
		chat = u.ChatID
	}
	if u.ModelID != 0 {
		modelID = u.ModelID
	}
	if u.Error != "" {
		errText = cut(u.Error, 300)
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO usage (at, profile, chat_id, provider, model_id, model,
		tokens_in, tokens_out, tokens_cached, cost_usd, cost_source, latency_ms, error)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		u.At.UnixMilli(), u.Profile, chat, u.Provider, modelID, u.Model,
		u.TokensIn, u.TokensOut, u.TokensCached, u.CostUSD, u.CostSource, u.Latency.Milliseconds(), errText)
	return err
}

func cut(s string, n int) string {
	s = strings.ToValidUTF8(s, "")
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n]) + "…"
}

// Totals add up a set of usage rows.
type Totals struct {
	Requests     int
	Errors       int
	TokensIn     int64
	TokensOut    int64
	TokensCached int64
	CostUSD      float64
}

type ModelTotals struct {
	ModelID  *int64
	Provider string
	Model    string
	Totals
}

type ChatTotals struct {
	ChatID string
	Totals
}

// Budget is the monthly budget and how much of it is spent. Warn is set at
// 80% and stays set past 100% (Over).
type Budget struct {
	MonthlyUSD *float64
	SpentUSD   float64
	Fraction   *float64
	Warn       bool
	Over       bool
}

// BudgetWarnAt is the share of the budget that raises the warning.
const BudgetWarnAt = 0.8

type Summary struct {
	Day       string // YYYY-MM-DD, owner's timezone
	Month     string // YYYY-MM
	Today     Totals
	ThisMonth Totals
	PerModel  []ModelTotals // this month, most expensive first
	TopChats  []ChatTotals  // this month, most expensive first, up to 10
	Budget    Budget
}

const totalsCols = `count(*), count(error), coalesce(sum(tokens_in), 0), coalesce(sum(tokens_out), 0),
	coalesce(sum(tokens_cached), 0), coalesce(sum(cost_usd), 0)`

func (t *Totals) dest() []any {
	return []any{&t.Requests, &t.Errors, &t.TokensIn, &t.TokensOut, &t.TokensCached, &t.CostUSD}
}

// Summary reports today, this month, per model, the top chats and the
// budget, by the owner's calendar.
func (s *Service) Summary(ctx context.Context) (Summary, error) {
	now := s.now().In(s.tz)
	dayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, s.tz)
	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, s.tz)
	monthEnd := monthStart.AddDate(0, 1, 0)
	sum := Summary{Day: dayStart.Format(time.DateOnly), Month: monthStart.Format("2006-01"), PerModel: []ModelTotals{}, TopChats: []ChatTotals{}}

	if err := s.db.QueryRowContext(ctx, `SELECT `+totalsCols+` FROM usage WHERE at >= ? AND at < ?`,
		dayStart.UnixMilli(), dayStart.AddDate(0, 0, 1).UnixMilli()).Scan(sum.Today.dest()...); err != nil {
		return sum, err
	}
	from, to := monthStart.UnixMilli(), monthEnd.UnixMilli()
	if err := s.db.QueryRowContext(ctx, `SELECT `+totalsCols+` FROM usage WHERE at >= ? AND at < ?`, from, to).
		Scan(sum.ThisMonth.dest()...); err != nil {
		return sum, err
	}

	rows, err := s.db.QueryContext(ctx, `SELECT model_id, provider, model, `+totalsCols+` FROM usage
		WHERE at >= ? AND at < ? GROUP BY model_id, provider, model ORDER BY sum(cost_usd) DESC, count(*) DESC`, from, to)
	if err != nil {
		return sum, err
	}
	for rows.Next() {
		var mt ModelTotals
		var id sql.NullInt64
		if err := rows.Scan(append([]any{&id, &mt.Provider, &mt.Model}, mt.dest()...)...); err != nil {
			rows.Close()
			return sum, err
		}
		if id.Valid {
			mt.ModelID = &id.Int64
		}
		sum.PerModel = append(sum.PerModel, mt)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return sum, err
	}

	rows, err = s.db.QueryContext(ctx, `SELECT chat_id, `+totalsCols+` FROM usage
		WHERE at >= ? AND at < ? AND chat_id IS NOT NULL GROUP BY chat_id ORDER BY sum(cost_usd) DESC, count(*) DESC LIMIT 10`, from, to)
	if err != nil {
		return sum, err
	}
	for rows.Next() {
		var ct ChatTotals
		if err := rows.Scan(append([]any{&ct.ChatID}, ct.dest()...)...); err != nil {
			rows.Close()
			return sum, err
		}
		sum.TopChats = append(sum.TopChats, ct)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return sum, err
	}

	limit, err := s.BudgetLimit(ctx)
	if err != nil {
		return sum, err
	}
	sum.Budget = budget(limit, sum.ThisMonth.CostUSD)
	return sum, nil
}

func budget(limit *float64, spent float64) Budget {
	b := Budget{MonthlyUSD: limit, SpentUSD: spent}
	if limit == nil {
		return b
	}
	if *limit == 0 {
		b.Warn, b.Over = spent > 0, spent > 0
		return b
	}
	f := spent / *limit
	b.Fraction = &f
	b.Warn = f >= BudgetWarnAt
	b.Over = f >= 1
	return b
}

// BudgetLimit is the monthly budget in USD, or nil when none is set.
func (s *Service) BudgetLimit(ctx context.Context) (*float64, error) {
	var v sql.NullFloat64
	err := s.db.QueryRowContext(ctx, `SELECT monthly_usd FROM model_budget WHERE id = 1`).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return nf(v), nil
}

// SetBudget sets the monthly budget in USD; nil removes it.
func (s *Service) SetBudget(ctx context.Context, monthlyUSD *float64) error {
	if v := monthlyUSD; v != nil && (math.IsNaN(*v) || *v < 0 || *v > 1_000_000) {
		return invalid("monthly_usd must be between 0 and 1000000")
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO model_budget (id, monthly_usd, updated_at) VALUES (1, ?, ?)
		ON CONFLICT (id) DO UPDATE SET monthly_usd = excluded.monthly_usd, updated_at = excluded.updated_at`,
		monthlyUSD, s.now().Unix())
	return err
}
