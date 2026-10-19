// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package tui

import (
	"os"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/screens"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/shell"
)

// TestRootFirstRunWelcome — an empty world with the flag unset auto-opens the
// welcome note on Init; dismissing persists the flag.
func TestRootFirstRunWelcome(t *testing.T) {
	cfg := testConfigForRoot(t)
	cfg.Settings.WelcomeShown = false
	r := New(screens.Snapshot{}, Options{Config: cfg})
	r.Update(tea.WindowSizeMsg{Width: 118, Height: 30})
	r.Init()

	o, ok := r.Shell().CurrentOverlay().(*shell.WelcomeOverlay)
	if !ok || o.Title() != "Welcome to Apocrypha" {
		t.Fatalf("first run did not open the welcome note (overlay %T)", r.Shell().CurrentOverlay())
	}
	feed(r, tea.KeyPressMsg{Code: tea.KeyEnter})
	if r.Shell().OverlayActive() {
		t.Fatal("enter did not dismiss the welcome note")
	}
	if !cfg.Settings.WelcomeShown {
		t.Fatal("welcome_shown not set")
	}
	data, err := os.ReadFile(cfg.File)
	if err != nil {
		t.Fatalf("config not saved: %v", err)
	}
	if !strings.Contains(string(data), "welcome_shown = true") {
		t.Fatalf("config missing welcome_shown:\n%s", data)
	}

	// A subsequent run stays quiet.
	r2 := New(screens.Snapshot{}, Options{Config: cfg})
	r2.Update(tea.WindowSizeMsg{Width: 118, Height: 30})
	r2.Init()
	if r2.Shell().OverlayActive() {
		t.Fatal("welcome note re-opened after dismissal")
	}
}

// TestRootWelcomeSkipsPopulatedWorld — existing users never see the first-run
// note even if the flag is somehow unset.
func TestRootWelcomeSkipsPopulatedWorld(t *testing.T) {
	cfg := testConfigForRoot(t)
	cfg.Settings.WelcomeShown = false
	snap := revisionsSnap() // one managed game
	r := New(snap, Options{Config: cfg})
	r.Update(tea.WindowSizeMsg{Width: 118, Height: 30})
	r.Init()
	if r.Shell().OverlayActive() {
		t.Fatal("welcome note opened over a populated world")
	}
}
