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

	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/screens"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/shell"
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
}

// New builds the Library screen over the shared snapshot.
func New(snap *screens.Snapshot) *Screen { return &Screen{snap: snap} }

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
		{Key: "/", Action: "filter"},
		{Key: "i", Action: "installed"},
		{Key: "esc", Action: "back"},
	}
}

// Body implements shell.Screen.
func (s *Screen) Body(width, height int) string {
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
		if it.UpdateAvailable {
			name = "↑ " + name
		}
		row := fmt.Sprintf("    %-38.38s %-10.10s %8s %-12.12s %s",
			name, ver, sizeText(it.Size), it.Source, inst)
		if i == s.cursor {
			row = lipgloss.NewStyle().Reverse(true).Render(row)
		}
		lines = append(lines, row)
	}
	lines = append(lines, "", "  enter install · u update · a add · delete delete · / filter · i installed · esc back")
	return shell.PadFrame(lines, width, height)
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
