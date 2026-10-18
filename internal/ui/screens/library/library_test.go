// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package library

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/screens"
)

func snap() *screens.Snapshot {
	return &screens.Snapshot{Library: []screens.LibraryItemSummary{
		{ID: 1, Name: "Unofficial Patch", Version: "2.1.3", Source: "nexus", Size: 18 << 20, InstalledIn: 1, UpdateAvailable: true, Usages: []string{"Loadout A (Skyrim SE)"}},
		{ID: 2, Name: "Local Rock Pack", Version: "", Source: "local", Size: 2 << 20, IsArchive: true},
		{ID: 3, Name: "SkyUI", Version: "5.2", Source: "nexus", Size: 4 << 20, InstalledIn: 2, Usages: []string{"A (Skyrim SE)", "B (Skyrim SE)"}},
	}}
}

func TestLibraryBodyAndFilter(t *testing.T) {
	s := New(snap())
	body := s.Body(120, 24)
	lines := strings.Split(body, "\n")
	if len(lines) != 24 {
		t.Fatalf("body rows = %d", len(lines))
	}
	for i, l := range lines {
		if lipgloss.Width(l) > 120 {
			t.Fatalf("row %d over width", i)
		}
	}
	for _, want := range []string{"LIBRARY", "Unofficial Patch", "Local Rock Pack", "SkyUI", "2 loadout(s)"} {
		if !strings.Contains(body, want) {
			t.Fatalf("body missing %q:\n%s", want, body)
		}
	}

	// Filter down to SkyUI: '/' then type.
	s.Update(tea.KeyPressMsg{Text: "/", Code: '/'})
	for _, r := range "sky" {
		s.Update(tea.KeyPressMsg{Text: string(r), Code: r})
	}
	s.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	body = s.Body(120, 24)
	if !strings.Contains(body, "SkyUI") || strings.Contains(body, "Unofficial Patch") {
		t.Fatalf("filter did not narrow:\n%s", body)
	}

	// Installed-only toggle keeps SkyUI (2 loadouts) but not local.
	s.Update(tea.KeyPressMsg{Text: "i", Code: 'i'})
	if strings.Contains(s.Body(120, 24), "Local Rock Pack") {
		t.Fatal("installed-only did not hide the local item")
	}
}

func TestLibraryIntents(t *testing.T) {
	s := New(snap())
	s.Body(120, 24)

	_, cmd := s.Update(tea.KeyPressMsg{Text: "a", Code: 'a'})
	if cmd == nil {
		t.Fatal("a returned no command")
	}
	if _, ok := cmd().(screens.AddLibraryItemMsg); !ok {
		t.Fatalf("a = %#v", cmd())
	}

	_, cmd = s.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("enter returned no command")
	}
	msg, ok := cmd().(screens.InstallLibraryItemMsg)
	if !ok || msg.ItemID != 1 {
		t.Fatalf("enter = %#v", cmd())
	}

	_, cmd = s.Update(tea.KeyPressMsg{Text: "u", Code: 'u'})
	if cmd == nil {
		t.Fatal("u returned no command")
	}
	upd, ok := cmd().(screens.UpdateLibraryItemMsg)
	if !ok || upd.ItemID != 1 {
		t.Fatalf("u = %#v", cmd())
	}

	_, cmd = s.Update(tea.KeyPressMsg{Code: tea.KeyDelete})
	if cmd == nil {
		t.Fatal("delete returned no command")
	}
	d, ok := cmd().(screens.DeleteLibraryItemMsg)
	if !ok || d.ItemID != 1 || d.InstalledIn != 1 || len(d.Usages) != 1 {
		t.Fatalf("delete = %#v", cmd())
	}
}

func TestLibraryEmpty(t *testing.T) {
	s := New(&screens.Snapshot{})
	if !strings.Contains(s.Body(80, 24), "No library items yet") {
		t.Fatalf("missing empty state:\n%s", s.Body(80, 24))
	}
}
