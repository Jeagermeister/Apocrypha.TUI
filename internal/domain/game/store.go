// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package game

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"
)

// InstallationRecord is one managed installation (an installations row —
// migration 0004). It is the persisted form of a detected Installation:
// `game manage` promotes a detection result, `game unmanage` removes it
// (the C# ManageInstallation get-or-create, LoadoutManager.cs:55-74).
type InstallationRecord struct {
	ID           int64
	GameID       string
	Store        Store
	StoreID      string
	Name         string
	Path         string
	TargetOS     TargetOS
	ProtonPrefix string
	DepotCache   string
	BuildID      string
	SizeOnDisk   uint64
	LocatorIDs   []string
	ManagedAt    time.Time
}

// Repo reads/writes the games + installations tables. Identity rows are NOT
// journaled (like sync_state/disk_state): managing is infrastructure state,
// not loadout content — journal revisions stay about loadout mutations
// (refines the C# model, where GameInstallMetadata lives in the datom store).
type Repo struct {
	db *sql.DB
}

// NewRepo wraps a database handle.
func NewRepo(db *sql.DB) *Repo {
	return &Repo{db: db}
}

// SeedGames upserts the static registry into the games table (idempotent;
// called by composition at startup so FKs always resolve).
func (r *Repo) SeedGames(ctx context.Context) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("game: seed begin: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // no-op after Commit

	for _, g := range Registry() {
		ids, err := json.Marshal(g.SteamAppIDs)
		if err != nil {
			return fmt.Errorf("game: seed %s: %w", g.ID, err)
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO games (id, nexus_game_id, display_name, store_json, module)
			 VALUES (?, ?, ?, ?, ?)
			 ON CONFLICT(id) DO UPDATE SET
			   nexus_game_id = excluded.nexus_game_id,
			   display_name  = excluded.display_name,
			   store_json    = excluded.store_json,
			   module        = excluded.module`,
			g.ID, g.NexusGameID, g.DisplayName, string(ids), string(g.Module)); err != nil {
			return fmt.Errorf("game: seed %s: %w", g.ID, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("game: seed commit: %w", err)
	}
	return nil
}

// Manage promotes a detected installation to a managed one (get-or-create on
// (store, store_id, path); fields refresh on re-manage). The registry
// definition must be non-nil — unsupported detections cannot be managed
// (they stay visible as detected-unmanaged, see package doc).
func (r *Repo) Manage(ctx context.Context, in Installation, g *Game) (int64, error) {
	if g == nil {
		return 0, fmt.Errorf("game: cannot manage %q: not a supported game", in.Name)
	}
	if err := r.SeedGames(ctx); err != nil {
		return 0, err
	}
	locators, err := json.Marshal(in.LocatorIDs)
	if err != nil {
		return 0, fmt.Errorf("game: manage %s: %w", in.StoreID, err)
	}
	var id int64
	err = r.db.QueryRowContext(ctx,
		`INSERT INTO installations
		   (game_id, store, store_id, name, path, target_os, proton_prefix,
		    depot_cache, build_id, size_on_disk, locator_json, managed_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(store, store_id, path) DO UPDATE SET
		   game_id = excluded.game_id, name = excluded.name,
		   target_os = excluded.target_os, proton_prefix = excluded.proton_prefix,
		   depot_cache = excluded.depot_cache, build_id = excluded.build_id,
		   size_on_disk = excluded.size_on_disk, locator_json = excluded.locator_json
		 RETURNING id`,
		g.ID, string(in.Store), in.StoreID, in.Name, in.Path, string(in.TargetOS),
		in.ProtonPrefix, in.DepotCache, in.BuildID, in.SizeOnDisk, string(locators),
		time.Now().UTC().Format(time.RFC3339)).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("game: manage %s: %w", in.StoreID, err)
	}
	return id, nil
}

const installationCols = `id, game_id, store, store_id, name, path, target_os,
	proton_prefix, depot_cache, build_id, size_on_disk, locator_json, managed_at`

func scanInstallation(scan func(dest ...any) error) (InstallationRecord, error) {
	var (
		rec       InstallationRecord
		store     string
		targetOS  string
		locatorJS string
		managedAt string
	)
	if err := scan(&rec.ID, &rec.GameID, &store, &rec.StoreID, &rec.Name, &rec.Path,
		&targetOS, &rec.ProtonPrefix, &rec.DepotCache, &rec.BuildID, &rec.SizeOnDisk,
		&locatorJS, &managedAt); err != nil {
		return InstallationRecord{}, err
	}
	rec.Store = Store(store)
	rec.TargetOS = TargetOS(targetOS)
	if locatorJS != "" {
		if err := json.Unmarshal([]byte(locatorJS), &rec.LocatorIDs); err != nil {
			return InstallationRecord{}, fmt.Errorf("game: locator_json: %w", err)
		}
	}
	if t, err := time.Parse(time.RFC3339, managedAt); err == nil {
		rec.ManagedAt = t
	}
	return rec, nil
}

// Get returns one managed installation by id.
func (r *Repo) Get(ctx context.Context, id int64) (InstallationRecord, bool, error) {
	row := r.db.QueryRowContext(ctx,
		`SELECT `+installationCols+` FROM installations WHERE id = ?`, id)
	rec, err := scanInstallation(row.Scan)
	if err == sql.ErrNoRows {
		return InstallationRecord{}, false, nil
	}
	if err != nil {
		return InstallationRecord{}, false, fmt.Errorf("game: get installation %d: %w", id, err)
	}
	return rec, true, nil
}

// List returns all managed installations, ordered by name.
func (r *Repo) List(ctx context.Context) ([]InstallationRecord, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT `+installationCols+` FROM installations ORDER BY name, id`)
	if err != nil {
		return nil, fmt.Errorf("game: list installations: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []InstallationRecord
	for rows.Next() {
		rec, err := scanInstallation(rows.Scan)
		if err != nil {
			return nil, fmt.Errorf("game: list installations: %w", err)
		}
		out = append(out, rec)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("game: list installations: %w", err)
	}
	return out, nil
}

// Unmanage removes the installation row. Callers (the loadout Manager) are
// responsible for the prior cleanup — deactivating, deleting loadouts,
// clearing sync/disk state and releasing CAS pins (the C# UnManage order,
// LoadoutManager.cs:326-385).
func (r *Repo) Unmanage(ctx context.Context, id int64) error {
	if _, err := r.db.ExecContext(ctx, `DELETE FROM installations WHERE id = ?`, id); err != nil {
		return fmt.Errorf("game: unmanage %d: %w", id, err)
	}
	return nil
}
