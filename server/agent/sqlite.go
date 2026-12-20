package agent

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/ajay-v11/erid/server/models/llm"
)

// SQLiteStore keeps everything in the server's database, with attachment
// bytes as files in a directory.
type SQLiteStore struct {
	db  *sql.DB
	dir string
	now func() time.Time
}

// NewSQLiteStore uses db (already migrated) and keeps attachment files in
// dir. now may be nil.
func NewSQLiteStore(db *sql.DB, dir string, now func() time.Time) (*SQLiteStore, error) {
	if now == nil {
		now = time.Now
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("agent: attachment directory: %w", err)
	}
	return &SQLiteStore{db: db, dir: dir, now: now}, nil
}

func ms(t time.Time) int64     { return t.UnixMilli() }
func fromMS(v int64) time.Time { return time.UnixMilli(v) }

// tx runs fn in one short transaction.
func (s *SQLiteStore) tx(ctx context.Context, fn func(*sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}

// ---- chats ----

const chatCols = `id, profile, title, mode, model_id, temperature, created_at, updated_at, trashed_at`

type scanner interface{ Scan(...any) error }

func scanChat(r scanner) (Chat, error) {
	var c Chat
	var model sql.NullInt64
	var temp sql.NullFloat64
	var created, updated int64
	var trashed sql.NullInt64
	err := r.Scan(&c.ID, &c.Profile, &c.Title, &c.Mode, &model, &temp, &created, &updated, &trashed)
	if errors.Is(err, sql.ErrNoRows) {
		return c, ErrNotFound
	}
	if err != nil {
		return c, err
	}
	if model.Valid {
		c.ModelID = &model.Int64
	}
	if temp.Valid {
		c.Temperature = &temp.Float64
	}
	c.CreatedAt, c.UpdatedAt = fromMS(created), fromMS(updated)
	if trashed.Valid {
		t := fromMS(trashed.Int64)
		c.TrashedAt = &t
	}
	return c, nil
}

func (s *SQLiteStore) CreateChat(ctx context.Context, c Chat) (Chat, error) {
	now := s.now()
	res, err := s.db.ExecContext(ctx, `INSERT INTO agent_chats (profile, title, mode, model_id, temperature, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`, c.Profile, c.Title, c.Mode, c.ModelID, c.Temperature, ms(now), ms(now))
	if err != nil {
		return Chat{}, err
	}
	id, _ := res.LastInsertId()
	return s.Chat(ctx, id)
}

func (s *SQLiteStore) Chat(ctx context.Context, id int64) (Chat, error) {
	return scanChat(s.db.QueryRowContext(ctx, `SELECT `+chatCols+` FROM agent_chats WHERE id = ?`, id))
}

// visibleCount counts a chat's messages the owner sees, for the list.
const visibleCount = `, (SELECT COUNT(*) FROM agent_messages m WHERE m.chat_id = agent_chats.id AND m.hidden = 0 AND m.role IN ('user', 'assistant'))`

func (s *SQLiteStore) Chats(ctx context.Context, profile string, trashed bool) ([]Chat, error) {
	q := `SELECT ` + chatCols + visibleCount + ` FROM agent_chats WHERE profile = ? AND trashed_at IS NULL ORDER BY updated_at DESC, id DESC`
	if trashed {
		q = `SELECT ` + chatCols + visibleCount + ` FROM agent_chats WHERE profile = ? AND trashed_at IS NOT NULL ORDER BY trashed_at DESC, id DESC`
	}
	rows, err := s.db.QueryContext(ctx, q, profile)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Chat
	for rows.Next() {
		var n int
		c, err := scanChat(counted{rows, &n})
		if err != nil {
			return nil, err
		}
		c.Messages = n
		out = append(out, c)
	}
	return out, rows.Err()
}

// counted scans a chat row followed by its message count.
type counted struct {
	r scanner
	n *int
}

func (c counted) Scan(dest ...any) error { return c.r.Scan(append(dest, c.n)...) }

func (s *SQLiteStore) UpdateChat(ctx context.Context, id int64, p ChatPatch) (Chat, error) {
	sets := []string{"updated_at = ?"}
	args := []any{ms(s.now())}
	if p.Title != nil {
		sets, args = append(sets, "title = ?"), append(args, *p.Title)
	}
	if p.Mode != nil {
		sets, args = append(sets, "mode = ?"), append(args, *p.Mode)
	}
	if p.ClearModel {
		sets = append(sets, "model_id = NULL")
	} else if p.ModelID != nil {
		sets, args = append(sets, "model_id = ?"), append(args, *p.ModelID)
	}
	if p.ClearTemp {
		sets = append(sets, "temperature = NULL")
	} else if p.Temperature != nil {
		sets, args = append(sets, "temperature = ?"), append(args, *p.Temperature)
	}
	res, err := s.db.ExecContext(ctx, `UPDATE agent_chats SET `+strings.Join(sets, ", ")+` WHERE id = ?`, append(args, id)...)
	if err != nil {
		return Chat{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return Chat{}, ErrNotFound
	}
	return s.Chat(ctx, id)
}

func (s *SQLiteStore) SetTrashed(ctx context.Context, id int64, at *time.Time) error {
	var v any
	if at != nil {
		v = ms(*at)
	}
	res, err := s.db.ExecContext(ctx, `UPDATE agent_chats SET trashed_at = ? WHERE id = ?`, v, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *SQLiteStore) DeleteChat(ctx context.Context, id int64) error {
	var files []string
	err := s.tx(ctx, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, `SELECT id FROM agent_attachments WHERE chat_id = ?`, id)
		if err != nil {
			return err
		}
		for rows.Next() {
			var a string
			if err := rows.Scan(&a); err != nil {
				rows.Close()
				return err
			}
			files = append(files, a)
		}
		rows.Close()
		res, err := tx.ExecContext(ctx, `DELETE FROM agent_chats WHERE id = ?`, id)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return ErrNotFound
		}
		return nil
	})
	if err != nil {
		return err
	}
	for _, f := range files {
		_ = os.Remove(s.file(f))
	}
	return nil
}

func (s *SQLiteStore) TrashedBefore(ctx context.Context, t time.Time) ([]int64, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id FROM agent_chats WHERE trashed_at IS NOT NULL AND trashed_at < ?`, ms(t))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// ---- messages ----

func jsonText(v any) string {
	b, _ := json.Marshal(v)
	if string(b) == "null" {
		return "[]"
	}
	return string(b)
}

func (s *SQLiteStore) Messages(ctx context.Context, chatID int64) ([]Message, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, seq, role, text, shown, hidden, partial, error, tool_calls,
		tool_call_id, blocks, receipts, model, fallback, context, exact, gen, ms, cost, currency, summary, created_at
		FROM agent_messages WHERE chat_id = ? ORDER BY seq`, chatID)
	if err != nil {
		return nil, err
	}
	var out []Message
	index := map[int64]int{}
	for rows.Next() {
		m := Message{ChatID: chatID}
		var calls, blocks, receipts string
		var created int64
		if err := rows.Scan(&m.ID, &m.Seq, &m.Role, &m.Text, &m.Shown, &m.Hidden, &m.Partial, &m.Error, &calls,
			&m.ToolCallID, &blocks, &receipts, &m.Model, &m.Fallback, &m.Context, &m.Exact, &m.Gen, &m.Millis,
			&m.Cost, &m.Currency, &m.Summary, &created); err != nil {
			rows.Close()
			return nil, err
		}
		if err := errors.Join(json.Unmarshal([]byte(calls), &m.ToolCalls), json.Unmarshal([]byte(blocks), &m.Blocks),
			json.Unmarshal([]byte(receipts), &m.Receipts)); err != nil {
			rows.Close()
			return nil, fmt.Errorf("agent: message %d: %w", m.ID, err)
		}
		if len(m.ToolCalls) == 0 {
			m.ToolCalls = nil
		}
		if len(m.Blocks) == 0 {
			m.Blocks = nil
		}
		if len(m.Receipts) == 0 {
			m.Receipts = nil
		}
		m.CreatedAt = fromMS(created)
		index[m.ID] = len(out)
		out = append(out, m)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	atts, err := s.attachments(ctx, `WHERE chat_id = ? AND message_id IS NOT NULL`, chatID)
	if err != nil {
		return nil, err
	}
	for _, a := range atts {
		if i, ok := index[a.MessageID]; ok {
			out[i].Attachments = append(out[i].Attachments, a)
		}
	}
	return out, nil
}

func (s *SQLiteStore) AddMessages(ctx context.Context, chatID int64, msgs ...Message) ([]Message, error) {
	now := s.now()
	out := make([]Message, 0, len(msgs))
	err := s.tx(ctx, func(tx *sql.Tx) error {
		var seq int
		if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(seq), 0) FROM agent_messages WHERE chat_id = ?`, chatID).Scan(&seq); err != nil {
			return err
		}
		for _, m := range msgs {
			seq++
			m.ChatID, m.Seq, m.CreatedAt = chatID, seq, now
			calls := m.ToolCalls
			if calls == nil {
				calls = []llm.ToolCall{}
			}
			res, err := tx.ExecContext(ctx, `INSERT INTO agent_messages (chat_id, seq, role, text, shown, hidden, partial,
				error, tool_calls, tool_call_id, blocks, receipts, model, fallback, context, exact, gen, ms, cost, currency,
				summary, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				chatID, seq, m.Role, m.Text, m.Shown, m.Hidden, m.Partial, m.Error, jsonText(calls), m.ToolCallID,
				jsonText(m.Blocks), jsonText(m.Receipts), m.Model, m.Fallback, m.Context, m.Exact, m.Gen, m.Millis,
				m.Cost, m.Currency, m.Summary, ms(now))
			if err != nil {
				return err
			}
			m.ID, _ = res.LastInsertId()
			for i, a := range m.Attachments {
				r, err := tx.ExecContext(ctx, `UPDATE agent_attachments SET message_id = ? WHERE id = ? AND chat_id = ? AND message_id IS NULL`,
					m.ID, a.ID, chatID)
				if err != nil {
					return err
				}
				if n, _ := r.RowsAffected(); n == 0 {
					return fmt.Errorf("agent: attachment %s is not an unsent attachment of this chat: %w", a.ID, ErrNotFound)
				}
				m.Attachments[i].MessageID = m.ID
			}
			out = append(out, m)
		}
		_, err := tx.ExecContext(ctx, `UPDATE agent_chats SET updated_at = ? WHERE id = ?`, ms(now), chatID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (s *SQLiteStore) SetSummary(ctx context.Context, messageID int64, summary string) error {
	res, err := s.db.ExecContext(ctx, `UPDATE agent_messages SET summary = ? WHERE id = ?`, summary, messageID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *SQLiteStore) DeleteMessage(ctx context.Context, messageID int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM agent_messages WHERE id = ?`, messageID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// ---- attachments ----

var attID = regexp.MustCompile(`^[0-9a-f]{32}$`)

func (s *SQLiteStore) file(id string) string { return filepath.Join(s.dir, id) }

const attCols = `id, chat_id, message_id, kind, mime, name, bytes, sha256, created_at`

func (s *SQLiteStore) attachments(ctx context.Context, where string, args ...any) ([]Attachment, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+attCols+` FROM agent_attachments `+where+` ORDER BY created_at, rowid`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Attachment
	for rows.Next() {
		var a Attachment
		var msg sql.NullInt64
		var created int64
		if err := rows.Scan(&a.ID, &a.ChatID, &msg, &a.Kind, &a.Mime, &a.Name, &a.Bytes, &a.SHA256, &created); err != nil {
			return nil, err
		}
		a.MessageID, a.CreatedAt = msg.Int64, fromMS(created)
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *SQLiteStore) PutAttachment(ctx context.Context, a Attachment, data []byte) (Attachment, error) {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return Attachment{}, err
	}
	sum := sha256.Sum256(data)
	a.ID, a.MessageID, a.Bytes, a.SHA256, a.CreatedAt = hex.EncodeToString(raw[:]), 0, len(data), hex.EncodeToString(sum[:]), s.now()
	// The file first: a row without a file would be worse than a stray
	// file, which CleanAttachments removes.
	if err := os.WriteFile(s.file(a.ID), data, 0o600); err != nil {
		return Attachment{}, err
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO agent_attachments (id, chat_id, kind, mime, name, bytes, sha256, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, a.ID, a.ChatID, a.Kind, a.Mime, a.Name, a.Bytes, a.SHA256, ms(a.CreatedAt))
	if err != nil {
		os.Remove(s.file(a.ID))
		return Attachment{}, err
	}
	return a, nil
}

func (s *SQLiteStore) Attachment(ctx context.Context, id string) (Attachment, error) {
	list, err := s.attachments(ctx, `WHERE id = ?`, id)
	if err != nil {
		return Attachment{}, err
	}
	if len(list) == 0 {
		return Attachment{}, ErrNotFound
	}
	return list[0], nil
}

func (s *SQLiteStore) AttachmentData(ctx context.Context, id string) ([]byte, error) {
	if !attID.MatchString(id) {
		return nil, ErrNotFound
	}
	b, err := os.ReadFile(s.file(id))
	if errors.Is(err, os.ErrNotExist) {
		return nil, ErrNotFound
	}
	return b, err
}

func (s *SQLiteStore) CleanAttachments(ctx context.Context, before time.Time) (int, error) {
	var gone []string
	err := s.tx(ctx, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, `SELECT id FROM agent_attachments WHERE message_id IS NULL AND created_at < ?`, ms(before))
		if err != nil {
			return err
		}
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return err
			}
			gone = append(gone, id)
		}
		rows.Close()
		_, err = tx.ExecContext(ctx, `DELETE FROM agent_attachments WHERE message_id IS NULL AND created_at < ?`, ms(before))
		return err
	})
	if err != nil {
		return 0, err
	}
	for _, id := range gone {
		_ = os.Remove(s.file(id))
	}
	// Stray files: no row (a crash between write and insert, or a chat
	// deleted before its files went). Only old ones, so an upload in
	// flight is never touched.
	known := map[string]bool{}
	rows, err := s.db.QueryContext(ctx, `SELECT id FROM agent_attachments`)
	if err != nil {
		return len(gone), err
	}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return len(gone), err
		}
		known[id] = true
	}
	rows.Close()
	ents, err := os.ReadDir(s.dir)
	if err != nil {
		return len(gone), err
	}
	n := len(gone)
	for _, e := range ents {
		if !attID.MatchString(e.Name()) || known[e.Name()] {
			continue
		}
		if info, err := e.Info(); err == nil && info.ModTime().Before(before) {
			if os.Remove(s.file(e.Name())) == nil {
				n++
			}
		}
	}
	return n, nil
}

// ---- proposals ----

const propCols = `id, chat_id, tool_kind, module, kind, title, ops, preview, undo, can_undo, status, error, notify, created_at, updated_at`

func scanProposal(r scanner) (Proposal, error) {
	var p Proposal
	var ops, preview, undo string
	var created, updated int64
	err := r.Scan(&p.ID, &p.ChatID, &p.ToolKind, &p.Module, &p.Kind, &p.Title, &ops, &preview, &undo, &p.CanUndo,
		&p.Status, &p.Error, &p.Notify, &created, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return p, ErrNotFound
	}
	if err != nil {
		return p, err
	}
	p.Ops = json.RawMessage(ops)
	if err := json.Unmarshal([]byte(preview), &p.Preview); err != nil && preview != "null" {
		return p, err
	}
	if undo != "null" {
		p.Undo = json.RawMessage(undo)
	}
	p.CreatedAt, p.UpdatedAt = fromMS(created), fromMS(updated)
	return p, nil
}

func rawText(r json.RawMessage) string {
	if len(r) == 0 {
		return "null"
	}
	return string(r)
}

func (s *SQLiteStore) CreateProposal(ctx context.Context, p Proposal) (Proposal, error) {
	now := s.now()
	preview, _ := json.Marshal(p.Preview)
	var id int64
	err := s.tx(ctx, func(tx *sql.Tx) error {
		if p.Status == StatusPending {
			if _, err := tx.ExecContext(ctx, `UPDATE agent_proposals SET status = ?, updated_at = ?
				WHERE chat_id = ? AND kind = ? AND status = ?`, StatusSuperseded, ms(now), p.ChatID, p.Kind, StatusPending); err != nil {
				return err
			}
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO agent_proposals (chat_id, tool_kind, module, kind, title, ops, preview,
			fingerprint, undo, can_undo, status, error, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			p.ChatID, p.ToolKind, p.Module, p.Kind, p.Title, rawText(p.Ops), string(preview), p.Preview.Fingerprint,
			rawText(p.Undo), p.CanUndo, p.Status, p.Error, ms(now), ms(now))
		if err != nil {
			return err
		}
		id, err = res.LastInsertId()
		return err
	})
	if err != nil {
		return Proposal{}, err
	}
	return s.Proposal(ctx, id)
}

func (s *SQLiteStore) Proposal(ctx context.Context, id int64) (Proposal, error) {
	return scanProposal(s.db.QueryRowContext(ctx, `SELECT `+propCols+` FROM agent_proposals WHERE id = ?`, id))
}

func (s *SQLiteStore) Proposals(ctx context.Context, chatID int64) ([]Proposal, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+propCols+` FROM agent_proposals WHERE chat_id = ? ORDER BY id`, chatID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Proposal
	for rows.Next() {
		p, err := scanProposal(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *SQLiteStore) UpdateProposal(ctx context.Context, p Proposal, from string) (Proposal, error) {
	preview, _ := json.Marshal(p.Preview)
	res, err := s.db.ExecContext(ctx, `UPDATE agent_proposals SET ops = ?, preview = ?, fingerprint = ?, undo = ?,
		can_undo = ?, status = ?, error = ?, notify = ?, updated_at = ? WHERE id = ? AND status = ?`,
		rawText(p.Ops), string(preview), p.Preview.Fingerprint, rawText(p.Undo), p.CanUndo, p.Status, p.Error,
		p.Notify, ms(s.now()), p.ID, from)
	if err != nil {
		return Proposal{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		if _, err := s.Proposal(ctx, p.ID); err != nil {
			return Proposal{}, err
		}
		return Proposal{}, ErrState
	}
	return s.Proposal(ctx, p.ID)
}

func (s *SQLiteStore) TakeFeedback(ctx context.Context, chatID int64) ([]Proposal, error) {
	var out []Proposal
	err := s.tx(ctx, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, `SELECT `+propCols+` FROM agent_proposals WHERE chat_id = ? AND notify = 1 ORDER BY updated_at, id`, chatID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			p, err := scanProposal(rows)
			if err != nil {
				return err
			}
			out = append(out, p)
		}
		if err := rows.Err(); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `UPDATE agent_proposals SET notify = 0 WHERE chat_id = ? AND notify = 1`, chatID)
		return err
	})
	return out, err
}
