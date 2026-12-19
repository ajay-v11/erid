package plans

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/ajay-v11/erid/server/api"
)

type phase struct {
	api.PlansPhase
	period
	rawTargets string
}

const phaseColumns = `id, name, start, end, weeks, targets, closed_at, end_note`

func scanPhase(row scanner) (phase, error) {
	var p phase
	err := row.Scan(&p.Id, &p.Name, &p.Start, &p.End, &p.Weeks, &p.rawTargets, &p.ClosedAt, &p.EndNote)
	if err != nil {
		return p, err
	}
	p.start, err = parseDay(p.Start)
	if err != nil {
		return p, err
	}
	p.end, err = parseDay(p.End)
	if err != nil {
		return p, err
	}
	err = json.Unmarshal([]byte(p.rawTargets), &p.targets)
	return p, err
}

func (c calendar) phase(p phase, today time.Time) api.PlansPhase {
	out := p.PlansPhase
	out.TotalDays = p.Weeks * 7
	out.Day = min(out.TotalDays, max(0, int(today.Sub(p.start)/(24*time.Hour))+1))
	out.Targets, out.Score = c.targetScores(p.period, nil, true)
	return out
}

func (w work) phaseView(p phase) (api.PlansPhase, error) {
	c, err := w.calendar(p.start, p.end, true)
	today, _ := parseDay(dayKey(w.now))
	return c.phase(p, today), err
}

func (w work) openPhase() (*phase, error) {
	p, err := scanPhase(w.row(`SELECT ` + phaseColumns + ` FROM plans_phases WHERE closed_at IS NULL`))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return &p, err
}

// CurrentPhase returns the unfinished phase, or nil when there is none.
func (s *Service) CurrentPhase(ctx context.Context) (*api.PlansPhase, error) {
	return run(s, ctx, func(w work) (*api.PlansPhase, error) {
		p, err := w.openPhase()
		if err != nil || p == nil {
			return nil, err
		}
		out, err := w.phaseView(*p)
		return &out, err
	})
}

func getCurrentPhase(s *Service, r *http.Request) (any, error) {
	p, err := s.CurrentPhase(r.Context())
	return api.PlansCurrentPhase{Phase: p}, err
}

func (w work) phaseByID(id int64) (phase, error) {
	return scanPhase(w.row(`SELECT `+phaseColumns+` FROM plans_phases WHERE id = ?`, id))
}

// Phase returns any phase, open or closed, with its scores.
func (s *Service) Phase(ctx context.Context, id int64) (api.PlansPhase, error) {
	return run(s, ctx, func(w work) (api.PlansPhase, error) {
		p, err := w.phaseByID(id)
		if err != nil {
			return api.PlansPhase{}, err
		}
		return w.phaseView(p)
	})
}

func getPhase(s *Service, r *http.Request) (any, error) {
	id, err := parseID(r.PathValue("id"))
	if err != nil {
		return nil, err
	}
	return s.Phase(r.Context(), id)
}

// phaseFields validates a phase write and returns its end day and targets.
func phaseFields(in *api.PlansPhaseInput) (time.Time, []byte, error) {
	start, err := parseDay(in.Start)
	if err != nil {
		return time.Time{}, nil, err
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || !textOK(in.Name, 120) || in.Weeks < 1 || in.Weeks > 52 {
		return time.Time{}, nil, invalid("phase requires a name and length of 1–52 weeks")
	}
	end := start.AddDate(0, 0, in.Weeks*7-1)
	if end.Year() > 9999 {
		return time.Time{}, nil, invalid("phase end is outside the supported date range")
	}
	targets, err := normalizeTargets(value(in.Targets, []api.PlansTargetInput{}))
	return end, targets, err
}

// checkPhaseDates rejects dates that overlap another phase, and unknown target references.
func (w work) checkPhaseDates(id int64, start string, end time.Time, targets []byte) error {
	var overlaps bool
	if err := w.row(`SELECT EXISTS (SELECT 1 FROM plans_phases WHERE id != ? AND start <= ? AND end >= ?)`,
		id, dayKey(end), start).Scan(&overlaps); err != nil {
		return err
	}
	if overlaps {
		return conflict("phase dates overlap an existing phase")
	}
	return w.validateTargetRefs(targets, nil)
}

func (w work) createPhase(in api.PlansPhaseInput) (api.PlansPhase, error) {
	end, targets, err := phaseFields(&in)
	if err != nil {
		return api.PlansPhase{}, err
	}
	p, err := w.openPhase()
	if err != nil {
		return api.PlansPhase{}, err
	}
	if p != nil {
		if p.Name == in.Name && p.Start == in.Start && p.Weeks == in.Weeks && p.rawTargets == string(targets) {
			return w.phaseView(*p)
		}
		return api.PlansPhase{}, conflict("the open phase is locked")
	}
	if err := w.checkPhaseDates(0, in.Start, end, targets); err != nil {
		return api.PlansPhase{}, err
	}
	w.rec.touch("phases", "")
	created, err := scanPhase(w.row(`INSERT INTO plans_phases (name, start, end, weeks, targets)
		VALUES (?, ?, ?, ?, ?) RETURNING `+phaseColumns, in.Name, in.Start, dayKey(end), in.Weeks, string(targets)))
	if err != nil {
		return api.PlansPhase{}, err
	}
	w.rec.created("phase", created.Id)
	return w.phaseView(created)
}

func createPhase(s *Service, r *http.Request) (any, error) {
	in, err := body[api.PlansPhaseInput](r)
	if err != nil {
		return nil, err
	}
	return run(s, r.Context(), func(w work) (api.PlansPhase, error) { return w.createPhase(in) })
}

// waitingPhase loads a phase that may still change: open and not yet at its
// first owner-local day.
func (w work) waitingPhase(id int64) (phase, error) {
	p, err := w.phaseByID(id)
	if err != nil {
		return p, err
	}
	if p.ClosedAt != nil || dayKey(w.now) >= p.Start {
		return p, conflict("the phase has started and is fixed")
	}
	return p, nil
}

func updatePhase(s *Service, r *http.Request) (any, error) {
	id, err := parseID(r.PathValue("id"))
	if err != nil {
		return nil, err
	}
	return run(s, r.Context(), func(w work) (api.PlansPhase, error) {
		p, err := w.waitingPhase(id)
		if err != nil {
			return api.PlansPhase{}, err
		}
		in, err := body[api.PlansPhaseInput](r)
		if err != nil {
			return api.PlansPhase{}, err
		}
		end, targets, err := phaseFields(&in)
		if err != nil {
			return api.PlansPhase{}, err
		}
		if err := w.checkPhaseDates(p.Id, in.Start, end, targets); err != nil {
			return api.PlansPhase{}, err
		}
		updated, err := scanPhase(w.row(`UPDATE plans_phases SET name = ?, start = ?, end = ?, weeks = ?, targets = ?
			WHERE id = ? RETURNING `+phaseColumns, in.Name, in.Start, dayKey(end), in.Weeks, string(targets), p.Id))
		if err != nil {
			return api.PlansPhase{}, err
		}
		return w.phaseView(updated)
	})
}

func cancelPhase(s *Service, r *http.Request) (any, error) {
	id, err := parseID(r.PathValue("id"))
	if err != nil {
		return nil, err
	}
	return run(s, r.Context(), func(w work) (any, error) {
		p, err := w.waitingPhase(id)
		if err != nil {
			return nil, err
		}
		if _, err := body[api.Empty](r); err != nil {
			return nil, err
		}
		if err := w.exec(`DELETE FROM plans_rituals WHERE kind = 'phase-end' AND period = ?`, strconv.FormatInt(p.Id, 10)); err != nil {
			return nil, err
		}
		return nil, w.exec(`DELETE FROM plans_phases WHERE id = ?`, p.Id)
	})
}

func closePhase(s *Service, r *http.Request) (any, error) {
	id, err := parseID(r.PathValue("id"))
	if err != nil {
		return nil, err
	}
	in, err := body[api.PlansClosePhaseInput](r)
	if err != nil {
		return nil, err
	}
	note := value(in.Note, "")
	if !textOK(note, 8000) {
		return nil, invalid("invalid end note")
	}
	return run(s, r.Context(), func(w work) (api.PlansPhase, error) {
		p, err := w.phaseByID(id)
		if err != nil {
			return api.PlansPhase{}, err
		}
		if p.ClosedAt != nil {
			if note != value(p.EndNote, "") {
				return api.PlansPhase{}, conflict("phase is already closed")
			}
			return w.phaseView(p)
		}
		if dayKey(w.now) < p.End {
			return api.PlansPhase{}, conflict("phase cannot close before its last day")
		}
		closed, err := scanPhase(w.row(`UPDATE plans_phases SET closed_at = ?, end_note = nullif(?, '') WHERE id = ?
			RETURNING `+phaseColumns, w.now.Unix(), note, id))
		if err != nil {
			return api.PlansPhase{}, err
		}
		// Queue plans.phase_closed for publication after commit.
		return w.phaseView(closed)
	})
}
