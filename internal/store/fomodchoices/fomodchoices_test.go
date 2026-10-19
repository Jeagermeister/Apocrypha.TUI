// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package fomodchoices

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/store/db"
)

func setup(t *testing.T) *Store {
	t.Helper()
	ctx := context.Background()
	d, err := db.Open(ctx, filepath.Join(t.TempDir(), "choices.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })
	// Minimal parent chain for the FKs (games → installations → loadouts,
	// library items).
	for _, stmt := range []string{
		`INSERT INTO games (id, display_name, module) VALUES ('test', 'Test', 'generic')`,
		`INSERT INTO installations (id, game_id, store, store_id, path, managed_at) VALUES (1, 'test', 'steam', '1', '/tmp/game', '2026-01-01T00:00:00Z')`,
		`INSERT INTO loadouts (id, installation_id, name, created_at) VALUES (11, 1, 'Loadout A', '2026-01-01T00:00:00Z')`,
		`INSERT INTO library_items (id, name, sha256, size, is_archive, created_at) VALUES (1, 'One', 'aa', 0, 1, '2026-01-01T00:00:00Z'), (2, 'Two', 'bb', 0, 1, '2026-01-01T00:00:00Z')`,
	} {
		if _, err := d.SQL().ExecContext(ctx, stmt); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}
	return New(d.SQL())
}

func TestSaveGetUpdate(t *testing.T) {
	ctx := context.Background()
	s := setup(t)

	if _, ok, err := s.Get(ctx, 1, 11); err != nil || ok {
		t.Fatalf("empty get = %v/%v", ok, err)
	}
	if err := s.Save(ctx, 1, 11, `{"type":"fomod"}`, "wizard"); err != nil {
		t.Fatal(err)
	}
	c, ok, err := s.Get(ctx, 1, 11)
	if err != nil || !ok || c.ChoicesJSON != `{"type":"fomod"}` || c.Source != "wizard" || c.LoadoutID == nil || *c.LoadoutID != 11 {
		t.Fatalf("get = %+v/%v/%v", c, ok, err)
	}
	if err := s.Save(ctx, 1, 11, `{"type":"fomod","options":[]}`, "collection"); err != nil {
		t.Fatal(err)
	}
	if c, _, _ := s.Get(ctx, 1, 11); c.ChoicesJSON != `{"type":"fomod","options":[]}` || c.Source != "collection" {
		t.Fatalf("update failed: %+v", c)
	}
	// The library default (NULL loadout) is a distinct scope.
	if err := s.Save(ctx, 1, 0, `{"default":true}`, ""); err != nil {
		t.Fatal(err)
	}
	c, ok, _ = s.Get(ctx, 1, 0)
	if !ok || c.LoadoutID != nil || c.Source != "wizard" {
		t.Fatalf("default scope = %+v/%v", c, ok)
	}
	if _, ok, _ := s.Get(ctx, 1, 12); ok {
		t.Fatal("unrelated loadout scope leaked")
	}
}

func TestCopyScopes(t *testing.T) {
	ctx := context.Background()
	s := setup(t)
	if err := s.Save(ctx, 1, 11, `{"scope":11}`, "wizard"); err != nil {
		t.Fatal(err)
	}
	if err := s.Save(ctx, 1, 0, `{"scope":0}`, "wizard"); err != nil {
		t.Fatal(err)
	}
	// Existing target rows win over the copy.
	if err := s.Save(ctx, 2, 11, `{"existing":true}`, "wizard"); err != nil {
		t.Fatal(err)
	}
	if err := s.Copy(ctx, 1, 2); err != nil {
		t.Fatal(err)
	}
	if c, ok, _ := s.Get(ctx, 2, 11); !ok || c.ChoicesJSON != `{"existing":true}` {
		t.Fatalf("copy overwrote target: %+v", c)
	}
	if c, ok, _ := s.Get(ctx, 2, 12); ok {
		t.Fatalf("copied a scope that did not exist: %+v", c)
	}
	if c, ok, _ := s.Get(ctx, 2, 0); !ok || c.ChoicesJSON != `{"scope":0}` {
		t.Fatalf("default not copied: %+v/%v", c, ok)
	}
}
