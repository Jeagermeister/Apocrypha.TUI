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

	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/screens"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/shell"
)

// Screen renders the transfer table.
type Screen struct {
	snap   *screens.Snapshot
	cursor int
	off    int
	vis    int
	game   string // "" = all
}

// New builds the screen over the shared snapshot.
func New(snap *screens.Snapshot) *Screen { return &Screen{snap: snap} }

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
	lines = append(lines, "", "  space pause/resume · x cancel · g game · esc back")
	return shell.PadFrame(lines, width, height)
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
