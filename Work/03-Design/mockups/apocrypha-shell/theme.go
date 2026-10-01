// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors
//
// Theme: six palettes (dark, dracula, nord, tokyo night, monokai, light) ×
// three style variants (compact / standard / heavy). The two default palettes
// use ANSI-256 colors on the terminal's own background; the four named
// palettes are full-bleed truecolor — they paint every cell (see paintFrame in
// main.go: lipgloss child spans end in a full SGR reset, so the paint must be
// re-applied after every reset rather than wrapped once around the frame).
// Colour is reserved for status + emphasis per the tui-design skill.

package main

import (
	"fmt"
	"image/color"
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"
)

type styleVariant int

const (
	styleCompact styleVariant = iota
	styleStandard
	styleHeavy
)

func (v styleVariant) next() styleVariant { return (v + 1) % 3 }

func (v styleVariant) label() string {
	switch v {
	case styleCompact:
		return "compact"
	case styleHeavy:
		return "heavy"
	default:
		return "standard"
	}
}

// ---------- palettes ----------

type paletteID int

const (
	palDark paletteID = iota
	palDracula
	palNord
	palTokyoNight
	palMonokai
	palLight
	numPalettes
)

var allPalettes = []paletteID{palDark, palDracula, palNord, palTokyoNight, palMonokai, palLight}

func (p paletteID) label() string {
	switch p {
	case palDracula:
		return "dracula"
	case palNord:
		return "nord"
	case palTokyoNight:
		return "tokyo night"
	case palMonokai:
		return "monokai"
	case palLight:
		return "light"
	default:
		return "dark"
	}
}

func (p paletteID) isDark() bool { return p != palLight }

func (p paletteID) next() paletteID { return (p + 1) % numPalettes }

// paletteFromLabel matches palette labels loosely (case, spaces, hyphens).
func paletteFromLabel(s string) paletteID {
	norm := strings.ToLower(strings.NewReplacer(" ", "", "-", "", "_", "").Replace(s))
	for _, p := range allPalettes {
		canon := strings.NewReplacer(" ", "", "-", "", "_", "").Replace(p.label())
		if norm == canon {
			return p
		}
	}
	return palDark
}

// ---------- theme ----------

type theme struct {
	variant styleVariant
	pal     paletteID
	dark    bool

	// Full-bleed paint sequences ("" for terminal-default-background palettes).
	// bgSeq/fgSeq paint the app surface; statusSeq paints the status line with
	// the palette's alternate background. Applied per line in paintFrame.
	bgSeq     string
	fgSeq     string
	statusSeq string

	base     color.Color
	dim      color.Color
	faint    color.Color
	accent   color.Color
	ok       color.Color
	warn     color.Color
	errCol   color.Color
	statusBg color.Color

	appTitle    lipgloss.Style
	crumbDim    lipgloss.Style
	crumbCur    lipgloss.Style
	headerMeta  lipgloss.Style
	statusBar   lipgloss.Style
	cmdKey      lipgloss.Style
	cmdText     lipgloss.Style
	screenTitle lipgloss.Style
	meta        lipgloss.Style
	section     lipgloss.Style
	colHead     lipgloss.Style
	rowSel      lipgloss.Style
	sideHead    lipgloss.Style
	sideItem    lipgloss.Style
	sideSel     lipgloss.Style
	sideSelBlur lipgloss.Style
	panel       lipgloss.Style
	panelFocus  lipgloss.Style
	divider     lipgloss.Style
	overlay     lipgloss.Style
	btn         lipgloss.Style
	btnSel      lipgloss.Style
	btnDanger   lipgloss.Style
	inputBox    lipgloss.Style
	ruleCol     color.Color
}

// truecolorSeq builds an SGR truecolor sequence (kind 48 = bg, 38 = fg).
func truecolorSeq(kind int, hex string) string {
	h := strings.TrimPrefix(hex, "#")
	r, _ := strconv.ParseUint(h[0:2], 16, 8)
	g, _ := strconv.ParseUint(h[2:4], 16, 8)
	b, _ := strconv.ParseUint(h[4:6], 16, 8)
	return fmt.Sprintf("\x1b[%d;2;%d;%d;%dm", kind, r, g, b)
}

func newTheme(v styleVariant, p paletteID) theme {
	dark := p.isDark()
	ld := lipgloss.LightDark(dark)
	t := theme{variant: v, pal: p, dark: dark}

	switch p {
	case palDracula:
		t.base = lipgloss.Color("#f8f8f2")
		t.dim = lipgloss.Color("#9ea3c9")
		t.faint = lipgloss.Color("#6272a4")
		t.accent = lipgloss.Color("#bd93f9")
		t.ok = lipgloss.Color("#50fa7b")
		t.warn = lipgloss.Color("#ffb86c")
		t.errCol = lipgloss.Color("#ff5555")
		t.statusBg = lipgloss.Color("#44475a")
		t.bgSeq, t.fgSeq = truecolorSeq(48, "#282a36"), truecolorSeq(38, "#f8f8f2")
		t.statusSeq = truecolorSeq(48, "#44475a")
	case palNord:
		t.base = lipgloss.Color("#eceff4")
		t.dim = lipgloss.Color("#a3adc1")
		t.faint = lipgloss.Color("#616e88")
		t.accent = lipgloss.Color("#88c0d0")
		t.ok = lipgloss.Color("#a3be8c")
		t.warn = lipgloss.Color("#ebcb8b")
		t.errCol = lipgloss.Color("#bf616a")
		t.statusBg = lipgloss.Color("#3b4252")
		t.bgSeq, t.fgSeq = truecolorSeq(48, "#2e3440"), truecolorSeq(38, "#eceff4")
		t.statusSeq = truecolorSeq(48, "#3b4252")
	case palTokyoNight:
		t.base = lipgloss.Color("#c0caf5")
		t.dim = lipgloss.Color("#8b93b8")
		t.faint = lipgloss.Color("#565f89")
		t.accent = lipgloss.Color("#7aa2f7")
		t.ok = lipgloss.Color("#9ece6a")
		t.warn = lipgloss.Color("#e0af68")
		t.errCol = lipgloss.Color("#f7768e")
		t.statusBg = lipgloss.Color("#24283b")
		t.bgSeq, t.fgSeq = truecolorSeq(48, "#1a1b26"), truecolorSeq(38, "#c0caf5")
		t.statusSeq = truecolorSeq(48, "#24283b")
	case palMonokai:
		t.base = lipgloss.Color("#f8f8f2")
		t.dim = lipgloss.Color("#a9a592")
		t.faint = lipgloss.Color("#75715e")
		t.accent = lipgloss.Color("#66d9ef")
		t.ok = lipgloss.Color("#a6e22e")
		t.warn = lipgloss.Color("#fd971f")
		t.errCol = lipgloss.Color("#f92672")
		t.statusBg = lipgloss.Color("#3e3d32")
		t.bgSeq, t.fgSeq = truecolorSeq(48, "#272822"), truecolorSeq(38, "#f8f8f2")
		t.statusSeq = truecolorSeq(48, "#3e3d32")
	default: // palDark / palLight — ANSI-256 on the terminal's own background
		t.base = ld(lipgloss.Color("16"), lipgloss.Color("252"))
		t.dim = ld(lipgloss.Color("238"), lipgloss.Color("245"))
		t.faint = ld(lipgloss.Color("244"), lipgloss.Color("238"))
		t.accent = ld(lipgloss.Color("23"), lipgloss.Color("86"))
		t.ok = ld(lipgloss.Color("28"), lipgloss.Color("78"))
		t.warn = ld(lipgloss.Color("136"), lipgloss.Color("221"))
		t.errCol = ld(lipgloss.Color("124"), lipgloss.Color("203"))
		t.statusBg = ld(lipgloss.Color("254"), lipgloss.Color("236"))
	}
	t.ruleCol = t.faint

	fg := func(c color.Color) lipgloss.Style { return lipgloss.NewStyle().Foreground(c) }

	t.appTitle = fg(t.accent).Bold(true)
	t.crumbDim = fg(t.dim)
	t.crumbCur = fg(t.base).Bold(true)
	t.headerMeta = fg(t.dim)
	t.statusBar = lipgloss.NewStyle().Background(t.statusBg)
	t.cmdKey = fg(t.base).Bold(true)
	t.cmdText = fg(t.dim)
	t.screenTitle = fg(t.base).Bold(true)
	t.meta = fg(t.dim)
	t.section = fg(t.dim).Bold(true)
	t.colHead = fg(t.dim).Bold(true).Underline(v != styleCompact).UnderlineSpaces(false)
	t.rowSel = lipgloss.NewStyle().Reverse(true)
	t.sideHead = fg(t.faint)
	t.sideItem = fg(t.dim)
	t.sideSel = lipgloss.NewStyle().Reverse(true)
	t.sideSelBlur = fg(t.base).Bold(true)
	t.divider = fg(t.faint)
	t.btn = fg(t.dim)
	t.btnSel = lipgloss.NewStyle().Reverse(true)
	t.btnDanger = fg(t.errCol)
	t.inputBox = fg(t.base)

	// panel borders per variant
	switch v {
	case styleStandard:
		t.panel = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(t.faint).Padding(0, 1)
		t.panelFocus = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(t.accent).Padding(0, 1)
		t.overlay = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(t.accent).Padding(1, 2)
	case styleHeavy:
		t.panel = lipgloss.NewStyle().Border(lipgloss.DoubleBorder()).BorderForeground(t.dim).Padding(0, 1)
		t.panelFocus = lipgloss.NewStyle().Border(lipgloss.DoubleBorder()).BorderForeground(t.accent).Padding(0, 1)
		t.overlay = lipgloss.NewStyle().Border(lipgloss.ThickBorder()).BorderForeground(t.accent).Padding(1, 2)
	default: // compact: no borders, whitespace + rules only
		t.panel = lipgloss.NewStyle().Padding(0, 1)
		t.panelFocus = lipgloss.NewStyle().Padding(0, 1)
		t.overlay = lipgloss.NewStyle().Border(lipgloss.NormalBorder()).BorderForeground(t.accent).Padding(0, 2)
	}
	return t
}

// sectionGapLines is how many blank lines sit between logical sections.
func (t theme) sectionGapLines() int {
	if t.variant == styleCompact {
		return 0
	}
	return 1
}

// headerRule renders the full-width rule under the header (empty in compact).
func (t theme) headerRule(w int) string {
	switch t.variant {
	case styleHeavy:
		return t.divider.Render(repeat("═", w))
	case styleStandard:
		return t.divider.Render(repeat("─", w))
	default:
		return ""
	}
}

func repeat(s string, n int) string {
	out := make([]byte, 0, n*len(s))
	for i := 0; i < n; i++ {
		out = append(out, s...)
	}
	return string(out)
}
