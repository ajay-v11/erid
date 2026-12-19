package plans

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/ajay-v11/erid/server/api"
)

const ritualColumns = `kind, period, answers, choice, note, updated_at, completed_at`

func scanRitual(row scanner) (api.PlansRitual, error) {
	var out api.PlansRitual
	var raw string
	if err := row.Scan(&out.Kind, &out.Period, &raw, &out.Choice, &out.Note, &out.UpdatedAt, &out.CompletedAt); err != nil {
		return out, err
	}
	decoder := json.NewDecoder(strings.NewReader(raw))
	decoder.UseNumber()
	err := decoder.Decode(&out.Answers)
	return out, err
}

func (w work) ritual(kind api.PlansRitualKind, key string) (api.PlansRitual, error) {
	return scanRitual(w.row(`SELECT `+ritualColumns+` FROM plans_rituals WHERE kind = ? AND period = ?`, kind, key))
}

func (w work) optionalRitual(kind api.PlansRitualKind, key string) (*api.PlansRitual, error) {
	out, err := w.ritual(kind, key)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return &out, err
}

func ritualKey(kind api.PlansRitualKind, key string) error {
	var err error
	switch kind {
	case "evening":
		_, err = parseDay(key)
	case "week-checkin", "week-review":
		_, err = parseWeek(key)
	case "month-review":
		_, err = parseMonth(key)
	case "phase-end":
		_, err = parseID(key)
	default:
		err = invalid("unknown ritual kind")
	}
	return err
}

// Ritual returns a saved ritual: kind is evening (period YYYY-MM-DD),
// week-checkin or week-review (YYYY-Www), month-review (YYYY-MM) or
// phase-end (phase ID).
func (s *Service) Ritual(ctx context.Context, kind api.PlansRitualKind, period string) (api.PlansRitual, error) {
	if err := ritualKey(kind, period); err != nil {
		return api.PlansRitual{}, err
	}
	return run(s, ctx, func(w work) (api.PlansRitual, error) { return w.ritual(kind, period) })
}

func getRitual(s *Service, r *http.Request) (any, error) {
	return s.Ritual(r.Context(), api.PlansRitualKind(r.PathValue("kind")), r.PathValue("period"))
}

func saveRitual(s *Service, r *http.Request) (any, error) {
	kind, key := api.PlansRitualKind(r.PathValue("kind")), r.PathValue("period")
	if err := ritualKey(kind, key); err != nil {
		return nil, err
	}
	in, err := body[api.PlansRitualInput](r)
	if err != nil {
		return nil, err
	}
	if in.Answers == nil || !textOK(value(in.Note, ""), 8000) || !textOK(value(in.Choice, ""), 120) {
		return nil, invalid("valid ritual answers, note and choice are required")
	}
	return run(s, r.Context(), func(w work) (api.PlansRitual, error) { return w.saveRitual(kind, key, in) })
}

func (w work) saveRitual(kind api.PlansRitualKind, key string, in api.PlansRitualInput) (api.PlansRitual, error) {
	if kind == "phase-end" {
		var end string
		if err := w.row(`SELECT end FROM plans_phases WHERE id = ?`, key).Scan(&end); err != nil {
			return api.PlansRitual{}, err
		}
		if value(in.Completed, true) && dayKey(w.now) < end {
			return api.PlansRitual{}, conflict("phase end cannot complete before the last day")
		}
	}
	// Use the original JSON values in storage; nested objects, arrays and
	// exact JSON numbers survive round trips.
	answers, err := json.Marshal(in.Answers)
	if err != nil {
		return api.PlansRitual{}, err
	}
	out, err := scanRitual(w.row(`INSERT INTO plans_rituals (kind, period, answers, choice, note, updated_at, completed_at)
		VALUES (?1, ?2, ?3, ?4, ?5, ?6, CASE WHEN ?7 THEN ?6 END)
		ON CONFLICT (kind, period) DO UPDATE SET
			updated_at = CASE WHEN answers <> excluded.answers OR choice IS NOT excluded.choice OR note IS NOT excluded.note
				OR (completed_at IS NULL) <> (excluded.completed_at IS NULL) THEN excluded.updated_at ELSE updated_at END,
			answers = excluded.answers, choice = excluded.choice, note = excluded.note,
			completed_at = CASE WHEN ?7 THEN coalesce(completed_at, excluded.completed_at) END
		RETURNING `+ritualColumns, kind, key, string(answers), in.Choice, in.Note, w.now.Unix(), value(in.Completed, true)))
	// Queue plans.day_closed, plans.week_closed and plans.month_closed on
	// first completion of evening, week-review and month-review respectively.
	return out, err
}
