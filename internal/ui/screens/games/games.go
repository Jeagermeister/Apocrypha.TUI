// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

// Package games is the Games screen: detected store installations annotated
// with support/managed state (Analysis 03 Games page). It supports selection,
// promoting a detected game (m), and opening a managed game's loadouts (enter).
package games

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/screens"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/shell"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/theme"
)

// Screen renders the Games surface.
type Screen struct {
	snap   *screens.Snapshot
	cursor int
	off    int
	vis    int
	theme  *theme.Theme
}

// New builds the Games screen over the shared snapshot.
func New(snap *screens.Snapshot) *Screen { return &Screen{snap: snap} }

// SetTheme opts Games into the design system.
func (s *Screen) SetTheme(th *theme.Theme) { s.theme = th }

// Update handles selection + the manage/open actions. Global chrome keys (esc,
// F1, ctrl+P, q) stay with the shell.
func (s *Screen) Update(msg tea.Msg) (shell.Screen, tea.Cmd) {
	key, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return s, nil
	}
	switch key.String() {
	case "up", "k":
		s.move(-1)
	case "down", "j":
		s.move(1)
	case "pgup", "pageup":
		s.move(-s.pageSize())
	case "pgdn", "pgdown", "pagedown":
		s.move(s.pageSize())
	case "home", "g":
		s.selectRow(0)
	case "end", "G":
		s.selectRow(len(s.snap.Detected) - 1)
	case "m", "enter":
		d, ok := s.selected()
		if !ok {
			return s, nil
		}
		if d.Managed {
			if key.String() == "enter" {
				return s, func() tea.Msg { return screens.OpenGameMsg{InstallationID: d.ID} }
			}
			return s, func() tea.Msg { return screens.WarnMsg{Text: d.Name + " is already managed"} }
		}
		// doc 02: detected-only enter/m opens the Manage dialog (the root
		// confirms before indexing the folder).
		return s, func() tea.Msg {
			return screens.ManageGameMsg{
				StoreID: d.StoreID, Name: d.Name, Path: d.Path, Supported: d.Supported,
			}
		}
	case "x":
		d, ok := s.selected()
		if !ok {
			return s, nil
		}
		if !d.Managed {
			return s, func() tea.Msg { return screens.WarnMsg{Text: d.Name + " is not managed"} }
		}
		return s, func() tea.Msg {
			return screens.UnmanageGameMsg{InstallationID: d.ID, Name: d.Name}
		}
	}
	return s, nil
}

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
	return []shell.Hint{
		{Key: "enter", Action: "open"},
		{Key: "m", Action: "manage"},
		{Key: "x", Action: "unmanage"},
		{Key: "esc", Action: "back"},
	}
}

// Body implements shell.Screen.
func (s *Screen) Body(width, height int) string {
	if s.theme != nil {
		return s.themedBody(width, height)
	}
	return s.legacyBody(width, height)
}

// legacyBody is the pre-2.8 renderer retained for direct tests.
func (s *Screen) legacyBody(width, height int) string {
	s.vis = height - 6 // title, blank, header, blank + footer
	if s.vis < 1 {
		s.vis = 1
	}
	s.clamp()

	lines := []string{"", "  GAMES", ""}
	if len(s.snap.Detected) == 0 {
		lines = append(lines,
			"  No store installations detected.",
			"",
			"  Apocrypha scans Steam libraries; install a game and retry.",
		)
		return shell.PadFrame(lines, width, height)
	}

	lines = append(lines, fmt.Sprintf("    %-30.30s %-16s %-12s %s", "NAME", "STORE", "STATUS", "PATH"))
	end := s.off + s.vis
	if end > len(s.snap.Detected) {
		end = len(s.snap.Detected)
	}
	for i := s.off; i < end; i++ {
		d := s.snap.Detected[i]
		status := "detected"
		switch {
		case d.Managed:
			status = "managed"
		case d.Supported:
			status = "supported"
		}
		line := fmt.Sprintf("    %-30.30s %-16s %-12s %s",
			d.Name, "steam:"+d.StoreID, status, d.Path)
		if i == s.cursor {
			line = lipgloss.NewStyle().Reverse(true).Render(line)
		}
		lines = append(lines, line)
	}
	lines = append(lines, "", "  enter open · m manage · esc back")
	return shell.PadFrame(lines, width, height)
}

// themedBody is the Direction B table template for store installs.
func (s *Screen) themedBody(width, height int) string {
	th := s.theme
	lines := []string{"", "  " + th.Section("Games", maxInt(1, width-2)), ""}
	footer := []string{"", "  " + th.HintText("enter open · m manage · x unmanage · esc back")}
	if len(s.snap.Detected) == 0 {
		lines = append(lines,
			"  "+th.BodyText("No store installations detected."),
			"",
			"  "+th.MetaText("Apocrypha scans Steam libraries; install a game and retry."),
			"",
			"  "+th.HintText("esc back"),
		)
		return shell.PadFrame(append(lines, footer...), width, height)
	}

	s.vis = height - len(lines) - len(footer) - 2 // header + divider
	if s.vis < 1 {
		s.vis = 1
	}
	s.clamp()

	contentW := maxInt(10, width-2)
	nameW := 28
	storeW := 16
	statusW := 12
	pathW := contentW - (nameW + storeW + statusW + 6)
	if pathW < 10 {
		pathW = 10
	}
	row := func(name, store, status, path string) string {
		return "  " + padCell(name, nameW, false) + "  " +
			padCell(store, storeW, false) + "  " +
			padCell(status, statusW, false) + "  " +
			padCell(path, pathW, false)
	}
	lines = append(lines, row(
		th.LabelText("Name"), th.LabelText("Store"), th.LabelText("Status"), th.LabelText("Path"),
	), "  "+th.Divider(contentW))

	end := s.off + s.vis
	if end > len(s.snap.Detected) {
		end = len(s.snap.Detected)
	}
	for i := s.off; i < end; i++ {
		d := s.snap.Detected[i]
		status, statusCell := "detected", th.FaintStyle.Render("detected")
		switch {
		case d.Managed:
			status, statusCell = "managed", th.OKStyle.Render("managed")
		case d.Supported:
			status, statusCell = "supported", th.LinkStyle.Render("supported")
		}
		line := row(
			th.BodyText(d.Name),
			th.CodeText("steam:"+d.StoreID),
			statusCell,
			th.MetaText(d.Path),
		)
		if i == s.cursor {
			plain := row("▌ "+d.Name, "steam:"+d.StoreID, status, d.Path)
			line = th.SelectedStyle.Render(padCell(plain, width, false))
		}
		lines = append(lines, line)
	}
	lines = append(lines, footer...)
	return shell.PadFrame(lines, width, height)
}

func padCell(s string, width int, right bool) string {
	if width <= 0 {
		return ""
	}
	s = ansi.Truncate(s, width, "")
	gap := width - lipgloss.Width(s)
	if gap <= 0 {
		return s
	}
	if right {
		return strings.Repeat(" ", gap) + s
	}
	return s + strings.Repeat(" ", gap)
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func (s *Screen) selected() (screens.DetectedGame, bool) {
	if s.cursor < 0 || s.cursor >= len(s.snap.Detected) {
		return screens.DetectedGame{}, false
	}
	return s.snap.Detected[s.cursor], true
}

func (s *Screen) pageSize() int {
	if s.vis <= 1 {
		return 1
	}
	return s.vis
}

func (s *Screen) move(delta int) {
	if len(s.snap.Detected) == 0 {
		return
	}
	s.selectRow(s.cursor + delta)
}

func (s *Screen) selectRow(i int) {
	if len(s.snap.Detected) == 0 {
		s.cursor, s.off = 0, 0
		return
	}
	if i < 0 {
		i = 0
	}
	if i > len(s.snap.Detected)-1 {
		i = len(s.snap.Detected) - 1
	}
	s.cursor = i
	s.clamp()
}

// clamp keeps the cursor inside the window [off, off+vis).
func (s *Screen) clamp() {
	if s.vis < 1 {
		s.vis = 1
	}
	// A snapshot reload can shrink the list under the cursor (delete /
	// unmanage): re-clamp it here or the highlight vanishes and enter/x
	// silently no-op (P2-13).
	if n := len(s.snap.Detected); n == 0 {
		s.cursor, s.off = 0, 0
		return
	} else if s.cursor > n-1 {
		s.cursor = n - 1
	}
	if s.cursor < 0 {
		s.cursor = 0
	}
	if s.cursor < s.off {
		s.off = s.cursor
	}
	if s.cursor >= s.off+s.vis {
		s.off = s.cursor - s.vis + 1
	}
	if max := len(s.snap.Detected) - s.vis; s.off > max {
		s.off = max
	}
	if s.off < 0 {
		s.off = 0
	}
}
