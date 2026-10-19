// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/config"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/diagnosis"
	fomodengine "github.com/Jeagermeister/Apocrypha.TUI/internal/games/fomod"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/screens"
	diagnosticsui "github.com/Jeagermeister/Apocrypha.TUI/internal/ui/screens/diagnostics"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/shell"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/theme"
)

// goldenSnap is deliberately fixed: no clock-derived fields, no paths from the
// developer machine, and a mix of every table/status state the templates use.
func goldenSnap() screens.Snapshot {
	ts := time.Date(2026, 10, 5, 14, 30, 0, 0, time.UTC)
	return screens.Snapshot{
		Managed: []screens.ManagedGame{{
			ID: 1, Name: "No Man's Sky", Path: "/games/NoMansSky", StoreID: "275850",
			Loadouts: 1, Active: "Loadout A",
			LoadoutList: []screens.LoadoutSummary{{
				ID: 11, InstallationID: 1, Name: "Loadout A", ShortName: "A",
				Active: true, PendingKnown: true, AppliedRev: 17,
				Items: []screens.ItemSummary{
					{ID: 101, Group: "Better Rewards", Name: "Better Rewards", Enabled: true},
					{ID: 102, Group: "JJs Better Ships", Name: "JJs Better Ships", Enabled: true},
					{ID: 103, Group: "Overrides", Name: "TKGRAPHICSSETTINGS.MXML", Enabled: false},
				},
			}},
		}},
		Detected: []screens.DetectedGame{
			{Name: "No Man's Sky", StoreID: "275850", Path: "/games/NoMansSky", Supported: true, Managed: true, ID: 1},
			{Name: "Subnautica", StoreID: "264710", Path: "/games/Subnautica", Supported: true},
			{Name: "Steamworks Shared", StoreID: "228980", Path: "/games/shared"},
		},
		Library: []screens.LibraryItemSummary{
			{ID: 1, Name: "Better Rewards", Version: "7.06", Source: "nexus", Size: 18 << 10, InstalledIn: 1, Usages: []string{"Loadout A (No Man's Sky)"}},
			{ID: 2, Name: "JJs Better Ships", Version: "5.4", Source: "nexus", Size: 7 << 10, InstalledIn: 1, Usages: []string{"Loadout A (No Man's Sky)"}},
			{ID: 3, Name: "Faster Scanning", Version: "7.0", Source: "nexus", Size: 25 << 10, UpdateAvailable: true},
			{ID: 4, Name: "Local Rock Pack", Version: "", Source: "local", Size: 2 << 20, IsArchive: true},
		},
		Downloads: []screens.DownloadSummary{
			{ID: "a", Name: "Faster Scanning", Game: "No Man's Sky", FileSize: 25 << 10, Progress: 0.45, Rate: 3.2 * 1024 * 1024, Status: "running"},
			{ID: "b", Name: "Better Rewards", Game: "No Man's Sky", FileSize: 18 << 10, Progress: 0.62, Status: "paused"},
			{ID: "c", Name: "JJs Better Ships", Game: "No Man's Sky", FileSize: 7 << 10, Progress: 1, Status: "completed"},
		},
		Revisions: []screens.RevisionSummary{
			{ID: 17, Label: "enabled Better Rewards", CreatedAt: ts, Entries: 1, Added: 1},
			{ID: 16, Label: "applied Loadout A", CreatedAt: ts.Add(-26 * time.Hour), Entries: 4, Added: 3, Removed: 1},
			{ID: 15, Label: "initial revision", CreatedAt: ts.Add(-40 * 24 * time.Hour), Entries: 128, Added: 128},
		},
	}
}

func goldenOptions() Options {
	return Options{
		Theme: theme.NewLookProfile(theme.ModConsole, theme.Standard, theme.BorderHeavy, theme.ShapeB, theme.ColorNone),
		Build: shell.BuildInfo{Version: "golden"},
		Config: &config.Config{
			Paths:    config.Paths{DataDir: "/data/apocrypha"},
			Settings: config.DefaultSettings(),
			File:     "/cfg/config.toml",
		},
	}
}

func renderGolden(screen string, width, height int) string {
	snap := goldenSnap()
	switch screen {
	case "dialog":
		r := New(snap, goldenOptions())
		r.Update(tea.WindowSizeMsg{Width: width, Height: height})
		r.Shell().OpenDialog(shell.Spec{
			Title:   "Delete loadout?",
			Body:    []string{"Delete \"Loadout A\"?", "This cannot be undone."},
			Buttons: []shell.Button{{ID: "cancel", Label: "Cancel", Default: true}, {ID: "delete", Label: "Delete", Danger: true}},
		})
		return r.View().Content
	case "jobs":
		r := New(snap, goldenOptions())
		r.Update(tea.WindowSizeMsg{Width: width, Height: height})
		r.Shell().OpenOverlay(shell.NewJobsOverlay([]shell.JobView{
			{ID: "j1", Name: "Apply Loadout A", Kind: "sync", Status: "running", Percent: 0.42, Rate: 1.2 * 1024 * 1024, Total: 100, Done: 42, Pausable: true},
			{ID: "j2", Name: "Nexus download", Kind: "download", Status: "paused", Percent: 0.18, Total: 100, Done: 18, Pausable: true},
			{ID: "j3", Name: "Index game folder", Kind: "index", Status: "completed", Percent: 1, Total: 100, Done: 100},
		}, nil))
		return r.View().Content
	case "diagnostics":
		r := New(snap, goldenOptions())
		r.Update(tea.WindowSizeMsg{Width: width, Height: height})
		rep := diagnosis.Report{Entries: []diagnosis.Diagnostic{
			{Severity: diagnosis.Error, Title: "BepInEx loader is not installed at the game root", Source: "Subnautica", Detail: "Missing:\n  winhttp.dll\n  doorstop_config.ini"},
			{Severity: diagnosis.Warn, Title: "Low free disk space", Source: "storage", Detail: "900 MB free"},
			{Severity: diagnosis.Warn, Title: "nxm:// is handled by apocrypha-csharp.desktop", Source: "protocol", Detail: "Run apocrypha associate-nxm"},
			{Severity: diagnosis.Info, Title: "BepInEx loader present — 2 plugin file(s)", Source: "Subnautica", Detail: "Root layout verified"},
			{Severity: diagnosis.Info, Title: "Journal healthy — 35 revisions", Source: "journal", Detail: "Newest: r35"},
			{Severity: diagnosis.Info, Title: "Nexus logged in", Source: "nexus", Detail: "OAuth session active"},
		}}
		r.Shell().Push(diagnosticsui.New(rep, "Subnautica · Loadout A"))
		return r.View().Content
	case "welcome":
		r := New(snap, goldenOptions())
		r.Update(tea.WindowSizeMsg{Width: width, Height: height})
		r.Shell().OpenOverlay(shell.NewWelcome())
		return r.View().Content
	case "fomod":
		r := New(snap, goldenOptions())
		r.Update(tea.WindowSizeMsg{Width: width, Height: height})
		cfg := &fomodengine.Config{ModuleName: "Faster Scanning", Steps: []fomodengine.Step{{
			Name: "Scanning Options",
			Groups: []fomodengine.Group{{
				Name: "Speed", Type: fomodengine.SelectExactlyOne,
				Options: []fomodengine.Option{
					{Name: "1 Sec.", Description: "Scan anything in 1 sec.", Type: fomodengine.TypeOptional},
					{Name: "Instant", Description: "Scan anything instantly.", Type: fomodengine.TypeOptional},
					{Name: "1 Sec. + No Delay", Description: "No delay between scans.", Type: fomodengine.TypeOptional},
				},
			}},
		}}}
		r.Shell().OpenOverlay(shell.NewFomodOverlay(cfg, "Faster Scanning", "Loadout A", nil))
		return r.View().Content
	default:
		return Dump(snap, goldenOptions(), width, height, screen)
	}
}

// TestGoldenFrames freezes every primary surface at the three supported frame
// sizes. Regenerate deliberately with:
//
//	GOLDEN_UPDATE=1 go test ./internal/ui/tui -run TestGoldenFrames
func TestGoldenFrames(t *testing.T) {
	screens := []string{"home", "games", "game:1", "mods:11", "revisions:11", "library", "downloads", "settings", "login", "dialog", "jobs", "fomod", "welcome", "diagnostics"}
	sizes := [][2]int{{80, 24}, {118, 30}, {140, 32}}
	dir := filepath.Join("testdata", "golden")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, screen := range screens {
		for _, sz := range sizes {
			name := fmt.Sprintf("%s-%dx%d.golden", strings.ReplaceAll(screen, ":", "-"), sz[0], sz[1])
			got := ansi.Strip(renderGolden(screen, sz[0], sz[1]))
			path := filepath.Join(dir, name)
			if os.Getenv("GOLDEN_UPDATE") == "1" {
				if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
					t.Fatal(err)
				}
				continue
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("%s: %v (run GOLDEN_UPDATE=1)", name, err)
			}
			if got != string(want) {
				t.Errorf("%s changed:\n%s", name, firstGoldenDiff(string(want), got))
			}
		}
	}
}

func firstGoldenDiff(want, got string) string {
	wl, gl := strings.Split(want, "\n"), strings.Split(got, "\n")
	for i := 0; i < len(wl) || i < len(gl); i++ {
		var w, g string
		if i < len(wl) {
			w = wl[i]
		}
		if i < len(gl) {
			g = gl[i]
		}
		if w != g {
			return fmt.Sprintf("row %d:\n  want: %q\n  got:  %q", i+1, w, g)
		}
	}
	return "frames differ only by trailing data"
}
