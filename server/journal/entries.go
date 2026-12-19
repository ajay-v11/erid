package journal

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/ajay-v11/erid/server/api"
)

// ErrInvalid matches input the journal refuses (a bad date, text or mood).
var ErrInvalid = errors.New("journal: invalid input")

func (e *requestError) Is(target error) bool { return target == ErrInvalid && e.status == 400 }

// Day returns one day's entry, mood and moments (YYYY-MM-DD).
func (s *Service) Day(ctx context.Context, day string) (api.JournalDay, error) {
	if !validDay(day) {
		return api.JournalDay{}, invalid("day must be a valid YYYY-MM-DD date")
	}
	days, err := s.readDays(ctx, day, day)
	if err != nil {
		return api.JournalDay{}, err
	}
	if out := days[day]; out != nil {
		return *out, nil
	}
	return *s.emptyDay(day), nil
}

// Days returns summaries of the days in from–to that have anything written,
// newest first: mood, the start of the entry (or first moment) and the
// moment count.
func (s *Service) Days(ctx context.Context, from, to string) ([]api.JournalDaySummary, error) {
	if !validDay(from) || !validDay(to) || from > to {
		return nil, invalid("from and to must be valid YYYY-MM-DD dates in order")
	}
	return s.summaries(ctx, from, to)
}

// Search finds days whose entry or moments contain every word of q as a
// prefix; up to 30 days with highlighted snippets.
func (s *Service) Search(ctx context.Context, q string) ([]api.JournalSearchHit, error) {
	query := strings.TrimSpace(q)
	if !utf8.ValidString(query) || !validText(query) || utf8.RuneCountInString(query) > 200 {
		return nil, invalid("q must be valid text of at most 200 characters")
	}
	if query == "" {
		return []api.JournalSearchHit{}, nil
	}
	return s.search(ctx, query)
}

// EntrySaved answers an entry write. Text is set only when appended text the
// writer had not seen was added back to what it sent.
type EntrySaved struct {
	UpdatedAt int64   `json:"updated_at"`
	Text      *string `json:"text,omitempty"`
}

// SetEntry replaces a day's entry; blank text deletes it. base is the
// updated_at of the entry the writer's text started from. With a base, text
// appended (AppendEntry) after it and missing from text is added back, so a
// stale draft can't erase it. Without one the last write wins.
func (s *Service) SetEntry(ctx context.Context, day, text string, base *int64) (EntrySaved, error) {
	if !validDay(day) {
		return EntrySaved{}, invalid("day must be a valid YYYY-MM-DD date")
	}
	if !validText(text) || len(text) > maxEntryBytes {
		return EntrySaved{}, invalid("valid text is required")
	}
	return inTx(s, ctx, func(tx *sql.Tx) (EntrySaved, error) { return s.setEntry(ctx, tx, day, text, base) })
}

// The PUT body limit is 1 MiB of JSON; appends keep the entry under it.
const maxEntryBytes = 1 << 20

func (s *Service) setEntry(ctx context.Context, tx *sql.Tx, day, text string, base *int64) (EntrySaved, error) {
	sent := text
	if base != nil {
		// Don't resurrect paragraphs removed by an editor that saw them.
		rows, err := tx.QueryContext(ctx, `SELECT a.text FROM journal_appends a
			JOIN journal_entries e ON e.day = a.day
			WHERE a.day = ? AND a.at > ? AND instr(e.text, a.text) > 0 ORDER BY a.id`, day, *base)
		if err != nil {
			return EntrySaved{}, err
		}
		if err := eachRow(rows, func() error {
			var added string
			if err := rows.Scan(&added); err != nil {
				return err
			}
			if !strings.Contains(text, strings.TrimSpace(added)) {
				text = joinEntry(text, added)
			}
			return nil
		}); err != nil {
			return EntrySaved{}, err
		}
	}
	if len(text) > maxEntryBytes {
		return EntrySaved{}, invalid("the merged entry would be over 1 MiB")
	}
	out := EntrySaved{UpdatedAt: s.now().Unix()}
	if text != sent {
		out.Text = &text
	}
	if strings.TrimSpace(text) == "" {
		_, err := tx.ExecContext(ctx, `DELETE FROM journal_entries WHERE day = ?`, day)
		return out, err
	}
	// updated_at never goes back, so it stays after every append's.
	err := tx.QueryRowContext(ctx, `
		INSERT INTO journal_entries (day, text, created_at, updated_at) VALUES (?, ?, ?, ?)
		ON CONFLICT (day) DO UPDATE SET
			updated_at = CASE WHEN text = excluded.text THEN updated_at ELSE max(updated_at, excluded.updated_at) END,
			text = excluded.text
		RETURNING updated_at`, day, text, out.UpdatedAt, out.UpdatedAt).Scan(&out.UpdatedAt)
	return out, err
}

func joinEntry(text, added string) string {
	text = strings.TrimRight(text, " \t\r\n")
	if text == "" {
		return added
	}
	return text + "\n\n" + added
}

// AppendEntry adds a paragraph to the end of a day's entry, creating it if
// needed, in one transaction. A later save from an editor that started
// before the append keeps it (see SetEntry).
func (s *Service) AppendEntry(ctx context.Context, day, text string) (api.JournalEntry, error) {
	if !validDay(day) {
		return api.JournalEntry{}, invalid("day must be a valid YYYY-MM-DD date")
	}
	return inTx(s, ctx, func(tx *sql.Tx) (api.JournalEntry, error) { return s.appendEntry(ctx, tx, day, text) })
}

func (s *Service) appendEntry(ctx context.Context, tx *sql.Tx, day, text string) (api.JournalEntry, error) {
	text = strings.TrimSpace(text)
	if text == "" || !validText(text) || utf8.RuneCountInString(text) > 20000 {
		return api.JournalEntry{}, invalid("appended text must be 1–20000 characters")
	}
	now := s.now().Unix()
	e := api.JournalEntry{Day: day, CreatedAt: now}
	err := tx.QueryRowContext(ctx, `SELECT text, created_at, updated_at FROM journal_entries WHERE day = ?`, day).
		Scan(&e.Text, &e.CreatedAt, &e.UpdatedAt)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return e, err
	}
	var last int64
	if err := tx.QueryRowContext(ctx, `SELECT coalesce(max(at), 0) FROM journal_appends WHERE day = ?`, day).Scan(&last); err != nil {
		return e, err
	}
	e.Text = joinEntry(e.Text, text)
	if len(e.Text) > maxEntryBytes {
		return e, invalid("the entry would be over 1 MiB")
	}
	// Strictly after every earlier write, so a base can tell them apart.
	e.UpdatedAt = max(now, e.UpdatedAt+1, last+1)
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO journal_entries (day, text, created_at, updated_at) VALUES (?, ?, ?, ?)
		ON CONFLICT (day) DO UPDATE SET text = excluded.text, updated_at = excluded.updated_at`,
		day, e.Text, e.CreatedAt, e.UpdatedAt); err != nil {
		return e, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO journal_appends (day, text, at) VALUES (?, ?, ?)`, day, text, e.UpdatedAt); err != nil {
		return e, err
	}
	// An editor open for a month is not a case worth keeping rows for.
	_, err = tx.ExecContext(ctx, `DELETE FROM journal_appends WHERE at < ?`, now-30*24*60*60)
	return e, err
}

// SetMood saves a day's mood: value 0–4 (Heavy, Low, Okay, Good, Bright)
// and an optional word or line.
func (s *Service) SetMood(ctx context.Context, day string, value int, word string) (api.JournalMood, error) {
	if !validDay(day) {
		return api.JournalMood{}, invalid("day must be a valid YYYY-MM-DD date")
	}
	return inTx(s, ctx, func(tx *sql.Tx) (api.JournalMood, error) { return s.setMood(ctx, tx, day, value, word) })
}

func (s *Service) setMood(ctx context.Context, tx *sql.Tx, day string, value int, word string) (api.JournalMood, error) {
	if value < 0 || value > 4 || !validText(word) || utf8.RuneCountInString(word) > 500 {
		return api.JournalMood{}, invalid("mood must be 0–4 and the note at most 500 characters")
	}
	m := api.JournalMood{Day: day, Value: value, Word: word, UpdatedAt: s.now().Unix()}
	_, err := tx.ExecContext(ctx, `
		INSERT INTO moods (day, value, word, updated_at) VALUES (?, ?, ?, ?)
		ON CONFLICT (day) DO UPDATE SET value = excluded.value, word = excluded.word, updated_at = excluded.updated_at`,
		m.Day, m.Value, m.Word, m.UpdatedAt)
	return m, err
}

// inTx holds SQLite's single connection only for fn.
func inTx[T any](s *Service, ctx context.Context, fn func(*sql.Tx) (T, error)) (T, error) {
	var zero T
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return zero, err
	}
	defer tx.Rollback()
	out, err := fn(tx)
	if err != nil {
		return zero, err
	}
	return out, tx.Commit()
}
