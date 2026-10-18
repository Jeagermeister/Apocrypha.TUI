// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package loadout

import (
	"context"
	"testing"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/store/journal"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/sync/executor"
)

func TestOverrideStoreLifecycle(t *testing.T) {
	ctx := context.Background()
	s, j, d := newTestStore(t)
	o := NewOverrideStore(s)
	l, _ := s.Create(ctx, 1, "")

	// --- put file: lazily creates the "Overrides" group + item + file
	// (GetOrCreateOverridesGroup MAIN:189-209, entity creation :1033-1052)
	revise(t, j, "ingest", func(jtx *journal.Tx) error {
		return o.JournalPut(ctx, jtx, executor.OverrideEntry{
			LoadoutID: l.ID, Path: "external/config.json", Kind: executor.OverrideKindFile,
			SHA256: "v1hash", Size: 6,
		})
	})
	groups, _ := s.Groups(ctx, l.ID)
	var og Group
	for _, g := range groups {
		if g.Kind == GroupOverrides {
			og = g
		}
	}
	if og.ID == 0 || og.Name != OverridesGroupName {
		t.Fatalf("overrides group not created: %+v", groups)
	}
	items, _ := s.Items(ctx, og.ID)
	if len(items) != 1 || items[0].Name != "config.json" {
		t.Errorf("override item = %+v, want one named after the file", items)
	}

	got, ok, err := o.Get(ctx, nil, l.ID, "external/config.json")
	if err != nil || !ok || got.SHA256 != "v1hash" || got.Kind != executor.OverrideKindFile {
		t.Fatalf("Get = %+v, %v, %v", got, ok, err)
	}
	// case-insensitive lookup (C# GamePath semantics)
	if _, ok, _ := o.Get(ctx, nil, l.ID, "EXTERNAL/Config.JSON"); !ok {
		t.Error("Get must fold case")
	}

	// --- update in place: SAME entity, new hash (:1015-1029 — issue 2908)
	fileID := got.CreatedRev
	revise(t, j, "re-ingest", func(jtx *journal.Tx) error {
		return o.JournalPut(ctx, jtx, executor.OverrideEntry{
			LoadoutID: l.ID, Path: "external/config.json", Kind: executor.OverrideKindFile,
			SHA256: "v2hash", Size: 6,
		})
	})
	got2, _, _ := o.Get(ctx, nil, l.ID, "external/config.json")
	if got2.SHA256 != "v2hash" {
		t.Errorf("update lost: %+v", got2)
	}
	if got2.CreatedRev != fileID {
		t.Errorf("re-ingest created a new entity (%d → %d) — must update in place", fileID, got2.CreatedRev)
	}
	items2, _ := s.Items(ctx, og.ID)
	if len(items2) != 1 {
		t.Errorf("re-ingest duplicated the item: %+v", items2)
	}

	// --- put reified delete + list merge
	revise(t, j, "reify", func(jtx *journal.Tx) error {
		return o.JournalPut(ctx, jtx, executor.OverrideEntry{
			LoadoutID: l.ID, Path: "GameData/core.dat", Kind: executor.OverrideKindDelete,
			Reason: "Reified delete",
		})
	})
	list, err := o.List(ctx, l.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 {
		t.Fatalf("List = %+v, want the file + the reified delete", list)
	}
	// sorted by path: GameData/core.dat < external/config.json
	if list[0].Kind != executor.OverrideKindDelete || list[0].Path != "GameData/core.dat" || list[0].Reason != "Reified delete" {
		t.Errorf("List[0] = %+v", list[0])
	}
	if list[1].Kind != executor.OverrideKindFile || list[1].SHA256 != "v2hash" {
		t.Errorf("List[1] = %+v", list[1])
	}

	// --- JournalDelete on the file entry retracts file AND its (now empty)
	// item — the reify-retraction branch (MAIN:833)
	revise(t, j, "retract", func(jtx *journal.Tx) error {
		return o.JournalDelete(ctx, jtx, l.ID, "external/config.json")
	})
	if _, ok, _ := o.Get(ctx, nil, l.ID, "external/config.json"); ok {
		t.Error("file entry survived JournalDelete")
	}
	items3, _ := s.Items(ctx, og.ID)
	if len(items3) != 0 {
		t.Errorf("empty override item must be retracted too: %+v", items3)
	}
	// delete entry still there; deleting it clears the last record
	revise(t, j, "unreify", func(jtx *journal.Tx) error {
		return o.JournalDelete(ctx, jtx, l.ID, "gamedata/CORE.DAT") // case-folded
	})
	list2, _ := o.List(ctx, l.ID)
	if len(list2) != 0 {
		t.Errorf("after full retraction: %+v", list2)
	}

	// --- journaled: reverting the ingest revisions removes the rows (D5)
	var n int
	if err := d.SQL().QueryRowContext(ctx, `SELECT COUNT(*) FROM files`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Errorf("files rows = %d after retraction, want 0", n)
	}
}

// TestOverridePutRetractsOppositeKind — a path may not hold both a file and
// a reified delete. The old code let the two coexist and compared row ids
// from independent tables, so a stale delete could re-delete a restored file
// forever (P1-4).
func TestOverridePutRetractsOppositeKind(t *testing.T) {
	ctx := context.Background()
	s, j, d := newTestStore(t)
	o := NewOverrideStore(s)
	l, _ := s.Create(ctx, 1, "")

	revise(t, j, "delete", func(jtx *journal.Tx) error {
		return o.JournalPut(ctx, jtx, executor.OverrideEntry{
			LoadoutID: l.ID, Path: "x.dat", Kind: executor.OverrideKindDelete, Reason: "Reified delete",
		})
	})
	revise(t, j, "restore", func(jtx *journal.Tx) error {
		return o.JournalPut(ctx, jtx, executor.OverrideEntry{
			LoadoutID: l.ID, Path: "x.dat", Kind: executor.OverrideKindFile, SHA256: "aa", Size: 1,
		})
	})
	list, err := o.List(ctx, l.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].Kind != executor.OverrideKindFile {
		t.Fatalf("after restore: %+v, want only the file", list)
	}
	var dels int
	if err := d.SQL().QueryRowContext(ctx, `SELECT COUNT(*) FROM deleted_files`).Scan(&dels); err != nil {
		t.Fatal(err)
	}
	if dels != 0 {
		t.Errorf("deleted_files rows = %d, want 0 (retracted)", dels)
	}

	revise(t, j, "re-delete", func(jtx *journal.Tx) error {
		return o.JournalPut(ctx, jtx, executor.OverrideEntry{
			LoadoutID: l.ID, Path: "x.dat", Kind: executor.OverrideKindDelete, Reason: "Reified delete",
		})
	})
	list, err = o.List(ctx, l.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].Kind != executor.OverrideKindDelete {
		t.Fatalf("after re-delete: %+v, want only the delete", list)
	}
	var files int
	if err := d.SQL().QueryRowContext(ctx, `SELECT COUNT(*) FROM files`).Scan(&files); err != nil {
		t.Fatal(err)
	}
	if files != 0 {
		t.Errorf("files rows = %d, want 0 (retracted)", files)
	}
}

func TestOverrideStoreIsolatedPerLoadout(t *testing.T) {
	ctx := context.Background()
	s, j, _ := newTestStore(t)
	o := NewOverrideStore(s)
	a, _ := s.Create(ctx, 1, "A")
	b, _ := s.Create(ctx, 1, "B")
	revise(t, j, "ingest-a", func(jtx *journal.Tx) error {
		return o.JournalPut(ctx, jtx, executor.OverrideEntry{
			LoadoutID: a.ID, Path: "x.txt", Kind: executor.OverrideKindFile, SHA256: "aa", Size: 1,
		})
	})
	listB, _ := o.List(ctx, b.ID)
	if len(listB) != 0 {
		t.Errorf("loadout B sees A's overrides: %+v", listB)
	}
	if _, ok, _ := o.Get(ctx, nil, b.ID, "x.txt"); ok {
		t.Error("Get crossed loadouts")
	}
}
