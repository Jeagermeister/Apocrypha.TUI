// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package diagnostics

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/diagnosis"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/screens"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/theme"
)

func testReport() diagnosis.Report {
	return diagnosis.Report{
		GeneratedAt: time.Now(),
		Entries: []diagnosis.Diagnostic{
			{Severity: diagnosis.Error, Title: "BepInEx loader is not installed", Source: "Subnautica", Detail: "Missing:\n  winhttp.dll"},
			{Severity: diagnosis.Warn, Title: "Low free disk space", Source: "storage", Detail: "900 MB free"},
			{Severity: diagnosis.Info, Title: "Journal healthy — 35 revisions", Source: "journal", Detail: "Newest: r35"},
		},
	}
}

func TestDiagnosticsRenderAndFilter(t *testing.T) {
	s := New(testReport(), "Subnautica · Loadout A")
	s.SetTheme(theme.NewLookProfile(theme.ModConsole, theme.Standard, theme.BorderHeavy, theme.ShapeB, theme.ColorNone))
	body := ansi.Strip(s.Body(114, 22))
	for _, want := range []string{"DIAGNOSTICS", "Subnautica · Loadout A", "1 error · 1 warn · 1 info",
		"severity: all", "BepInEx loader is not installed", "Low free disk space", "Journal healthy"} {
		if !strings.Contains(body, want) {
			t.Fatalf("body missing %q:\n%s", want, body)
		}
	}
	if s.Summary() != "1 error · 1 warn · 1 info" {
		t.Fatalf("summary = %q", s.Summary())
	}
	for i, l := range strings.Split(body, "\n") {
		if lipgloss.Width(l) > 114 {
			t.Fatalf("row %d is %d cells", i, lipgloss.Width(l))
		}
	}

	// s cycles all → error → warn → info → all, resetting the cursor.
	for _, want := range []string{"error", "warn", "info", "all"} {
		s.Update(tea.KeyPressMsg{Text: "s", Code: 's'})
		plain := ansi.Strip(s.Body(114, 22))
		if !strings.Contains(plain, "severity: "+want) {
			t.Fatalf("filter did not cycle to %q:\n%s", want, plain)
		}
	}
}

func TestDiagnosticsFilteredEmpty(t *testing.T) {
	rep := diagnosis.Report{Entries: []diagnosis.Diagnostic{
		{Severity: diagnosis.Info, Title: "all good", Source: "journal"},
	}}
	s := New(rep, "workspace")
	s.SetTheme(theme.NewLook(theme.ModConsole, theme.Standard, theme.BorderHeavy, theme.ShapeB))
	s.Update(tea.KeyPressMsg{Text: "s", Code: 's'}) // → error
	if !strings.Contains(ansi.Strip(s.Body(100, 20)), "(nothing here yet)") {
		t.Fatal("filtered-empty state missing")
	}
	if got := s.Summary(); got != "0 error · 0 warn · 1 info" {
		t.Fatalf("counts must ignore the filter: %q", got)
	}
}

func TestDiagnosticsDetailIntent(t *testing.T) {
	s := New(testReport(), "Subnautica")
	// Cursor starts on the first (error) row.
	_, cmd := s.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("enter returned no command")
	}
	msg, ok := cmd().(screens.OpenDiagnosticMsg)
	if !ok || msg.Severity != "error" || !strings.Contains(msg.Title, "BepInEx") {
		t.Fatalf("enter produced %#v", msg)
	}
	// Move down → warn row.
	s.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	_, cmd = s.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	msg, _ = cmd().(screens.OpenDiagnosticMsg)
	if msg.Severity != "warn" || msg.Source != "storage" {
		t.Fatalf("second row = %#v", msg)
	}
}

func TestDiagnosticsEmptyReport(t *testing.T) {
	s := New(diagnosis.Report{}, "")
	s.SetTheme(theme.NewLook(theme.ModConsole, theme.Standard, theme.BorderHeavy, theme.ShapeB))
	body := ansi.Strip(s.Body(80, 20))
	if !strings.Contains(body, "(nothing here yet)") || !strings.Contains(body, "workspace") {
		t.Fatalf("empty report body:\n%s", body)
	}
	if _, cmd := s.Update(tea.KeyPressMsg{Code: tea.KeyEnter}); cmd != nil {
		t.Fatal("enter on an empty report must be a no-op")
	}
}
