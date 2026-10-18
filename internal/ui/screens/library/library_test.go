// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package library

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/screens"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/theme"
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

// TestLibraryThemedBody — the Direction B table + wide detail pane renders
// under every palette and keeps the frame contract.
func TestLibraryThemedBody(t *testing.T) {
	for _, p := range theme.Palettes() {
		s := New(snap())
		s.SetTheme(theme.NewLook(p, theme.Standard, theme.BorderHeavy, theme.ShapeB))
		body := s.Body(114, 24)
		lines := strings.Split(body, "\n")
		if len(lines) != 24 {
			t.Fatalf("%v: rows = %d, want 24", p, len(lines))
		}
		for i, l := range lines {
			if got := lipgloss.Width(l); got > 114 {
				t.Fatalf("%v: row %d is %d cells", p, i, got)
			}
		}
		plain := ansi.Strip(body)
		for _, want := range []string{"LIBRARY", "NAME", "VERSION", "INSTALLED", "SELECTED", "Unofficial Patch", "INSTALL"} {
			if !strings.Contains(plain, want) {
				t.Fatalf("%v: body missing %q:\n%s", p, want, plain)
			}
		}
		if !strings.Contains(plain, "▌") {
			t.Fatalf("%v: no accent selection bar", p)
		}
	}
}

func TestLibraryThemedNarrowHasNoDetail(t *testing.T) {
	s := New(snap())
	s.SetTheme(theme.NewLook(theme.ModConsole, theme.Standard, theme.BorderHeavy, theme.ShapeB))
	body := s.Body(80, 24)
	plain := ansi.Strip(body)
	if strings.Contains(plain, "SELECTED") {
		t.Fatalf("narrow layout should not show the detail pane:\n%s", plain)
	}
	for i, l := range strings.Split(body, "\n") {
		if got := lipgloss.Width(l); got > 80 {
			t.Fatalf("narrow row %d is %d cells", i, got)
		}
	}
}

func TestLibraryThemedFilterAndTinyWidth(t *testing.T) {
	s := New(snap())
	s.SetTheme(theme.NewLook(theme.ModConsole, theme.Standard, theme.BorderHeavy, theme.ShapeB))
	s.Update(tea.KeyPressMsg{Text: "/", Code: '/'})
	for _, r := range "sky" {
		s.Update(tea.KeyPressMsg{Text: string(r), Code: r})
	}
	s.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	body := s.Body(40, 12)
	plain := ansi.Strip(body)
	if !strings.Contains(plain, "SkyUI") || strings.Contains(plain, "Unofficial Patch") {
		t.Fatalf("themed filter did not narrow:\n%s", plain)
	}
	for i, l := range strings.Split(body, "\n") {
		if got := lipgloss.Width(l); got > 40 {
			t.Fatalf("tiny row %d is %d cells", i, got)
		}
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
