// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package loadout

import (
	"context"
	"strings"
	"testing"
)

func TestCreateLoadout(t *testing.T) {
	ctx := context.Background()
	s, _, _ := newTestStore(t)

	l, err := s.Create(ctx, 1, "")
	if err != nil {
		t.Fatal(err)
	}
	// LoadoutManager.cs:104-113 defaults
	if l.Name != "Loadout A" || l.ShortName != "A" || l.Kind != KindDefault || !l.IsVisible() {
		t.Errorf("loadout = %+v, want 'Loadout A'/A/default/visible", l)
	}
	if l.InstallationID != 1 {
		t.Errorf("installation = %d", l.InstallationID)
	}
	// exactly ONE group: the "My Mods" collection (:115-128)
	groups, err := s.Groups(ctx, l.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(groups) != 1 || groups[0].Name != DefaultGroupName || groups[0].Kind != GroupCollection || groups[0].ReadOnly {
		t.Errorf("groups = %+v, want exactly one writable %q collection", groups, DefaultGroupName)
	}

	// suggested name wins over the default
	l2, err := s.Create(ctx, 1, "Modded Run")
	if err != nil {
		t.Fatal(err)
	}
	if l2.Name != "Modded Run" || l2.ShortName != "B" {
		t.Errorf("second loadout = %+v, want 'Modded Run'/B", l2)
	}
}

func TestShortNameCycle(t *testing.T) {
	ctx := context.Background()
	s, _, _ := newTestStore(t)
	// A..Z then AA (LoadoutNameProvider.cs:14-50)
	var last Loadout
	for i := 0; i < 27; i++ {
		l, err := s.Create(ctx, 1, "")
		if err != nil {
			t.Fatalf("create %d: %v", i, err)
		}
		last = l
	}
	if last.ShortName != "AA" {
		t.Errorf("27th short name = %q, want AA (A..Z then AA..ZZ cycle)", last.ShortName)
	}
	// a deleted loadout's short name FREES UP for reuse: the cycle scans
	// visible loadouts only (GetNewShortName :96-99 — faithful to C#)
	if err := s.MarkDeleted(ctx, last.ID); err != nil {
		t.Fatal(err)
	}
	next, err := s.Create(ctx, 1, "")
	if err != nil {
		t.Fatal(err)
	}
	if next.ShortName != "AA" {
		t.Errorf("after deleting AA: next = %q, want AA (deleted short names are reused — C# scans visible loadouts only)", next.ShortName)
	}
}

func TestResolveIDOrName(t *testing.T) {
	ctx := context.Background()
	s, _, _ := newTestStore(t)
	l, _ := s.Create(ctx, 1, "Main")

	// by id
	got, err := s.Resolve(ctx, 1, "1")
	if err != nil || got.ID != l.ID {
		t.Errorf("resolve by id: %v, %v", got, err)
	}
	// by unique name
	got, err = s.Resolve(ctx, 1, "Main")
	if err != nil || got.ID != l.ID {
		t.Errorf("resolve by name: %v, %v", got, err)
	}
	// unknown
	if _, err := s.Resolve(ctx, 1, "nope"); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Errorf("unknown ref: %v, want ErrNotFound", err)
	}
	// wrong installation
	if _, err := s.Resolve(ctx, 99, "Main"); err == nil {
		t.Error("cross-installation resolve must fail")
	}
	// ambiguous name → ErrAmbiguous listing candidates (D16)
	if _, err := s.Create(ctx, 1, "Main"); err != nil {
		t.Fatal(err)
	}
	_, err = s.Resolve(ctx, 1, "Main")
	if err == nil || !strings.Contains(err.Error(), "ambiguous") || !strings.Contains(err.Error(), "[1, 2]") {
		t.Errorf("ambiguous resolve = %v, want ErrAmbiguous with candidate ids", err)
	}
}

func TestCreateIsRevertable(t *testing.T) {
	// D5: domain mutations are journal entities — reverting the creation
	// revision removes loadout AND its group (codec Restore(nil) deletes)
	ctx := context.Background()
	s, j, d := newTestStore(t)
	l, err := s.Create(ctx, 1, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := j.Revert(ctx, 0); err != nil { // undo everything after rev 0
		t.Fatalf("Revert: %v", err)
	}
	var n int
	if err := d.SQL().QueryRowContext(ctx, `SELECT COUNT(*) FROM loadouts WHERE id = ?`, l.ID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Error("revert left the loadout row")
	}
	if err := d.SQL().QueryRowContext(ctx, `SELECT COUNT(*) FROM groups`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Error("revert left the My Mods group")
	}
}

func TestMarkDeletedHides(t *testing.T) {
	ctx := context.Background()
	s, _, _ := newTestStore(t)
	l, _ := s.Create(ctx, 1, "")
	if err := s.MarkDeleted(ctx, l.ID); err != nil {
		t.Fatal(err)
	}
	got, ok, _ := s.Get(ctx, l.ID)
	if !ok || got.Kind != KindDeleted || got.IsVisible() {
		t.Errorf("after mark: %+v (want kind=deleted, invisible)", got)
	}
	visible, _ := s.ListVisible(ctx, 1)
	if len(visible) != 0 {
		t.Errorf("ListVisible = %+v, want empty", visible)
	}
	// idempotent
	if err := s.MarkDeleted(ctx, l.ID); err != nil {
		t.Errorf("second mark: %v", err)
	}
}
