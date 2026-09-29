// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

// Package db owns the SQLite datastore: connection setup, pragmas, and the
// migration runner.
//
// Design notes (Plan 01 D5, Plan 02 §2):
//   - modernc.org/sqlite (pure Go — CGO_ENABLED=0 is a project invariant).
//   - WAL mode: readers never block on the single writer.
//   - Migrations are plain numbered .sql files embedded in the binary and
//     applied in a transaction each. No golang-migrate: its sqlite driver is
//     CGO-bound (mattn), and the runner we need is ~80 lines. This is a
//     recorded deviation from D5's tooling pick, not from its intent
//     (versioned, embedded, forward-only migrations + fingerprint guard).
package db

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite" // pure-Go SQLite driver, registered as "sqlite"
)

// DB is an open, migrated datastore.
type DB struct {
	sql     *sql.DB
	path    string
	version string
}

// maxOpenConns caps the database/sql pool. WAL supports one writer + many
// readers; busy_timeout (DSN pragma) absorbs writer contention.
const maxOpenConns = 8

// Open opens (creating if needed) the database at path, applies connection
// pragmas to EVERY pooled connection via DSN parameters, and runs pending
// migrations. The parent directory is created 0700. Path must be a real file
// location — in-memory mode is deliberately not offered: with a connection
// pool each ":memory:" connection would be a separate database.
func Open(ctx context.Context, path string) (*DB, error) {
	if path == "" {
		return nil, fmt.Errorf("db: empty path")
	}
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return nil, fmt.Errorf("db: create dir %s: %w", dir, err)
		}
	}

	// Per-connection pragmas must ride the DSN so pooled connections all get
	// them (busy_timeout and foreign_keys are per-connection state).
	dsn := (&url.URL{
		Scheme: "file",
		Path:   path,
		RawQuery: "_pragma=busy_timeout(5000)" +
			"&_pragma=journal_mode(WAL)" +
			"&_pragma=synchronous(NORMAL)" +
			"&_pragma=foreign_keys(ON)",
	}).String()

	sqlDB, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("db: open %s: %w", path, err)
	}
	sqlDB.SetMaxOpenConns(maxOpenConns)

	if err := sqlDB.PingContext(ctx); err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("db: ping %s: %w", path, err)
	}

	version, err := migrate(ctx, sqlDB)
	if err != nil {
		_ = sqlDB.Close()
		return nil, err
	}
	return &DB{sql: sqlDB, path: path, version: version}, nil
}

// SQL exposes the underlying handle for repositories.
func (d *DB) SQL() *sql.DB { return d.sql }

// Path is the database file location.
func (d *DB) Path() string { return d.path }

// SchemaVersion is the highest applied migration version (e.g. "0001").
func (d *DB) SchemaVersion() string { return d.version }

// Close closes the underlying pool.
func (d *DB) Close() error { return d.sql.Close() }
