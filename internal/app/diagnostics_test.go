// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/diagnosis"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/domain/game"
)

// TestDiagnoseWorkspace — the baseline emitters run without a game context and
// produce a sorted report with storage/database/journal entries.
func TestDiagnoseWorkspace(t *testing.T) {
	ctx := context.Background()
	svc, _, _ := launchFixture(t)

	rep := svc.Diagnose(ctx, 0, 0)
	if len(rep.Entries) == 0 {
		t.Fatal("empty report")
	}
	sources := map[string]bool{}
	for _, d := range rep.Entries {
		sources[d.Source] = true
		if d.Title == "" {
			t.Errorf("diagnostic without a title: %+v", d)
		}
	}
	for _, want := range []string{"storage", "config", "database", "cas", "journal", "nexus", "protontricks", "downloads", "installation", "loadout"} {
		if !sources[want] {
			t.Errorf("report missing %q emitter (sources: %v)", want, sources)
		}
	}
	// Sorted worst-first.
	last := diagnosis.Error
	for _, d := range rep.Entries {
		if d.Severity < last {
			t.Fatalf("report not severity-sorted at %q", d.Title)
		}
		last = d.Severity
	}
}

// TestDiagnoseBepInExInstallation — a Proton BepInEx install with no loader and
// no winhttp override reports both failures.
func TestDiagnoseBepInExInstallation(t *testing.T) {
	ctx := context.Background()
	svc, _, _ := launchFixture(t)

	root := t.TempDir()
	gameDir := filepath.Join(root, "Subnautica")
	prefix := filepath.Join(root, "pfx")
	for _, dir := range []string{gameDir, prefix} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(prefix, "user.reg"), []byte("WINE REGISTRY Version 2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	g := game.BySteamAppID(264710)
	if g == nil || g.Module != game.ModuleBepInEx {
		t.Fatal("Subnautica registry entry missing/not BepInEx")
	}
	id, err := svc.Games.Manage(ctx, game.Installation{
		Game: g, Store: game.StoreSteam, StoreID: "264710", Name: "Subnautica",
		Path: gameDir, TargetOS: game.OSWindows, ProtonPrefix: prefix,
	}, g)
	if err != nil {
		t.Fatal(err)
	}

	rep := svc.Diagnose(ctx, id, 0)
	var loaderErr, overrideWarn bool
	for _, d := range rep.Entries {
		switch {
		case strings.Contains(d.Title, "BepInEx loader is not installed"):
			loaderErr = d.Severity == diagnosis.Error
		case strings.Contains(d.Title, "winhttp DLL override is not set"):
			overrideWarn = d.Severity == diagnosis.Warn
		}
	}
	if !loaderErr {
		t.Errorf("missing BepInEx loader error:\n%s", renderTitles(rep))
	}
	if !overrideWarn {
		t.Errorf("missing winhttp override warning:\n%s", renderTitles(rep))
	}
}

func renderTitles(rep diagnosis.Report) string {
	var b strings.Builder
	for _, d := range rep.Entries {
		b.WriteString(d.Severity.Label() + " " + d.Source + " — " + d.Title + "\n")
	}
	return b.String()
}
