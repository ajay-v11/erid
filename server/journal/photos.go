package journal

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ajay-v11/erid/server/api"
)

const (
	maxPhotoSize = 15 << 20
	uploadPrefix = ".upload-"
)

type photo struct {
	id, mime, sha256 string
	bytes, createdAt int64
	width, height    int
}

func validPhotoID(id string) bool {
	return len(id) == 32 && strings.IndexFunc(id, func(r rune) bool {
		return !(r >= '0' && r <= '9' || r >= 'a' && r <= 'f')
	}) == -1
}

func (s *Service) handleUpload(w http.ResponseWriter, r *http.Request) {
	controller := http.NewResponseController(w)
	now := time.Now()
	_ = controller.SetReadDeadline(now.Add(5 * time.Minute))
	// Leave time to validate and store a photo after a slow upload.
	_ = controller.SetWriteDeadline(now.Add(6 * time.Minute))
	// Cap the whole multipart body as well as the file part.
	r.Body = http.MaxBytesReader(w, r.Body, maxPhotoSize+(64<<10))
	reader, err := r.MultipartReader()
	if err != nil {
		s.respondErr(w, "upload photo", invalid("invalid multipart body"))
		return
	}
	part, err := reader.NextRawPart()
	if err != nil || part.FormName() != "photo" || part.Header.Get("Content-Transfer-Encoding") != "" {
		s.uploadBodyError(w, err)
		return
	}
	f, err := os.CreateTemp(s.photoDir, uploadPrefix)
	if err != nil {
		s.respondErr(w, "stage photo", err)
		return
	}
	defer os.Remove(f.Name())
	defer f.Close()

	hash := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, hash), io.LimitReader(part, maxPhotoSize+1))
	if err != nil {
		var disk *os.PathError
		if errors.As(err, &disk) {
			s.respondErr(w, "stage photo", err)
		} else {
			s.uploadBodyError(w, err)
		}
		return
	}
	if n > maxPhotoSize {
		writeError(w, http.StatusRequestEntityTooLarge, api.PayloadTooLarge, "photo exceeds 15 MiB")
		return
	}
	if _, err := reader.NextRawPart(); err != io.EOF {
		s.uploadBodyError(w, err)
		return
	}
	// Drain any epilogue too, so the total limit applies to the entire request.
	if _, err := io.Copy(io.Discard, r.Body); err != nil {
		s.uploadBodyError(w, err)
		return
	}
	mime, width, height := photoConfig(io.NewSectionReader(f, 0, n))
	if mime == "" {
		writeError(w, http.StatusUnsupportedMediaType, api.UnsupportedType, "send a JPEG, PNG or WebP image")
		return
	}
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		s.respondErr(w, "generate photo ID", err)
		return
	}
	p := photo{
		id: hex.EncodeToString(random[:]), mime: mime, sha256: hex.EncodeToString(hash.Sum(nil)),
		bytes: n, width: width, height: height, createdAt: s.now().Unix(),
	}
	if err := f.Sync(); err != nil {
		s.respondErr(w, "sync photo", err)
		return
	}
	if err := f.Close(); err != nil {
		s.respondErr(w, "close photo", err)
		return
	}
	if err := s.storePhoto(r.Context(), f.Name(), p); err != nil {
		s.respondErr(w, "store photo", err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"id": p.id})
}

func (s *Service) uploadBodyError(w http.ResponseWriter, err error) {
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		writeError(w, http.StatusRequestEntityTooLarge, api.PayloadTooLarge, "multipart body too large")
		return
	}
	writeError(w, http.StatusBadRequest, api.BadRequest, "send exactly one photo part")
}

func (s *Service) storePhoto(ctx context.Context, staged string, p photo) error {
	s.photos.Lock()
	defer s.photos.Unlock()
	path := filepath.Join(s.photoDir, p.id)
	// Link rather than overwrite if the random ID ever collides.
	if err := os.Link(staged, path); err != nil {
		return err
	}
	err := syncDir(s.photoDir)
	if err == nil {
		_, err = s.db.ExecContext(ctx, `INSERT INTO photos (id, mime, bytes, width, height, sha256, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?)`, p.id, p.mime, p.bytes, p.width, p.height, p.sha256, p.createdAt)
	}
	if err != nil {
		s.unlinkPhoto(p.id)
	}
	return err
}

func syncDir(path string) error {
	dir, err := os.Open(path)
	if err != nil {
		return err
	}
	defer dir.Close()
	return dir.Sync()
}

func (s *Service) handlePhoto(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !validPhotoID(id) {
		s.respondErr(w, "read photo", invalid("invalid photo ID"))
		return
	}
	f, mime, err := s.openPhoto(r.Context(), id)
	if err != nil {
		s.respondErr(w, "read photo", err)
		return
	}
	defer f.Close()
	w.Header().Set("Content-Type", mime)
	w.Header().Set("Cache-Control", "private, no-cache")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, r, "", time.Time{}, f)
}

func (s *Service) openPhoto(ctx context.Context, id string) (*os.File, string, error) {
	s.photos.Lock()
	defer s.photos.Unlock()
	var mime string
	if err := s.db.QueryRowContext(ctx, `SELECT mime FROM photos WHERE id = ?`, id).Scan(&mime); err != nil {
		return nil, "", err
	}
	f, err := os.Open(filepath.Join(s.photoDir, id))
	return f, mime, err
}

func (s *Service) unlinkPhoto(id string) {
	if err := os.Remove(filepath.Join(s.photoDir, id)); err != nil && !errors.Is(err, os.ErrNotExist) {
		s.log.Error("journal: photo file cleanup failed")
	}
}

// RunPhotoPruner expires unattached uploads at startup and on each tick.
func (s *Service) RunPhotoPruner(ctx context.Context, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		if err := s.PrunePhotos(ctx); err != nil && ctx.Err() == nil {
			s.log.Error("journal: prune unattached photos failed")
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func (s *Service) PrunePhotos(ctx context.Context) error {
	s.photos.Lock()
	defer s.photos.Unlock()

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, `
		DELETE FROM photos
		WHERE created_at < ? AND NOT EXISTS (SELECT 1 FROM moments WHERE photo_id = photos.id)
		RETURNING id`, s.now().Add(-24*time.Hour).Unix())
	if err != nil {
		return err
	}
	var ids []string
	if err := eachRow(rows, func() error {
		var id string
		if err := rows.Scan(&id); err != nil {
			return err
		}
		ids = append(ids, id)
		return nil
	}); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	for _, id := range ids {
		s.unlinkPhoto(id)
	}
	return nil
}

// A crash can leave a staging file or a file whose metadata was never
// committed (or has just been deleted). Reconcile those files at startup.
func (s *Service) removeOrphanFiles(ctx context.Context) error {
	files, err := os.ReadDir(s.photoDir)
	if err != nil {
		return err
	}
	for _, file := range files {
		name := file.Name()
		if file.IsDir() {
			continue
		}
		if validPhotoID(name) {
			var id string
			err := s.db.QueryRowContext(ctx, `SELECT id FROM photos WHERE id = ?`, name).Scan(&id)
			if err == nil {
				continue
			}
			if !errors.Is(err, sql.ErrNoRows) {
				return err
			}
		} else if !strings.HasPrefix(name, uploadPrefix) && !strings.HasPrefix(name, exportPrefix) {
			continue
		}
		if err := os.Remove(filepath.Join(s.photoDir, name)); err != nil {
			return err
		}
	}
	return nil
}
