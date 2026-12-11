// Package journal owns the daily diary, moods, moments and their photos.
package journal

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/ajay-v11/erid/server/core"
)

//go:embed migrations/*.sql
var migrations embed.FS

func Migrations() core.Migrations {
	fsys, _ := fs.Sub(migrations, "migrations")
	return core.Migrations{Module: "journal", FS: fsys}
}

type Options struct {
	DataDir  string
	Timezone *time.Location
	Now      func() time.Time
	Log      *slog.Logger
}

type Service struct {
	db       *sql.DB
	photoDir string
	tz       *time.Location
	now      func() time.Time
	log      *slog.Logger

	// Keep photo file operations ordered with moment changes and exports.
	photos sync.Mutex
}

// New opens photo storage after Journal migrations have run.
func New(db *sql.DB, opts Options) (*Service, error) {
	if opts.Now == nil {
		opts.Now = time.Now
	}
	if opts.Log == nil {
		opts.Log = slog.Default()
	}
	if opts.Timezone == nil || opts.DataDir == "" {
		return nil, fmt.Errorf("journal: data directory and timezone are required")
	}
	s := &Service{
		db: db, photoDir: filepath.Join(opts.DataDir, "photos"),
		tz: opts.Timezone, now: opts.Now, log: opts.Log,
	}
	if err := os.MkdirAll(s.photoDir, 0o700); err != nil {
		return nil, fmt.Errorf("journal: create photos directory: %w", err)
	}
	if err := s.removeOrphanFiles(context.Background()); err != nil {
		return nil, fmt.Errorf("journal: clean up photo storage: %w", err)
	}
	return s, nil
}
