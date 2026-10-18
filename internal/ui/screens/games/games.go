// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

// Package games is the Games screen: detected store installations annotated
// with support/managed state (Analysis 03 Games page). Read-only for now;
// manage/unmanage actions land with the next 2.4 slice.
package games

import (
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/screens"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/shell"
)

// Screen renders the Games surface.
type Screen struct{ snap screens.Snapshot }

// New builds the Games screen over a snapshot.
func New(snap screens.Snapshot) *Screen { return &Screen{snap: snap} }

// Update handles Games-local keys. `esc` (back) and the rest of the chrome keys
// are the shell's; manage actions arrive with the next slice.
func (s *Screen) Update(tea.Msg) (shell.Screen, tea.Cmd) { return s, nil }

// Title implements shell.Screen.
func (s *Screen) Title() string { return "Games" }

// Summary implements shell.Screen.
func (s *Screen) Summary() string {
	managed := 0
	for _, d := range s.snap.Detected {
		if d.Managed {
			managed++
		}
	}
	return fmt.Sprintf("%d detected · %d managed", len(s.snap.Detected), managed)
}

// Hints implements shell.Screen.
func (s *Screen) Hints() []shell.Hint {
	return []shell.Hint{{Key: "esc", Action: "back"}}
}

// Body implements shell.Screen.
func (s *Screen) Body(width, height int) string {
	lines := []string{"", "  GAMES", ""}
	if len(s.snap.Detected) == 0 {
		lines = append(lines,
			"  No store installations detected.",
			"",
			"  Apocrypha scans Steam libraries; install a game and retry.",
		)
	} else {
		lines = append(lines, fmt.Sprintf("    %-30.30s %-16s %-12s %s", "NAME", "STORE", "STATUS", "PATH"))
		for _, d := range s.snap.Detected {
			status := "detected"
			switch {
			case d.Managed:
				status = "managed"
			case d.Supported:
				status = "supported"
			}
			lines = append(lines, fmt.Sprintf("    %-30.30s %-16s %-12s %s",
				d.Name, "steam:"+d.StoreID, status, d.Path))
		}
	}
	lines = append(lines, "", "  manage from the CLI for now: apocrypha game manage <appid>")
	return shell.PadFrame(lines, width, height)
}
