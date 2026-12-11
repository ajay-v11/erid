package core

import (
	"context"
	"database/sql"
	"fmt"
	"io/fs"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Migrations is one module's set of numbered SQL files, e.g.
// 0001_init.sql, 0002_add_x.sql, at the root of FS. Each module embeds its
// own and owns only its own tables.
type Migrations struct {
	Module string
	FS     fs.FS
}

type migration struct {
	version int
	name    string
	sql     string
}

const migrationsTable = `CREATE TABLE IF NOT EXISTS schema_migrations (
	module     TEXT    NOT NULL,
	version    INTEGER NOT NULL,
	applied_at INTEGER NOT NULL,
	PRIMARY KEY (module, version)
) STRICT`

// Migrate applies every migration that hasn't run yet, module by module in
// the order given and file by file in version order. Each file runs in its
// own transaction together with its schema_migrations row, so a failed file
// leaves nothing behind. Running it again is a no-op.
func Migrate(ctx context.Context, db *sql.DB, sets ...Migrations) error {
	if _, err := db.ExecContext(ctx, migrationsTable); err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	for _, set := range sets {
		if set.Module == "" {
			return fmt.Errorf("migrate: a migration set has no module name")
		}
		ms, err := readMigrations(set.FS)
		if err != nil {
			return fmt.Errorf("migrate %s: %w", set.Module, err)
		}
		for _, m := range ms {
			if err := applyOne(ctx, db, set.Module, m); err != nil {
				return fmt.Errorf("migrate %s %s: %w", set.Module, m.name, err)
			}
		}
	}
	return nil
}

func applyOne(ctx context.Context, db *sql.DB, module string, m migration) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var n int
	if err := tx.QueryRowContext(ctx,
		`SELECT count(*) FROM schema_migrations WHERE module = ? AND version = ?`,
		module, m.version).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	if _, err := tx.ExecContext(ctx, m.sql); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO schema_migrations (module, version, applied_at) VALUES (?, ?, ?)`,
		module, m.version, time.Now().Unix()); err != nil {
		return err
	}
	return tx.Commit()
}

func readMigrations(fsys fs.FS) ([]migration, error) {
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return nil, err
	}
	var ms []migration
	seen := map[int]string{}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".sql") {
			continue
		}
		num, _, ok := strings.Cut(e.Name(), "_")
		if !ok {
			return nil, fmt.Errorf("%s: want NNNN_name.sql", e.Name())
		}
		v, err := strconv.Atoi(num)
		if err != nil || v <= 0 {
			return nil, fmt.Errorf("%s: want a positive number before the first _", e.Name())
		}
		if prev, dup := seen[v]; dup {
			return nil, fmt.Errorf("%s and %s share version %d", prev, e.Name(), v)
		}
		seen[v] = e.Name()
		b, err := fs.ReadFile(fsys, e.Name())
		if err != nil {
			return nil, err
		}
		ms = append(ms, migration{version: v, name: e.Name(), sql: string(b)})
	}
	sort.Slice(ms, func(i, j int) bool { return ms[i].version < ms[j].version })
	return ms, nil
}
