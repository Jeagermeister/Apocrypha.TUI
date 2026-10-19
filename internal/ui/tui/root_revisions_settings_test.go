// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/config"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/store/journal"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/screens"
	settingsui "github.com/Jeagermeister/Apocrypha.TUI/internal/ui/screens/settings"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/shell"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/theme"
)

// revisionsSnap adds journal history to the standard root-test world.
func revisionsSnap() screens.Snapshot {
	snap := testSnap()
	ts := time.Date(2026, 10, 5, 14, 30, 0, 0, time.UTC)
	snap.Revisions = []screens.RevisionSummary{
		{ID: 17, Label: "enabled SkyUI", CreatedAt: ts, Entries: 1, Added: 1},
		{ID: 16, Label: "applied Loadout A", CreatedAt: ts.Add(-26 * time.Hour), Entries: 2},
		{ID: 15, Label: "initial revision", CreatedAt: ts.Add(-72 * time.Hour), Entries: 3, Added: 3},
	}
	return snap
}

// openMods navigates Home → Game → Mods for loadout 11.
func openMods(r *Root) {
	feed(r, screens.OpenGameMsg{InstallationID: 1})
	feed(r, screens.OpenLoadoutMsg{LoadoutID: 11})
}

// TestRootRevisionsFlow — F4 from Mods pushes Revisions; enter opens the diff
// overlay; r opens the D23 revert confirm; confirming runs the revert. (5.4)
func TestRootRevisionsFlow(t *testing.T) {
	snap := revisionsSnap()
	fake := &fakeActions{snap: snap}
	r := New(snap, Options{Actions: fake})
	r.Update(tea.WindowSizeMsg{Width: 118, Height: 30})
	openMods(r)
	if r.Shell().Stack().Top().Title() != "Loadout A" {
		t.Fatalf("top = %q, want Loadout A (Mods)", r.Shell().Stack().Top().Title())
	}

	feed(r, tea.KeyPressMsg{Code: tea.KeyF4})
	if got := r.Shell().Stack().Top().Title(); got != "Revisions" {
		t.Fatalf("F4 top = %q, want Revisions", got)
	}
	frame := ansi.Strip(r.View().Content)
	if !strings.Contains(frame, "enabled SkyUI") || !strings.Contains(frame, "WHEN") {
		t.Fatalf("revisions frame missing rows:\n%s", frame)
	}

	// enter on the head row opens the revision diff overlay.
	feed(r, tea.KeyPressMsg{Code: tea.KeyEnter})
	o, ok := r.Shell().CurrentOverlay().(*shell.TextOverlay)
	if !ok {
		t.Fatal("enter did not open the revision diff overlay")
	}
	_ = o
	feed(r, tea.KeyPressMsg{Code: tea.KeyEscape})
	if r.Shell().OverlayActive() {
		t.Fatal("esc did not close the diff overlay")
	}

	// r opens the global-scope revert confirm; confirming runs the revert.
	feed(r, tea.KeyPressMsg{Text: "r", Code: 'r'})
	if !r.Shell().DialogActive() {
		t.Fatal("r did not open the revert confirm")
	}
	dlg := ansi.Strip(r.View().Content)
	if !strings.Contains(dlg, "Rewinds ALL state") {
		t.Fatalf("revert dialog must state the global scope (D23):\n%s", dlg)
	}
	feed(r, tea.KeyPressMsg{Code: tea.KeyRight}) // focus Revert (danger button)
	feed(r, tea.KeyPressMsg{Code: tea.KeyEnter})
	if fake.revertedTo != 17 {
		t.Fatalf("RevertJournal target = %d, want 17", fake.revertedTo)
	}
}

// TestRootRevisionsEscPops — esc on Revisions returns to Mods (screen stack).
func TestRootRevisionsEscPops(t *testing.T) {
	snap := revisionsSnap()
	r := New(snap, Options{Actions: &fakeActions{snap: snap}})
	r.Update(tea.WindowSizeMsg{Width: 118, Height: 30})
	openMods(r)
	feed(r, tea.KeyPressMsg{Code: tea.KeyF4})
	feed(r, tea.KeyPressMsg{Code: tea.KeyEscape})
	if got := r.Shell().Stack().Top().Title(); got != "Loadout A" {
		t.Fatalf("esc top = %q, want Loadout A", got)
	}
}

// testConfigForRoot is a temp-file config for settings apply tests.
func testConfigForRoot(t *testing.T) *config.Config {
	t.Helper()
	dir := t.TempDir()
	return &config.Config{
		Paths:    config.Paths{ConfigDir: dir, DataDir: "/data/apocrypha"},
		Settings: config.DefaultSettings(),
		File:     filepath.Join(dir, "config.toml"),
	}
}

// TestRootSettingsLiveApply — cycling the Theme row saves the config AND
// re-resolves the theme immediately (wireframe 10 "applies immediately").
func TestRootSettingsLiveApply(t *testing.T) {
	snap := revisionsSnap()
	cfg := testConfigForRoot(t)
	r := New(snap, Options{
		Actions: &fakeActions{snap: snap},
		Config:  cfg,
		Theme:   theme.NewLookProfile(theme.ModConsole, theme.Standard, theme.BorderHeavy, theme.ShapeB, theme.ColorNone),
	})
	r.Update(tea.WindowSizeMsg{Width: 118, Height: 30})
	feed(r, shell.NavigateMsg{ID: "settings"})
	if got := r.Shell().Stack().Top().Title(); got != "Settings" {
		t.Fatalf("top = %q, want Settings", got)
	}

	// Theme row is index 3 (storage/max-parallel/log-level/theme).
	for i := 0; i < 3; i++ {
		feed(r, tea.KeyPressMsg{Code: tea.KeyDown})
	}
	feed(r, tea.KeyPressMsg{Code: tea.KeyEnter})
	if cfg.Settings.Palette != "dracula" {
		t.Fatalf("palette = %q, want dracula", cfg.Settings.Palette)
	}
	data, err := os.ReadFile(cfg.File)
	if err != nil {
		t.Fatalf("config not saved: %v", err)
	}
	if !strings.Contains(string(data), "palette = 'dracula'") {
		t.Fatalf("saved file missing palette:\n%s", data)
	}
	frame := ansi.Strip(r.View().Content)
	if !strings.Contains(frame, "< dracula >") {
		t.Fatalf("settings frame did not re-render the new value:\n%s", frame)
	}
}

// TestRootSettingsValidation — bad free-form values are rejected with a toast
// and never reach the file.
func TestRootSettingsValidation(t *testing.T) {
	snap := revisionsSnap()
	cfg := testConfigForRoot(t)
	r := New(snap, Options{Actions: &fakeActions{snap: snap}, Config: cfg})
	r.Update(tea.WindowSizeMsg{Width: 118, Height: 30})

	feed(r, screens.SetSettingMsg{Key: settingsui.KeyDataDir, Value: "relative/dir"})
	if cfg.Settings.DataDir != "" {
		t.Fatal("relative data_dir must be rejected")
	}
	if _, err := os.Stat(cfg.File); err == nil {
		t.Fatal("file must not be written on a rejected value")
	}

	feed(r, screens.SetSettingMsg{Key: settingsui.KeyDataDir, Value: "/mods/data"})
	if cfg.Settings.DataDir != "/mods/data" {
		t.Fatalf("data_dir = %q, want /mods/data", cfg.Settings.DataDir)
	}
	data, _ := os.ReadFile(cfg.File)
	if !strings.Contains(string(data), `/mods/data`) {
		t.Fatalf("saved file missing data_dir:\n%s", data)
	}

	feed(r, screens.SetSettingMsg{Key: settingsui.KeyMaxParallel, Value: "99"})
	if cfg.Settings.MaxParallelDownloads != 4 {
		t.Fatal("out-of-range max_parallel_downloads must be rejected")
	}
}

// TestRootSettingsPathDialog — the storage-location row opens a prompt and
// saving its input applies the value.
func TestRootSettingsPathDialog(t *testing.T) {
	snap := revisionsSnap()
	cfg := testConfigForRoot(t)
	r := New(snap, Options{Actions: &fakeActions{snap: snap}, Config: cfg})
	r.Update(tea.WindowSizeMsg{Width: 118, Height: 30})
	feed(r, shell.NavigateMsg{ID: "settings"})

	feed(r, tea.KeyPressMsg{Code: tea.KeyEnter}) // storage location row
	if !r.Shell().DialogActive() {
		t.Fatal("enter on the path row did not open a dialog")
	}
	for _, ch := range "/mnt/mods" {
		feed(r, tea.KeyPressMsg{Text: string(ch), Code: rune(ch)})
	}
	feed(r, tea.KeyPressMsg{Code: tea.KeyEnter}) // first enter blurs the field
	feed(r, tea.KeyPressMsg{Code: tea.KeyEnter}) // second confirms (Save is default)
	if cfg.Settings.DataDir != "/mnt/mods" {
		t.Fatalf("data_dir = %q, want /mnt/mods", cfg.Settings.DataDir)
	}
}

// TestDiffEntryLine — the journal-entry renderer's +/~/− convention.
func TestDiffEntryLine(t *testing.T) {
	put := journal.Entry{Op: "put", Entity: "items", EntityID: "42",
		After: []byte(`{"id":42,"name":"SkyUI"}`)}
	if got := diffEntryLine(put); got != "+ items#42  SkyUI" {
		t.Errorf("added line = %q", got)
	}
	del := journal.Entry{Op: "del", Entity: "files", EntityID: "7",
		Before: []byte(`{"id":7,"path":"Data/a.esp"}`)}
	if got := diffEntryLine(del); got != "- files#7  Data/a.esp" {
		t.Errorf("removed line = %q", got)
	}
	mod := journal.Entry{Op: "put", Entity: "loadouts", EntityID: "11",
		Before: []byte(`{"id":11,"name":"A"}`), After: []byte(`{"id":11,"name":"B"}`)}
	if got := diffEntryLine(mod); got != "~ loadouts#11  B" {
		t.Errorf("modified line = %q", got)
	}
	bare := journal.Entry{Op: "put", Entity: "sort_orders", EntityID: "3",
		Before: []byte(`{"id":3}`), After: []byte(`{"id":3,"priority":2}`)}
	if got := diffEntryLine(bare); got != "~ sort_orders#3" {
		t.Errorf("nameless line = %q", got)
	}
}
