// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

// Package diskstate persists the sync disk index — the DiskStateEntry analog
// (spec: Analysis 02 §1 item tree; Plan 02 §5 `disk_state(installation_id,
// path, sha256, size, mtime_ns, scanned_rev)`).
//
// One full scan replaces the installation's rows wholesale: the indexer walks
// the whole game directory, so partial upserts could only mask drift between
// the table and the disk. The synchronizer (task 1.3+) reads "disk (current)"
// from here for the 3-way merge (spec: Analysis 02 §3 — merge-join read-back,
// ALoadoutSynchronizer.cs:361-413).
package diskstate

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

// Row is one persisted disk-state entry. Hash is lowercase hex sha256
// (same identity domain as the CAS — D6: sha256 everywhere).
type Row struct {
	Path       string // slash-relative to the game root
	SHA256     string // lowercase hex, 64 chars
	Size       int64
	MtimeNs    int64 // unix nanoseconds — incremental re-index key
	ScannedRev int64
}

// Store reads/writes the disk_state table.
type Store struct {
	db *sql.DB
}

// New wraps a database handle (same pattern as store/cas and store/journal).
func New(db *sql.DB) *Store {
	return &Store{db: db}
}

// SaveReplace atomically swaps an installation's full disk state (migration
// 0002). Rows must be the complete scan result; empty rows clears the state
// (e.g. after unmanage).
func (s *Store) SaveReplace(ctx context.Context, installationID int64, rows []Row) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("diskstate: begin: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // no-op after Commit

	if err := saveReplace(ctx, tx, installationID, rows); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("diskstate: commit: %w", err)
	}
	return nil
}

// SaveReplaceTx performs the replacement inside a caller-owned transaction —
// the synchronizer commits the post-apply snapshot atomically with its apply
// revision (C# updates the DiskStateEntry datoms inside the run tx,
// MAIN:888-916 and :967-977, so "last scanned" is post-apply truth).
func (s *Store) SaveReplaceTx(ctx context.Context, tx *sql.Tx, installationID int64, rows []Row) error {
	return saveReplace(ctx, tx, installationID, rows)
}

func saveReplace(ctx context.Context, tx *sql.Tx, installationID int64, rows []Row) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM disk_state WHERE installation_id = ?`, installationID); err != nil {
		return fmt.Errorf("diskstate: clear: %w", err)
	}
	if len(rows) > 0 {
		const batch = 500
		insert := func(chunk []Row) error {
			var sb strings.Builder
			sb.WriteString(`INSERT INTO disk_state (installation_id, path, sha256, size, mtime_ns, scanned_rev) VALUES `)
			args := make([]any, 0, len(chunk)*6)
			for i, r := range chunk {
				if i > 0 {
					sb.WriteString(", ")
				}
				sb.WriteString("(?, ?, ?, ?, ?, ?)")
				args = append(args, installationID, r.Path, r.SHA256, r.Size, r.MtimeNs, r.ScannedRev)
			}
			if _, err := tx.ExecContext(ctx, sb.String(), args...); err != nil {
				return fmt.Errorf("diskstate: insert: %w", err)
			}
			return nil
		}
		for start := 0; start < len(rows); start += batch {
			end := min(start+batch, len(rows))
			if err := insert(rows[start:end]); err != nil {
				return err
			}
		}
	}
	return nil
}

// Load returns an installation's persisted disk state, sorted by path
// (matches the indexer's output order — merge joins stay cheap).
func (s *Store) Load(ctx context.Context, installationID int64) ([]Row, error) {
	q := `SELECT path, sha256, size, mtime_ns, scanned_rev
	      FROM disk_state WHERE installation_id = ? ORDER BY path`
	rows, err := s.db.QueryContext(ctx, q, installationID)
	if err != nil {
		return nil, fmt.Errorf("diskstate: query: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []Row
	for rows.Next() {
		var r Row
		if err := rows.Scan(&r.Path, &r.SHA256, &r.Size, &r.MtimeNs, &r.ScannedRev); err != nil {
			return nil, fmt.Errorf("diskstate: scan: %w", err)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("diskstate: rows: %w", err)
	}
	return out, nil
}

// Count returns the number of persisted rows for an installation (cheap
// "do we have a disk state yet?" probe for the sync pipeline).
func (s *Store) Count(ctx context.Context, installationID int64) (int64, error) {
	var n int64
	err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM disk_state WHERE installation_id = ?`, installationID).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("diskstate: count: %w", err)
	}
	return n, nil
}
