// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package app

import (
	"context"
	"testing"
)

// TestRevisionScopeAndJournalRead — the app-layer journal surface the TUI
// Revisions screen consumes: list (with change counts), per-loadout scope
// (the TrackedEntitiesForLoadout analog), and the diff window.
func TestRevisionScopeAndJournalRead(t *testing.T) {
	ctx := context.Background()
	svc, _, instID := launchFixture(t)

	before, err := svc.Revisions(ctx)
	if err != nil {
		t.Fatalf("revisions: %v", err)
	}
	l, err := svc.Loadouts.Create(ctx, instID, "")
	if err != nil {
		t.Fatalf("create loadout: %v", err)
	}
	revs, err := svc.Revisions(ctx)
	if err != nil {
		t.Fatalf("revisions: %v", err)
	}
	if len(revs) <= len(before) {
		t.Fatalf("creating a loadout added no revision (%d → %d)", len(before), len(revs))
	}
	head := revs[len(revs)-1]
	if head.Entries == 0 || head.Added == 0 {
		t.Errorf("head revision counts = entries %d, added %d — want non-zero", head.Entries, head.Added)
	}
	if head.Label == "" {
		t.Error("head revision label empty")
	}

	// Scope: the create's journal rows touch the loadout's tree.
	scope, err := svc.RevisionScope(ctx, l.ID)
	if err != nil {
		t.Fatalf("scope: %v", err)
	}
	if !scope[head.ID] {
		t.Errorf("scope misses the creating revision r%d", head.ID)
	}

	// A second (unrelated) loadout must not claim the first one's revision.
	other, err := svc.Loadouts.Create(ctx, instID, "")
	if err != nil {
		t.Fatalf("create second loadout: %v", err)
	}
	otherScope, err := svc.RevisionScope(ctx, other.ID)
	if err != nil {
		t.Fatalf("second scope: %v", err)
	}
	if otherScope[head.ID] {
		t.Errorf("r%d leaked into the second loadout's scope", head.ID)
	}

	// Diff window (0, head] reproduces the create's entity rows.
	entries, err := svc.JournalDiff(ctx, 0, head.ID)
	if err != nil {
		t.Fatalf("diff: %v", err)
	}
	var sawLoadout bool
	for _, e := range entries {
		if e.RevID == head.ID && e.Entity == "loadout" {
			sawLoadout = true
		}
	}
	if !sawLoadout {
		t.Error("diff window missing the loadout-entity row")
	}
}
