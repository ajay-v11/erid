package core

import (
	"context"
	"testing"
	"testing/fstest"
)

func TestOpenDBPragmas(t *testing.T) {
	db, err := OpenDB(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var mode string
	var fk, busy int
	if err := db.QueryRow("PRAGMA journal_mode").Scan(&mode); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow("PRAGMA foreign_keys").Scan(&fk); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow("PRAGMA busy_timeout").Scan(&busy); err != nil {
		t.Fatal(err)
	}
	if mode != "wal" || fk != 1 || busy != 5000 {
		t.Fatalf("journal_mode=%q foreign_keys=%d busy_timeout=%d", mode, fk, busy)
	}
}

func TestMigrate(t *testing.T) {
	ctx := context.Background()
	db, err := OpenDB(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	a := Migrations{Module: "a", FS: fstest.MapFS{
		"0002_more.sql": {Data: []byte(`ALTER TABLE things ADD COLUMN note TEXT; INSERT INTO things (id) VALUES (2);`)},
		"0001_init.sql": {Data: []byte(`CREATE TABLE things (id INTEGER PRIMARY KEY); INSERT INTO things (id) VALUES (1);`)},
		"README.md":     {Data: []byte("ignored")},
	}}
	b := Migrations{Module: "b", FS: fstest.MapFS{
		"0001_init.sql": {Data: []byte(`CREATE TABLE others (id INTEGER PRIMARY KEY);`)},
	}}
	for i := 0; i < 2; i++ { // second run must be a no-op
		if err := Migrate(ctx, db, a, b); err != nil {
			t.Fatalf("run %d: %v", i, err)
		}
	}
	var n int
	if err := db.QueryRow(`SELECT count(*) FROM things`).Scan(&n); err != nil || n != 2 {
		t.Fatalf("things rows = %d (%v), want 2", n, err)
	}
	if err := db.QueryRow(`SELECT count(*) FROM schema_migrations`).Scan(&n); err != nil || n != 3 {
		t.Fatalf("schema_migrations rows = %d (%v), want 3", n, err)
	}

	// A new failing file rolls back completely and stops.
	a.FS.(fstest.MapFS)["0003_bad.sql"] = &fstest.MapFile{Data: []byte(`CREATE TABLE half (id INTEGER); SELECT * FROM missing_table;`)}
	if err := Migrate(ctx, db, a); err == nil {
		t.Fatal("want an error from a broken migration")
	}
	if err := db.QueryRow(`SELECT count(*) FROM sqlite_master WHERE name = 'half'`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("half-applied migration left table behind (n=%d, err=%v)", n, err)
	}
	if err := db.QueryRow(`SELECT count(*) FROM schema_migrations WHERE module='a' AND version=3`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("failed migration recorded as applied")
	}
}

func TestMigrateRejectsBadNames(t *testing.T) {
	db, err := OpenDB(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for name, fsys := range map[string]fstest.MapFS{
		"duplicate": {"0001_a.sql": {Data: []byte("SELECT 1")}, "001_b.sql": {Data: []byte("SELECT 1")}},
		"no number": {"init.sql": {Data: []byte("SELECT 1")}},
		"zero":      {"0000_init.sql": {Data: []byte("SELECT 1")}},
	} {
		if err := Migrate(context.Background(), db, Migrations{Module: "x", FS: fsys}); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
}
