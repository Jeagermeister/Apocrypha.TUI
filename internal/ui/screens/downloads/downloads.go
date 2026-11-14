// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

// Package downloads is the Downloads screen (wireframe 09): live rows with a
// 12-cell progress bar, size, rate and state, plus per-row pause/resume/cancel
// and a per-game filter.
package downloads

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

// Screen renders the transfer table.
type Screen struct {
	snap   *screens.Snapshot
	cursor int
	off    int
	vis    int
	game   string // "" = all
	theme  *theme.Theme
}

// New builds the screen over the shared snapshot.
func New(snap *screens.Snapshot) *Screen { return &Screen{snap: snap} }

// SetTheme opts Downloads into the design system.
func (s *Screen) SetTheme(th *theme.Theme) { s.theme = th }

// Update handles selection and row controls. Global chrome keys stay with the
// shell.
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
		if key.String() == "g" {
			s.cycleGame()
		} else {
			s.selectRow(0)
		}
	case "end", "G":
		s.selectRow(len(s.list()) - 1)
	case "space":
		if d, ok := s.selected(); ok {
			act := screens.DownloadPause
			if d.Status == "paused" {
				act = screens.DownloadResume
			} else if d.Status != "running" && d.Status != "queued" {
				return s, nil
			}
			return s, func() tea.Msg { return screens.DownloadActionMsg{ID: d.ID, Action: act} }
		}
	case "x":
		if d, ok := s.selected(); ok {
			return s, func() tea.Msg {
				return screens.DownloadActionMsg{ID: d.ID, Action: screens.DownloadCancel}
			}
		}
	}
	return s, nil
}

// Title implements shell.Screen.
func (s *Screen) Title() string { return "Downloads" }

// Summary implements shell.Screen.
func (s *Screen) Summary() string {
	active, paused := 0, 0
	for _, d := range s.snap.Downloads {
		switch d.Status {
		case "running", "queued":
			active++
		case "paused":
			paused++
		}
	}
	return fmt.Sprintf("%d active · %d paused · %d total", active, paused, len(s.snap.Downloads))
}

// Hints implements shell.Screen.
func (s *Screen) Hints() []shell.Hint {
	return []shell.Hint{
		{Key: "space", Action: "pause/resume"},
		{Key: "x", Action: "cancel"},
		{Key: "g", Action: "game"},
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
	s.vis = height - 6
	if s.vis < 1 {
		s.vis = 1
	}
	s.clamp()

	lines := []string{"", "  DOWNLOADS", ""}
	if s.game != "" {
		lines = append(lines, "  game: "+s.game+"   (g cycles)")
	} else if len(s.snap.Downloads) == 0 {
		lines = append(lines, "  (nothing here yet)")
	}
	list := s.list()
	// Same contract as the themed body: a failed row explains itself.
	detail := ""
	if d, ok := s.selected(); ok && d.Error != "" {
		detail = "  ✗ " + d.Error
		s.vis -= 2
		if s.vis < 1 {
			s.vis = 1
		}
		s.clamp()
	}
	if len(s.snap.Downloads) > 0 && len(list) == 0 {
		lines = append(lines, "  (no downloads for this game)")
	}
	if len(list) > 0 {
		lines = append(lines, fmt.Sprintf("    %-34.34s %8s  %-12s %5s  %9s  %s",
			"NAME", "SIZE", "PROGRESS", "", "RATE", "STATE"))
		end := s.off + s.vis
		if end > len(list) {
			end = len(list)
		}
		for i := s.off; i < end; i++ {
			d := list[i]
			bar := progressBar(d.Progress, 12)
			rate := "—"
			if d.Status == "running" {
				rate = rateText(d.Rate)
			}
			state := stateText(d)
			row := fmt.Sprintf("    %-34.34s %8s  %s %3.0f%%  %9s  %s",
				d.Name, sizeText(d.FileSize), bar, d.Progress*100, rate, state)
			if i == s.cursor {
				row = lipgloss.NewStyle().Reverse(true).Render(row)
			}
			lines = append(lines, row)
		}
	}
	if detail != "" {
		lines = append(lines, "", detail)
	}
	lines = append(lines, "", "  space pause/resume · x cancel · g game · esc back")
	return shell.PadFrame(lines, width, height)
}

// themedBody is the Direction B transfer table: CAPS labels, a semantic
// progress bar, and colored rate/state cells.
func (s *Screen) themedBody(width, height int) string {
	th := s.theme
	lines := []string{"", "  " + th.Section("Downloads", maxInt(1, width-2)), ""}
	filter := "  " + th.HintText("/ all games") + "   " + th.HintText("g cycles")
	if s.game != "" {
		filter = "  " + th.MetaText("game: "+s.game) + "   " + th.HintText("g cycles · esc back")
	}
	lines = append(lines, filter, "")

	footer := []string{"", "  " + th.HintText("space pause/resume · x cancel · g game · esc back")}
	list := s.list()
	if len(s.snap.Downloads) == 0 {
		lines = append(lines,
			"  "+th.BodyText("(nothing here yet)"),
			"",
			"  "+th.HintText("downloads queued from nxm:// links appear here"),
		)
		return shell.PadFrame(append(lines, footer...), width, height)
	}
	if len(list) == 0 {
		lines = append(lines, "  "+th.MetaText("(no downloads for this game)"))
		return shell.PadFrame(append(lines, footer...), width, height)
	}

	s.vis = height - len(lines) - len(footer) - 2
	if s.vis < 1 {
		s.vis = 1
	}
	s.clamp()

	// The failure reason of the selected row gets its own line: the row's
	// state cell only has room for "✗ failed", and a silently dropped error
	// is how a failed transfer goes unexplained.
	detail := ""
	if d, ok := s.selected(); ok && d.Error != "" {
		detail = "  " + th.ErrStyle.Render(padCell("✗ "+d.Error, maxInt(10, width-2), false))
		s.vis -= 2 // the detail line plus its blank separator
		if s.vis < 1 {
			s.vis = 1
		}
		s.clamp()
	}

	contentW := maxInt(10, width-2)
	sizeW, rateW, stateW := 8, 9, 11
	nameW := contentW - (sizeW + 12 + 1 + 4 + rateW + stateW + 8)
	if nameW < 12 {
		nameW = 12
	}
	row := func(name, size, bar, pct, rate, state string) string {
		return "  " + padCell(name, nameW, false) + "  " +
			padCell(size, sizeW, true) + "  " +
			padCell(bar, 12, false) + " " +
			padCell(pct, 4, true) + "  " +
			padCell(rate, rateW, true) + "  " +
			padCell(state, stateW, false)
	}
	lines = append(lines, row(
		th.LabelText("Name"), th.LabelText("Size"), th.LabelText("Progress"),
		th.LabelText("%"), th.LabelText("Rate"), th.LabelText("State"),
	), "  "+th.Divider(contentW))

	end := s.off + s.vis
	if end > len(list) {
		end = len(list)
	}
	for i := s.off; i < end; i++ {
		d := list[i]
		rate := "—"
		if d.Status == "running" {
			rate = rateText(d.Rate)
		}
		state := stateText(d)
		stateCell := th.AccentStyle.Render(state)
		switch d.Status {
		case "completed":
			stateCell = th.OKStyle.Render(state)
		case "failed":
			stateCell = th.ErrStyle.Render(state)
		case "cancelled":
			stateCell = th.FaintStyle.Render(state)
		case "paused", "queued":
			stateCell = th.WarnStyle.Render(state)
		}
		bar := themedProgressBar(th, d.Progress, 12)
		line := row(
			th.BodyText(d.Name), th.MetaText(sizeText(d.FileSize)), bar,
			th.CodeText(fmt.Sprintf("%3.0f%%", d.Progress*100)),
			th.MetaText(rate), stateCell,
		)
		if i == s.cursor {
			plain := row("▌ "+d.Name, sizeText(d.FileSize), progressBar(d.Progress, 12),
				fmt.Sprintf("%3.0f%%", d.Progress*100), rate, state)
			line = th.SelectedStyle.Render(padCell(plain, width, false))
		}
		lines = append(lines, line)
	}
	if detail != "" {
		lines = append(lines, "", detail)
	}
	lines = append(lines, footer...)
	return shell.PadFrame(lines, width, height)
}

func themedProgressBar(th *theme.Theme, p float64, width int) string {
	if p < 0 {
		p = 0
	}
	if p > 1 {
		p = 1
	}
	n := int(p*float64(width) + 0.5)
	if n > width {
		n = width
	}
	if n < 0 {
		n = 0
	}
	return th.AccentStyle.Render(strings.Repeat("█", n)) +
		th.FaintStyle.Render(strings.Repeat("░", width-n))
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

func stateText(d screens.DownloadSummary) string {
	switch d.Status {
	case "completed":
		return "✓ done"
	case "failed":
		return "✗ failed"
	case "cancelled":
		return "cancelled"
	case "paused":
		return "paused"
	case "queued":
		return "queued"
	default:
		return "downloading"
	}
}

func progressBar(p float64, width int) string {
	if p < 0 {
		p = 0
	}
	if p > 1 {
		p = 1
	}
	n := int(p*float64(width) + 0.5)
	if n > width {
		n = width
	}
	if n < 0 {
		n = 0
	}
	return strings.Repeat("█", n) + strings.Repeat("░", width-n)
}

func sizeText(n int64) string {
	if n <= 0 {
		return "—"
	}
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

func rateText(rate float64) string {
	if rate <= 0 {
		return "—"
	}
	return sizeText(int64(rate)) + "/s"
}

// list applies the per-game filter.
func (s *Screen) list() []screens.DownloadSummary {
	if s.game == "" {
		return s.snap.Downloads
	}
	out := make([]screens.DownloadSummary, 0, len(s.snap.Downloads))
	for _, d := range s.snap.Downloads {
		if d.Game == s.game {
			out = append(out, d)
		}
	}
	return out
}

func (s *Screen) games() []string {
	set := map[string]bool{}
	for _, d := range s.snap.Downloads {
		if d.Game != "" {
			set[d.Game] = true
		}
	}
	var out []string
	for g := range set {
		out = append(out, g)
	}
	sortStrings(out)
	return out
}

func (s *Screen) cycleGame() {
	games := append([]string{""}, s.games()...)
	idx := 0
	for i, g := range games {
		if g == s.game {
			idx = i
			break
		}
	}
	s.game = games[(idx+1)%len(games)]
	s.cursor, s.off = 0, 0
}

func (s *Screen) selected() (screens.DownloadSummary, bool) {
	list := s.list()
	if s.cursor < 0 || s.cursor >= len(list) {
		return screens.DownloadSummary{}, false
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

func sortStrings(v []string) {
	for i := 1; i < len(v); i++ {
		for j := i; j > 0 && v[j] < v[j-1]; j-- {
			v[j], v[j-1] = v[j-1], v[j]
		}
	}
}
