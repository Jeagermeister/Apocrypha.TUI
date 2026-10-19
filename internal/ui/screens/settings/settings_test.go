// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package settings

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/config"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/screens"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/theme"
)

func testConfig() *config.Config {
	s := config.DefaultSettings()
	return &config.Config{
		Paths:    config.Paths{DataDir: "/data/apocrypha"},
		Settings: s,
		File:     "/cfg/config.toml",
	}
}

// TestSettingsRender walks the frame contract at the minimum size and checks
// the inventory rows, hints, and restart flags render.
func TestSettingsRender(t *testing.T) {
	s := New(&screens.Snapshot{}, testConfig())
	s.SetTheme(theme.NewLookProfile(theme.ModConsole, theme.Standard, theme.BorderHeavy, theme.ShapeB, theme.ColorNone))
	body := ansi.Strip(s.Body(76, 18))
	for _, want := range []string{
		"GENERAL", "INTERFACE",
		"Storage location", "/data/apocrypha", "restart",
		"Max parallel downloads", "< 4 >",
		"Theme", "< mod console >", "applies immedia", // hint ellipsizes on narrow frames
		"Use system 7z extractor", "[ ] off",
		"Register protocol handlers", "nxm://",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("settings body missing %q:\n%s", want, body)
		}
	}
	for i, l := range strings.Split(body, "\n") {
		if got := lipgloss.Width(l); got > 76 {
			t.Fatalf("row %d is %d cells (max 76)", i, got)
		}
	}
	if s.Title() != "Settings" {
		t.Fatalf("title = %q", s.Title())
	}
}

// TestSettingsCycleCombo — enter on a combo emits the next option (wraps).
func TestSettingsCycleCombo(t *testing.T) {
	cfg := testConfig()
	s := New(&screens.Snapshot{}, cfg)
	// Cursor starts on "Storage location" (path); next rows are combos.
	s.Update(tea.KeyPressMsg{Code: tea.KeyDown}) // Max parallel downloads
	_, cmd := s.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	msg, ok := cmd().(screens.SetSettingMsg)
	if !ok || msg.Key != KeyMaxParallel || msg.Value != "8" {
		t.Fatalf("enter produced %#v, want SetSettingMsg{max_parallel_downloads, 8}", msg)
	}
	cfg.Settings.MaxParallelDownloads = 16
	_, cmd = s.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	msg, _ = cmd().(screens.SetSettingMsg)
	if msg.Value != "1" {
		t.Fatalf("combo did not wrap: got %q, want 1", msg.Value)
	}
}

// TestSettingsToggle — enter on a toggle flips it and reports a bool string.
func TestSettingsToggle(t *testing.T) {
	s := New(&screens.Snapshot{}, testConfig())
	// Walk to "Use system 7z extractor" (GENERAL has 3 rows, then 5 interface rows).
	for i := 0; i < 7; i++ {
		s.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	}
	_, cmd := s.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	msg, ok := cmd().(screens.SetSettingMsg)
	if !ok || msg.Key != KeySystemExtractor || msg.Value != "true" {
		t.Fatalf("enter produced %#v, want SetSettingMsg{use_system_extractor, true}", msg)
	}
}

// TestSettingsPathPrompt — enter on the path row asks the root for a dialog.
func TestSettingsPathPrompt(t *testing.T) {
	s := New(&screens.Snapshot{}, testConfig())
	_, cmd := s.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	msg, ok := cmd().(screens.OpenPathSettingMsg)
	if !ok || msg.Key != KeyDataDir {
		t.Fatalf("enter produced %#v, want OpenPathSettingMsg{data_dir}", msg)
	}
}

// TestSettingsNilConfig — a headless context without a config renders a
// notice instead of panicking.
func TestSettingsNilConfig(t *testing.T) {
	s := New(&screens.Snapshot{}, nil)
	if !strings.Contains(s.Body(80, 10), "config unavailable") {
		t.Fatal("nil config must render the notice")
	}
}
