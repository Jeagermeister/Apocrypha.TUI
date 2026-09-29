// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package db

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"sort"
	"strings"
	"time"
)

//go:embed migrations/*.sql
var migrationsFS embed.FS

// migration is one numbered schema file.
type migration struct {
	version string // filename stem up to the first underscore, e.g. "0001"
	name    string // full filename, e.g. "0001_initial.sql"
	stmts   string
}

func loadMigrations() ([]migration, error) {
	entries, err := migrationsFS.ReadDir("migrations")
	if err != nil {
		return nil, fmt.Errorf("db: read embedded migrations: %w", err)
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".sql") {
			continue
		}
		names = append(names, e.Name())
	}
	sort.Strings(names) // lexicographic == numeric for zero-padded prefixes

	out := make([]migration, 0, len(names))
	for _, name := range names {
		data, err := migrationsFS.ReadFile("migrations/" + name)
		if err != nil {
			return nil, fmt.Errorf("db: read migration %s: %w", name, err)
		}
		version := strings.SplitN(strings.TrimSuffix(name, ".sql"), "_", 2)[0]
		out = append(out, migration{version: version, name: name, stmts: string(data)})
	}
	return out, nil
}

// migrate applies all pending migrations, each in its own transaction, and
// returns the highest applied version. Re-running is a no-op.
func migrate(ctx context.Context, db *sql.DB) (string, error) {
	const createBookkeeping = `
CREATE TABLE IF NOT EXISTS schema_migrations (
    version    TEXT PRIMARY KEY,
    name       TEXT NOT NULL,
    applied_at TEXT NOT NULL
);`
	if _, err := db.ExecContext(ctx, createBookkeeping); err != nil {
		return "", fmt.Errorf("db: create schema_migrations: %w", err)
	}

	applied := map[string]bool{}
	rows, err := db.QueryContext(ctx, `SELECT version FROM schema_migrations`)
	if err != nil {
		return "", fmt.Errorf("db: read schema_migrations: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			return "", fmt.Errorf("db: scan schema_migrations: %w", err)
		}
		applied[v] = true
	}
	if err := rows.Err(); err != nil {
		return "", fmt.Errorf("db: iterate schema_migrations: %w", err)
	}

	migrations, err := loadMigrations()
	if err != nil {
		return "", err
	}

	highest := ""
	for _, m := range migrations {
		if applied[m.version] {
			highest = m.version
			continue
		}
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return "", fmt.Errorf("db: begin %s: %w", m.name, err)
		}
		if _, err := tx.ExecContext(ctx, m.stmts); err != nil {
			_ = tx.Rollback()
			return "", fmt.Errorf("db: apply %s: %w", m.name, err)
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO schema_migrations (version, name, applied_at) VALUES (?, ?, ?)`,
			m.version, m.name, time.Now().UTC().Format(time.RFC3339),
		); err != nil {
			_ = tx.Rollback()
			return "", fmt.Errorf("db: record %s: %w", m.name, err)
		}
		if err := tx.Commit(); err != nil {
			return "", fmt.Errorf("db: commit %s: %w", m.name, err)
		}
		highest = m.version
	}
	if highest == "" {
		return "", fmt.Errorf("db: no migrations found — refusing to open an unmanaged store")
	}
	return highest, nil
}
