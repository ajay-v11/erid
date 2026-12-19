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
	CostAmount   float64 // as billed, in CostCurrency
	CostCurrency string  // USD or INR; empty means INR
	CostSource   string  // provider, prices or none
	Latency      time.Duration
	Error        string
}

// Currencies for prices and costs. Erid counts money in rupees.
const (
	CurrencyUSD = "USD"
	CurrencyINR = "INR"
)

// Record writes one usage row with its cost converted to rupees at the
// current USD→INR rate (left unconverted, and counted as such, when no rate
// is set). The private profile's chat ID is never stored, and errors are
// cut to 300 characters.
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
	if math.IsNaN(u.CostAmount) || math.IsInf(u.CostAmount, 0) || u.CostAmount < 0 {
		u.CostAmount = 0
	}
	if u.CostCurrency != CurrencyUSD {
		u.CostCurrency = CurrencyINR
	}
	var costINR any = u.CostAmount
	if u.CostCurrency == CurrencyUSD && u.CostAmount > 0 {
		m, err := s.Money(ctx)
		if err != nil {
			return err
		}
		if m.USDINR == nil {
			costINR = nil
			s.log.Warn("models: no USD→INR rate set; cost left unconverted (erid models set-rate)")
		} else {
			costINR = u.CostAmount * *m.USDINR
		}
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
		tokens_in, tokens_out, tokens_cached, cost_inr, cost_amount, cost_currency, cost_source, latency_ms, error)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		u.At.UnixMilli(), u.Profile, chat, u.Provider, modelID, u.Model,
		u.TokensIn, u.TokensOut, u.TokensCached, costINR, u.CostAmount, u.CostCurrency, u.CostSource,
		u.Latency.Milliseconds(), errText)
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
	CostINR      float64
	Unconverted  int // USD costs logged while no rate was set; not in CostINR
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

// Budget is the monthly budget in rupees and how much of it is spent. Warn
// is set at 80% and stays set past 100% (Over). USDINR is the rate in use.
type Budget struct {
	MonthlyINR *float64
	SpentINR   float64
	Fraction   *float64
	Warn       bool
	Over       bool
	USDINR     *float64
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
	coalesce(sum(tokens_cached), 0), coalesce(sum(cost_inr), 0), count(*) - count(cost_inr)`

func (t *Totals) dest() []any {
	return []any{&t.Requests, &t.Errors, &t.TokensIn, &t.TokensOut, &t.TokensCached, &t.CostINR, &t.Unconverted}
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
		WHERE at >= ? AND at < ? GROUP BY model_id, provider, model ORDER BY coalesce(sum(cost_inr), 0) DESC, count(*) DESC`, from, to)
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
		WHERE at >= ? AND at < ? AND chat_id IS NOT NULL GROUP BY chat_id ORDER BY coalesce(sum(cost_inr), 0) DESC, count(*) DESC LIMIT 10`, from, to)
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

	money, err := s.Money(ctx)
	if err != nil {
		return sum, err
	}
	sum.Budget = budget(money.MonthlyINR, sum.ThisMonth.CostINR)
	sum.Budget.USDINR = money.USDINR
	return sum, nil
}

func budget(limit *float64, spent float64) Budget {
	b := Budget{MonthlyINR: limit, SpentINR: spent}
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

// Money is the owner's money settings: the monthly budget and the USD→INR
// rate, both in rupees and both nil until set.
type Money struct {
	MonthlyINR *float64
	USDINR     *float64
}

func (s *Service) Money(ctx context.Context) (Money, error) {
	var budget, rate sql.NullFloat64
	err := s.db.QueryRowContext(ctx, `SELECT monthly_inr, usd_inr FROM model_money WHERE id = 1`).Scan(&budget, &rate)
	if errors.Is(err, sql.ErrNoRows) {
		return Money{}, nil
	}
	if err != nil {
		return Money{}, err
	}
	return Money{MonthlyINR: nf(budget), USDINR: nf(rate)}, nil
}

// SetBudget sets the monthly budget in rupees; nil removes it.
func (s *Service) SetBudget(ctx context.Context, monthlyINR *float64) error {
	if v := monthlyINR; v != nil && (math.IsNaN(*v) || *v < 0 || *v > 100_000_000) {
		return invalid("monthly_inr must be between 0 and 100000000")
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO model_money (id, monthly_inr, updated_at) VALUES (1, ?, ?)
		ON CONFLICT (id) DO UPDATE SET monthly_inr = excluded.monthly_inr, updated_at = excluded.updated_at`,
		monthlyINR, s.now().Unix())
	return err
}

// SetUSDINR sets the rupees-per-dollar rate that converts USD prices and
// provider-reported USD costs from now on. Logged rows keep their cost.
func (s *Service) SetUSDINR(ctx context.Context, rate float64) error {
	if math.IsNaN(rate) || rate <= 0 || rate > 10_000 {
		return invalid("usd_inr must be above 0 and at most 10000")
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO model_money (id, usd_inr, updated_at) VALUES (1, ?, ?)
		ON CONFLICT (id) DO UPDATE SET usd_inr = excluded.usd_inr, updated_at = excluded.updated_at`,
		rate, s.now().Unix())
	return err
}
