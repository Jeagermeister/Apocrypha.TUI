// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package shell

import (
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestAboutOverlayShowsBuildAndChecks(t *testing.T) {
	checked := false
	a := NewAbout(BuildInfo{
		Version: "1.2.3",
		Go:      "go1.27.1",
		OSArch:  "linux/amd64",
		Source:  "/src/checkout",
		Prefix:  "/home/u/.local",
	}, func() (string, error) {
		checked = true
		return "✓ up to date with origin/main", nil
	})

	view := ansi.Strip(a.View(80, 24))
	for _, want := range []string{"About Apocrypha", "1.2.3", "linux/amd64", "/src/checkout", "press u to check"} {
		if !strings.Contains(view, want) {
			t.Fatalf("about view missing %q:\n%s", want, view)
		}
	}

	runAboutCheck(t, a, keyRune('u'))
	if !checked {
		t.Fatal("u did not run the update check")
	}
	if !strings.Contains(a.Status(), "up to date") {
		t.Fatalf("status = %q", a.Status())
	}
	if !strings.Contains(ansi.Strip(a.View(80, 24)), "up to date") {
		t.Fatal("status not rendered")
	}

	a.Update(key(tea.KeyEscape))
	if !a.Done() {
		t.Fatal("esc did not close")
	}
}

func TestAboutOverlayNoSourceAndError(t *testing.T) {
	a := NewAbout(BuildInfo{}, nil)
	if !strings.Contains(ansi.Strip(a.View(60, 20)), "dev") {
		t.Fatal("empty BuildInfo should render version dev")
	}
	a.Update(keyRune('u'))
	if !strings.Contains(a.Status(), "no update source") {
		t.Fatalf("status = %q", a.Status())
	}

	b := NewAbout(BuildInfo{Version: "x"}, func() (string, error) { return "", errors.New("boom") })
	runAboutCheck(t, b, keyRune('u'))
	if !strings.Contains(b.Status(), "boom") {
		t.Fatalf("status = %q", b.Status())
	}
}

// runAboutCheck executes the async update-check command and delivers its
// result the way the shell event loop does.
func runAboutCheck(t *testing.T, a *AboutOverlay, msg tea.Msg) {
	t.Helper()
	_, cmd := a.Update(msg)
	if cmd == nil {
		t.Fatal("u returned no command")
	}
	m := cmd()
	res, ok := m.(aboutCheckMsg)
	if !ok {
		t.Fatalf("check msg = %T, want aboutCheckMsg", m)
	}
	a.setStatus(res.status)
}

// TestShellAboutFromPalette — the About/Version surface is always offered by
// the palette and dispatches to the overlay.
func TestShellAboutFromPalette(t *testing.T) {
	root := &fakeScreen{title: "Home"}
	checked := false
	s := New(root, ShellOptions{
		Build: BuildInfo{Version: "9.9.9", Go: "go1.27.1", OSArch: "linux/amd64", Source: "/src"},
		CheckUpdate: func() (string, error) {
			checked = true
			return "✓ up to date with origin/main", nil
		},
	})
	s.Update(tea.WindowSizeMsg{Width: 118, Height: 30})

	s.onKey(ctrlKey('p'))
	for _, r := range "about" {
		s.onKey(keyRune(r))
	}
	s.onKey(key(tea.KeyEnter))

	a, ok := s.overlay.Current().(*AboutOverlay)
	if !ok {
		t.Fatalf("overlay = %T, want *AboutOverlay", s.overlay.Current())
	}
	if !strings.Contains(ansi.Strip(a.View(80, 24)), "9.9.9") {
		t.Fatal("about overlay did not render the version")
	}

	cmd := s.onKey(keyRune('u'))
	if cmd == nil {
		t.Fatal("u returned no command")
	}
	s.Update(cmd())
	if !checked || !strings.Contains(a.Status(), "up to date") {
		t.Fatalf("check not run (checked=%v status=%q)", checked, a.Status())
	}

	s.onKey(key(tea.KeyEscape))
	if s.overlay.Active() {
		t.Fatal("about overlay did not close on esc")
	}
}
