// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

// Package mods is the Mods-in-loadout screen: the items of one loadout with
// their effective enablement. Space toggles, `a` applies the loadout.
package mods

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

// Screen renders one loadout's items.
type Screen struct {
	snap      *screens.Snapshot
	loadoutID int64
	cursor    int
	off       int
	vis       int
	theme     *theme.Theme
}

// New builds the Mods screen for a loadout.
func New(snap *screens.Snapshot, loadoutID int64) *Screen {
	return &Screen{snap: snap, loadoutID: loadoutID}
}

// SetTheme opts Mods into the design system.
func (s *Screen) SetTheme(th *theme.Theme) { s.theme = th }

// Update handles selection, toggle (space), and apply (a).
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
		s.selectRow(len(s.items()) - 1)
	case " ", "space":
		if it, ok := s.selected(); ok {
			return s, func() tea.Msg {
				return screens.ToggleItemMsg{
					LoadoutID: s.loadoutID, ItemID: it.ID, Name: it.Name, Enabled: !it.Enabled,
				}
			}
		}
	case "a", "f9":
		return s, func() tea.Msg { return screens.ApplyLoadoutMsg{LoadoutID: s.loadoutID} }
	case "d":
		return s, func() tea.Msg { return screens.DiffLoadoutMsg{LoadoutID: s.loadoutID} }
	case "f4":
		return s, func() tea.Msg { return screens.OpenRevisionsMsg{LoadoutID: s.loadoutID} }
	case "f5":
		if lo, ok := s.loadout(); ok {
			return s, func() tea.Msg {
				return screens.OpenDiagnosticsMsg{InstallationID: lo.InstallationID, LoadoutID: s.loadoutID}
			}
		}
	case "l", "f10":
		if lo, ok := s.loadout(); ok {
			return s, func() tea.Msg {
				return screens.LaunchGameMsg{InstallationID: lo.InstallationID, LoadoutID: s.loadoutID}
			}
		}
	}
	return s, nil
}

// Title implements shell.Screen.
func (s *Screen) Title() string {
	if lo, ok := s.loadout(); ok {
		return lo.Name
	}
	return "Mods"
}

// Summary implements shell.Screen.
func (s *Screen) Summary() string {
	lo, ok := s.loadout()
	if !ok {
		return ""
	}
	enabled := 0
	for _, it := range lo.Items {
		if it.Enabled {
			enabled++
		}
	}
	return fmt.Sprintf("%d items · %d enabled · %d pending", len(lo.Items), enabled, lo.Pending)
}

// Hints implements shell.Screen.
func (s *Screen) Hints() []shell.Hint {
	return []shell.Hint{
		{Key: "space", Action: "toggle"},
		{Key: "a", Action: "apply"},
		{Key: "d", Action: "diff"},
		{Key: "f4", Action: "revisions"},
		{Key: "f5", Action: "diagnostics"},
		{Key: "l", Action: "launch"},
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
	lines := []string{"", "  " + strings.ToUpper(s.Title()), ""}
	lo, ok := s.loadout()
	if !ok {
		lines = append(lines, "  Loadout not found.")
		return shell.PadFrame(lines, width, height)
	}
	items := lo.Items
	if len(items) == 0 {
		lines = append(lines,
			"  No items in this loadout.",
			"",
			"  Install mods with the CLI for now:",
			"    apocrypha loadout add-file <loadout> <target-path> <file>",
		)
		return shell.PadFrame(lines, width, height)
	}

	s.vis = height - 7 // title, blank, header + blank, status, footer
	if s.vis < 1 {
		s.vis = 1
	}
	s.clamp()

	lines = append(lines, fmt.Sprintf("    %-22.22s %-34.34s %s", "GROUP", "ITEM", "ON"))
	end := s.off + s.vis
	if end > len(items) {
		end = len(items)
	}
	for i := s.off; i < end; i++ {
		it := items[i]
		on := " "
		if it.Enabled {
			on = "✓"
		}
		line := fmt.Sprintf("    %-22.22s %-34.34s %s", it.Group, it.Name, on)
		if i == s.cursor {
			line = lipgloss.NewStyle().Reverse(true).Render(line)
		}
		lines = append(lines, line)
	}
	status := "  not applied"
	if lo.Active {
		status = fmt.Sprintf("  applied rev %d", lo.AppliedRev)
	}
	switch {
	case !lo.PendingKnown:
		// Never render "clean" when the diff failed — the footer is the
		// user's sync-safety signal (P2-15).
		status += "  ·  ? pending unknown"
	case lo.Pending > 0:
		status += fmt.Sprintf("  ·  ⚠ %d pending change(s)", lo.Pending)
	default:
		status += "  ·  ✓ no pending changes"
	}
	lines = append(lines, "", status, "  space toggle · a apply · d diff · f4 rev · f5 diag · l launch · esc back")
	return shell.PadFrame(lines, width, height)
}

// themedBody is the Direction B loadout-items table with semantic enablement
// and a sync-safety footer.
func (s *Screen) themedBody(width, height int) string {
	th := s.theme
	lo, ok := s.loadout()
	if !ok {
		return shell.PadFrame([]string{"", "  " + th.HeadingText("Mods"), "", "  " + th.MetaText("Loadout not found.")}, width, height)
	}
	lines := []string{
		"",
		"  " + th.Section(s.Title(), maxInt(1, width-2)),
		"  " + th.MetaText(fmt.Sprintf("%d items · %d enabled · %d pending", len(lo.Items), enabledCount(lo), lo.Pending)),
		"",
	}
	items := lo.Items
	if len(items) == 0 {
		lines = append(lines,
			"  "+th.BodyText("No items in this loadout."),
			"",
			"  "+th.MetaText("Install mods with the CLI for now:"),
			"    "+th.CodeText("apocrypha loadout add-file <loadout> <target-path> <file>"),
		)
		return shell.PadFrame(lines, width, height)
	}

	s.vis = height - len(lines) - 3 // header + status + footer
	if s.vis < 1 {
		s.vis = 1
	}
	s.clamp()

	contentW := maxInt(10, width-2)
	groupW, onW := 22, 8
	nameW := contentW - (groupW + onW + 4)
	if nameW < 12 {
		nameW = 12
	}
	row := func(group, name, on string) string {
		return "  " + padCell(group, groupW, false) + "  " +
			padCell(name, nameW, false) + "  " +
			padCell(on, onW, false)
	}
	lines = append(lines, row(
		th.LabelText("Group"), th.LabelText("Item"), th.LabelText("On"),
	), "  "+th.Divider(contentW))

	end := s.off + s.vis
	if end > len(items) {
		end = len(items)
	}
	for i := s.off; i < end; i++ {
		it := items[i]
		on, onCell := "OFF", th.FaintStyle.Render("OFF")
		if it.Enabled {
			on, onCell = "✓ ON", th.OKStyle.Render("✓ ON")
		}
		line := row(th.MetaText(it.Group), th.BodyText(it.Name), onCell)
		if i == s.cursor {
			plain := row("▌ "+it.Group, it.Name, on)
			line = th.SelectedStyle.Render(padCell(plain, width, false))
		}
		lines = append(lines, line)
	}

	status := "  " + th.MetaText("not applied")
	if lo.Active {
		status = "  " + th.OKStyle.Render(fmt.Sprintf("applied rev %d", lo.AppliedRev))
	}
	switch {
	case !lo.PendingKnown:
		status += "  ·  " + th.WarnStyle.Render("? pending unknown")
	case lo.Pending > 0:
		status += "  ·  " + th.WarnStyle.Render(fmt.Sprintf("⚠ %d pending change(s)", lo.Pending))
	default:
		status += "  ·  " + th.OKStyle.Render("✓ no pending changes")
	}
	lines = append(lines, "", status,
		"  "+th.HintText("space toggle · a apply · d diff · f4 rev · f5 diag · l launch · esc back"))
	return shell.PadFrame(lines, width, height)
}

func enabledCount(lo screens.LoadoutSummary) int {
	n := 0
	for _, it := range lo.Items {
		if it.Enabled {
			n++
		}
	}
	return n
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

func (s *Screen) loadout() (screens.LoadoutSummary, bool) {
	for _, g := range s.snap.Managed {
		for _, lo := range g.LoadoutList {
			if lo.ID == s.loadoutID {
				return lo, true
			}
		}
	}
	return screens.LoadoutSummary{}, false
}

func (s *Screen) items() []screens.ItemSummary {
	lo, ok := s.loadout()
	if !ok {
		return nil
	}
	return lo.Items
}

func (s *Screen) selected() (screens.ItemSummary, bool) {
	items := s.items()
	if s.cursor < 0 || s.cursor >= len(items) {
		return screens.ItemSummary{}, false
	}
	return items[s.cursor], true
}

func (s *Screen) pageSize() int {
	if s.vis <= 1 {
		return 1
	}
	return s.vis
}

func (s *Screen) move(delta int) {
	if len(s.items()) == 0 {
		return
	}
	s.selectRow(s.cursor + delta)
}

func (s *Screen) selectRow(i int) {
	n := len(s.items())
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
	if n := len(s.items()); n == 0 {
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
	if max := len(s.items()) - s.vis; s.off > max {
		s.off = max
	}
	if s.off < 0 {
		s.off = 0
	}
}
