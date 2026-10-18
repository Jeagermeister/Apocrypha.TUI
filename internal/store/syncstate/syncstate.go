// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

// Package syncstate persists the executor's per-installation bookkeeping
// (migration 0003): the sync markers (GameInstallMetadata analog — spec:
// Sdk/Games/Models/GameInstallMetadata.cs:50-62) and the applied-state
// snapshot ("previously applied" side of the 3-way merge — spec:
// ILoadoutSynchronizer.cs:62-77; Plan 02 §3:93 snapshot-table option).
//
// The sync_overrides table this package briefly hosted was dissolved by the
// D16 absorption (migration 0005): ingested external changes and reified
// deletes live in the loadout-domain entities — see
// internal/domain/loadout/overrides.go (the executor.OverrideStore impl).
package syncstate

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/store/diskstate"
)

// State is one installation's sync markers.
type State struct {
	InstallationID int64
	// LastSyncedLoadoutID is nil when the installation was never applied
	// (C# GameInstallMetadata.LastSyncedLoadout).
	LastSyncedLoadoutID *int64
	// LastSyncedTx is the journal revision of the last successful apply
	// (LastSyncedLoadoutTransaction — the applied_state snapshot matches it).
	LastSyncedTx int64
	// LastScannedTx is the journal revision of the last disk scan
	// (LastScannedDiskStateTransaction).
	LastScannedTx int64
	// SwitchInProgressLoadoutID is the crash marker: non-nil means the last
	// loadout switch did not finish and the disk is an indeterminate mix
	// (SwitchInProgressLoadout — GameInstallMetadata.cs:50-62).
	SwitchInProgressLoadoutID *int64
}

// Store reads/writes the sync_state and applied_state tables.
type Store struct {
	db *sql.DB
}

// New wraps a database handle (same pattern as store/cas and store/diskstate).
func New(db *sql.DB) *Store {
	return &Store{db: db}
}

// Get returns an installation's markers; a never-synced installation yields
// the zero State (no row) without error.
func (s *Store) Get(ctx context.Context, installationID int64) (State, error) {
	st := State{InstallationID: installationID}
	q := `SELECT last_synced_loadout_id, last_synced_tx, last_scanned_tx, switch_in_progress_loadout_id
	      FROM sync_state WHERE installation_id = ?`
	err := s.db.QueryRowContext(ctx, q, installationID).
		Scan(&st.LastSyncedLoadoutID, &st.LastSyncedTx, &st.LastScannedTx, &st.SwitchInProgressLoadoutID)
	if err == sql.ErrNoRows {
		return State{InstallationID: installationID}, nil
	}
	if err != nil {
		return State{}, fmt.Errorf("syncstate: get: %w", err)
	}
	return st, nil
}

// MarkSwitchInProgress sets the crash marker in its OWN committed
// transaction, before anything touches the disk — the marker must be
// durable exactly while the disk is indeterminate (spec:
// ALoadoutSynchronizer.cs:1074-1079, comment :1040-1045).
func (s *Store) MarkSwitchInProgress(ctx context.Context, installationID, loadoutID int64) error {
	q := `INSERT INTO sync_state (installation_id, switch_in_progress_loadout_id)
	      VALUES (?, ?)
	      ON CONFLICT(installation_id) DO UPDATE SET switch_in_progress_loadout_id = excluded.switch_in_progress_loadout_id`
	if _, err := s.db.ExecContext(ctx, q, installationID, loadoutID); err != nil {
		return fmt.Errorf("syncstate: mark switch: %w", err)
	}
	return nil
}

// RecordScan stamps last_scanned_tx after a fresh disk index (C#
// ReindexState sets LastScannedDiskStateTransactionId — MAIN:1459-1462).
func (s *Store) RecordScan(ctx context.Context, installationID, rev int64) error {
	q := `INSERT INTO sync_state (installation_id, last_scanned_tx)
	      VALUES (?, ?)
	      ON CONFLICT(installation_id) DO UPDATE SET last_scanned_tx = excluded.last_scanned_tx`
	if _, err := s.db.ExecContext(ctx, q, installationID, rev); err != nil {
		return fmt.Errorf("syncstate: record scan: %w", err)
	}
	return nil
}

// CommitSync writes the apply-commit bookkeeping inside the caller's
// journal transaction (single-tx atomicity — spec: MAIN:529-547):
// last-synced markers, cleared switch marker, last-scanned tx, and the
// applied_state snapshot replacement.
func (s *Store) CommitSync(ctx context.Context, tx *sql.Tx, installationID, lastSyncedLoadoutID, rev int64, applied []diskstate.Row) error {
	q := `INSERT INTO sync_state (installation_id, last_synced_loadout_id, last_synced_tx, last_scanned_tx, switch_in_progress_loadout_id)
	      VALUES (?, ?, ?, ?, NULL)
	      ON CONFLICT(installation_id) DO UPDATE SET
	        last_synced_loadout_id = excluded.last_synced_loadout_id,
	        last_synced_tx = excluded.last_synced_tx,
	        last_scanned_tx = excluded.last_scanned_tx,
	        switch_in_progress_loadout_id = NULL`
	if _, err := tx.ExecContext(ctx, q, installationID, lastSyncedLoadoutID, rev, rev); err != nil {
		return fmt.Errorf("syncstate: commit markers: %w", err)
	}
	// ResetToVanilla passes lastSyncedLoadoutID = 0 → retract (NULL),
	// mirroring RunActions(installation) MAIN:767-771.
	if lastSyncedLoadoutID == 0 {
		if _, err := tx.ExecContext(ctx,
			`UPDATE sync_state SET last_synced_loadout_id = NULL WHERE installation_id = ?`, installationID); err != nil {
			return fmt.Errorf("syncstate: retract last synced: %w", err)
		}
	}
	if _, err := tx.ExecContext(ctx,
		`DELETE FROM applied_state WHERE installation_id = ?`, installationID); err != nil {
		return fmt.Errorf("syncstate: clear applied: %w", err)
	}
	const batch = 500
	for start := 0; start < len(applied); start += batch {
		end := min(start+batch, len(applied))
		chunk := applied[start:end]
		var sb strings.Builder
		sb.WriteString(`INSERT INTO applied_state (installation_id, path, sha256, size, mtime_ns, scanned_rev) VALUES `)
		args := make([]any, 0, len(chunk)*6)
		for i, r := range chunk {
			if i > 0 {
				sb.WriteString(", ")
			}
			sb.WriteString("(?, ?, ?, ?, ?, ?)")
			// scanned_rev is stamped from rev: the snapshot belongs to the
			// commit by definition (row values are ignored for that column)
			args = append(args, installationID, r.Path, r.SHA256, r.Size, r.MtimeNs, rev)
		}
		if _, err := tx.ExecContext(ctx, sb.String(), args...); err != nil {
			return fmt.Errorf("syncstate: insert applied: %w", err)
		}
	}
	return nil
}

// SaveApplied replaces the applied-state snapshot WITHOUT touching the
// markers — the baseline-adoption seeding path (wave-1 hashdb substitute):
// adopting the game folder asserts disk == baseline == applied, so the
// first loadout sync sees AAB (backup+extract) for modded-over game files
// instead of AxB (external-collision ingest). C# reaches the same state via
// its first-loadout ingest (LoadoutManager.cs:133-138) + hashdb layer 0.
func (s *Store) SaveApplied(ctx context.Context, installationID int64, rows []diskstate.Row) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("syncstate: save applied begin: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // no-op after Commit
	if _, err := tx.ExecContext(ctx, `DELETE FROM applied_state WHERE installation_id = ?`, installationID); err != nil {
		return fmt.Errorf("syncstate: save applied clear: %w", err)
	}
	const batch = 500
	for start := 0; start < len(rows); start += batch {
		end := min(start+batch, len(rows))
		chunk := rows[start:end]
		var sb strings.Builder
		sb.WriteString(`INSERT INTO applied_state (installation_id, path, sha256, size, mtime_ns, scanned_rev) VALUES `)
		args := make([]any, 0, len(chunk)*6)
		for i, r := range chunk {
			if i > 0 {
				sb.WriteString(", ")
			}
			sb.WriteString("(?, ?, ?, ?, ?, ?)")
			args = append(args, installationID, r.Path, r.SHA256, r.Size, r.MtimeNs, r.ScannedRev)
		}
		if _, err := tx.ExecContext(ctx, sb.String(), args...); err != nil {
			return fmt.Errorf("syncstate: save applied insert: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("syncstate: save applied commit: %w", err)
	}
	return nil
}

// ClearSwitchMarker retracts the crash marker without a full commit (the
// "target loadout was deleted" recovery branch — spec: MAIN:1097-1111).
func (s *Store) ClearSwitchMarker(ctx context.Context, installationID int64) error {
	q := `INSERT INTO sync_state (installation_id, switch_in_progress_loadout_id)
	      VALUES (?, NULL)
	      ON CONFLICT(installation_id) DO UPDATE SET switch_in_progress_loadout_id = NULL`
	if _, err := s.db.ExecContext(ctx, q, installationID); err != nil {
		return fmt.Errorf("syncstate: clear marker: %w", err)
	}
	return nil
}

// DeleteInstallation clears all of an installation's bookkeeping — markers
// and applied snapshot (the UnManage retraction of the metadata tx pointers,
// LoadoutManager.cs:355-380).
func (s *Store) DeleteInstallation(ctx context.Context, installationID int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("syncstate: delete begin: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // no-op after Commit
	if _, err := tx.ExecContext(ctx, `DELETE FROM sync_state WHERE installation_id = ?`, installationID); err != nil {
		return fmt.Errorf("syncstate: delete markers: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM applied_state WHERE installation_id = ?`, installationID); err != nil {
		return fmt.Errorf("syncstate: delete applied: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM game_files WHERE installation_id = ?`, installationID); err != nil {
		return fmt.Errorf("syncstate: delete baseline: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("syncstate: delete commit: %w", err)
	}
	return nil
}

// RollbackAppliedAfter removes applied-state rows written by revisions
// after `rev` — the revert companion to CommitSync.
//
// Semantics, stated honestly: runActions re-stamps EVERY applied row with
// the current revision on every commit, so after any apply all rows carry
// the latest scanned_rev and a revert to any past revision drops the whole
// snapshot. The next sync therefore re-converges from an empty "previously
// applied" view: files deployed inside the reverted range are re-ingested
// as overrides rather than deleted-with-backup as C#'s AsOf would do. This
// is a documented approximation, never data loss — deletes always back up
// first. Returns the number of rows dropped.
//
// Not atomic with journal.Revert (which owns its transaction): a crash
// between the two leaves applied rows for reverted syncs — the next sync
// re-converges.
func (s *Store) RollbackAppliedAfter(ctx context.Context, installationID, rev int64) (int64, error) {
	res, err := s.db.ExecContext(ctx,
		`DELETE FROM applied_state WHERE installation_id = ? AND scanned_rev > ?`, installationID, rev)
	if err != nil {
		return 0, fmt.Errorf("syncstate: rollback applied: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("syncstate: rollback applied rows: %w", err)
	}
	return n, nil
}

// LoadApplied returns the applied-state snapshot (previously applied disk
// state), sorted by (lowercase) path.
func (s *Store) LoadApplied(ctx context.Context, installationID int64) ([]diskstate.Row, error) {
	q := `SELECT path, sha256, size, mtime_ns, scanned_rev
	      FROM applied_state WHERE installation_id = ? ORDER BY path`
	rows, err := s.db.QueryContext(ctx, q, installationID)
	if err != nil {
		return nil, fmt.Errorf("syncstate: query applied: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []diskstate.Row
	for rows.Next() {
		var r diskstate.Row
		if err := rows.Scan(&r.Path, &r.SHA256, &r.Size, &r.MtimeNs, &r.ScannedRev); err != nil {
			return nil, fmt.Errorf("syncstate: scan applied: %w", err)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("syncstate: rows applied: %w", err)
	}
	return out, nil
}

// ---------------------------------------------------------------------------
// game_files — the wave-1 baseline (mini-hashdb, migration 0006)
// ---------------------------------------------------------------------------

// SaveBaseline replaces an installation's game-files baseline wholesale
// (adoption / rebaseline runs). Rows carry Path/SHA256/Size; MtimeNs and
// ScannedRev are ignored (the baseline caches content identity, not scan
// metadata).
func (s *Store) SaveBaseline(ctx context.Context, installationID int64, rows []diskstate.Row) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("syncstate: baseline begin: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // no-op after Commit

	if _, err := tx.ExecContext(ctx, `DELETE FROM game_files WHERE installation_id = ?`, installationID); err != nil {
		return fmt.Errorf("syncstate: baseline clear: %w", err)
	}
	now := time.Now().UTC().Format(time.RFC3339)
	stmt, err := tx.PrepareContext(ctx,
		`INSERT INTO game_files (installation_id, path, sha256, size, baselined_at) VALUES (?, ?, ?, ?, ?)`)
	if err != nil {
		return fmt.Errorf("syncstate: baseline prepare: %w", err)
	}
	defer func() { _ = stmt.Close() }()
	for _, r := range rows {
		if _, err := stmt.ExecContext(ctx, installationID, r.Path, r.SHA256, r.Size, now); err != nil {
			return fmt.Errorf("syncstate: baseline insert %s: %w", r.Path, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("syncstate: baseline commit: %w", err)
	}
	return nil
}

// LoadBaseline returns the game-files baseline sorted by path (rows carry
// Path/SHA256/Size; MtimeNs/ScannedRev stay zero).
func (s *Store) LoadBaseline(ctx context.Context, installationID int64) ([]diskstate.Row, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT path, sha256, size FROM game_files WHERE installation_id = ? ORDER BY path`, installationID)
	if err != nil {
		return nil, fmt.Errorf("syncstate: query baseline: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []diskstate.Row
	for rows.Next() {
		var r diskstate.Row
		if err := rows.Scan(&r.Path, &r.SHA256, &r.Size); err != nil {
			return nil, fmt.Errorf("syncstate: scan baseline: %w", err)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("syncstate: rows baseline: %w", err)
	}
	return out, nil
}

// HasBaseline reports whether an installation has a game-files baseline —
// the wave-1 VersionKnown source for the vanished-files guard.
func (s *Store) HasBaseline(ctx context.Context, installationID int64) (bool, error) {
	var n int
	if err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM game_files WHERE installation_id = ? LIMIT 1`, installationID).Scan(&n); err != nil {
		return false, fmt.Errorf("syncstate: baseline probe: %w", err)
	}
	return n > 0, nil
}

// ClearBaseline drops an installation's baseline (rebaseline / unmanage).
func (s *Store) ClearBaseline(ctx context.Context, installationID int64) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM game_files WHERE installation_id = ?`, installationID); err != nil {
		return fmt.Errorf("syncstate: baseline clear: %w", err)
	}
	return nil
}
