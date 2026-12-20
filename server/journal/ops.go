package journal

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"

	"github.com/ajay-v11/erid/server/api"
)

// Ops are journal changes Rocky proposes or logs, with the same
// Preview / Apply / Undo contract as Planning's ops.
//
//	{"op":"entry.append","day":"2026-12-19","text":"..."}
//	{"op":"entry.set","day":"2026-12-19","text":"..."}   (blank text deletes)
//	{"op":"mood.set","day":"2026-12-19","value":3,"word":"calm"}
//
// "restore" is the undo Apply returns; only Undo accepts it.
type Op struct {
	Op    string     `json:"op"`
	Day   string     `json:"day,omitempty"`
	Text  string     `json:"text,omitempty"`
	Value *int       `json:"value,omitempty"`
	Word  string     `json:"word,omitempty"`
	State []dayState `json:"state,omitempty"`
}

// ErrStale means a day the change touches was written since the preview
// (Apply) or since the apply (Undo).
var ErrStale = errors.New("journal: the day changed since this was proposed")

// OpError is an op the journal refused. Nothing was applied.
type OpError struct {
	Index   int    `json:"index"`
	Op      string `json:"op"`
	Message string `json:"message"`
}

func (e *OpError) Error() string {
	return fmt.Sprintf("journal: op %d (%s): %s", e.Index, e.Op, e.Message)
}

// Fingerprint names the days a change touches and hashes their entry and mood.
type Fingerprint struct {
	Days []string `json:"days"`
	Hash string   `json:"hash"`
}

// Change is one day's entry and mood before and after.
type Change struct {
	Day        string            `json:"day"`
	Before     *api.JournalEntry `json:"before,omitempty"`
	After      *api.JournalEntry `json:"after,omitempty"`
	MoodBefore *api.JournalMood  `json:"mood_before,omitempty"`
	MoodAfter  *api.JournalMood  `json:"mood_after,omitempty"`
}

type Preview struct {
	OK      bool        `json:"ok"`
	Error   *OpError    `json:"error,omitempty"`
	Base    Fingerprint `json:"base"`
	Changes []Change    `json:"changes"`
}

type Result struct {
	Changes []Change    `json:"changes"`
	Undo    []Op        `json:"undo"`
	After   Fingerprint `json:"after"`
}

type dayState struct {
	Day        string            `json:"day"`
	Entry      *api.JournalEntry `json:"entry,omitempty"`
	Mood       *api.JournalMood  `json:"mood,omitempty"`
	LastAppend int64             `json:"last_append"`
}

func checkOps(ops []Op, restore bool) error {
	if len(ops) == 0 || len(ops) > 50 {
		return &OpError{Message: "send between 1 and 50 ops"}
	}
	for i, op := range ops {
		switch op.Op {
		case "entry.append", "entry.set", "mood.set":
			if restore {
				return &OpError{Index: i, Op: op.Op, Message: "undo takes only restore ops"}
			}
			if !validDay(op.Day) {
				return &OpError{Index: i, Op: op.Op, Message: "day must be a valid YYYY-MM-DD date"}
			}
		case "restore":
			if !restore {
				return &OpError{Index: i, Op: op.Op, Message: "restore ops are only for undo"}
			}
		default:
			return &OpError{Index: i, Op: op.Op, Message: "unknown op"}
		}
	}
	return nil
}

func opDays(ops []Op) []string {
	seen := map[string]bool{}
	var days []string
	for _, op := range ops {
		if !seen[op.Day] {
			seen[op.Day] = true
			days = append(days, op.Day)
		}
	}
	sort.Strings(days)
	return days
}

func (s *Service) applyOps(ctx context.Context, tx *sql.Tx, ops []Op) error {
	for i, op := range ops {
		var err error
		switch op.Op {
		case "entry.append":
			_, err = s.appendEntry(ctx, tx, op.Day, op.Text)
		case "entry.set":
			if !validText(op.Text) || len(op.Text) > maxEntryBytes {
				err = invalid("valid text is required")
			} else {
				_, err = s.setEntry(ctx, tx, op.Day, op.Text, nil)
			}
		case "mood.set":
			if op.Value == nil {
				err = invalid("mood must be 0–4 and the note at most 500 characters")
			} else {
				_, err = s.setMood(ctx, tx, op.Day, *op.Value, op.Word)
			}
		}
		var re *requestError
		if errors.As(err, &re) {
			return &OpError{Index: i, Op: op.Op, Message: re.msg}
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) snapshot(ctx context.Context, tx *sql.Tx, days []string) ([]dayState, string, error) {
	out := make([]dayState, len(days))
	for i, day := range days {
		d := dayState{Day: day}
		e := api.JournalEntry{Day: day}
		switch err := tx.QueryRowContext(ctx, `SELECT text, created_at, updated_at FROM journal_entries WHERE day = ?`, day).
			Scan(&e.Text, &e.CreatedAt, &e.UpdatedAt); {
		case err == nil:
			d.Entry = &e
		case !errors.Is(err, sql.ErrNoRows):
			return nil, "", err
		}
		m := api.JournalMood{Day: day}
		switch err := tx.QueryRowContext(ctx, `SELECT value, word, updated_at FROM moods WHERE day = ?`, day).
			Scan(&m.Value, &m.Word, &m.UpdatedAt); {
		case err == nil:
			d.Mood = &m
		case !errors.Is(err, sql.ErrNoRows):
			return nil, "", err
		}
		if err := tx.QueryRowContext(ctx, `SELECT coalesce(max(id), 0) FROM journal_appends WHERE day = ?`, day).
			Scan(&d.LastAppend); err != nil {
			return nil, "", err
		}
		out[i] = d
	}
	// LastAppend is left out of the hash: an append always changes the entry,
	// and pruning old appends on other days must not make this day stale.
	hashed := make([]dayState, len(out))
	for i, d := range out {
		d.LastAppend = 0
		hashed[i] = d
	}
	raw, err := json.Marshal(hashed)
	sum := sha256.Sum256(raw)
	return out, hex.EncodeToString(sum[:16]), err
}

func changes(before, after []dayState) []Change {
	out := make([]Change, len(before))
	for i := range before {
		out[i] = Change{Day: before[i].Day, Before: before[i].Entry, After: after[i].Entry,
			MoodBefore: before[i].Mood, MoodAfter: after[i].Mood}
	}
	return out
}

// Preview applies ops in a transaction that always rolls back.
func (s *Service) Preview(ctx context.Context, ops []Op) (Preview, error) {
	if err := checkOps(ops, false); err != nil {
		return Preview{Error: err.(*OpError), Changes: []Change{}}, nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Preview{}, err
	}
	defer tx.Rollback()
	days := opDays(ops)
	before, hash, err := s.snapshot(ctx, tx, days)
	if err != nil {
		return Preview{}, err
	}
	out := Preview{Base: Fingerprint{Days: days, Hash: hash}, Changes: []Change{}}
	if err := s.applyOps(ctx, tx, ops); err != nil {
		if !errors.As(err, &out.Error) {
			return Preview{}, err
		}
		return out, nil
	}
	after, _, err := s.snapshot(ctx, tx, days)
	if err != nil {
		return Preview{}, err
	}
	out.OK, out.Changes = true, changes(before, after)
	return out, nil
}

// Apply runs ops all or none. With a base from Preview it returns ErrStale
// when a touched day changed; a zero base skips the check (logs that apply
// at once).
func (s *Service) Apply(ctx context.Context, ops []Op, base Fingerprint) (Result, error) {
	if err := checkOps(ops, false); err != nil {
		return Result{}, err
	}
	return inTx(s, ctx, func(tx *sql.Tx) (Result, error) {
		days := opDays(ops)
		before, hash, err := s.snapshot(ctx, tx, days)
		if err != nil {
			return Result{}, err
		}
		if base.Hash != "" && (hash != base.Hash || !sameDays(base.Days, days)) {
			return Result{}, ErrStale
		}
		if err := s.applyOps(ctx, tx, ops); err != nil {
			return Result{}, err
		}
		after, afterHash, err := s.snapshot(ctx, tx, days)
		if err != nil {
			return Result{}, err
		}
		return Result{Changes: changes(before, after), Undo: []Op{{Op: "restore", State: before}},
			After: Fingerprint{Days: days, Hash: afterHash}}, nil
	})
}

func sameDays(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// Undo puts the touched days back, when they still match after. The entry
// keeps a fresh updated_at so open editors see it as newer.
func (s *Service) Undo(ctx context.Context, undo []Op, after Fingerprint) error {
	if err := checkOps(undo, true); err != nil {
		return err
	}
	_, err := inTx(s, ctx, func(tx *sql.Tx) (struct{}, error) {
		_, hash, err := s.snapshot(ctx, tx, after.Days)
		if err != nil {
			return struct{}{}, err
		}
		if hash != after.Hash {
			return struct{}{}, ErrStale
		}
		now := s.now().Unix()
		for _, op := range undo {
			for _, d := range op.State {
				if err := restoreDay(ctx, tx, d, now); err != nil {
					return struct{}{}, err
				}
			}
		}
		return struct{}{}, nil
	})
	return err
}

func restoreDay(ctx context.Context, tx *sql.Tx, d dayState, now int64) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM journal_appends WHERE day = ? AND id > ?`, d.Day, d.LastAppend); err != nil {
		return err
	}
	var err error
	if d.Entry == nil {
		_, err = tx.ExecContext(ctx, `DELETE FROM journal_entries WHERE day = ?`, d.Day)
	} else {
		_, err = tx.ExecContext(ctx, `
			INSERT INTO journal_entries (day, text, created_at, updated_at) VALUES (?1, ?2, ?3, ?4)
			ON CONFLICT (day) DO UPDATE SET text = excluded.text,
				updated_at = CASE WHEN text = excluded.text THEN updated_at ELSE max(?4, updated_at + 1) END`,
			d.Day, d.Entry.Text, d.Entry.CreatedAt, max(now, d.Entry.UpdatedAt))
	}
	if err != nil {
		return err
	}
	if d.Mood == nil {
		_, err = tx.ExecContext(ctx, `DELETE FROM moods WHERE day = ?`, d.Day)
	} else {
		_, err = tx.ExecContext(ctx, `INSERT INTO moods (day, value, word, updated_at) VALUES (?, ?, ?, ?)
			ON CONFLICT (day) DO UPDATE SET value = excluded.value, word = excluded.word, updated_at = excluded.updated_at`,
			d.Day, d.Mood.Value, d.Mood.Word, d.Mood.UpdatedAt)
	}
	return err
}
