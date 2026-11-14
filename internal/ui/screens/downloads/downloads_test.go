// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package downloads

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
	return &screens.Snapshot{Downloads: []screens.DownloadSummary{
		{ID: "a", Name: "Ordinator - Perks of Skyrim", Game: "Skyrim SE", FileSize: 15 << 20, Progress: 0.45, Rate: 3.2 * 1024 * 1024, Status: "running"},
		{ID: "b", Name: "Apocalypse - Magic", Game: "Skyrim SE", FileSize: 10 << 20, Progress: 0.62, Status: "paused"},
		{ID: "c", Name: "Static Mesh Improvement", Game: "Fallout 4", FileSize: 45 << 20, Progress: 1, Status: "completed"},
	}}
}

func TestDownloadsBodyAndControls(t *testing.T) {
	s := New(snap())
	body := s.Body(118, 30)
	lines := strings.Split(body, "\n")
	if len(lines) != 30 {
		t.Fatalf("rows = %d", len(lines))
	}
	for i, l := range lines {
		if lipgloss.Width(l) > 118 {
			t.Fatalf("row %d over width", i)
		}
	}
	for _, want := range []string{"DOWNLOADS", "Ordinator", "████", "45%", "downloading", "paused", "✓ done", "3.2 MB/s"} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %q:\n%s", want, body)
		}
	}
	if summary := s.Summary(); !strings.Contains(summary, "1 active") || !strings.Contains(summary, "1 paused") {
		t.Fatalf("summary = %q", summary)
	}

	// space pauses the running row; a second space resumes the paused row.
	_, cmd := s.Update(tea.KeyPressMsg{Text: " ", Code: ' '})
	if cmd == nil {
		t.Fatal("space returned no command")
	}
	if msg, ok := cmd().(screens.DownloadActionMsg); !ok || msg.Action != screens.DownloadPause || msg.ID != "a" {
		t.Fatalf("space = %#v", cmd())
	}
	s.Update(tea.KeyPressMsg{Text: "j", Code: 'j'})
	_, cmd = s.Update(tea.KeyPressMsg{Text: " ", Code: ' '})
	if msg, ok := cmd().(screens.DownloadActionMsg); !ok || msg.Action != screens.DownloadResume || msg.ID != "b" {
		t.Fatalf("resume = %#v", cmd())
	}

	// x cancels the selected row.
	_, cmd = s.Update(tea.KeyPressMsg{Text: "x", Code: 'x'})
	if msg, ok := cmd().(screens.DownloadActionMsg); !ok || msg.Action != screens.DownloadCancel {
		t.Fatalf("x = %#v", cmd())
	}

	// g filters to one game.
	s.Update(tea.KeyPressMsg{Text: "g", Code: 'g'})
	body = s.Body(118, 30)
	if strings.Contains(body, "Ordinator") || !strings.Contains(body, "Static Mesh") {
		t.Fatalf("game filter did not narrow:\n%s", body)
	}
}

func TestDownloadsThemedBody(t *testing.T) {
	for _, p := range theme.Palettes() {
		s := New(snap())
		s.SetTheme(theme.NewLook(p, theme.Standard, theme.BorderHeavy, theme.ShapeB))
		body := s.Body(114, 24)
		plain := ansi.Strip(body)
		for _, want := range []string{"DOWNLOADS", "NAME", "PROGRESS", "RATE", "STATE", "Ordinator", "████", "45%", "downloading", "paused", "✓ done", "3.2 MB/s", "▌"} {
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

func TestDownloadsThemedNarrow(t *testing.T) {
	s := New(snap())
	s.SetTheme(theme.New(theme.ModConsole, theme.Standard))
	body := s.Body(40, 12)
	for i, l := range strings.Split(body, "\n") {
		if lipgloss.Width(l) > 40 {
			t.Fatalf("narrow row %d is %d cells", i, lipgloss.Width(l))
		}
	}
}

func TestDownloadsEmpty(t *testing.T) {
	s := New(&screens.Snapshot{})
	if !strings.Contains(s.Body(80, 24), "nothing here yet") {
		t.Fatalf("missing empty state:\n%s", s.Body(80, 24))
	}
}

// A failed row must explain itself: the state cell only says "✗ failed", so
// the reason goes on its own line under the table while the row is selected.
func TestDownloadsShowFailureReason(t *testing.T) {
	const reason = "library: insert item: database is locked (5) (SQLITE_BUSY)"
	s := New(&screens.Snapshot{Downloads: []screens.DownloadSummary{
		{ID: "f", Name: "nomanssky mod 2284", Game: "nomanssky", FileSize: 24900, Progress: 1, Status: "failed", Error: reason},
		{ID: "a", Name: "Ordinator", Game: "Skyrim SE", Progress: 0.4, Status: "running"},
	}})

	check := func(body, want string, present bool) {
		t.Helper()
		if strings.Contains(body, want) != present {
			t.Fatalf("reason present=%v, want %v:\n%s", strings.Contains(body, want), present, body)
		}
		if got := len(strings.Split(body, "\n")); got != 24 {
			t.Fatalf("body is %d lines, want 24:\n%s", got, body)
		}
		for i, l := range strings.Split(body, "\n") {
			if lipgloss.Width(l) > 110 {
				t.Fatalf("row %d over width:\n%s", i, body)
			}
		}
	}

	// Selected by default (cursor 0).
	check(s.Body(110, 24), reason, true)

	// Selecting a healthy row hides it again.
	s.Update(tea.KeyPressMsg{Text: "j", Code: 'j'})
	check(s.Body(110, 24), reason, false)

	// …and it is reachable again by moving back up.
	s.Update(tea.KeyPressMsg{Text: "k", Code: 'k'})
	check(s.Body(110, 24), reason, true)

	// The themed renderer carries the same line.
	s.SetTheme(theme.New(theme.ModConsole, theme.Standard))
	if plain := ansi.Strip(s.Body(110, 24)); !strings.Contains(plain, reason) {
		t.Fatalf("themed body dropped the reason:\n%s", plain)
	}
}
