// Package backup takes the hourly encrypted backups: a VACUUM INTO
// snapshot of the database, gzipped and age-encrypted, plus every journal
// photo encrypted once, uploaded to Oracle Object Storage (through a
// write-only pre-authenticated request) and to Cloudflare R2 (S3 API,
// SigV4). The private key never sits on the server; restore runs on the
// owner's Mac (deploy/restore.md).
package backup

import (
	"context"
	"database/sql"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"filippo.io/age"

	"github.com/ajay-v11/erid/server/core"
)

//go:embed migrations/*.sql
var migrations embed.FS

// Migrations are the backup module's own tables.
func Migrations() core.Migrations {
	fsys, _ := fs.Sub(migrations, "migrations")
	return core.Migrations{Module: "backup", FS: fsys}
}

// ErrNotConfigured means no destination has its keys: nothing was done.
var ErrNotConfigured = errors.New("backups not configured: no destination has its keys")

const (
	keepRuns   = 30 * 24 * time.Hour
	tempPrefix = ".backup-"
)

type Options struct {
	DataDir        string
	RecipientsFile string
	SecretsFile    string
	Log            *slog.Logger
	Now            func() time.Time
}

type Service struct {
	db             *sql.DB
	dataDir        string
	photoDir       string
	recipientsFile string
	secretsFile    string
	log            *slog.Logger
	now            func() time.Time

	client     *http.Client
	backoff    time.Duration
	r2Endpoint func(accountID string) string

	runMu  sync.Mutex
	warnMu sync.Mutex
	warned map[string]bool
}

func New(db *sql.DB, opts Options) *Service {
	s := &Service{
		db:             db,
		dataDir:        opts.DataDir,
		photoDir:       filepath.Join(opts.DataDir, "photos"),
		recipientsFile: opts.RecipientsFile,
		secretsFile:    opts.SecretsFile,
		log:            opts.Log,
		now:            opts.Now,
		client: &http.Client{
			// Never follow a redirect with a backup body or a signature.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
		backoff: 5 * time.Second,
		r2Endpoint: func(account string) string {
			return "https://" + account + ".r2.cloudflarestorage.com"
		},
		warned: map[string]bool{},
	}
	if s.log == nil {
		s.log = slog.New(slog.DiscardHandler)
	}
	if s.now == nil {
		s.now = time.Now
	}
	return s
}

// RunLoop runs a backup after first, then every interval, until ctx ends.
func (s *Service) RunLoop(ctx context.Context, first, every time.Duration) {
	t := time.NewTimer(first)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		_, _ = s.Run(ctx) // Run logs its own outcome.
		t.Reset(every)
	}
}

// Result is one run's outcome. Dests maps each configured destination to
// "ok" or its (redacted) error.
type Result struct {
	Started  time.Time         `json:"-"`
	Finished time.Time         `json:"-"`
	OK       bool              `json:"-"`
	DBKey    string            `json:"db,omitempty"`
	DBBytes  int64             `json:"db_bytes,omitempty"`
	Dests    map[string]string `json:"dests"`
	Photos   map[string]int    `json:"photos,omitempty"`
	Error    string            `json:"error,omitempty"`
}

// Run takes one backup now. It returns ErrNotConfigured, without
// recording a run, when no destination is configured.
func (s *Service) Run(ctx context.Context) (Result, error) {
	s.runMu.Lock()
	defer s.runMu.Unlock()

	sec, missing, err := loadSecrets(s.secretsFile)
	if err != nil {
		s.warnOnce("secrets", "backup: secrets file unreadable; backups skipped", "err", err.Error())
		return Result{}, err
	}
	if missing {
		s.warnOnce("secrets-missing", "backup: no secrets file; backups skipped", "file", s.secretsFile)
	}
	red := newRedactor(sec)
	dests := s.destinations(sec)
	hc := sec["HEALTHCHECK_URL"]
	if len(dests) == 0 {
		if !missing {
			s.warnOnce("no-dests", "backup: no destination configured; backups skipped")
		}
		if hc != "" {
			if err := s.ping(ctx, hc, false); err != nil {
				s.log.Warn("backup: healthcheck ping failed", "err", red.String(err.Error()))
			}
		}
		return Result{}, ErrNotConfigured
	}

	res := Result{Started: s.now(), Dests: map[string]string{}, Photos: map[string]int{}}
	failed := map[string]error{}
	runErr := s.run(ctx, dests, failed, &res)
	res.Finished = s.now()
	for _, d := range dests {
		if e := failed[d.name()]; e != nil {
			res.Dests[d.name()] = red.String(e.Error())
		} else if runErr != nil {
			res.Dests[d.name()] = "not run"
		} else {
			res.Dests[d.name()] = "ok"
		}
	}
	if runErr != nil {
		res.Error = red.String(runErr.Error())
	}
	res.OK = runErr == nil && len(failed) == 0

	// Record with a fresh context, so a shutdown mid-run still leaves a trace.
	recCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	if err := s.record(recCtx, res); err != nil {
		s.log.Error("backup: record run", "err", err.Error())
	}

	attrs := []any{"ok", res.OK, "seconds", int(res.Finished.Sub(res.Started).Seconds()), "db", res.DBKey, "db_bytes", res.DBBytes}
	names := make([]string, 0, len(res.Dests))
	for n := range res.Dests {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		attrs = append(attrs, n, res.Dests[n], n+"_photos", res.Photos[n])
	}
	if res.Error != "" {
		attrs = append(attrs, "err", res.Error)
	}
	if res.OK {
		s.log.Info("backup done", attrs...)
	} else {
		s.log.Error("backup failed", attrs...)
	}

	if hc != "" {
		if err := s.ping(recCtx, hc, res.OK); err != nil {
			s.log.Warn("backup: healthcheck ping failed", "err", red.String(err.Error()))
		}
	}
	if !res.OK {
		msg := res.Error
		if msg == "" {
			msg = "a destination failed"
		}
		return res, errors.New(msg)
	}
	return res, nil
}

// destinations returns the destinations whose keys are all present,
// warning once about each one that is skipped.
func (s *Service) destinations(sec secrets) []destination {
	var out []destination
	if sec["ORACLE_PAR_URL"] != "" {
		out = append(out, oracleDest{base: sec["ORACLE_PAR_URL"]})
	} else if len(sec) > 0 {
		s.warnOnce("oracle", "backup: ORACLE_PAR_URL not set; skipping Oracle")
	}
	r2 := []string{"R2_ACCOUNT_ID", "R2_BUCKET", "R2_ACCESS_KEY_ID", "R2_SECRET_ACCESS_KEY"}
	var lacking []string
	for _, k := range r2 {
		if sec[k] == "" {
			lacking = append(lacking, k)
		}
	}
	if len(lacking) == 0 {
		out = append(out, r2Dest{
			endpoint:  s.r2Endpoint(sec["R2_ACCOUNT_ID"]),
			bucket:    sec["R2_BUCKET"],
			accessKey: sec["R2_ACCESS_KEY_ID"],
			secretKey: sec["R2_SECRET_ACCESS_KEY"],
			now:       s.now,
		})
	} else if len(sec) > 0 {
		s.warnOnce("r2", "backup: R2 keys missing; skipping R2", "missing", strings.Join(lacking, ","))
	}
	return out
}

// run does the work: photos first, so a snapshot that names a photo never
// lands before the photo itself, then the database. A destination's
// error goes in failed; a returned error stops the whole run.
func (s *Service) run(ctx context.Context, dests []destination, failed map[string]error, res *Result) error {
	s.cleanStale()
	recipients, err := s.recipients()
	if err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(s.dataDir, tempPrefix)
	if err != nil {
		return fmt.Errorf("staging dir: %w", err)
	}
	defer os.RemoveAll(tmp)

	if err := s.uploadPhotos(ctx, tmp, recipients, dests, failed, res); err != nil {
		return err
	}

	snap, err := s.snapshot(ctx, tmp)
	if err != nil {
		return err
	}
	f, err := os.Open(snap)
	if err != nil {
		return err
	}
	obj, err := seal(tmp, f, true, recipients)
	f.Close()
	os.Remove(snap) // the plaintext copy goes as soon as it's sealed
	if err != nil {
		return fmt.Errorf("encrypt snapshot: %w", err)
	}
	t := s.now().UTC()
	res.DBKey = "db/" + t.Format("2006-01-02") + "/" + t.Format("150405") + ".db.gz.age"
	res.DBBytes = obj.size
	for _, d := range dests {
		if err := s.upload(ctx, d, res.DBKey, obj); err != nil {
			if failed[d.name()] == nil {
				failed[d.name()] = err
			}
		}
	}
	return nil
}

func (s *Service) recipients() ([]age.Recipient, error) {
	f, err := os.Open(s.recipientsFile)
	if err != nil {
		return nil, fmt.Errorf("recipients file: %w", err)
	}
	defer f.Close()
	r, err := age.ParsePostQuantumRecipients(f)
	if err != nil {
		return nil, fmt.Errorf("recipients file: %w", err)
	}
	return r, nil
}

// snapshot writes a consistent copy of the database into dir. The pool
// has one connection, so VACUUM INTO holds it and every other query waits
// its turn (a few hundred milliseconds for a personal database). It never
// runs inside a transaction.
func (s *Service) snapshot(ctx context.Context, dir string) (string, error) {
	path := filepath.Join(dir, core.DBFile)
	if _, err := s.db.ExecContext(ctx, "VACUUM INTO ?", path); err != nil {
		return "", fmt.Errorf("vacuum into: %w", err)
	}
	return path, nil
}

// uploadPhotos uploads each photo not yet at a destination. A destination
// that fails is left alone for the rest of the run.
func (s *Service) uploadPhotos(ctx context.Context, tmp string, recipients []age.Recipient, dests []destination, failed map[string]error, res *Result) error {
	ids, err := s.photoIDs()
	if err != nil {
		return err
	}
	if len(ids) == 0 {
		return nil
	}
	done, err := s.uploaded(ctx)
	if err != nil {
		return err
	}
	for _, id := range ids {
		var need []destination
		for _, d := range dests {
			if failed[d.name()] == nil && !done[d.name()][id] {
				need = append(need, d)
			}
		}
		if len(need) == 0 {
			continue
		}
		f, err := os.Open(filepath.Join(s.photoDir, id))
		if errors.Is(err, fs.ErrNotExist) {
			continue // deleted since the listing
		}
		if err != nil {
			return fmt.Errorf("open photo: %w", err)
		}
		obj, err := seal(tmp, f, false, recipients)
		f.Close()
		if err != nil {
			return fmt.Errorf("encrypt photo: %w", err)
		}
		for _, d := range need {
			if err := s.upload(ctx, d, "photos/"+id+".age", obj); err != nil {
				failed[d.name()] = err
				continue
			}
			if _, err := s.db.ExecContext(ctx,
				`INSERT INTO backup_uploaded (dest, photo_id, at) VALUES (?, ?, ?) ON CONFLICT DO NOTHING`,
				d.name(), id, s.now().Unix()); err != nil {
				os.Remove(obj.path)
				return fmt.Errorf("record upload: %w", err)
			}
			res.Photos[d.name()]++
		}
		os.Remove(obj.path)
	}
	return nil
}

// photoIDs lists the photo files (32 hex characters), skipping staging
// files. It reads the directory only, never the journal's tables.
func (s *Service) photoIDs() ([]string, error) {
	entries, err := os.ReadDir(s.photoDir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("list photos: %w", err)
	}
	var ids []string
	for _, e := range entries {
		if e.Type().IsRegular() && isPhotoID(e.Name()) {
			ids = append(ids, e.Name())
		}
	}
	return ids, nil
}

func isPhotoID(name string) bool {
	if len(name) != 32 {
		return false
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

func (s *Service) uploaded(ctx context.Context) (map[string]map[string]bool, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT dest, photo_id FROM backup_uploaded`)
	if err != nil {
		return nil, fmt.Errorf("read uploaded photos: %w", err)
	}
	defer rows.Close()
	out := map[string]map[string]bool{}
	for rows.Next() {
		var dest, id string
		if err := rows.Scan(&dest, &id); err != nil {
			return nil, err
		}
		if out[dest] == nil {
			out[dest] = map[string]bool{}
		}
		out[dest][id] = true
	}
	return out, rows.Err()
}

// cleanStale removes staging dirs left by a crash (older than six hours,
// so a run in another process is never touched).
func (s *Service) cleanStale() {
	matches, _ := filepath.Glob(filepath.Join(s.dataDir, tempPrefix+"*"))
	for _, m := range matches {
		if fi, err := os.Stat(m); err == nil && fi.IsDir() && s.now().Sub(fi.ModTime()) > 6*time.Hour {
			os.RemoveAll(m)
		}
	}
}

func (s *Service) record(ctx context.Context, res Result) error {
	detail, err := json.Marshal(res)
	if err != nil {
		return err
	}
	ok := 0
	if res.OK {
		ok = 1
	}
	if _, err := s.db.ExecContext(ctx,
		`INSERT INTO backup_runs (started_at, finished_at, ok, detail) VALUES (?, ?, ?, ?)`,
		res.Started.Unix(), res.Finished.Unix(), ok, string(detail)); err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `DELETE FROM backup_runs WHERE started_at < ?`, s.now().Add(-keepRuns).Unix())
	return err
}

func (s *Service) warnOnce(key, msg string, args ...any) {
	s.warnMu.Lock()
	seen := s.warned[key]
	s.warned[key] = true
	s.warnMu.Unlock()
	if !seen {
		s.log.Warn(msg, args...)
	}
}
