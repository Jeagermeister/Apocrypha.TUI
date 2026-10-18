// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

// Package game is the Game (loadouts) screen: the loadouts of one managed
// installation (Analysis 03 doc 03). Read-only for now; create/clone/delete
// land with the next 2.4 slice.
package game

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/screens"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/shell"
)

// Screen renders one installation's loadouts.
type Screen struct {
	snap   *screens.Snapshot
	instID int64
}

// New builds the Game screen for an installation.
func New(snap *screens.Snapshot, installationID int64) *Screen {
	return &Screen{snap: snap, instID: installationID}
}

// Update has no screen-local keys yet (esc is the shell's back).
func (s *Screen) Update(tea.Msg) (shell.Screen, tea.Cmd) { return s, nil }

// Title implements shell.Screen.
func (s *Screen) Title() string {
	if g, ok := s.game(); ok {
		return g.Name
	}
	return "Game"
}

// Summary implements shell.Screen.
func (s *Screen) Summary() string {
	if g, ok := s.game(); ok {
		return fmt.Sprintf("%d loadouts · %s", len(g.LoadoutList), g.Path)
	}
	return ""
}

// Hints implements shell.Screen.
func (s *Screen) Hints() []shell.Hint {
	return []shell.Hint{{Key: "esc", Action: "back"}}
}

// Body implements shell.Screen.
func (s *Screen) Body(width, height int) string {
	g, ok := s.game()
	lines := []string{"", "  " + strings.ToUpper(s.Title()), ""}
	if !ok {
		lines = append(lines, "  Installation not found (was it unmanaged?)")
		return shell.PadFrame(lines, width, height)
	}
	if len(g.LoadoutList) == 0 {
		lines = append(lines,
			"  No loadouts yet.",
			"",
			"  Create one from the CLI for now:",
			"    apocrypha loadout create "+g.Name,
		)
		return shell.PadFrame(lines, width, height)
	}

	lines = append(lines, fmt.Sprintf("    %-5s %-26.26s %-6s %s", "SHORT", "NAME", "ACTIVE", "LAST APPLIED"))
	for _, lo := range g.LoadoutList {
		active := ""
		if lo.Active {
			active = "✓"
		}
		last := "never"
		if !lo.LastApplied.IsZero() {
			last = lo.LastApplied.Local().Format("2006-01-02 15:04")
		}
		lines = append(lines, fmt.Sprintf("    %-5s %-26.26s %-6s %s", lo.ShortName, lo.Name, active, last))
	}
	lines = append(lines, "", "  create/clone/delete from the TUI lands next · esc back")
	return shell.PadFrame(lines, width, height)
}

func (s *Screen) game() (screens.ManagedGame, bool) {
	for _, g := range s.snap.Managed {
		if g.ID == s.instID {
			return g, true
		}
	}
	return screens.ManagedGame{}, false
}
