// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package tui

import (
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
