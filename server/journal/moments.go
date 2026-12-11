package journal

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ajay-v11/erid/server/api"
)

const momentColumns = `id, day, at, text, photo_id, created_at, updated_at`

func scanMoment(row interface{ Scan(...any) error }) (api.JournalMoment, error) {
	var m api.JournalMoment
	err := row.Scan(&m.Id, &m.Day, &m.At, &m.Text, &m.PhotoId, &m.CreatedAt, &m.UpdatedAt)
	return m, err
}

type momentInput struct {
	Text *string `json:"text"`
	At   *int64  `json:"at"`
	// Omission keeps the photo; null removes it.
	PhotoID json.RawMessage `json:"photo_id"`
}

func (s *Service) applyMomentInput(m *api.JournalMoment, in momentInput) error {
	if in.Text != nil {
		m.Text = *in.Text
	}
	if in.At != nil {
		m.At = *in.At
	}
	if in.PhotoID != nil {
		m.PhotoId = nil
		if err := json.Unmarshal(in.PhotoID, &m.PhotoId); err != nil {
			return invalid("photo_id must be a photo ID or null")
		}
	}
	switch {
	case !validText(m.Text) || utf8.RuneCountInString(m.Text) > 140:
		return invalid("moment text must be at most 140 characters")
	case m.PhotoId != nil && !validPhotoID(*m.PhotoId):
		return invalid("invalid photo ID")
	case strings.TrimSpace(m.Text) == "" && m.PhotoId == nil:
		return invalid("a moment needs text or a photo")
	case time.Unix(m.At, 0).In(s.tz).Format(time.DateOnly) != m.Day:
		return invalid("at must fall on the moment's local day")
	default:
		return nil
	}
}

func (s *Service) handleCreateMoment(w http.ResponseWriter, r *http.Request) {
	day, ok := pathDay(w, r)
	var in momentInput
	if !ok || !decodeJSON(w, r, &in) {
		return
	}
	now := s.now().In(s.tz)
	at := now
	if now.Format(time.DateOnly) != day {
		at, _ = time.ParseInLocation("2006-01-02 15:04", day+" 12:00", s.tz)
	}
	m := api.JournalMoment{Day: day, At: at.Unix(), CreatedAt: now.Unix(), UpdatedAt: now.Unix()}
	if err := s.applyMomentInput(&m, in); err != nil {
		s.respondErr(w, "create moment", err)
		return
	}
	if err := s.insertMoment(r.Context(), &m); err != nil {
		s.respondErr(w, "create moment", err)
		return
	}
	// Publish journal.moment_added here when there are subscribers.
	writeJSON(w, http.StatusCreated, m)
}

func (s *Service) insertMoment(ctx context.Context, m *api.JournalMoment) error {
	s.photos.Lock()
	defer s.photos.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := checkPhoto(ctx, tx, m.PhotoId); err != nil {
		return err
	}
	err = tx.QueryRowContext(ctx, `
		INSERT INTO moments (day, at, text, photo_id, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?) RETURNING id`,
		m.Day, m.At, m.Text, m.PhotoId, m.CreatedAt, m.UpdatedAt).Scan(&m.Id)
	if err != nil {
		return err
	}
	return tx.Commit()
}

func checkPhoto(ctx context.Context, tx *sql.Tx, id *string) error {
	if id == nil {
		return nil
	}
	var used bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM moments WHERE photo_id = photos.id)
		FROM photos WHERE id = ?`, *id).Scan(&used); err != nil {
		return err
	}
	if used {
		return &requestError{http.StatusConflict, api.PhotoInUse, "photo is already attached to a moment"}
	}
	return nil
}

func (s *Service) handleUpdateMoment(w http.ResponseWriter, r *http.Request) {
	id, ok := pathMoment(w, r)
	var in momentInput
	if !ok || !decodeJSON(w, r, &in) {
		return
	}
	m, err := s.changeMoment(r.Context(), id, &in)
	if err != nil {
		s.respondErr(w, "update moment", err)
		return
	}
	writeJSON(w, http.StatusOK, m)
}

func (s *Service) handleDeleteMoment(w http.ResponseWriter, r *http.Request) {
	id, ok := pathMoment(w, r)
	if !ok || !decodeJSON(w, r, &api.Empty{}) {
		return
	}
	if _, err := s.changeMoment(r.Context(), id, nil); err != nil {
		s.respondErr(w, "delete moment", err)
		return
	}
	noContent(w)
}

// A nil input deletes the moment. Remove displaced photo metadata in the same
// transaction, then unlink the file only after a successful commit.
func (s *Service) changeMoment(ctx context.Context, id int64, in *momentInput) (api.JournalMoment, error) {
	s.photos.Lock()
	defer s.photos.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return api.JournalMoment{}, err
	}
	defer tx.Rollback()
	m, err := scanMoment(tx.QueryRowContext(ctx, `SELECT `+momentColumns+` FROM moments WHERE id = ?`, id))
	if err != nil {
		return m, err
	}
	oldPhoto := m.PhotoId
	if in == nil {
		m.PhotoId = nil
		_, err = tx.ExecContext(ctx, `DELETE FROM moments WHERE id = ?`, id)
	} else {
		if err := s.applyMomentInput(&m, *in); err != nil {
			return m, err
		}
		if !samePhoto(oldPhoto, m.PhotoId) {
			if err := checkPhoto(ctx, tx, m.PhotoId); err != nil {
				return m, err
			}
		}
		m.UpdatedAt = s.now().Unix()
		_, err = tx.ExecContext(ctx, `UPDATE moments SET at = ?, text = ?, photo_id = ?, updated_at = ? WHERE id = ?`,
			m.At, m.Text, m.PhotoId, m.UpdatedAt, m.Id)
	}
	if err != nil {
		return m, err
	}
	remove := oldPhoto != nil && !samePhoto(oldPhoto, m.PhotoId)
	if remove {
		if _, err := tx.ExecContext(ctx, `DELETE FROM photos WHERE id = ?`, *oldPhoto); err != nil {
			return m, err
		}
	}
	if err := tx.Commit(); err != nil {
		return m, err
	}
	if remove {
		s.unlinkPhoto(*oldPhoto)
	}
	return m, nil
}

func samePhoto(a, b *string) bool {
	return a == b || a != nil && b != nil && *a == *b
}
