// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

// Package fomodchoices persists FOMOD preset choices (migration 0011).
//
// The stored text is the engine's name-based Preset JSON (the collection
// `Choices` shape); this package never interprets it, so the store layer does
// not depend on the games/fomod package. Scope is (library item, loadout) with
// loadout 0 meaning the library-level default used for new loadouts.
package fomodchoices

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// Choice is one stored preset row.
type Choice struct {
	LibraryItemID int64
	LoadoutID     *int64
	ChoicesJSON   string
	Source        string
	UpdatedAt     time.Time
}

// Store reads/writes fomod_choices.
type Store struct{ db *sql.DB }

// New wires a store over the datastore handle.
func New(db *sql.DB) *Store { return &Store{db: db} }

// Get returns the preset for a scope. loadoutID=0 is the library default.
func (s *Store) Get(ctx context.Context, libraryItemID, loadoutID int64) (Choice, bool, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT library_item_id, loadout_id, choices_json, source, updated_at
		   FROM fomod_choices
		  WHERE library_item_id = ? AND COALESCE(loadout_id, 0) = ?`,
		libraryItemID, loadoutID)
	var (
		c         Choice
		loadout   sql.NullInt64
		updatedAt string
	)
	if err := row.Scan(&c.LibraryItemID, &loadout, &c.ChoicesJSON, &c.Source, &updatedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Choice{}, false, nil
		}
		return Choice{}, false, fmt.Errorf("fomodchoices: get item %d loadout %d: %w", libraryItemID, loadoutID, err)
	}
	if loadout.Valid {
		id := loadout.Int64
		c.LoadoutID = &id
	}
	c.UpdatedAt, _ = time.Parse(time.RFC3339Nano, updatedAt)
	return c, true, nil
}

// Save upserts the preset for a scope (loadoutID=0 = library default).
func (s *Store) Save(ctx context.Context, libraryItemID, loadoutID int64, choicesJSON, source string) error {
	var scope any
	if loadoutID != 0 {
		scope = loadoutID
	}
	if source == "" {
		source = "wizard"
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO fomod_choices (library_item_id, loadout_id, choices_json, source, updated_at)
		 VALUES (?, ?, ?, ?, ?)
		 ON CONFLICT DO UPDATE SET
		   choices_json = excluded.choices_json,
		   source = excluded.source,
		   updated_at = excluded.updated_at`,
		libraryItemID, scope, choicesJSON, source, time.Now().UTC().Format(time.RFC3339Nano))
	if err != nil {
		return fmt.Errorf("fomodchoices: save item %d loadout %d: %w", libraryItemID, loadoutID, err)
	}
	return nil
}

// Copy carries every stored scope from one library item to another (the 3.7
// update path creates a new item id). Existing rows in the target win.
func (s *Store) Copy(ctx context.Context, fromItemID, toItemID int64) error {
	rows, err := s.db.QueryContext(ctx,
		`SELECT COALESCE(loadout_id, 0), choices_json, source FROM fomod_choices WHERE library_item_id = ?`,
		fromItemID)
	if err != nil {
		return fmt.Errorf("fomodchoices: copy read item %d: %w", fromItemID, err)
	}
	defer func() { _ = rows.Close() }()
	type row struct {
		loadoutID int64
		json      string
		source    string
	}
	var all []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.loadoutID, &r.json, &r.source); err != nil {
			return fmt.Errorf("fomodchoices: copy scan: %w", err)
		}
		all = append(all, r)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, r := range all {
		if _, exists, err := s.Get(ctx, toItemID, r.loadoutID); err != nil {
			return err
		} else if exists {
			continue
		}
		if err := s.Save(ctx, toItemID, r.loadoutID, r.json, r.source); err != nil {
			return err
		}
	}
	return nil
}
