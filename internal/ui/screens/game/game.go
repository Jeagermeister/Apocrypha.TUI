// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

// Package game is the Game (loadouts) screen: the loadouts of one managed
// installation (Analysis 03 doc 03). It supports selection plus create (n),
// clone (c), and delete (x) through the shell's dialog primitive.
package game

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

// Screen renders one installation's loadouts.
type Screen struct {
	snap   *screens.Snapshot
	instID int64
	cursor int
	off    int
	vis    int
	theme  *theme.Theme
}

// New builds the Game screen for an installation.
func New(snap *screens.Snapshot, installationID int64) *Screen {
	return &Screen{snap: snap, instID: installationID}
}

// SetTheme opts Game into the design system.
func (s *Screen) SetTheme(th *theme.Theme) { s.theme = th }

// Update handles selection and the loadout actions. Global chrome keys stay with
// the shell.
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
		s.selectRow(len(s.list()) - 1)
	case "n", "f2":
		return s, func() tea.Msg { return screens.CreateLoadoutMsg{InstallationID: s.instID} }
	case "c":
		if lo, ok := s.selected(); ok {
			return s, func() tea.Msg { return screens.CloneLoadoutMsg{LoadoutID: lo.ID} }
		}
	case "enter":
		if lo, ok := s.selected(); ok {
			return s, func() tea.Msg { return screens.OpenLoadoutMsg{LoadoutID: lo.ID} }
		}
	case "delete", "D":
		if lo, ok := s.selected(); ok {
			return s, func() tea.Msg { return screens.DeleteLoadoutMsg{LoadoutID: lo.ID, Name: lo.Name} }
		}
	case "f5":
		return s, func() tea.Msg {
			return screens.OpenDiagnosticsMsg{InstallationID: s.instID, LoadoutID: s.activeLoadoutID()}
		}
	case "x":
		// doc 03/18: x on the Game screen is UNMANAGE, not delete-loadout.
		g, ok := s.game()
		if !ok {
			return s, nil
		}
		return s, func() tea.Msg {
			return screens.UnmanageGameMsg{InstallationID: s.instID, Name: g.Name}
		}
	}
	return s, nil
}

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
	return []shell.Hint{
		{Key: "enter", Action: "open"},
		{Key: "n", Action: "new"},
		{Key: "c", Action: "clone"},
		{Key: "delete", Action: "delete"},
		{Key: "x", Action: "unmanage"},
		{Key: "f5", Action: "health check"},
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
	g, ok := s.game()
	lines := []string{"", "  " + strings.ToUpper(s.Title()), ""}
	if !ok {
		lines = append(lines, "  Installation not found (was it unmanaged?)")
		return shell.PadFrame(lines, width, height)
	}

	s.vis = height - 6 // title, blank, header + blank, footer
	if s.vis < 1 {
		s.vis = 1
	}
	s.clamp()

	list := g.LoadoutList
	if len(list) == 0 {
		lines = append(lines, "  No loadouts yet.", "", "  press n to create one", "", "  n new · esc back")
		return shell.PadFrame(lines, width, height)
	}

	lines = append(lines, fmt.Sprintf("    %-5s %-26.26s %-6s %s", "SHORT", "NAME", "ACTIVE", "LAST APPLIED"))
	end := s.off + s.vis
	if end > len(list) {
		end = len(list)
	}
	for i := s.off; i < end; i++ {
		lo := list[i]
		active := ""
		if lo.Active {
			active = "✓"
		}
		last := "never"
		if !lo.LastApplied.IsZero() {
			last = lo.LastApplied.Local().Format("2006-01-02 15:04")
		}
		line := fmt.Sprintf("    %-5s %-26.26s %-6s %s", lo.ShortName, lo.Name, active, last)
		if i == s.cursor {
			line = lipgloss.NewStyle().Reverse(true).Render(line)
		}
		lines = append(lines, line)
	}
	lines = append(lines, "", "  enter open · n new · c clone · delete delete · x unmanage · f5 diag · esc back")
	return shell.PadFrame(lines, width, height)
}

// themedBody is the Direction B loadout table. The installation path is a
// metadata line under the CAPS section header; the table keeps the same fields
// and actions as the legacy renderer.
func (s *Screen) themedBody(width, height int) string {
	th := s.theme
	g, ok := s.game()
	if !ok {
		return shell.PadFrame([]string{"", "  " + th.HeadingText("Game"), "", "  " + th.MetaText("Installation not found (was it unmanaged?)")}, width, height)
	}
	lines := []string{
		"",
		"  " + th.Section(g.Name, maxInt(1, width-2)),
		"  " + th.MetaText(g.Path),
		"",
	}
	footer := []string{"", "  " + th.HintText("enter open · n new · c clone · delete delete · x unmanage · f5 diag · esc back")}
	list := g.LoadoutList
	if len(list) == 0 {
		lines = append(lines,
			"  "+th.BodyText("No loadouts yet."),
			"",
			"  "+th.HintText("press n to create one"),
			"",
			"  "+th.HintText("n new · esc back"),
		)
		return shell.PadFrame(append(lines, footer...), width, height)
	}

	s.vis = height - len(lines) - len(footer) - 2
	if s.vis < 1 {
		s.vis = 1
	}
	s.clamp()

	contentW := maxInt(10, width-2)
	shortW, activeW, lastW := 7, 9, 18
	nameW := contentW - (shortW + activeW + lastW + 6)
	if nameW < 12 {
		nameW = 12
	}
	row := func(short, name, active, last string) string {
		return "  " + padCell(short, shortW, false) + "  " +
			padCell(name, nameW, false) + "  " +
			padCell(active, activeW, false) + "  " +
			padCell(last, lastW, false)
	}
	lines = append(lines, row(
		th.LabelText("Short"), th.LabelText("Name"), th.LabelText("Active"), th.LabelText("Last applied"),
	), "  "+th.Divider(contentW))

	end := s.off + s.vis
	if end > len(list) {
		end = len(list)
	}
	for i := s.off; i < end; i++ {
		lo := list[i]
		active, activeCell := "—", th.FaintStyle.Render("—")
		if lo.Active {
			active, activeCell = "✓ ACTIVE", th.OKStyle.Render("✓ ACTIVE")
		}
		last, lastCell := "never", th.FaintStyle.Render("never")
		if !lo.LastApplied.IsZero() {
			last = lo.LastApplied.Local().Format("2006-01-02 15:04")
			lastCell = th.MetaText(last)
		}
		line := row(th.CodeText(lo.ShortName), th.BodyText(lo.Name), activeCell, lastCell)
		if i == s.cursor {
			plain := row("▌ "+lo.ShortName, lo.Name, active, last)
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

func (s *Screen) game() (screens.ManagedGame, bool) {
	for _, g := range s.snap.Managed {
		if g.ID == s.instID {
			return g, true
		}
	}
	return screens.ManagedGame{}, false
}

func (s *Screen) list() []screens.LoadoutSummary {
	g, ok := s.game()
	if !ok {
		return nil
	}
	return g.LoadoutList
}

func (s *Screen) selected() (screens.LoadoutSummary, bool) {
	list := s.list()
	if s.cursor < 0 || s.cursor >= len(list) {
		return screens.LoadoutSummary{}, false
	}
	return list[s.cursor], true
}

func (s *Screen) pageSize() int {
	if s.vis <= 1 {
		return 1
	}
	return s.vis
}

func (s *Screen) move(delta int) {
	if len(s.list()) == 0 {
		return
	}
	s.selectRow(s.cursor + delta)
}

func (s *Screen) selectRow(i int) {
	n := len(s.list())
	if n == 0 {
		s.cursor, s.off = 0, 0
		return
	}
	if i < 0 {
		i = 0
	}
	if i > n-1 {
		i = n - 1
	}
	s.cursor = i
	s.clamp()
}

func (s *Screen) clamp() {
	if s.vis < 1 {
		s.vis = 1
	}
	// Re-clamp after a snapshot shrink (P2-13).
	if n := len(s.list()); n == 0 {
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
	if max := len(s.list()) - s.vis; s.off > max {
		s.off = max
	}
	if s.off < 0 {
		s.off = 0
	}
}

// activeLoadoutID returns the installation's active loadout id (0 when none),
// the health-check context for F5.
func (s *Screen) activeLoadoutID() int64 {
	if g, ok := s.game(); ok {
		for _, lo := range g.LoadoutList {
			if lo.Active {
				return lo.ID
			}
		}
	}
	return 0
}
