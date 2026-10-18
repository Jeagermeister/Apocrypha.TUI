// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package tui

import (
	"context"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/screens"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/shell"
)

func testSnap() screens.Snapshot {
	return screens.Snapshot{
		Managed: []screens.ManagedGame{{
			ID: 1, Name: "Subnautica", Path: "/games/Subnautica", StoreID: "264710",
			Loadouts: 1, Active: "Loadout A",
			LoadoutList: []screens.LoadoutSummary{{ID: 11, Name: "Loadout A", ShortName: "A", Active: true}},
		}},
		Detected: []screens.DetectedGame{{
			Name: "Subnautica", StoreID: "264710", Path: "/games/Subnautica",
			Supported: true, Managed: true,
		}},
	}
}

func sized(t *testing.T) *Root {
	t.Helper()
	r := New(testSnap(), Options{Build: shell.BuildInfo{Version: "1.0.0"}})
	r.Update(tea.WindowSizeMsg{Width: 118, Height: 30})
	return r
}

func TestRootFrameAndChrome(t *testing.T) {
	r := sized(t)
	lines := strings.Split(r.View().Content, "\n")
	if len(lines) != 30 {
		t.Fatalf("frame rows = %d, want 30", len(lines))
	}
	for i, l := range lines {
		if got := lipgloss.Width(l); got > 118 {
			t.Fatalf("row %d is %d cells (max 118)", i, got)
		}
	}
	content := ansi.Strip(r.View().Content)
	for _, want := range []string{"Apocrypha", "Home", "MANAGED GAMES", "Subnautica", "F1 help", "q quit"} {
		if !strings.Contains(content, want) {
			t.Fatalf("chrome missing %q:\n%s", want, content)
		}
	}
}

func TestRootNavigateHomeGamesHome(t *testing.T) {
	r := sized(t)
	_, cmd := r.Update(tea.KeyPressMsg{Text: "g", Code: 'g'})
	if cmd == nil {
		t.Fatal("g produced no command")
	}
	if msg := cmd(); msg != nil {
		r.Update(msg)
	}
	if got := r.Shell().Stack().Top().Title(); got != "Games" {
		t.Fatalf("top = %q, want Games", got)
	}
	if !strings.Contains(ansi.Strip(r.View().Content), "GAMES") {
		t.Fatal("games body not rendered")
	}

	r.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	if got := r.Shell().Stack().Top().Title(); got != "Home" {
		t.Fatalf("after esc top = %q, want Home", got)
	}
}

func TestRootHelpAndAbout(t *testing.T) {
	r := New(testSnap(), Options{
		Build:       shell.BuildInfo{Version: "9.9.9"},
		CheckUpdate: func() (string, error) { return "✓ up to date with origin/main", nil },
	})
	r.Update(tea.WindowSizeMsg{Width: 118, Height: 30})

	// F1 → the keymap help overlay; esc closes it.
	r.Update(tea.KeyPressMsg{Code: tea.KeyF1})
	if !r.Shell().OverlayActive() {
		t.Fatal("F1 did not open help")
	}
	if o, ok := r.Shell().CurrentOverlay().(*shell.TextOverlay); !ok || o.Title() != "Keys" {
		t.Fatalf("help overlay = %T", r.Shell().CurrentOverlay())
	}
	r.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	if r.Shell().OverlayActive() {
		t.Fatal("esc did not close help")
	}

	// ctrl+P → palette → "about" → the About/Version overlay.
	r.Update(tea.KeyPressMsg{Code: 'p', Mod: tea.ModCtrl})
	for _, ch := range "about" {
		r.Update(tea.KeyPressMsg{Text: string(ch), Code: ch})
	}
	r.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	a, ok := r.Shell().CurrentOverlay().(*shell.AboutOverlay)
	if !ok {
		t.Fatalf("about overlay = %T", r.Shell().CurrentOverlay())
	}
	if !strings.Contains(ansi.Strip(a.View(80, 24)), "9.9.9") {
		t.Fatal("about overlay missing the version")
	}
	r.Update(tea.KeyPressMsg{Text: "u", Code: 'u'})
	if !strings.Contains(a.Status(), "up to date") {
		t.Fatalf("check status = %q", a.Status())
	}
	r.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	if r.Shell().OverlayActive() {
		t.Fatal("about did not close on esc")
	}
}

// fakeActions is the test double for the root's domain surface.
type fakeActions struct {
	snap    screens.Snapshot
	managed bool
}

func (f *fakeActions) Snapshot(context.Context) screens.Snapshot { return f.snap }

func (f *fakeActions) Manage(_ context.Context, storeID string) (int64, string, error) {
	f.managed = true
	f.snap.Managed = append(f.snap.Managed, screens.ManagedGame{
		ID: 2, Name: "Bannerlord", StoreID: storeID, Path: "/y", Loadouts: 1,
		LoadoutList: []screens.LoadoutSummary{{ID: 12, Name: "Loadout A", ShortName: "A"}},
	})
	for i := range f.snap.Detected {
		if f.snap.Detected[i].StoreID == storeID {
			f.snap.Detected[i].Managed = true
			f.snap.Detected[i].ID = 2
		}
	}
	return 2, "Bannerlord", nil
}

func TestRootManageGame(t *testing.T) {
	snap := screens.Snapshot{Detected: []screens.DetectedGame{
		{Name: "Bannerlord", StoreID: "261550", Path: "/y", Supported: true},
	}}
	fake := &fakeActions{snap: snap}
	r := New(snap, Options{Actions: fake})
	r.Update(tea.WindowSizeMsg{Width: 118, Height: 30})

	_, cmd := r.Update(tea.KeyPressMsg{Text: "g", Code: 'g'})
	if cmd != nil {
		r.Update(cmd())
	}
	if got := r.Shell().Stack().Top().Title(); got != "Games" {
		t.Fatalf("top = %q, want Games", got)
	}

	_, cmd = r.Update(tea.KeyPressMsg{Text: "m", Code: 'm'})
	if cmd == nil {
		t.Fatal("m returned no command")
	}
	r.Update(cmd())
	if !fake.managed {
		t.Fatal("Manage was not called")
	}
	content := ansi.Strip(r.View().Content)
	if !strings.Contains(content, "managed") {
		t.Fatalf("games screen did not refresh after manage:\n%s", content)
	}
	if !strings.Contains(content, "1 managed") {
		t.Fatalf("summary not refreshed after manage:\n%s", content)
	}
}

func TestRootOpenGame(t *testing.T) {
	r := New(testSnap(), Options{})
	r.Update(tea.WindowSizeMsg{Width: 118, Height: 30})
	r.Update(screens.OpenGameMsg{InstallationID: 1})
	if got := r.Shell().Stack().Top().Title(); got != "Subnautica" {
		t.Fatalf("top = %q, want Subnautica", got)
	}
	if !strings.Contains(ansi.Strip(r.View().Content), "Loadout A") {
		t.Fatal("game screen did not render the loadout")
	}
	r.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	if got := r.Shell().Stack().Top().Title(); got != "Home" {
		t.Fatalf("after esc top = %q, want Home", got)
	}
}
