package journal

import (
	"context"
	"database/sql"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/ajay-v11/erid/server/api"
)

func (s *Service) handleEntry(w http.ResponseWriter, r *http.Request) {
	day, ok := pathDay(w, r)
	if !ok {
		return
	}
	var in struct {
		Text *string `json:"text"`
		Base *int64  `json:"base_updated_at"`
	}
	if !decodeLimitedJSON(w, r, &in, 1<<20, "1 MiB") {
		return
	}
	if in.Text == nil {
		s.respondErr(w, "save entry", invalid("valid text is required"))
		return
	}
	saved, err := s.SetEntry(r.Context(), day, *in.Text, in.Base)
	if err != nil {
		s.respondErr(w, "save entry", err)
		return
	}
	// Publish journal.entry_saved here when there are subscribers.
	writeJSON(w, http.StatusOK, saved)
}

func (s *Service) handleMood(w http.ResponseWriter, r *http.Request) {
	day, ok := pathDay(w, r)
	if !ok {
		return
	}
	var in struct {
		Value *int   `json:"value"`
		Word  string `json:"word"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	if in.Value == nil {
		s.respondErr(w, "save mood", invalid("mood must be 0–4 and the note at most 500 characters"))
		return
	}
	m, err := s.SetMood(r.Context(), day, *in.Value, in.Word)
	if err != nil {
		s.respondErr(w, "save mood", err)
		return
	}
	// Publish journal.mood_logged here when there are subscribers.
	writeJSON(w, http.StatusOK, m)
}

func (s *Service) handleDeleteMood(w http.ResponseWriter, r *http.Request) {
	day, ok := pathDay(w, r)
	if !ok || !decodeJSON(w, r, &api.Empty{}) {
		return
	}
	if _, err := s.db.ExecContext(r.Context(), `DELETE FROM moods WHERE day = ?`, day); err != nil {
		s.respondErr(w, "delete mood", err)
		return
	}
	noContent(w)
}

func (s *Service) emptyDay(day string) *api.JournalDay {
	return &api.JournalDay{Day: day, Timezone: s.tz.String(), Moments: []api.JournalMoment{}}
}

func (s *Service) handleDay(w http.ResponseWriter, r *http.Request) {
	day, ok := pathDay(w, r)
	if !ok {
		return
	}
	out, err := s.Day(r.Context(), day)
	if err != nil {
		s.respondErr(w, "read day", err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// Read all three record types in one snapshot, including for export.
func (s *Service) readDays(ctx context.Context, from, to string) (map[string]*api.JournalDay, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	days := make(map[string]*api.JournalDay)
	dayFor := func(day string) *api.JournalDay {
		if days[day] == nil {
			days[day] = s.emptyDay(day)
		}
		return days[day]
	}
	rows, err := tx.QueryContext(ctx, `
		SELECT day, text, created_at, updated_at FROM journal_entries WHERE day BETWEEN ? AND ?`, from, to)
	if err != nil {
		return nil, err
	}
	if err := eachRow(rows, func() error {
		var e api.JournalEntry
		if err := rows.Scan(&e.Day, &e.Text, &e.CreatedAt, &e.UpdatedAt); err != nil {
			return err
		}
		dayFor(e.Day).Entry = &e
		return nil
	}); err != nil {
		return nil, err
	}
	rows, err = tx.QueryContext(ctx, `SELECT day, value, word, updated_at FROM moods WHERE day BETWEEN ? AND ?`, from, to)
	if err != nil {
		return nil, err
	}
	if err := eachRow(rows, func() error {
		var m api.JournalMood
		if err := rows.Scan(&m.Day, &m.Value, &m.Word, &m.UpdatedAt); err != nil {
			return err
		}
		dayFor(m.Day).Mood = &m
		return nil
	}); err != nil {
		return nil, err
	}
	rows, err = tx.QueryContext(ctx, `SELECT `+momentColumns+` FROM moments WHERE day BETWEEN ? AND ? ORDER BY day, at, id`, from, to)
	if err != nil {
		return nil, err
	}
	if err := eachRow(rows, func() error {
		m, err := scanMoment(rows)
		if err != nil {
			return err
		}
		d := dayFor(m.Day)
		d.Moments = append(d.Moments, m)
		return nil
	}); err != nil {
		return nil, err
	}
	return days, tx.Commit()
}

func eachRow(rows *sql.Rows, scan func() error) error {
	defer rows.Close()
	for rows.Next() {
		if err := scan(); err != nil {
			return err
		}
	}
	return rows.Err()
}

func (s *Service) handleDays(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	out, err := s.Days(r.Context(), q.Get("from"), q.Get("to"))
	if err != nil {
		s.respondErr(w, "list days", err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Service) summaries(ctx context.Context, from, to string) ([]api.JournalDaySummary, error) {
	rows, err := s.db.QueryContext(ctx, `
		WITH moment_days AS (
			SELECT day, text, count(*) OVER (PARTITION BY day) AS total,
				row_number() OVER (PARTITION BY day ORDER BY text = '', at, id) AS first
			FROM moments WHERE day BETWEEN ?1 AND ?2
		), days AS (
			SELECT day FROM journal_entries WHERE day BETWEEN ?1 AND ?2
			UNION SELECT day FROM moods WHERE day BETWEEN ?1 AND ?2
			UNION SELECT day FROM moment_days
		)
		SELECT d.day, e.day IS NOT NULL, substr(coalesce(e.text, md.text, ''), 1, 513),
			m.value, m.word, m.updated_at, coalesce(md.total, 0)
		FROM days d
		LEFT JOIN journal_entries e ON e.day = d.day
		LEFT JOIN moods m ON m.day = d.day
		LEFT JOIN moment_days md ON md.day = d.day AND md.first = 1
		ORDER BY d.day DESC`, from, to)
	if err != nil {
		return nil, err
	}
	out := []api.JournalDaySummary{}
	err = eachRow(rows, func() error {
		var d api.JournalDaySummary
		var value sql.NullInt64
		var word sql.NullString
		var updatedAt sql.NullInt64
		if err := rows.Scan(&d.Day, &d.HasEntry, &d.Snippet, &value, &word, &updatedAt, &d.MomentCount); err != nil {
			return err
		}
		if value.Valid {
			d.Mood = &api.JournalMood{Day: d.Day, Value: int(value.Int64), Word: word.String, UpdatedAt: updatedAt.Int64}
		}
		runes := []rune(strings.Join(strings.Fields(d.Snippet), " "))
		if len(runes) > 160 {
			runes = append(runes[:159], '…')
		} else if utf8.RuneCountInString(d.Snippet) > 512 {
			runes = append(runes[:min(159, len(runes))], '…')
		}
		d.Snippet = string(runes)
		out = append(out, d)
		return nil
	})
	return out, err
}

func (s *Service) handleSearch(w http.ResponseWriter, r *http.Request) {
	out, err := s.Search(r.Context(), r.URL.Query().Get("q"))
	if err != nil {
		s.respondErr(w, "search", err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Service) search(ctx context.Context, query string) ([]api.JournalSearchHit, error) {
	out := []api.JournalSearchHit{}
	// Quote each word so input can never introduce FTS operators.
	words := strings.Fields(query)
	for i, word := range words {
		words[i] = `"` + strings.ReplaceAll(word, `"`, `""`) + `"*`
	}
	rows, err := s.db.QueryContext(ctx, `
		WITH matches AS MATERIALIZED (
			SELECT rowid, day, rank, snippet(journal_fts, 3, char(1), char(2), '…', 18) AS excerpt
			FROM journal_fts WHERE journal_fts MATCH ?
		), ranked AS (
			SELECT *, row_number() OVER (PARTITION BY day ORDER BY rank, rowid) AS best FROM matches
		)
		SELECT day, excerpt FROM ranked WHERE best = 1 ORDER BY rank, day DESC LIMIT 30`, strings.Join(words, " AND "))
	if err != nil {
		return nil, err
	}
	err = eachRow(rows, func() error {
		var hit api.JournalSearchHit
		var excerpt string
		if err := rows.Scan(&hit.Day, &excerpt); err != nil {
			return err
		}
		hit.Snippet = snippetParts(excerpt)
		out = append(out, hit)
		return nil
	})
	return out, err
}

func snippetParts(excerpt string) []api.JournalSnippetPart {
	parts := []api.JournalSnippetPart{}
	highlighted := false
	for _, text := range strings.FieldsFunc(excerpt, func(r rune) bool { return r == 1 || r == 2 }) {
		start := strings.Index(excerpt, text)
		for _, marker := range excerpt[:start] {
			highlighted = marker == 1
		}
		parts = append(parts, api.JournalSnippetPart{Text: text, Highlighted: highlighted})
		excerpt = excerpt[start+len(text):]
	}
	return parts
}
