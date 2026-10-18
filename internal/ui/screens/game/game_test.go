// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package game

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/screens"
)

func TestGameBody(t *testing.T) {
	snap := screens.Snapshot{Managed: []screens.ManagedGame{{
		ID: 1, Name: "Subnautica", Path: "/games/Subnautica", Loadouts: 2,
		LoadoutList: []screens.LoadoutSummary{
			{ID: 11, Name: "Loadout A", ShortName: "A", Active: true, LastApplied: time.Now()},
			{ID: 12, Name: "Loadout B", ShortName: "B"},
		},
	}}}
	s := New(&snap, 1)
	if s.Title() != "Subnautica" {
		t.Fatalf("title = %q", s.Title())
	}
	body := s.Body(120, 20)
	lines := strings.Split(body, "\n")
	if len(lines) != 20 {
		t.Fatalf("body has %d rows, want 20", len(lines))
	}
	for i, l := range lines {
		if got := lipgloss.Width(l); got > 120 {
			t.Fatalf("row %d is %d cells (max 120)", i, got)
		}
	}
	for _, want := range []string{"SUBNAUTICA", "Loadout A", "Loadout B", "✓", "never"} {
		if !strings.Contains(body, want) {
			t.Fatalf("game body missing %q:\n%s", want, body)
		}
	}
	if !strings.Contains(s.Summary(), "2 loadouts") {
		t.Fatalf("summary = %q", s.Summary())
	}
}

func TestGameMissingInstallation(t *testing.T) {
	s := New(&screens.Snapshot{}, 99)
	if !strings.Contains(s.Body(80, 24), "not found") {
		t.Fatalf("missing not-found state:\n%s", s.Body(80, 24))
	}
}

func TestGameActions(t *testing.T) {
	snap := screens.Snapshot{Managed: []screens.ManagedGame{{
		ID: 1, Name: "Subnautica",
		LoadoutList: []screens.LoadoutSummary{
			{ID: 11, Name: "Loadout A", ShortName: "A"},
			{ID: 12, Name: "Loadout B", ShortName: "B"},
		},
	}}}
	s := New(&snap, 1)
	s.Body(120, 20)

	_, cmd := s.Update(tea.KeyPressMsg{Text: "n", Code: 'n'})
	if cmd == nil {
		t.Fatal("n returned no command")
	}
	if _, ok := cmd().(screens.CreateLoadoutMsg); !ok {
		t.Fatalf("n produced %#v, want CreateLoadoutMsg", cmd())
	}

	_, cmd = s.Update(tea.KeyPressMsg{Text: "c", Code: 'c'})
	if cmd == nil {
		t.Fatal("c returned no command")
	}
	if msg, ok := cmd().(screens.CloneLoadoutMsg); !ok || msg.LoadoutID != 11 {
		t.Fatalf("c produced %#v, want CloneLoadoutMsg{11}", cmd())
	}

	s.Update(tea.KeyPressMsg{Text: "j", Code: 'j'})
	_, cmd = s.Update(tea.KeyPressMsg{Code: tea.KeyDelete})
	if cmd == nil {
		t.Fatal("delete returned no command")
	}
	if msg, ok := cmd().(screens.DeleteLoadoutMsg); !ok || msg.LoadoutID != 12 {
		t.Fatalf("delete produced %#v, want DeleteLoadoutMsg{12}", cmd())
	}

	// doc 03/18: x on the Game screen is unmanage, not delete.
	_, cmd = s.Update(tea.KeyPressMsg{Text: "x", Code: 'x'})
	if cmd == nil {
		t.Fatal("x returned no command")
	}
	if msg, ok := cmd().(screens.UnmanageGameMsg); !ok || msg.InstallationID != 1 {
		t.Fatalf("x produced %#v, want UnmanageGameMsg{1}", cmd())
	}
}

func TestGameEnterOpensMods(t *testing.T) {
	snap := screens.Snapshot{Managed: []screens.ManagedGame{{
		ID: 1, Name: "Subnautica",
		LoadoutList: []screens.LoadoutSummary{{ID: 11, Name: "Loadout A", ShortName: "A"}},
	}}}
	s := New(&snap, 1)
	s.Body(120, 20)
	_, cmd := s.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("enter returned no command")
	}
	if msg, ok := cmd().(screens.OpenLoadoutMsg); !ok || msg.LoadoutID != 11 {
		t.Fatalf("enter produced %#v, want OpenLoadoutMsg{11}", cmd())
	}
}
