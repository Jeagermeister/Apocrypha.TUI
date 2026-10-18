// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package home

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/screens"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/shell"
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
