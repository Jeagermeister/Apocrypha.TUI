// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package mods

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/screens"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/theme"
)

func snapWithItems() *screens.Snapshot {
	return &screens.Snapshot{Managed: []screens.ManagedGame{{
		ID: 1, Name: "Subnautica",
		LoadoutList: []screens.LoadoutSummary{{
			ID: 11, InstallationID: 1, Name: "Loadout A", ShortName: "A", Active: true, PendingKnown: true,
			Items: []screens.ItemSummary{
				{ID: 101, Group: "Mods", Name: "SkyUI", Enabled: true},
				{ID: 102, Group: "Mods", Name: "SKSE64", Enabled: false},
			},
		}},
	}}}
}

func TestModsBodyAndIntents(t *testing.T) {
	s := New(snapWithItems(), 11)
	if s.Title() != "Loadout A" {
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
	for _, want := range []string{"LOADOUT A", "SkyUI", "SKSE64", "✓"} {
		if !strings.Contains(body, want) {
			t.Fatalf("mods body missing %q:\n%s", want, body)
		}
	}
	if summary := s.Summary(); !strings.Contains(summary, "2 items") || !strings.Contains(summary, "1 enabled") {
		t.Fatalf("summary = %q", summary)
	}

	// space on the enabled first item → toggle to disabled.
	_, cmd := s.Update(tea.KeyPressMsg{Text: " ", Code: ' '})
	if cmd == nil {
		t.Fatal("space returned no command")
	}
	msg, ok := cmd().(screens.ToggleItemMsg)
	if !ok || msg.LoadoutID != 11 || msg.ItemID != 101 || msg.Enabled {
		t.Fatalf("space produced %#v, want ToggleItemMsg{11,101,false}", cmd())
	}

	// a → apply.
	_, cmd = s.Update(tea.KeyPressMsg{Text: "a", Code: 'a'})
	if cmd == nil {
		t.Fatal("a returned no command")
	}
	if _, ok := cmd().(screens.ApplyLoadoutMsg); !ok {
		t.Fatalf("a produced %#v, want ApplyLoadoutMsg", cmd())
	}
}

func TestModsThemedBody(t *testing.T) {
	for _, p := range theme.Palettes() {
		s := New(snapWithItems(), 11)
		s.SetTheme(theme.NewLook(p, theme.Standard, theme.BorderHeavy, theme.ShapeB))
		body := s.Body(114, 24)
		plain := ansi.Strip(body)
		for _, want := range []string{"LOADOUT A", "GROUP", "ITEM", "✓ ON", "OFF", "SkyUI", "SKSE64", "applied rev 0", "no pending changes", "▌"} {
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

func TestModsThemedEmpty(t *testing.T) {
	snap := &screens.Snapshot{Managed: []screens.ManagedGame{{
		ID: 1, Name: "Subnautica",
		LoadoutList: []screens.LoadoutSummary{{ID: 11, Name: "Loadout A"}},
	}}}
	s := New(snap, 11)
	s.SetTheme(theme.New(theme.ModConsole, theme.Standard))
	if !strings.Contains(ansi.Strip(s.Body(80, 24)), "No items") {
		t.Fatalf("missing themed empty state:\n%s", ansi.Strip(s.Body(80, 24)))
	}
}

func TestModsEmpty(t *testing.T) {
	snap := &screens.Snapshot{Managed: []screens.ManagedGame{{
		ID: 1, Name: "Subnautica",
		LoadoutList: []screens.LoadoutSummary{{ID: 11, Name: "Loadout A"}},
	}}}
	s := New(snap, 11)
	if !strings.Contains(s.Body(80, 24), "No items") {
		t.Fatalf("missing empty state:\n%s", s.Body(80, 24))
	}
}

func TestModsDiffAndLaunchIntents(t *testing.T) {
	s := New(snapWithItems(), 11)
	s.Body(120, 20)

	_, cmd := s.Update(tea.KeyPressMsg{Text: "d", Code: 'd'})
	if cmd == nil {
		t.Fatal("d returned no command")
	}
	if _, ok := cmd().(screens.DiffLoadoutMsg); !ok {
		t.Fatalf("d produced %#v, want DiffLoadoutMsg", cmd())
	}

	_, cmd = s.Update(tea.KeyPressMsg{Text: "l", Code: 'l'})
	if cmd == nil {
		t.Fatal("l returned no command")
	}
	msg, ok := cmd().(screens.LaunchGameMsg)
	if !ok || msg.InstallationID != 1 || msg.LoadoutID != 11 {
		t.Fatalf("l produced %#v, want LaunchGameMsg{1,11}", cmd())
	}
}
