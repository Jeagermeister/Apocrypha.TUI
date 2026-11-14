// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

// Package library is the Library screen (wireframe 06): the cross-game list
// of content-library items with search, installed filtering, add-from-path,
// install into the current loadout, and warning-gated delete.
package library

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

// Screen renders the Library table.
type Screen struct {
	snap *screens.Snapshot

	cursor        int
	off           int
	vis           int
	filter        string
	typing        bool
	installedOnly bool

	// marked holds the rows the user picked with space for a bulk update
	// (3.7). Keyed by item id so a filter change keeps the selection.
	marked map[int64]bool

	theme *theme.Theme
}

// New builds the Library screen over the shared snapshot.
func New(snap *screens.Snapshot) *Screen { return &Screen{snap: snap} }

// SetTheme opts Library into the design system. nil keeps the legacy renderer
// for direct unit tests.
func (s *Screen) SetTheme(th *theme.Theme) { s.theme = th }

// Update handles search and row actions. Global chrome keys stay with the
// shell; esc backs out when not typing.
func (s *Screen) Update(msg tea.Msg) (shell.Screen, tea.Cmd) {
	key, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return s, nil
	}
	if s.typing {
		switch key.String() {
		case "esc":
			s.filter, s.typing = "", false
			s.clamp()
		case "enter":
			s.typing = false
		case "backspace":
			if s.filter != "" {
				r := []rune(s.filter)
				s.filter = string(r[:len(r)-1])
				s.clamp()
			}
		default:
			if key.Text != "" {
				s.filter += key.Text
				s.clamp()
			}
		}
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
	case "/":
		s.typing = true
	case "i":
		s.installedOnly = !s.installedOnly
		s.clamp()
	case " ", "space":
		s.toggleMark()
	case "U":
		return s, s.batchUpdateCmd()
	case "h":
		if it, ok := s.selected(); ok {
			if it.Source != "nexus" {
				return s, func() tea.Msg { return screens.WarnMsg{Text: it.Name + " has no Nexus update badge"} }
			}
			return s, func() tea.Msg {
				return screens.ToggleLibraryUpdateHiddenMsg{
					ItemID: it.ID, Name: it.Name, Hidden: !it.UpdateHidden,
				}
			}
		}
	case "a":
		return s, func() tea.Msg { return screens.AddLibraryItemMsg{} }
	case "u":
		if it, ok := s.selected(); ok {
			if !it.UpdateAvailable {
				return s, func() tea.Msg { return screens.WarnMsg{Text: it.Name + " has no available update"} }
			}
			return s, func() tea.Msg {
				return screens.UpdateLibraryItemMsg{ItemID: it.ID, Name: it.Name}
			}
		}
	case "enter", "l":
		if it, ok := s.selected(); ok {
			return s, func() tea.Msg {
				return screens.InstallLibraryItemMsg{ItemID: it.ID, Name: it.Name}
			}
		}
	case "delete", "D":
		if it, ok := s.selected(); ok {
			return s, func() tea.Msg {
				return screens.DeleteLibraryItemMsg{
					ItemID: it.ID, Name: it.Name, InstalledIn: it.InstalledIn,
					Usages: append([]string(nil), it.Usages...),
				}
			}
		}
	}
	return s, nil
}

// Title implements shell.Screen.
func (s *Screen) Title() string { return "Library" }

// Summary implements shell.Screen.
func (s *Screen) Summary() string {
	installed := 0
	for _, it := range s.snap.Library {
		if it.InstalledIn > 0 {
			installed++
		}
	}
	return fmt.Sprintf("%d items · %d installed", len(s.snap.Library), installed)
}

// Hints implements shell.Screen.
func (s *Screen) Hints() []shell.Hint {
	return []shell.Hint{
		{Key: "enter", Action: "install"},
		{Key: "a", Action: "add"},
		{Key: "delete", Action: "delete"},
		{Key: "u", Action: "update"},
		{Key: "U", Action: "update all"},
		{Key: "space", Action: "mark"},
		{Key: "h", Action: "hide update"},
		{Key: "/", Action: "filter"},
		{Key: "i", Action: "installed"},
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

// legacyBody is the pre-2.8 table renderer retained for direct unit tests.
func (s *Screen) legacyBody(width, height int) string {
	s.vis = height - 7 // title, blank, filter line, header, blank, footer
	if s.vis < 1 {
		s.vis = 1
	}
	s.clamp()

	lines := []string{"", "  LIBRARY", ""}
	line := "  "
	if s.typing {
		line += "filter: " + s.filter + "█   (enter done · esc clear)"
	} else if s.filter != "" {
		line += "filter: " + s.filter + "   (/ edit · press / then esc to clear)"
	} else {
		line += "/ filter"
	}
	if s.installedOnly {
		line += "   · installed only"
	}
	if n := s.markCount(); n > 0 {
		line += fmt.Sprintf("   · %d marked", n)
	}
	lines = append(lines, line, "")

	list := s.list()
	if len(s.snap.Library) == 0 {
		lines = append(lines,
			"  No library items yet.",
			"",
			"  Press a and paste a path to an archive (zip/7z/rar/tar) or loose file.",
			"",
			"  a add · esc back",
		)
		return shell.PadFrame(lines, width, height)
	}
	if len(list) == 0 {
		lines = append(lines, "  (nothing matches the filter)")
		return shell.PadFrame(lines, width, height)
	}

	lines = append(lines, fmt.Sprintf("    %-38.38s %-10s %8s %-12s %s",
		"NAME", "VERSION", "SIZE", "SOURCE", "INSTALLED"))
	end := s.off + s.vis
	if end > len(list) {
		end = len(list)
	}
	for i := s.off; i < end; i++ {
		it := list[i]
		ver := it.Version
		if ver == "" {
			ver = "—"
		}
		inst := "—"
		if it.InstalledIn > 0 {
			inst = fmt.Sprintf("%d loadout(s)", it.InstalledIn)
		}
		name := it.Name
		if s.marked[it.ID] {
			name = "✓ " + name
		}
		if it.UpdateVisible() {
			name = "↑ " + name
		}
		row := fmt.Sprintf("    %-38.38s %-10.10s %8s %-12.12s %s",
			name, ver, sizeText(it.Size), it.Source, inst)
		if i == s.cursor {
			row = lipgloss.NewStyle().Reverse(true).Render(row)
		}
		lines = append(lines, row)
	}
	lines = append(lines, "", "  enter install · u update · U update all · space mark · h hide update · a add · delete delete · / filter · i installed · esc back")
	return shell.PadFrame(lines, width, height)
}

// themedBody is the Direction B Library template: a CAPS section, a filter
// strip, a table with an accent selection row, and (at wide widths) a selected
// item detail pane. It is list-only below 104 content columns.
func (s *Screen) themedBody(width, height int) string {
	th := s.theme
	wide := width >= 104
	detailW, listW := 0, width
	if wide {
		detailW = width / 3
		if detailW < 32 {
			detailW = 32
		}
		if detailW > 44 {
			detailW = 44
		}
		listW = width - detailW - 2
	}

	top := []string{"", "  " + th.Section("Library", maxInt(1, width-2)), ""}
	filter := "/ filter"
	switch {
	case s.typing:
		filter = "/ " + s.filter + "█" + "   enter done · esc clear"
	case s.filter != "":
		filter = "/ " + s.filter + "   / edit"
	}
	if s.installedOnly {
		filter += "   · " + th.LabelText("installed only")
	}
	if n := s.markCount(); n > 0 {
		filter += fmt.Sprintf("   · %s", th.LabelText(fmt.Sprintf("%d marked", n)))
	}
	top = append(top, "  "+th.HintText(filter), "")

	footer := []string{"", "  " + th.HintText("enter install · u update · U update all · space mark · h hide update · a add · delete delete · / filter · i installed · esc back")}
	if len(s.snap.Library) == 0 {
		top = append(top,
			"  "+th.BodyText("No library items yet."),
			"",
			"  "+th.MetaText("Press a and paste a path to an archive (zip/7z/rar/tar) or loose file."),
			"",
			"  "+th.HintText("a add · esc back"),
		)
		return shell.PadFrame(append(top, footer...), width, height)
	}

	list := s.list()
	if len(list) == 0 {
		top = append(top, "  "+th.MetaText("(nothing matches the filter)"))
		return shell.PadFrame(append(top, footer...), width, height)
	}

	// Reserve the table header + divider and the footer, then let the existing
	// scroll window clamp the cursor.
	s.vis = height - len(top) - len(footer) - 2
	if s.vis < 1 {
		s.vis = 1
	}
	s.clamp()

	table := s.themedTable(list, listW)
	if wide && len(table) > 2 {
		detail := s.themedDetail(detailW, len(table))
		table = joinColumns(table, detail, listW, 2)
	}
	lines := append(top, table...)
	lines = append(lines, footer...)
	return shell.PadFrame(lines, width, height)
}

func (s *Screen) themedTable(list []screens.LibraryItemSummary, width int) []string {
	th := s.theme
	contentW := maxInt(10, width-2)
	// name + version + size + source + installed, with four 2-cell separators
	nameW := contentW - (8 + 7 + 8 + 14 + 8)
	if nameW < 10 {
		nameW = 10
	}
	row := func(name, ver, size, source, installed string) string {
		return "  " + padCell(name, nameW, false) + "  " +
			padCell(ver, 8, false) + "  " +
			padCell(size, 7, true) + "  " +
			padCell(source, 8, false) + "  " +
			padCell(installed, 14, false)
	}
	header := row(
		th.LabelText("Name"), th.LabelText("Version"), th.LabelText("Size"),
		th.LabelText("Source"), th.LabelText("Installed"),
	)
	out := []string{header, "  " + th.Divider(contentW)}
	end := s.off + s.vis
	if end > len(list) {
		end = len(list)
	}
	for i := s.off; i < end; i++ {
		it := list[i]
		ver := it.Version
		if ver == "" {
			ver = "—"
		}
		installed := "—"
		if it.InstalledIn > 0 {
			installed = fmt.Sprintf("%d loadout(s)", it.InstalledIn)
		}
		name, verCell := it.Name, th.CodeText(ver)
		if s.marked[it.ID] {
			name = "✓ " + name
		}
		if it.UpdateVisible() {
			name = "↑ " + name
		}
		nameCell := th.BodyText(name)
		if it.UpdateVisible() {
			nameCell = th.WarnStyle.Render(name)
		}
		installedCell := th.FaintStyle.Render(installed)
		if it.InstalledIn > 0 {
			installedCell = th.OKStyle.Render(installed)
		}
		sourceCell := th.MetaText(it.Source)
		if it.Source == "nexus" {
			sourceCell = th.LinkText(it.Source)
		}
		line := row(nameCell, verCell, th.MetaText(sizeText(it.Size)), sourceCell, installedCell)
		if i == s.cursor {
			// Build a plain row for the selection, then apply one background
			// span so nested child resets cannot punch holes in it.
			plain := row("▌ "+name, ver, sizeText(it.Size), it.Source, installed)
			line = th.SelectedStyle.Render(padCell(plain, width, false))
		}
		out = append(out, line)
	}
	return out
}

func (s *Screen) themedDetail(width, height int) []string {
	th := s.theme
	if width < 8 || height < 3 {
		return nil
	}
	it, ok := s.selected()
	inner := width - 4
	if inner < 4 {
		inner = 4
	}
	content := []string{}
	if !ok {
		content = append(content, th.MetaText("No item selected."))
	} else {
		content = append(content, th.BodyText(it.Name))
		ver := it.Version
		if ver == "" {
			ver = "—"
		}
		content = append(content, th.MetaText(fmt.Sprintf("%s · %s · %s", ver, sizeText(it.Size), it.Source)))
		if it.UpdateVisible() {
			content = append(content, th.WarnStyle.Render("↑ UPDATE AVAILABLE"))
		} else if it.UpdateAvailable && it.UpdateHidden {
			content = append(content, th.FaintStyle.Render("update available · hidden"))
		}
		if it.InstalledIn > 0 {
			content = append(content, th.OKStyle.Render(fmt.Sprintf("Installed in %d loadout(s)", it.InstalledIn)))
		} else {
			content = append(content, th.FaintStyle.Render("Not installed"))
		}
		for i, usage := range it.Usages {
			if i >= 2 {
				break
			}
			content = append(content, th.MetaText("· "+usage))
		}
		content = append(content, "", th.HeadingText("[ Install ]")+"  "+th.HeadingText("[ Update ]")+"  "+th.HeadingText("[ Delete ]"))
	}
	if limit := height - 2; limit >= 0 && len(content) > limit {
		content = content[:limit]
	}
	for i := range content {
		content[i] = ansi.Truncate(content[i], inner, "")
	}
	return strings.Split(th.PanelBox("Selected", content, width), "\n")
}

// joinColumns joins a left table (already listW wide) and a right panel with a
// gutter. Missing rows are padded so the total frame stays rectangular.
func joinColumns(left, right []string, leftW, gap int) []string {
	n := len(left)
	if len(right) > n {
		n = len(right)
	}
	out := make([]string, n)
	for i := 0; i < n; i++ {
		var l, r string
		if i < len(left) {
			l = left[i]
		}
		if i < len(right) {
			r = right[i]
		}
		pad := leftW - lipgloss.Width(l)
		if pad < 0 {
			pad = 0
		}
		out[i] = l + strings.Repeat(" ", pad+gap) + r
	}
	return out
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

// list applies the free-text filter and the installed-only toggle.
func (s *Screen) list() []screens.LibraryItemSummary {
	if s.filter == "" && !s.installedOnly {
		return s.snap.Library
	}
	needle := strings.ToLower(s.filter)
	out := make([]screens.LibraryItemSummary, 0, len(s.snap.Library))
	for _, it := range s.snap.Library {
		if s.installedOnly && it.InstalledIn == 0 {
			continue
		}
		if needle != "" {
			hay := strings.ToLower(it.Name + " " + it.Version + " " + it.Source)
			if !strings.Contains(hay, needle) {
				continue
			}
		}
		out = append(out, it)
	}
	return out
}

func (s *Screen) selected() (screens.LibraryItemSummary, bool) {
	list := s.list()
	if s.cursor < 0 || s.cursor >= len(list) {
		return screens.LibraryItemSummary{}, false
	}
	return list[s.cursor], true
}

// toggleMark flips the selected row's bulk-update mark and advances the
// cursor (the usual mark-then-continue gesture).
func (s *Screen) toggleMark() {
	it, ok := s.selected()
	if !ok {
		return
	}
	if s.marked == nil {
		s.marked = map[int64]bool{}
	}
	if s.marked[it.ID] {
		delete(s.marked, it.ID)
	} else {
		s.marked[it.ID] = true
	}
	s.move(1)
}

// markCount is the number of marked rows.
func (s *Screen) markCount() int { return len(s.marked) }

// batchUpdateCmd builds the bulk-update request: marked rows when there are
// any, otherwise every visible update in the current list.
func (s *Screen) batchUpdateCmd() tea.Cmd {
	var items []screens.LibraryUpdateTarget
	marked := s.markCount() > 0
	for _, it := range s.list() {
		if marked {
			if !s.marked[it.ID] {
				continue
			}
			items = append(items, screens.LibraryUpdateTarget{ID: it.ID, Name: it.Name})
			continue
		}
		if it.UpdateVisible() {
			items = append(items, screens.LibraryUpdateTarget{ID: it.ID, Name: it.Name})
		}
	}
	if len(items) == 0 {
		text := "no items with available updates"
		if marked {
			text = "none of the marked items has an available update"
		}
		return func() tea.Msg { return screens.WarnMsg{Text: text} }
	}
	// The replacement swaps item ids, so marks would be stale after the run.
	s.marked = nil
	return func() tea.Msg { return screens.UpdateLibraryBatchMsg{Items: items, Marked: marked} }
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
	n := len(s.list())
	if n == 0 {
		s.cursor, s.off = 0, 0
		return
	}
	if s.cursor > n-1 {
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
	if max := n - s.vis; s.off > max {
		s.off = max
	}
	if s.off < 0 {
		s.off = 0
	}
}

func sizeText(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for x := n / unit; x >= unit; x /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(n)/float64(div), "KMGTPE"[exp])
}
