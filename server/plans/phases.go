package plans

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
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

func getCurrentPhase(w work, _ *http.Request) (any, error) {
	p, err := w.openPhase()
	if err != nil || p == nil {
		return api.PlansCurrentPhase{}, err
	}
	out, err := w.phaseView(*p)
	return api.PlansCurrentPhase{Phase: &out}, err
}

func getPhase(w work, r *http.Request) (any, error) {
	id, err := parseID(r.PathValue("id"))
	if err != nil {
		return nil, err
	}
	p, err := scanPhase(w.row(`SELECT `+phaseColumns+` FROM plans_phases WHERE id = ?`, id))
	if err != nil {
		return nil, err
	}
	return w.phaseView(p)
}

func createPhase(w work, r *http.Request) (any, error) {
	in, err := body[api.PlansPhaseInput](r)
	if err != nil {
		return nil, err
	}
	start, err := parseDay(in.Start)
	if err != nil {
		return nil, err
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || !textOK(in.Name, 120) || in.Weeks < 1 || in.Weeks > 52 {
		return nil, invalid("phase requires a name and length of 1–52 weeks")
	}
	end := start.AddDate(0, 0, in.Weeks*7-1)
	if end.Year() > 9999 {
		return nil, invalid("phase end is outside the supported date range")
	}
	targets, err := normalizeTargets(value(in.Targets, []api.PlansTargetInput{}))
	if err != nil {
		return nil, err
	}
	p, err := w.openPhase()
	if err != nil {
		return nil, err
	}
	if p != nil {
		if p.Name == in.Name && p.Start == in.Start && p.Weeks == in.Weeks && p.rawTargets == string(targets) {
			return w.phaseView(*p)
		}
		return nil, conflict("the open phase is locked")
	}
	var overlaps bool
	if err := w.row(`SELECT EXISTS (SELECT 1 FROM plans_phases WHERE start <= ? AND end >= ?)`,
		dayKey(end), in.Start).Scan(&overlaps); err != nil {
		return nil, err
	}
	if overlaps {
		return nil, conflict("phase dates overlap an existing phase")
	}
	if err := w.validateTargetRefs(targets, nil); err != nil {
		return nil, err
	}
	created, err := scanPhase(w.row(`INSERT INTO plans_phases (name, start, end, weeks, targets)
		VALUES (?, ?, ?, ?, ?) RETURNING `+phaseColumns, in.Name, in.Start, dayKey(end), in.Weeks, string(targets)))
	if err != nil {
		return nil, err
	}
	return w.phaseView(created)
}

func closePhase(w work, r *http.Request) (any, error) {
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
	p, err := scanPhase(w.row(`SELECT `+phaseColumns+` FROM plans_phases WHERE id = ?`, id))
	if err != nil {
		return nil, err
	}
	if p.ClosedAt != nil {
		if note != value(p.EndNote, "") {
			return nil, conflict("phase is already closed")
		}
		return w.phaseView(p)
	}
	if dayKey(w.now) < p.End {
		return nil, conflict("phase cannot close before its last day")
	}
	closed, err := scanPhase(w.row(`UPDATE plans_phases SET closed_at = ?, end_note = nullif(?, '') WHERE id = ?
		RETURNING `+phaseColumns, w.now.Unix(), note, id))
	if err != nil {
		return nil, err
	}
	// Queue plans.phase_closed for publication after commit.
	return w.phaseView(closed)
}
