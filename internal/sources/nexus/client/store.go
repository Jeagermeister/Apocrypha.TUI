// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package client

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// Store caches Nexus mod/file metadata in SQLite (migration 0009). It is a
// remote cache, not loadout content, so rows are not journaled.
type Store struct {
	db *sql.DB
}

// NewStore wraps a migrated database.
func NewStore(db *sql.DB) *Store { return &Store{db: db} }

// CachedMod is one nexus_mods row.
type CachedMod struct {
	ModInfo
	FetchedAt time.Time
}

// CachedFile is one nexus_files row.
type CachedFile struct {
	ModFile
	FetchedAt time.Time
}

// UpsertMod writes/refreshes a mod-page row.
func (s *Store) UpsertMod(ctx context.Context, domain string, m ModInfo) error {
	now := time.Now().UTC().Format(time.RFC3339)
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO nexus_mods
		   (domain, mod_id, uid, game_id, name, summary, version, author, category_id, available, updated_at, fetched_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(domain, mod_id) DO UPDATE SET
		   uid = excluded.uid, game_id = excluded.game_id, name = excluded.name,
		   summary = excluded.summary, version = excluded.version, author = excluded.author,
		   category_id = excluded.category_id, available = excluded.available,
		   updated_at = excluded.updated_at, fetched_at = excluded.fetched_at`,
		domain, m.ModID, m.UID, m.GameID, m.Name, m.Summary, m.Version, m.Author,
		m.CategoryID, btoi(m.Available), m.UpdatedTimestamp, now)
	if err != nil {
		return fmt.Errorf("nexus cache: upsert mod %s/%d: %w", domain, m.ModID, err)
	}
	return nil
}

// Mod reads one cached mod page.
func (s *Store) Mod(ctx context.Context, domain string, modID uint64) (CachedMod, bool, error) {
	var (
		m       CachedMod
		avail   int
		fetched string
	)
	err := s.db.QueryRowContext(ctx,
		`SELECT uid, mod_id, game_id, name, summary, version, author, category_id,
		        available, updated_at, fetched_at
		   FROM nexus_mods WHERE domain = ? AND mod_id = ?`, domain, modID).
		Scan(&m.UID, &m.ModID, &m.GameID, &m.Name, &m.Summary, &m.Version, &m.Author,
			&m.CategoryID, &avail, &m.UpdatedTimestamp, &fetched)
	if errors.Is(err, sql.ErrNoRows) {
		return CachedMod{}, false, nil
	}
	if err != nil {
		return CachedMod{}, false, fmt.Errorf("nexus cache: mod %s/%d: %w", domain, modID, err)
	}
	m.Available = avail != 0
	m.FetchedAt, _ = time.Parse(time.RFC3339, fetched)
	m.DomainName = domain
	return m, true, nil
}

// UpsertFile writes/refreshes a file row.
func (s *Store) UpsertFile(ctx context.Context, domain string, modID uint64, f ModFile) error {
	now := time.Now().UTC().Format(time.RFC3339)
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO nexus_files
		   (domain, mod_id, file_id, uid, name, version, mod_version, file_name,
		    category_name, is_primary, size_kb, size_bytes, uploaded_at, fetched_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(domain, mod_id, file_id) DO UPDATE SET
		   uid = excluded.uid, name = excluded.name, version = excluded.version,
		   mod_version = excluded.mod_version, file_name = excluded.file_name,
		   category_name = excluded.category_name, is_primary = excluded.is_primary,
		   size_kb = excluded.size_kb, size_bytes = excluded.size_bytes,
		   uploaded_at = excluded.uploaded_at, fetched_at = excluded.fetched_at`,
		domain, modID, f.FileID, f.UID, f.Name, f.Version, f.ModVersion, f.FileName,
		f.CategoryName, btoi(f.IsPrimary), f.SizeKB, f.SizeInBytes, f.UploadedTimestamp, now)
	if err != nil {
		return fmt.Errorf("nexus cache: upsert file %s/%d/%d: %w", domain, modID, f.FileID, err)
	}
	return nil
}

// File reads one cached file row.
func (s *Store) File(ctx context.Context, domain string, modID, fileID uint64) (CachedFile, bool, error) {
	var (
		f       CachedFile
		primary int
		fetched string
	)
	err := s.db.QueryRowContext(ctx,
		`SELECT uid, file_id, name, version, mod_version, file_name, category_name,
		        is_primary, size_kb, size_bytes, uploaded_at, fetched_at
		   FROM nexus_files WHERE domain = ? AND mod_id = ? AND file_id = ?`,
		domain, modID, fileID).
		Scan(&f.UID, &f.FileID, &f.Name, &f.Version, &f.ModVersion, &f.FileName,
			&f.CategoryName, &primary, &f.SizeKB, &f.SizeInBytes, &f.UploadedTimestamp, &fetched)
	if errors.Is(err, sql.ErrNoRows) {
		return CachedFile{}, false, nil
	}
	if err != nil {
		return CachedFile{}, false, fmt.Errorf("nexus cache: file %s/%d/%d: %w", domain, modID, fileID, err)
	}
	f.IsPrimary = primary != 0
	f.FetchedAt, _ = time.Parse(time.RFC3339, fetched)
	return f, true, nil
}

// GetOrAddMod returns a cached mod page when fresher than maxAge; otherwise it
// fetches once and upserts (GetOrAddModPage semantics). maxAge <= 0 forces a
// fetch.
func (s *Store) GetOrAddMod(ctx context.Context, c *Client, domain string, modID uint64, maxAge time.Duration) (CachedMod, error) {
	if maxAge > 0 {
		if m, ok, err := s.Mod(ctx, domain, modID); err != nil {
			return CachedMod{}, err
		} else if ok && time.Since(m.FetchedAt) <= maxAge {
			return m, nil
		}
	}
	resp, err := c.ModInfo(ctx, domain, modID)
	if err != nil {
		return CachedMod{}, err
	}
	resp.Data.DomainName = domain
	if resp.Data.ModID == 0 {
		resp.Data.ModID = int64(modID)
	}
	if err := s.UpsertMod(ctx, domain, resp.Data); err != nil {
		return CachedMod{}, err
	}
	m, _, err := s.Mod(ctx, domain, modID)
	return m, err
}

// GetOrAddFile returns a cached file row when fresher than maxAge; otherwise it
// fetches once and upserts.
func (s *Store) GetOrAddFile(ctx context.Context, c *Client, domain string, modID, fileID uint64, maxAge time.Duration) (CachedFile, error) {
	if maxAge > 0 {
		if f, ok, err := s.File(ctx, domain, modID, fileID); err != nil {
			return CachedFile{}, err
		} else if ok && time.Since(f.FetchedAt) <= maxAge {
			return f, nil
		}
	}
	resp, err := c.ModFile(ctx, domain, modID, fileID)
	if err != nil {
		return CachedFile{}, err
	}
	if resp.Data.FileID == 0 {
		resp.Data.FileID = fileID
	}
	if err := s.UpsertFile(ctx, domain, modID, resp.Data); err != nil {
		return CachedFile{}, err
	}
	f, _, err := s.File(ctx, domain, modID, fileID)
	return f, err
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}
