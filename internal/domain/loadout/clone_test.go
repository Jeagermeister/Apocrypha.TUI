// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package loadout

import (
	"context"
	"testing"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/store/journal"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/sync/executor"
)

func TestCloneCopiesEverythingButNames(t *testing.T) {
	ctx := context.Background()
	s, j, _ := newTestStore(t)
	mt := buildModTree(t, s, 1, "mods/a.esp", "aaa")
	// a reified delete + a sort order to carry (CopyLoadout_CopiesLoadOrder
	// :151-178)
	if err := s.SetSortOrder(ctx, mt.loadoutID, "plugins", []string{"a.esp", "b.esp"}); err != nil {
		t.Fatal(err)
	}
	revise(t, j, "reify", func(jtx *journal.Tx) error {
		return NewOverrideStore(s).JournalPut(ctx, jtx, executor.OverrideEntry{
			LoadoutID: mt.loadoutID, Path: "gone.dat",
			Kind: executor.OverrideKindDelete, Reason: "Reified delete",
		})
	})

	clone, err := s.Clone(ctx, mt.loadoutID, "")
	if err != nil {
		t.Fatal(err)
	}
	if clone.ID == mt.loadoutID {
		t.Fatal("clone reused the source id")
	}
	// name/short reset (:234-239 — "Loadout <newShort>", NOT "Copy of")
	if clone.Name != "Loadout B" || clone.ShortName != "B" {
		t.Errorf("clone names = %q/%q, want 'Loadout B'/B", clone.Name, clone.ShortName)
	}
	if clone.InstallationID != 1 || clone.Kind != KindDefault {
		t.Errorf("clone identity = %+v", clone)
	}

	// groups: My Mods + mod group + none else; priorities copied verbatim
	// (:208-209)
	groups, _ := s.Groups(ctx, clone.ID)
	if len(groups) != 2 {
		t.Fatalf("clone groups = %+v, want 2 (My Mods + mod group)", groups)
	}
	var modGroup Group
	for _, g := range groups {
		if g.Kind == GroupRegular {
			modGroup = g
		}
		if g.ID == mt.groupID {
			t.Error("clone group reused a source id")
		}
	}
	if modGroup.Priority != 1 {
		t.Errorf("clone priority = %d, want 1 (copied verbatim)", modGroup.Priority)
	}

	// items+files copied under remapped ids, same content
	items, _ := s.Items(ctx, modGroup.ID)
	if len(items) != 1 || items[0].ID == mt.itemID {
		t.Fatalf("clone items = %+v", items)
	}
	files, _ := s.ItemFiles(ctx, items[0].ID)
	if len(files) != 1 || files[0].TargetPath != "mods/a.esp" || files[0].SHA256 != "aaa" {
		t.Errorf("clone files = %+v", files)
	}

	// reified delete carried
	dels, _ := s.DeletedFiles(ctx, clone.ID)
	if len(dels) != 1 || dels[0].TargetPath != "gone.dat" {
		t.Errorf("clone reified deletes = %+v", dels)
	}

	// sort order carried and re-referenced to the CLONE (:176-177)
	orders, _ := s.SortOrders(ctx, clone.ID)
	if len(orders) != 1 || orders[0].LoadoutID != clone.ID ||
		len(orders[0].Positions) != 2 || orders[0].Positions[0] != "a.esp" {
		t.Errorf("clone sort orders = %+v", orders)
	}

	// source untouched
	srcGroups, _ := s.Groups(ctx, mt.loadoutID)
	if len(srcGroups) != 2 {
		t.Errorf("source groups changed: %+v", srcGroups)
	}
	srcOrders, _ := s.SortOrders(ctx, mt.loadoutID)
	if len(srcOrders) != 1 || srcOrders[0].LoadoutID != mt.loadoutID {
		t.Errorf("source sort order changed: %+v", srcOrders)
	}
}

func TestCloneSuggestedName(t *testing.T) {
	ctx := context.Background()
	s, _, _ := newTestStore(t)
	l, _ := s.Create(ctx, 1, "Original")
	clone, err := s.Clone(ctx, l.ID, "My Copy")
	if err != nil {
		t.Fatal(err)
	}
	if clone.Name != "My Copy" {
		t.Errorf("clone name = %q, want the suggested one", clone.Name)
	}
	if clone.ShortName == l.ShortName {
		t.Error("clone must get a fresh short name")
	}
}
