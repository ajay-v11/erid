package core

import (
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite" // registers the "sqlite" driver (pure Go, no cgo)
)

// DBFile is the database's file name inside the data directory.
const DBFile = "erid.db"

// OpenDB opens (creating if needed) the SQLite database in dataDir.
//
// Setup: WAL journal, foreign keys on, a 5 s busy timeout, synchronous
// NORMAL (safe with WAL) and BEGIN IMMEDIATE for every transaction, so a
// writer takes the lock up front instead of failing halfway. The pool holds
// a single connection: Erid has one user, so serialising all access costs
// nothing and rules out SQLITE_BUSY between our own goroutines. Other
// processes (the `erid auth` CLI) wait on the busy timeout.
//
// Because there is only one connection, code must never use the *sql.DB
// while it holds a transaction from it: that would wait forever.
func OpenDB(dataDir string) (*sql.DB, error) {
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return nil, fmt.Errorf("db: create data dir: %w", err)
	}
	path := filepath.Join(dataDir, DBFile)
	q := url.Values{}
	for _, p := range []string{
		"journal_mode(WAL)",
		"foreign_keys(1)",
		"busy_timeout(5000)",
		"synchronous(NORMAL)",
	} {
		q.Add("_pragma", p)
	}
	q.Set("_txlock", "immediate")
	db, err := sql.Open("sqlite", "file:"+path+"?"+q.Encode())
	if err != nil {
		return nil, fmt.Errorf("db: open: %w", err)
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	db.SetConnMaxLifetime(0)
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, fmt.Errorf("db: ping: %w", err)
	}
	var mode string
	if err := db.QueryRow("PRAGMA journal_mode").Scan(&mode); err != nil || mode != "wal" {
		db.Close()
		return nil, fmt.Errorf("db: journal_mode = %q (%v), want wal", mode, err)
	}
	return db, nil
}
