// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

// Package syncstate persists the executor's bookkeeping (migration 0003):
// per-installation sync markers (the GameInstallMetadata analog — spec:
// Sdk/Games/Models/GameInstallMetadata.cs:50-62), the applied-state snapshot
// ("previously applied" side of the 3-way merge — spec:
// ILoadoutSynchronizer.cs:62-77; Plan 02 §3:93 snapshot-table option), and
// the sync_overrides entity table (ingested external changes + reified
// deletes) with its journal Codec (D5 before/after images).
package syncstate

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/store/diskstate"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/store/journal"
)

// Override kinds (sync_overrides.kind).
const (
	// KindOverride is an ingested external change — the C# Overrides-group
	// LoadoutFile (spec: ALoadoutSynchronizer.cs:988-1068).
	KindOverride = "override"
	// KindReifiedDelete is a user deletion promoted into the loadout — the
	// C# DeletedFile entity (spec: ALoadoutSynchronizer.cs:807-853).
	KindReifiedDelete = "reified_delete"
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

// Override is one sync_overrides row.
type Override struct {
	LoadoutID  int64
	Path       string // declared casing; joins fold case
	Kind       string // KindOverride | KindReifiedDelete
	SHA256     string // override only
	Size       int64  // override only
	Reason     string // reified_delete only
	CreatedRev int64
}

// Store reads/writes the migration-0003 tables.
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
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("syncstate: delete commit: %w", err)
	}
	return nil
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

// PutOverride upserts an override/reified-delete row inside the caller's
// transaction (the state-table half of a journal Mutate).
func (s *Store) PutOverride(ctx context.Context, tx *sql.Tx, o Override) error {
	q := `INSERT INTO sync_overrides (loadout_id, path, kind, sha256, size, reason, created_rev)
	      VALUES (?, ?, ?, ?, ?, ?, ?)
	      ON CONFLICT(loadout_id, path) DO UPDATE SET
	        kind = excluded.kind, sha256 = excluded.sha256, size = excluded.size,
	        reason = excluded.reason, created_rev = excluded.created_rev`
	if _, err := tx.ExecContext(ctx, q, o.LoadoutID, o.Path, o.Kind, o.SHA256, o.Size, o.Reason, o.CreatedRev); err != nil {
		return fmt.Errorf("syncstate: put override: %w", err)
	}
	return nil
}

// DeleteOverride removes a row inside the caller's transaction.
func (s *Store) DeleteOverride(ctx context.Context, tx *sql.Tx, loadoutID int64, path string) error {
	if _, err := tx.ExecContext(ctx,
		`DELETE FROM sync_overrides WHERE loadout_id = ? AND path = ?`, loadoutID, path); err != nil {
		return fmt.Errorf("syncstate: delete override: %w", err)
	}
	return nil
}

// GetOverride reads one row; tx may be nil to read outside a transaction.
func (s *Store) GetOverride(ctx context.Context, tx *sql.Tx, loadoutID int64, path string) (Override, bool, error) {
	q := `SELECT loadout_id, path, kind, sha256, size, reason, created_rev
	      FROM sync_overrides WHERE loadout_id = ? AND path = ?`
	var o Override
	var err error
	if tx != nil {
		err = tx.QueryRowContext(ctx, q, loadoutID, path).
			Scan(&o.LoadoutID, &o.Path, &o.Kind, &o.SHA256, &o.Size, &o.Reason, &o.CreatedRev)
	} else {
		err = s.db.QueryRowContext(ctx, q, loadoutID, path).
			Scan(&o.LoadoutID, &o.Path, &o.Kind, &o.SHA256, &o.Size, &o.Reason, &o.CreatedRev)
	}
	if err == sql.ErrNoRows {
		return Override{}, false, nil
	}
	if err != nil {
		return Override{}, false, fmt.Errorf("syncstate: get override: %w", err)
	}
	return o, true, nil
}

// ListOverrides returns all rows for a loadout, sorted by path — the
// executor folds them into the desired state at layer 2 (C#: they live in
// the Overrides group and flow through WinningFiles).
func (s *Store) ListOverrides(ctx context.Context, loadoutID int64) ([]Override, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT loadout_id, path, kind, sha256, size, reason, created_rev
		 FROM sync_overrides WHERE loadout_id = ? ORDER BY path`, loadoutID)
	if err != nil {
		return nil, fmt.Errorf("syncstate: list overrides: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []Override
	for rows.Next() {
		var o Override
		if err := rows.Scan(&o.LoadoutID, &o.Path, &o.Kind, &o.SHA256, &o.Size, &o.Reason, &o.CreatedRev); err != nil {
			return nil, fmt.Errorf("syncstate: scan override: %w", err)
		}
		out = append(out, o)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("syncstate: rows overrides: %w", err)
	}
	return out, nil
}

// ---------------------------------------------------------------------------
// Journal codec (D5): sync_overrides rows are journaled entities.
// ---------------------------------------------------------------------------

// OverrideEntity is the journal entity-type key (stable, never renamed —
// journal.Codec discipline).
const OverrideEntity = "sync_override"

// overrideID builds the journal entity id: "<loadoutID>:<path>". Paths may
// contain colons; the FIRST colon separates (SplitN 2), loadout ids never
// contain one.
func overrideID(loadoutID int64, path string) string {
	return strconv.FormatInt(loadoutID, 10) + ":" + path
}

// OverrideID is the exported entity-id builder — the executor needs it for
// journal Tx.Mutate calls (journal entity "sync_override").
func OverrideID(loadoutID int64, path string) string { return overrideID(loadoutID, path) }

func parseOverrideID(id string) (int64, string, error) {
	lo, path, ok := strings.Cut(id, ":")
	if !ok {
		return 0, "", fmt.Errorf("syncstate: malformed override id %q", id)
	}
	loadoutID, err := strconv.ParseInt(lo, 10, 64)
	if err != nil {
		return 0, "", fmt.Errorf("syncstate: malformed override id %q: %w", id, err)
	}
	return loadoutID, path, nil
}

// overrideImage is the journaled JSON image of one row.
type overrideImage struct {
	Kind       string `json:"kind"`
	SHA256     string `json:"sha256,omitempty"`
	Size       int64  `json:"size,omitempty"`
	Reason     string `json:"reason,omitempty"`
	CreatedRev int64  `json:"created_rev,omitempty"`
}

// OverrideCodec journals sync_overrides mutations (entity "sync_override").
// Register it when composing the journal: journal.New(db, syncstate.OverrideCodec()).
func OverrideCodec() journal.Codec { return overrideCodec{} }

type overrideCodec struct{}

func (overrideCodec) Entity() string { return OverrideEntity }

func (overrideCodec) Snapshot(ctx context.Context, tx *sql.Tx, id string) ([]byte, bool, error) {
	loadoutID, path, err := parseOverrideID(id)
	if err != nil {
		return nil, false, err
	}
	q := `SELECT kind, sha256, size, reason, created_rev FROM sync_overrides WHERE loadout_id = ? AND path = ?`
	var img overrideImage
	err = tx.QueryRowContext(ctx, q, loadoutID, path).
		Scan(&img.Kind, &img.SHA256, &img.Size, &img.Reason, &img.CreatedRev)
	if err == sql.ErrNoRows {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("syncstate: snapshot %q: %w", id, err)
	}
	data, err := json.Marshal(img)
	if err != nil {
		return nil, false, fmt.Errorf("syncstate: encode %q: %w", id, err)
	}
	return data, true, nil
}

func (overrideCodec) Restore(ctx context.Context, tx *sql.Tx, id string, data []byte) error {
	loadoutID, path, err := parseOverrideID(id)
	if err != nil {
		return err
	}
	if data == nil { // delete
		if _, err := tx.ExecContext(ctx,
			`DELETE FROM sync_overrides WHERE loadout_id = ? AND path = ?`, loadoutID, path); err != nil {
			return fmt.Errorf("syncstate: restore-delete %q: %w", id, err)
		}
		return nil
	}
	var img overrideImage
	if err := json.Unmarshal(data, &img); err != nil {
		return fmt.Errorf("syncstate: decode %q: %w", id, err)
	}
	q := `INSERT INTO sync_overrides (loadout_id, path, kind, sha256, size, reason, created_rev)
	      VALUES (?, ?, ?, ?, ?, ?, ?)
	      ON CONFLICT(loadout_id, path) DO UPDATE SET
	        kind = excluded.kind, sha256 = excluded.sha256, size = excluded.size,
	        reason = excluded.reason, created_rev = excluded.created_rev`
	if _, err := tx.ExecContext(ctx, q, loadoutID, path, img.Kind, img.SHA256, img.Size, img.Reason, img.CreatedRev); err != nil {
		return fmt.Errorf("syncstate: restore-put %q: %w", id, err)
	}
	return nil
}
