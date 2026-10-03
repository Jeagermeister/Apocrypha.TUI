// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package loadout

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/store/db"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/store/journal"
)

// newTestStore opens a temp datastore with all domain codecs registered and
// a fixture installation (FK target for loadouts).
func newTestStore(t *testing.T) (*Store, *journal.Journal, *db.DB) {
	t.Helper()
	ctx := context.Background()
	d, err := db.Open(ctx, filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	t.Cleanup(func() { _ = d.Close() })
	j, err := journal.New(d.SQL(), Codecs()...)
	if err != nil {
		t.Fatalf("journal.New: %v", err)
	}
	// minimal fixture identity rows (games/installations are not journaled)
	if _, err := d.SQL().ExecContext(ctx,
		`INSERT INTO games (id, nexus_game_id, display_name, store_json, module)
		 VALUES ('Test.Game', 0, 'Test Game', '{}', 'generic')`); err != nil {
		t.Fatal(err)
	}
	if _, err := d.SQL().ExecContext(ctx,
		`INSERT INTO installations (id, game_id, store, store_id, name, path, managed_at)
		 VALUES (1, 'Test.Game', 'steam', '123', 'Test Game', '/games/test', '2026-01-01T00:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	return NewStore(d.SQL(), j), j, d
}

// revise runs fn inside a journal revision (test access to tx-level APIs).
func revise(t *testing.T, j *journal.Journal, label string, fn func(*journal.Tx) error) int64 {
	t.Helper()
	rev, err := j.Revise(context.Background(), label, fn)
	if err != nil {
		t.Fatalf("%s: %v", label, err)
	}
	return rev
}
