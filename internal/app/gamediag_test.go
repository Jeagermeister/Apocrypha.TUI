// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package app

// The game-diagnostics wiring (backlog 4.5): Services.Diagnose surfaces the
// Creation Engine emitters end to end — missing masters from parsed TES4
// headers, and the save-breaking load-order change counted against the
// Preferences/Saves directory (Proton-aware).

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestDiagnoseGameMissingMaster exercises the master check end to end.
func TestDiagnoseGameMissingMaster(t *testing.T) {
	ctx := context.Background()
	svc, _, instID := launchFixture(t)
	l, err := svc.Loadouts.Create(ctx, instID, "diag")
	if err != nil {
		t.Fatal(err)
	}
	installBytes(t, svc, l.ID, "Data/A.esp", craftPlugin(t, 0, "B.esm"))

	rep := svc.Diagnose(ctx, instID, l.ID)
	for _, d := range rep.Entries {
		if d.Title == "A.esp requires B.esm which is not installed" {
			if d.ID != "Apocrypha.Games.CreationEngine: 1" {
				t.Errorf("id = %q", d.ID)
			}
			if d.Severity.String() != "error" {
				t.Errorf("severity = %v", d.Severity)
			}
			return
		}
	}
	t.Fatalf("missing-master entry not found in %+v", rep.Entries)
}

func TestDiagnoseGameSaveBreaking(t *testing.T) {
	ctx := context.Background()
	home := t.TempDir()
	t.Setenv("HOME", home) // keeps Preferences resolution out of the real home
	svc, _, instID := launchFixture(t)
	l, err := svc.Loadouts.Create(ctx, instID, "diag")
	if err != nil {
		t.Fatal(err)
	}
	installBytes(t, svc, l.ID, "Data/A.esp", craftPlugin(t, 0))

	// No saves yet: no save-breaking entry (nothing to break).
	rep := svc.Diagnose(ctx, instID, l.ID)
	for _, d := range rep.Entries {
		if strings.Contains(d.Title, "existing save(s)") {
			t.Fatalf("save-breaking entry without saves: %q", d.Title)
		}
	}

	// Two saves exist and the loadout adds a plugin: warn.
	saves := filepath.Join(home, "Documents", "My Games", "Skyrim Special Edition", "Saves")
	if err := os.MkdirAll(saves, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Save1.ess", "Save2.ess"} {
		if err := os.WriteFile(filepath.Join(saves, name), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	rep = svc.Diagnose(ctx, instID, l.ID)
	for _, d := range rep.Entries {
		if strings.Contains(d.Title, "existing save(s)") {
			want := "2 existing save(s) were made with a different set of plugins (1 added, 0 removed)"
			if d.Title != want {
				t.Errorf("title = %q, want %q", d.Title, want)
			}
			if d.ID != "Apocrypha.Games.CreationEngine: 3" {
				t.Errorf("id = %q", d.ID)
			}
			return
		}
	}
	t.Fatalf("save-breaking entry not found in %+v", rep.Entries)
}
