// Package plans owns the owner's goals and calendar commitments.
package plans

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"io/fs"
	"log/slog"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ajay-v11/erid/server/core"
)

//go:embed migrations/*.sql
var migrations embed.FS

func Migrations() core.Migrations {
	fsys, _ := fs.Sub(migrations, "migrations")
	return core.Migrations{Module: "plans", FS: fsys}
}

type Options struct {
	Timezone *time.Location
	Now      func() time.Time
	Log      *slog.Logger
}

type Service struct {
	db   *sql.DB
	opts Options
}

func New(db *sql.DB, opts Options) (*Service, error) {
	if opts.Timezone == nil {
		return nil, fmt.Errorf("plans: timezone is required")
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	if opts.Log == nil {
		opts.Log = slog.Default()
	}
	return &Service{db: db, opts: opts}, nil
}

// All operations use one transaction, so composite views and writes see a
// consistent snapshot. now is captured once in the owner's timezone. rec is
// set only while ops are applied, to record which rows they touch.
type work struct {
	ctx context.Context
	tx  *sql.Tx
	now time.Time
	rec *recorder
}

// run holds SQLite's single connection only for fn, and commits when fn
// succeeds.
func run[T any](s *Service, ctx context.Context, fn func(work) (T, error)) (T, error) {
	return runTx(s, ctx, true, fn)
}

func runTx[T any](s *Service, ctx context.Context, commit bool, fn func(work) (T, error)) (T, error) {
	var zero T
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return zero, err
	}
	defer tx.Rollback()
	out, err := fn(work{ctx: ctx, tx: tx, now: s.opts.Now().In(s.opts.Timezone)})
	if err != nil {
		return zero, err
	}
	if commit {
		if err := tx.Commit(); err != nil {
			return zero, err
		}
	}
	return out, nil
}

type scanner interface{ Scan(...any) error }

func collect[T any](rows *sql.Rows, err error, scan func(scanner) (T, error)) ([]T, error) {
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []T{}
	for rows.Next() {
		item, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (w work) exec(query string, args ...any) error {
	_, err := w.tx.ExecContext(w.ctx, query, args...)
	return err
}

func (w work) row(query string, args ...any) *sql.Row {
	return w.tx.QueryRowContext(w.ctx, query, args...)
}

func (w work) rows(query string, args ...any) (*sql.Rows, error) {
	return w.tx.QueryContext(w.ctx, query, args...)
}

func parseDay(day string) (time.Time, error) {
	date, err := time.Parse(time.DateOnly, day)
	if err != nil || date.Year() < 1 || date.Format(time.DateOnly) != day {
		return time.Time{}, invalid("day must be a valid YYYY-MM-DD date")
	}
	return date, nil
}

func dayKey(date time.Time) string { return date.Format(time.DateOnly) }

func weekKey(date time.Time) string {
	year, week := date.ISOWeek()
	return fmt.Sprintf("%04d-W%02d", year, week)
}

func monday(date time.Time) time.Time {
	return date.AddDate(0, 0, -(int(date.Weekday())+6)%7)
}

func parseWeek(key string) (time.Time, error) {
	if len(key) == 8 {
		jan4, err := parseDay(key[:4] + "-01-04")
		n, nerr := strconv.Atoi(key[6:])
		if err == nil && nerr == nil && n >= 1 && n <= 53 {
			start := monday(jan4).AddDate(0, 0, (n-1)*7)
			if weekKey(start) == key && start.AddDate(0, 0, 6).Year() <= 9999 {
				return start, nil
			}
		}
	}
	return time.Time{}, invalid("week must be a valid ISO week (YYYY-Www)")
}

const monthLayout = "2006-01"

func parseMonth(key string) (time.Time, error) {
	date, err := time.Parse(monthLayout, key)
	if err != nil || date.Year() < 1 || date.Format(monthLayout) != key {
		return time.Time{}, invalid("month must be a valid YYYY-MM month")
	}
	return date, nil
}

func parseID(key string) (int64, error) {
	id, err := strconv.ParseInt(key, 10, 64)
	if err != nil || id < 1 || strconv.FormatInt(id, 10) != key {
		return 0, invalid("invalid ID")
	}
	return id, nil
}

func value[T any](p *T, fallback T) T {
	if p == nil {
		return fallback
	}
	return *p
}

func ptr[T any](v T) *T { return &v }

func textOK(text string, max int) bool {
	return !strings.ContainsRune(text, 0) && utf8.RuneCountInString(text) <= max
}
