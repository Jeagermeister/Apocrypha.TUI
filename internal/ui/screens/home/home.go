// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

// Package home is the Home screen: managed games and a way into Games.
package home

import (
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/screens"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/shell"
)

// Screen renders the Home surface.
type Screen struct{ snap *screens.Snapshot }

// New builds the Home screen over the shared snapshot.
func New(snap *screens.Snapshot) *Screen { return &Screen{snap: snap} }

// Update handles Home's keys (g: browse games). Globals (F1, ctrl+P, q, esc)
// are the shell's.
func (s *Screen) Update(msg tea.Msg) (shell.Screen, tea.Cmd) {
	key, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return s, nil
	}
	switch key.String() {
	case "g":
		return s, func() tea.Msg { return shell.NavigateMsg{ID: "games"} }
	case "l":
		return s, func() tea.Msg { return shell.NavigateMsg{ID: "library"} }
	case "d":
		return s, func() tea.Msg { return shell.NavigateMsg{ID: "downloads"} }
	}
	return s, nil
}

// Title implements shell.Screen.
func (s *Screen) Title() string { return "Home" }

// Summary implements shell.Screen.
func (s *Screen) Summary() string { return fmt.Sprintf("%d games managed", len(s.snap.Managed)) }

// Hints implements shell.Screen.
func (s *Screen) Hints() []shell.Hint {
	return []shell.Hint{{Key: "g", Action: "games"}, {Key: "l", Action: "library"}, {Key: "d", Action: "downloads"}, {Key: "?", Action: "help"}}
}

// Body implements shell.Screen.
func (s *Screen) Body(width, height int) string {
	lines := []string{"", "  HOME", ""}
	if len(s.snap.Managed) == 0 {
		lines = append(lines,
			"  No games managed yet.",
			"",
			"  Manage one from the CLI:",
			"    apocrypha game manage <appid>",
			"",
			"  Then press g to browse detected games.",
		)
	} else {
		lines = append(lines, "  MANAGED GAMES", "")
		lines = append(lines, fmt.Sprintf("    %-30.30s %8s   %s", "NAME", "LOADOUTS", "ACTIVE"))
		for _, g := range s.snap.Managed {
			active := g.Active
			if active == "" {
				active = "—"
			}
			lines = append(lines, fmt.Sprintf("    %-30.30s %8d   %s", g.Name, g.Loadouts, active))
		}
		lines = append(lines, "", "  press g to browse all detected games · l for the library")
	}
	return shell.PadFrame(lines, width, height)
}
