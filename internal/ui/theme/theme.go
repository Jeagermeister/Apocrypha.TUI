// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

// Package theme is the look layer for the TUI (Plan 03 task 2.2; D-UI-6/7):
// six palettes × three densities, the derived Lip Gloss styles the shell and
// widgets share, and the full-bleed paint pass.
//
// Palettes: the default "dark" uses the terminal's own background with ANSI-256
// accents (no paint pass — it respects the user's terminal). The five named
// palettes (dracula, nord, tokyo night, monokai, light) are full-bleed
// truecolor. Density (compact/standard/heavy) changes chrome geometry and row
// pitch only — never the keymap or information hierarchy (D-UI-6).
//
// Full-bleed port note (00-Shell-Chrome): Lip Gloss v2 child spans terminate in
// a full SGR reset (\x1b[m), so a wrapper Background does not survive nesting.
// Paint therefore pads each row to the frame width, prefixes the truecolor
// fg/bg sequences, and RE-APPLIES them after every reset.
package theme

import (
	"fmt"
	"image/color"
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"
)

// PaletteID names a color palette.
type PaletteID int

// The bundled palettes (D-UI-7).
const (
	Dark PaletteID = iota
	Dracula
	Nord
	TokyoNight
	Monokai
	Light
)

// Palettes lists the bundled palettes in cycle order (dark first — the default).
func Palettes() []PaletteID { return []PaletteID{Dark, Dracula, Nord, TokyoNight, Monokai, Light} }

// String is the palette's display name.
func (p PaletteID) String() string {
	switch p {
	case Dracula:
		return "dracula"
	case Nord:
		return "nord"
	case TokyoNight:
		return "tokyo night"
	case Monokai:
		return "monokai"
	case Light:
		return "light"
	default:
		return "dark"
	}
}

// FullBleed reports whether the palette paints every cell (truecolor) rather
// than using the terminal background.
func (p PaletteID) FullBleed() bool { return p != Dark }

// ParsePalette matches a palette by loose name (case/space/hyphen insensitive).
func ParsePalette(s string) (PaletteID, bool) {
	norm := normalize(s)
	for _, p := range Palettes() {
		if normalize(p.String()) == norm {
			return p, true
		}
	}
	return Dark, false
}

// Density is the row-pitch / chrome-geometry variant (D-UI-6).
type Density int

// Density variants.
const (
	Compact Density = iota
	Standard
	Heavy
)

// String is the density's display name.
func (d Density) String() string {
	switch d {
	case Compact:
		return "compact"
	case Heavy:
		return "heavy"
	default:
		return "standard"
	}
}

// Densities lists the variants in cycle order.
func Densities() []Density { return []Density{Compact, Standard, Heavy} }

// ParseDensity matches a density by loose name.
func ParseDensity(s string) (Density, bool) {
	norm := normalize(s)
	for _, d := range Densities() {
		if normalize(d.String()) == norm {
			return d, true
		}
	}
	return Standard, false
}

func normalize(s string) string {
	return strings.ToLower(strings.NewReplacer(" ", "", "-", "", "_", "").Replace(s))
}

// Theme is a palette + density, resolved into colors and styles.
type Theme struct {
	Palette PaletteID
	Density Density
	Dark    bool

	// Semantic colors (also the source for the widget styles).
	Base, Dim, Faint, Accent, OK, Warn, Err color.Color

	// Chrome geometry (D-UI-13/6): the top bar is 1 line; the rule under it is
	// present at standard/heavy and omitted when compact.
	HeaderLines int
	RuleLines   int
	PadX        int

	// Shared styles.
	AppTitle, CrumbDim, CrumbCur, HeaderMeta, Meta, Rule            lipgloss.Style
	StatusBar, CmdBar                                               lipgloss.Style
	AccentStyle, DimStyle, FaintStyle, OKStyle, WarnStyle, ErrStyle lipgloss.Style
	Selected, OverlayTitle, OverlayDim                              lipgloss.Style

	// Full-bleed paint sequences ("" for the terminal-background palette).
	fgSeq, bgSeq, statusSeq string
}

// New resolves a theme from a palette and density.
func New(p PaletteID, d Density) *Theme {
	def := paletteDefs[p]
	t := &Theme{
		Palette: p,
		Density: d,
		Dark:    def.dark,
		Base:    lipgloss.Color(def.fg),
		Dim:     lipgloss.Color(def.dim),
		Faint:   lipgloss.Color(def.faint),
		Accent:  lipgloss.Color(def.accent),
		OK:      lipgloss.Color(def.ok),
		Warn:    lipgloss.Color(def.warn),
		Err:     lipgloss.Color(def.err),
	}
	t.HeaderLines = 1
	t.RuleLines = 1
	t.PadX = 2
	if d == Compact {
		t.RuleLines = 0
		t.PadX = 1
	}

	t.AppTitle = lipgloss.NewStyle().Bold(true).Foreground(t.Accent)
	t.CrumbDim = lipgloss.NewStyle().Foreground(t.Dim)
	t.CrumbCur = lipgloss.NewStyle().Bold(true).Foreground(t.Base)
	t.HeaderMeta = lipgloss.NewStyle().Foreground(t.Faint)
	t.Meta = lipgloss.NewStyle().Foreground(t.Dim)
	t.Rule = lipgloss.NewStyle().Foreground(t.Faint)
	t.StatusBar = lipgloss.NewStyle().Foreground(t.Base)
	t.CmdBar = lipgloss.NewStyle().Foreground(t.Dim)
	t.AccentStyle = lipgloss.NewStyle().Foreground(t.Accent)
	t.DimStyle = lipgloss.NewStyle().Foreground(t.Dim)
	t.FaintStyle = lipgloss.NewStyle().Foreground(t.Faint)
	t.OKStyle = lipgloss.NewStyle().Foreground(t.OK)
	t.WarnStyle = lipgloss.NewStyle().Foreground(t.Warn)
	t.ErrStyle = lipgloss.NewStyle().Foreground(t.Err)
	t.Selected = lipgloss.NewStyle().Reverse(true)
	t.OverlayTitle = lipgloss.NewStyle().Bold(true).Foreground(t.Accent)
	t.OverlayDim = lipgloss.NewStyle().Faint(true)

	if p.FullBleed() {
		t.fgSeq = seqFG(def.fg)
		t.bgSeq = seqBG(def.bg)
		t.statusSeq = seqBG(def.statusBg)
	}
	return t
}

// LookLabel is the status-line look indicator (D-UI-3 rightmost segment).
func (t *Theme) LookLabel() string {
	return fmt.Sprintf("%s · %s", t.Density, t.Palette)
}

// Paint applies the full-bleed background to every row of the frame, padding
// each row to width first. statusRow (0-based) is painted with the alternate
// status background. No-op for the terminal-background palette.
func (t *Theme) Paint(frame string, width, statusRow int) string {
	if !t.Palette.FullBleed() {
		return frame
	}
	lines := strings.Split(frame, "\n")
	for i, l := range lines {
		l = padTo(l, width)
		seq := t.bgSeq + t.fgSeq
		if i == statusRow {
			seq = t.statusSeq + t.fgSeq
		}
		lines[i] = seq + reapply(l, seq) + "\x1b[m"
	}
	return strings.Join(lines, "\n")
}

// reapply re-injects seq after every full SGR reset in s.
func reapply(s, seq string) string {
	s = strings.ReplaceAll(s, "\x1b[m", "\x1b[m"+seq)
	return strings.ReplaceAll(s, "\x1b[0m", "\x1b[0m"+seq)
}

func padTo(s string, width int) string {
	if gap := width - lipgloss.Width(s); gap > 0 {
		return s + strings.Repeat(" ", gap)
	}
	return s
}

// paletteDef is the raw definition of a palette.
type paletteDef struct {
	dark                                      bool
	bg, fg, dim, faint, accent, ok, warn, err string
	statusBg                                  string
}

var paletteDefs = map[PaletteID]paletteDef{
	Dark: {
		dark: true,
		// the terminal palette: ANSI-256 indices, no bg
		fg: "252", dim: "244", faint: "240",
		accent: "39", ok: "42", warn: "214", err: "203",
	},
	Dracula: {
		dark: true,
		bg:   "#282a36", fg: "#f8f8f2", dim: "#6272a4", faint: "#44475a",
		accent: "#bd93f9", ok: "#50fa7b", warn: "#f1fa8c", err: "#ff5555",
		statusBg: "#21222c",
	},
	Nord: {
		dark: true,
		bg:   "#2e3440", fg: "#d8dee9", dim: "#7b88a1", faint: "#4c566a",
		accent: "#88c0d0", ok: "#a3be8c", warn: "#ebcb8b", err: "#bf616a",
		statusBg: "#272c36",
	},
	TokyoNight: {
		dark: true,
		bg:   "#1a1b26", fg: "#c0caf5", dim: "#565f89", faint: "#3b4261",
		accent: "#7aa2f7", ok: "#9ece6a", warn: "#e0af68", err: "#f7768e",
		statusBg: "#16161e",
	},
	Monokai: {
		dark: true,
		bg:   "#272822", fg: "#f8f8f2", dim: "#75715e", faint: "#49483e",
		accent: "#66d9ef", ok: "#a6e22e", warn: "#e6db74", err: "#f92672",
		statusBg: "#1e1f1c",
	},
	Light: {
		dark: false,
		bg:   "#f7f7f8", fg: "#24292e", dim: "#6a737d", faint: "#d1d5da",
		accent: "#0366d6", ok: "#22863a", warn: "#b08800", err: "#d73a49",
		statusBg: "#e8eaed",
	},
}

// seqFG / seqBG build 24-bit truecolor SGR sequences. Both accept a hex
// ("#rrggbb") or a numeric ANSI-256 index (used only by the dark palette, which
// never paints — so these are only ever called with hex).
func seqFG(c string) string {
	if strings.HasPrefix(c, "#") {
		r, g, b := hexRGB(c)
		return fmt.Sprintf("\x1b[38;2;%d;%d;%dm", r, g, b)
	}
	return "\x1b[38;5;" + c + "m"
}

func seqBG(c string) string {
	if strings.HasPrefix(c, "#") {
		r, g, b := hexRGB(c)
		return fmt.Sprintf("\x1b[48;2;%d;%d;%dm", r, g, b)
	}
	return "\x1b[48;5;" + c + "m"
}

func hexRGB(s string) (int, int, int) {
	s = strings.TrimPrefix(s, "#")
	if len(s) != 6 {
		return 0, 0, 0
	}
	r, _ := strconv.ParseUint(s[0:2], 16, 8)
	g, _ := strconv.ParseUint(s[2:4], 16, 8)
	b, _ := strconv.ParseUint(s[4:6], 16, 8)
	return int(r), int(g), int(b)
}
