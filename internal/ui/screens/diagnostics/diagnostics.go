// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

// Package diagnostics is the health-report screen (wireframe 11): severity-
// classified entries with counts, an `s` filter cycle, and enter → plaintext
// detail dialog. Reports come from the app's emitters; the screen is a pure
// view over one report.
package diagnostics

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/diagnosis"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/screens"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/shell"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/theme"
)

// Screen renders one diagnostics report.
type Screen struct {
	report  diagnosis.Report
	context string // "No Man's Sky · Loadout A" (breadcrumb subtitle)
	filter  diagnosis.Filter
	cursor  int
	off     int
	vis     int
	theme   *theme.Theme
}

// New builds the Diagnostics screen.
func New(report diagnosis.Report, context string) *Screen {
	return &Screen{report: report, context: context}
}

// SetTheme opts Diagnostics into the design system.
func (s *Screen) SetTheme(th *theme.Theme) { s.theme = th }

// Update handles movement, the severity filter, and the detail dialog.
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
		s.selectRow(len(s.visible()) - 1)
	case "s":
		s.filter = s.filter.Next()
		s.cursor, s.off = 0, 0
	case "enter":
		if d, ok := s.selected(); ok {
			return s, func() tea.Msg {
				return screens.OpenDiagnosticMsg{
					Title: d.Title, Severity: d.Severity.String(),
					Source: d.Source, Detail: d.Detail,
				}
			}
		}
	}
	return s, nil
}

// Title implements shell.Screen.
func (s *Screen) Title() string { return "Diagnostics" }

// Summary implements shell.Screen (counts over ALL entries, filter-independent).
func (s *Screen) Summary() string {
	errors, warnings, infos := s.report.Counts()
	return fmt.Sprintf("%d error · %d warn · %d info", errors, warnings, infos)
}

// Hints implements shell.Screen.
func (s *Screen) Hints() []shell.Hint {
	return []shell.Hint{
		{Key: "enter", Action: "details"},
		{Key: "s", Action: "severity filter"},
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
	lines := []string{"", "  DIAGNOSTICS", ""}
	entries := s.visible()
	if len(entries) == 0 {
		lines = append(lines, "  (nothing here yet)")
		return shell.PadFrame(lines, width, height)
	}
	s.vis = height - 7
	if s.vis < 1 {
		s.vis = 1
	}
	s.clamp()
	for i := s.off; i < s.off+s.vis && i < len(entries); i++ {
		d := entries[i]
		line := fmt.Sprintf("    %-8.8s %-40.40s %s", d.Severity.Label(), d.Title, d.Source)
		if i == s.cursor {
			line = lipgloss.NewStyle().Reverse(true).Render(line)
		}
		lines = append(lines, line)
	}
	lines = append(lines, "", "  enter details · s severity filter · esc back")
	return shell.PadFrame(lines, width, height)
}

// themedBody is the wireframe-11 list: severity cell (8) · title (flex) ·
// source (30), with the filter state on its own options line.
func (s *Screen) themedBody(width, height int) string {
	th := s.theme
	errors, warnings, infos := s.report.Counts()
	context := s.context
	if context == "" {
		context = "workspace"
	}
	lines := []string{
		"",
		"  " + th.Section("Diagnostics", maxInt(1, width-2)),
		"  " + th.MetaText(fmt.Sprintf("Diagnostics — %s", context)) + "  " +
			th.MetaText(fmt.Sprintf("%d error · %d warn · %d info", errors, warnings, infos)),
		"",
	}
	filter := "severity: " + s.filter.String() + "   (s cycles)"
	if s.filter != diagnosis.FilterAll {
		filter = th.AccentStyle.Render("severity: "+s.filter.String()) + "   (s cycles)"
	} else {
		filter = th.MetaText(filter)
	}
	lines = append(lines, "  "+filter, "")

	entries := s.visible()
	if len(entries) == 0 {
		lines = append(lines, "  "+th.MetaText("(nothing here yet)"))
		return shell.PadFrame(lines, width, height)
	}

	s.vis = height - len(lines) - 3 // rows + blank + footer
	if s.vis < 1 {
		s.vis = 1
	}
	s.clamp()

	contentW := maxInt(10, width-2)
	sevW, sourceW, gaps := 8, 30, 4
	titleW := contentW - (sevW + sourceW + gaps)
	if titleW < 10 {
		titleW = 10
	}
	rowLine := func(sev, title, source string) string {
		return "  " + padCell(sev, sevW) + "  " + padCell(title, titleW) + "  " + padCell(source, sourceW)
	}

	end := s.off + s.vis
	if end > len(entries) {
		end = len(entries)
	}
	for i := s.off; i < end; i++ {
		d := entries[i]
		var sevCell string
		switch d.Severity {
		case diagnosis.Error:
			sevCell = th.ErrStyle.Render(d.Severity.Label())
		case diagnosis.Warn:
			sevCell = th.WarnStyle.Render(d.Severity.Label())
		default:
			sevCell = th.FaintStyle.Render(d.Severity.Label())
		}
		line := rowLine(sevCell, th.BodyText(d.Title), th.MetaText(d.Source))
		if i == s.cursor {
			plain := rowLine(d.Severity.Label(), d.Title, d.Source)
			line = th.SelectedStyle.Render(padCell(plain, width))
		}
		lines = append(lines, line)
	}
	lines = append(lines, "", "  "+th.HintText("enter details · s severity filter · esc back"))
	return shell.PadFrame(lines, width, height)
}

func (s *Screen) visible() []diagnosis.Diagnostic { return s.report.Visible(s.filter) }

func (s *Screen) selected() (diagnosis.Diagnostic, bool) {
	entries := s.visible()
	if s.cursor < 0 || s.cursor >= len(entries) {
		return diagnosis.Diagnostic{}, false
	}
	return entries[s.cursor], true
}

func (s *Screen) pageSize() int {
	if s.vis <= 1 {
		return 1
	}
	return s.vis
}

func (s *Screen) move(delta int) {
	if len(s.visible()) == 0 {
		return
	}
	s.selectRow(s.cursor + delta)
}

func (s *Screen) selectRow(i int) {
	n := len(s.visible())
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
	if n := len(s.visible()); n == 0 {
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
	if max := len(s.visible()) - s.vis; s.off > max {
		s.off = max
	}
	if s.off < 0 {
		s.off = 0
	}
}

func padCell(s string, width int) string {
	if width <= 0 {
		return ""
	}
	s = ansi.Truncate(s, width, "")
	gap := width - lipgloss.Width(s)
	if gap <= 0 {
		return s
	}
	return s + strings.Repeat(" ", gap)
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
