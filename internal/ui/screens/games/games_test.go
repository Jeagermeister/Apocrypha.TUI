// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package games

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/screens"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/theme"
)

func TestGamesBody(t *testing.T) {
	snap := screens.Snapshot{
		Managed: []screens.ManagedGame{{Name: "Subnautica", StoreID: "264710", Path: "/games/Subnautica"}},
		Detected: []screens.DetectedGame{
			{Name: "Subnautica", StoreID: "264710", Path: "/games/Subnautica", Supported: true, Managed: true},
			{Name: "Bannerlord", StoreID: "261550", Path: "/games/Bannerlord", Supported: true},
			{Name: "Steamworks Shared", StoreID: "228980", Path: "/games/shared"},
		},
	}
	s := New(&snap)
	body := s.Body(140, 20)
	lines := strings.Split(body, "\n")
	if len(lines) != 20 {
		t.Fatalf("body has %d rows, want 20", len(lines))
	}
	for i, l := range lines {
		if got := lipgloss.Width(l); got > 140 {
			t.Fatalf("row %d is %d cells (max 140)", i, got)
		}
	}
	for _, want := range []string{"GAMES", "steam:264710", "managed", "supported", "detected"} {
		if !strings.Contains(body, want) {
			t.Fatalf("games body missing %q:\n%s", want, body)
		}
	}
	if sum := s.Summary(); !strings.Contains(sum, "3 detected") || !strings.Contains(sum, "1 managed") {
		t.Fatalf("summary = %q", sum)
	}
}

func TestGamesThemedBody(t *testing.T) {
	snap := screens.Snapshot{Detected: []screens.DetectedGame{
		{Name: "Subnautica", StoreID: "264710", Path: "/games/Subnautica", Supported: true, Managed: true},
		{Name: "Bannerlord", StoreID: "261550", Path: "/games/Bannerlord", Supported: true},
		{Name: "Steamworks Shared", StoreID: "228980", Path: "/games/shared"},
	}}
	for _, p := range theme.Palettes() {
		s := New(&snap)
		s.SetTheme(theme.NewLook(p, theme.Standard, theme.BorderHeavy, theme.ShapeB))
		body := s.Body(114, 24)
		plain := ansi.Strip(body)
		for _, want := range []string{"GAMES", "NAME", "STORE", "STATUS", "PATH", "steam:264710", "managed", "supported", "detected", "▌"} {
			if !strings.Contains(plain, want) {
				t.Fatalf("%v: missing %q:\n%s", p, want, plain)
			}
		}
		for i, l := range strings.Split(body, "\n") {
			if lipgloss.Width(l) > 114 {
				t.Fatalf("%v: row %d over width", p, i)
			}
		}
	}
}

func TestGamesThemedNarrow(t *testing.T) {
	snap := screens.Snapshot{Detected: []screens.DetectedGame{{Name: "X", StoreID: "1", Path: "/x", Managed: true}}}
	s := New(&snap)
	s.SetTheme(theme.New(theme.ModConsole, theme.Standard))
	body := s.Body(40, 12)
	for i, l := range strings.Split(body, "\n") {
		if lipgloss.Width(l) > 40 {
			t.Fatalf("narrow row %d is %d cells", i, lipgloss.Width(l))
		}
	}
}

func TestGamesEmpty(t *testing.T) {
	s := New(&screens.Snapshot{})
	body := s.Body(80, 24)
	if !strings.Contains(body, "No store installations detected") {
		t.Fatalf("missing empty state:\n%s", body)
	}
}

func TestGamesCursorManageAndOpen(t *testing.T) {
	snap := screens.Snapshot{
		Managed: []screens.ManagedGame{{ID: 7, Name: "Subnautica", StoreID: "264710", Path: "/x"}},
		Detected: []screens.DetectedGame{
			{Name: "Bannerlord", StoreID: "261550", Path: "/y", Supported: true},
			{Name: "Subnautica", StoreID: "264710", Path: "/x", Supported: true, Managed: true, ID: 7},
		},
	}
	s := New(&snap)
	s.Body(120, 20) // sets the visible window; cursor starts at 0

	_, cmd := s.Update(tea.KeyPressMsg{Text: "m", Code: 'm'})
	if cmd == nil {
		t.Fatal("m on a supported/unmanaged row returned no command")
	}
	if msg, ok := cmd().(screens.ManageGameMsg); !ok || msg.StoreID != "261550" {
		t.Fatalf("m produced %#v, want ManageGameMsg{261550}", msg)
	}

	s.Update(tea.KeyPressMsg{Text: "j", Code: 'j'})
	_, cmd = s.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("enter on a managed row returned no command")
	}
	if msg, ok := cmd().(screens.OpenGameMsg); !ok || msg.InstallationID != 7 {
		t.Fatalf("enter produced %#v, want OpenGameMsg{7}", msg)
	}
}

func TestGamesUnmanageIntent(t *testing.T) {
	snap := screens.Snapshot{
		Managed: []screens.ManagedGame{{ID: 7, Name: "Subnautica", StoreID: "264710", Path: "/x"}},
		Detected: []screens.DetectedGame{{
			Name: "Subnautica", StoreID: "264710", Path: "/x", Supported: true, Managed: true, ID: 7,
		}},
	}
	s := New(&snap)
	s.Body(120, 20)
	_, cmd := s.Update(tea.KeyPressMsg{Text: "x", Code: 'x'})
	if cmd == nil {
		t.Fatal("x returned no command")
	}
	if msg, ok := cmd().(screens.UnmanageGameMsg); !ok || msg.InstallationID != 7 {
		t.Fatalf("x produced %#v, want UnmanageGameMsg{7}", cmd())
	}
}
