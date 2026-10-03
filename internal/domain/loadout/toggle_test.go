// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package loadout

import (
	"context"
	"testing"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/store/journal"
)

// buildModTree makes: loadout → "My Mods" collection → mod group (with
// priority) → one item with one file. Returns ids.
type modTree struct {
	loadoutID, groupID, itemID, fileID int64
}

func buildModTree(t *testing.T, s *Store, installationID int64, path, sha string) modTree {
	t.Helper()
	ctx := context.Background()
	l, err := s.Create(ctx, installationID, "")
	if err != nil {
		t.Fatal(err)
	}
	g, err := s.AddModGroup(ctx, l.ID, "Mod "+path)
	if err != nil {
		t.Fatal(err)
	}
	it, err := s.CreateItemWithFiles(ctx, g.ID, "item "+path, []NewFile{{TargetPath: path, SHA256: sha, Size: int64(len(sha))}})
	if err != nil {
		t.Fatal(err)
	}
	files, err := s.ItemFiles(ctx, it.ID)
	if err != nil || len(files) != 1 {
		t.Fatalf("files = %+v, %v", files, err)
	}
	return modTree{loadoutID: l.ID, groupID: g.ID, itemID: it.ID, fileID: files[0].ID}
}

func TestSetEnabledItemMarker(t *testing.T) {
	ctx := context.Background()
	s, _, _ := newTestStore(t)
	mt := buildModTree(t, s, 1, "a.txt", "aaa")

	enabled, err := s.ItemEnabled(ctx, mt.itemID)
	if err != nil || !enabled {
		t.Fatalf("fresh item must be enabled: %v %v", enabled, err)
	}

	changed, skipped, err := s.SetEnabled(ctx, mt.loadoutID, []int64{mt.itemID}, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	if changed != 1 || len(skipped) != 0 {
		t.Errorf("disable: changed=%d skipped=%+v", changed, skipped)
	}
	if enabled, _ := s.ItemEnabled(ctx, mt.itemID); enabled {
		t.Error("item still enabled after disable")
	}
	// idempotent: second disable changes nothing
	changed, _, _ = s.SetEnabled(ctx, mt.loadoutID, []int64{mt.itemID}, nil, false)
	if changed != 0 {
		t.Errorf("second disable changed %d, want 0", changed)
	}
	// re-enable
	if _, _, err := s.SetEnabled(ctx, mt.loadoutID, []int64{mt.itemID}, nil, true); err != nil {
		t.Fatal(err)
	}
	if enabled, _ := s.ItemEnabled(ctx, mt.itemID); !enabled {
		t.Error("item not re-enabled")
	}
}

func TestDisabledGroupImpliesItems(t *testing.T) {
	ctx := context.Background()
	s, _, _ := newTestStore(t)
	mt := buildModTree(t, s, 1, "a.txt", "aaa")

	// toggling the GROUP sets only the group marker (:796-799) — the item
	// keeps its own state, but effective enablement is hierarchical
	// (Synchronizer.sql:26-28)
	if _, _, err := s.SetEnabled(ctx, mt.loadoutID, nil, []int64{mt.groupID}, false); err != nil {
		t.Fatal(err)
	}
	g, _, _ := s.Group(ctx, mt.groupID)
	if !g.Disabled {
		t.Error("group marker not set")
	}
	if enabled, _ := s.ItemEnabled(ctx, mt.itemID); enabled {
		t.Error("item under a disabled group must be effectively disabled")
	}

	// and the item is no longer TOGGLEABLE — its state is implied
	// ("The collection ... is switched off", LoadoutViewModel.cs:743-750)
	changed, skipped, err := s.SetEnabled(ctx, mt.loadoutID, []int64{mt.itemID}, nil, true)
	if err != nil {
		t.Fatal(err)
	}
	if changed != 0 || len(skipped) != 1 || skipped[0].Reason != SkipParentDisabled {
		t.Errorf("toggle under disabled parent: changed=%d skipped=%+v, want skip/parent-disabled", changed, skipped)
	}

	// re-enable the group → the item is effective again (its own marker was
	// never touched)
	if _, _, err := s.SetEnabled(ctx, mt.loadoutID, nil, []int64{mt.groupID}, true); err != nil {
		t.Fatal(err)
	}
	if enabled, _ := s.ItemEnabled(ctx, mt.itemID); !enabled {
		t.Error("item must be enabled after the group re-enables")
	}
}

func TestCollectionRequiredLock(t *testing.T) {
	// items inside a collection-required group are locked ("This mod is
	// required by the collection ... and can't be turned off",
	// LoadoutViewModel.cs:761; IsRequired attribute semantics,
	// NexusCollectionItemLoadoutGroup.cs:16)
	ctx := context.Background()
	s, j, _ := newTestStore(t)
	mt := buildModTree(t, s, 1, "a.txt", "aaa")
	// mark the group collection-required via the meta seam
	revise(t, j, "lock", func(jtx *journal.Tx) error {
		g, ok, err := snapshotGroup(ctx, jtx.SQL(), mt.groupID)
		if err != nil || !ok {
			return err
		}
		g.CollectionMetaJSON = `{"required":true}`
		return restoreGroup(ctx, jtx.SQL(), mt.groupID, g)
	})

	changed, skipped, err := s.SetEnabled(ctx, mt.loadoutID, []int64{mt.itemID}, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	if changed != 0 || len(skipped) != 1 || skipped[0].Reason != SkipCollectionRequired {
		t.Errorf("required-lock: changed=%d skipped=%+v, want skip/collection-required", changed, skipped)
	}
}

func TestToggleDirection(t *testing.T) {
	ctx := context.Background()
	s, _, _ := newTestStore(t)
	a := buildModTree(t, s, 1, "a.txt", "aaa")
	// all disabled → enable; any enabled → disable (:774-775)
	enable, err := s.ToggleDirection(ctx, []int64{a.itemID})
	if err != nil {
		t.Fatal(err)
	}
	if enable {
		t.Error("fresh (enabled) items must toggle toward disable")
	}
	if _, _, err := s.SetEnabled(ctx, a.loadoutID, []int64{a.itemID}, nil, false); err != nil {
		t.Fatal(err)
	}
	enable, err = s.ToggleDirection(ctx, []int64{a.itemID})
	if err != nil {
		t.Fatal(err)
	}
	if !enable {
		t.Error("all-disabled batch must toggle toward enable")
	}
}
