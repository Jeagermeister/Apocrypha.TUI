// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

// Package home is the Home screen: managed games and a way into Games.
package home

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/screens"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/shell"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/theme"
)

// Screen renders the Home surface.
type Screen struct {
	snap  *screens.Snapshot
	theme *theme.Theme
}

// New builds the Home screen over the shared snapshot.
func New(snap *screens.Snapshot) *Screen { return &Screen{snap: snap} }

// SetTheme opts Home into the design system (2.8.3). Shell calls this for the
// root and every pushed screen; nil keeps the legacy plain renderer for direct
// unit tests.
func (s *Screen) SetTheme(th *theme.Theme) { s.theme = th }

// Update handles Home's keys (g: browse games). Globals (F1, ctrl+P, q, esc)
// are the shell's.
func (s *Screen) Update(msg tea.Msg) (shell.Screen, tea.Cmd) {
	key, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return s, nil
	}
	switch key.String() {
	case "g":
		return s, func() tea.Msg { return shell.NavigateMsg{ID: "games"} }
	case "l":
		return s, func() tea.Msg { return shell.NavigateMsg{ID: "library"} }
	case "d":
		return s, func() tea.Msg { return shell.NavigateMsg{ID: "downloads"} }
	}
	return s, nil
}

// Title implements shell.Screen.
func (s *Screen) Title() string { return "Home" }

// Summary implements shell.Screen.
func (s *Screen) Summary() string { return fmt.Sprintf("%d games managed", len(s.snap.Managed)) }

// Hints implements shell.Screen.
func (s *Screen) Hints() []shell.Hint {
	return []shell.Hint{{Key: "g", Action: "games"}, {Key: "l", Action: "library"}, {Key: "d", Action: "downloads"}, {Key: "?", Action: "help"}}
}

// Body implements shell.Screen.
func (s *Screen) Body(width, height int) string {
	if s.theme == nil {
		return s.legacyBody(width, height)
	}
	return s.dashboard(width, height)
}

// legacyBody is the pre-2.8 renderer retained for direct screen tests and any
// caller that has not resolved a theme yet. Production always supplies one.
func (s *Screen) legacyBody(width, height int) string {
	lines := []string{"", "  HOME", ""}
	if len(s.snap.Managed) == 0 {
		lines = append(lines,
			"  No games managed yet.",
			"",
			"  Manage one from the CLI:",
			"    apocrypha game manage <appid>",
			"",
			"  Then press g to browse detected games.",
		)
	} else {
		lines = append(lines, "  MANAGED GAMES", "")
		lines = append(lines, fmt.Sprintf("    %-30.30s %8s   %s", "NAME", "LOADOUTS", "ACTIVE"))
		for _, g := range s.snap.Managed {
			active := g.Active
			if active == "" {
				active = "—"
			}
			lines = append(lines, fmt.Sprintf("    %-30.30s %8d   %s", g.Name, g.Loadouts, active))
		}
		lines = append(lines, "", "  press g to browse all detected games · l for the library")
	}
	return shell.PadFrame(lines, width, height)
}

// dashboard is the Direction B Home template: a CAPS section header, two
// bordered summary cards, and a "jump back in" list. It never wraps; every row
// is clipped/padded by shell.PadFrame.
func (s *Screen) dashboard(width, height int) string {
	th := s.theme
	lines := []string{
		"",
		"  " + th.Section("Operations", maxInt(1, width-2)),
		"",
	}

	managed, library := s.managedCard(), s.libraryCard()
	if width >= 50 {
		cardW := (width - 2) / 2 // 2-cell gutter
		left := th.PanelBox("Managed games", managed, cardW)
		right := th.PanelBox("Library", library, cardW)
		lines = append(lines, sideBySide(left, right, 2)...)
	} else {
		lines = append(lines, strings.Split(th.PanelBox("Managed games", managed, width), "\n")...)
		lines = append(lines, "")
		lines = append(lines, strings.Split(th.PanelBox("Library", library, width), "\n")...)
	}

	lines = append(lines, "", "  "+th.HeadingText("Jump back in"))
	if len(s.snap.Managed) == 0 {
		lines = append(lines, "    "+th.MetaText("No games managed yet."))
		lines = append(lines, "", "    "+th.HintText("press g to browse detected games"))
	} else {
		for _, g := range s.snap.Managed {
			active := g.Active
			if active == "" {
				active = "no active loadout"
			}
			lines = append(lines, "    "+th.BodyText(g.Name)+"  "+th.MetaText(active))
		}
		lines = append(lines, "", "  "+th.HintText("press g to browse all detected games · l for the library"))
	}
	return shell.PadFrame(lines, width, height)
}

func (s *Screen) managedCard() []string {
	out := []string{plural(len(s.snap.Managed), "game"), ""}
	if len(s.snap.Managed) == 0 {
		out = append(out, "No games managed yet.")
	} else {
		for _, g := range s.snap.Managed {
			active := g.Active
			if active == "" {
				active = "—"
			}
			out = append(out, fmt.Sprintf("%s · %s · %s", g.Name, plural(g.Loadouts, "loadout"), active))
		}
	}
	return padCard(out, 4)
}

func (s *Screen) libraryCard() []string {
	installed, updates := 0, 0
	for _, it := range s.snap.Library {
		if it.InstalledIn > 0 {
			installed++
		}
		if it.UpdateAvailable {
			updates++
		}
	}
	active := 0
	for _, d := range s.snap.Downloads {
		switch d.Status {
		case "downloading", "queued", "paused", "resolving":
			active++
		}
	}
	return padCard([]string{
		plural(len(s.snap.Library), "item"),
		fmt.Sprintf("%d installed", installed),
		fmt.Sprintf("%d updates", updates),
		plural(active, "active download"),
	}, 4)
}

func padCard(in []string, n int) []string {
	for len(in) < n {
		in = append(in, "")
	}
	return in
}

func plural(n int, noun string) string {
	if n == 1 {
		return fmt.Sprintf("1 %s", noun)
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

// sideBySide joins two equal-height framed columns with a gutter, padding the
// left column to its display width so the result stays cell-aligned.
func sideBySide(left, right string, gap int) []string {
	l, r := strings.Split(left, "\n"), strings.Split(right, "\n")
	n := len(l)
	if len(r) > n {
		n = len(r)
	}
	lw := 0
	for _, line := range l {
		if w := lipgloss.Width(line); w > lw {
			lw = w
		}
	}
	out := make([]string, n)
	for i := 0; i < n; i++ {
		var a, b string
		if i < len(l) {
			a = l[i]
		}
		if i < len(r) {
			b = r[i]
		}
		out[i] = a + strings.Repeat(" ", maxInt(0, lw-lipgloss.Width(a)+gap)) + b
	}
	return out
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
