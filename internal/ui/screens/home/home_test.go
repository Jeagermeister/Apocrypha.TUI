// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package home

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/screens"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/shell"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/theme"
)

func assertFrame(t *testing.T, body string, w, h int) []string {
	t.Helper()
	lines := strings.Split(body, "\n")
	if len(lines) != h {
		t.Fatalf("body has %d rows, want %d", len(lines), h)
	}
	for i, l := range lines {
		if got := lipgloss.Width(l); got > w {
			t.Fatalf("row %d is %d cells (max %d)", i, got, w)
		}
	}
	return lines
}

func TestHomeBody(t *testing.T) {
	snap := screens.Snapshot{Managed: []screens.ManagedGame{
		{Name: "Skyrim Special Edition", Loadouts: 2, Active: "Vanilla+"},
	}}
	s := New(&snap)
	body := s.Body(120, 20)
	assertFrame(t, body, 120, 20)
	for _, want := range []string{"MANAGED GAMES", "Skyrim Special Edition", "Vanilla+", "press g"} {
		if !strings.Contains(body, want) {
			t.Fatalf("home body missing %q:\n%s", want, body)
		}
	}
	if s.Title() != "Home" || !strings.Contains(s.Summary(), "1") {
		t.Fatalf("title/summary = %q / %q", s.Title(), s.Summary())
	}
}

// TestHomeDashboardSwitchesTheme — the Direction B dashboard is theme-agnostic:
// the same cards/rows render under Mod Console, Dracula, Nord, and Light.
func TestHomeDashboardSwitchesTheme(t *testing.T) {
	snap := screens.Snapshot{
		Managed: []screens.ManagedGame{{Name: "No Man's Sky", Loadouts: 1, Active: "Loadout A"}},
		Library: []screens.LibraryItemSummary{{Name: "Better Rewards", InstalledIn: 1}},
	}
	for _, p := range theme.Palettes() {
		s := New(&snap)
		s.SetTheme(theme.NewLook(p, theme.Standard, theme.BorderHeavy, theme.ShapeB))
		body := s.Body(114, 24)
		assertFrame(t, body, 114, 24)
		plain := ansi.Strip(body)
		for _, want := range []string{"OPERATIONS", "MANAGED GAMES", "LIBRARY", "No Man's Sky", "JUMP BACK IN"} {
			if !strings.Contains(plain, want) {
				t.Fatalf("%v: dashboard missing %q", p, want)
			}
		}
	}
}

func TestHomeEmptyState(t *testing.T) {
	s := New(&screens.Snapshot{})
	body := s.Body(80, 24)
	assertFrame(t, body, 80, 24)
	if !strings.Contains(body, "No games managed yet") {
		t.Fatalf("missing empty state:\n%s", body)
	}
}

func TestHomeNavigate(t *testing.T) {
	s := New(&screens.Snapshot{})
	_, cmd := s.Update(tea.KeyPressMsg{Text: "g", Code: 'g'})
	if cmd == nil {
		t.Fatal("g returned no command")
	}
	nav, ok := cmd().(shell.NavigateMsg)
	if !ok || nav.ID != "games" {
		t.Fatalf("g produced %#v, want NavigateMsg{games}", cmd())
	}
}
