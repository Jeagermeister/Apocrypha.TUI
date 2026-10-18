// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

// Package theme is the look layer for the TUI (Plan 03 task 2.2; D-UI-6/7 and
// the 2.8 design system): palettes × densities, semantic surface/border/type
// tokens, the derived Lip Gloss styles the shell and widgets share, and the
// full-bleed paint pass.
//
// Palettes: the "dark" palette uses the terminal's own background with ANSI-256
// accents (no paint pass — it respects the user's terminal). "mod console" is
// the owner-selected Direction B look (violet/magenta/cyan on a dark canvas).
// The remaining named palettes (dracula, nord, tokyo night, monokai, light) are
// full-bleed truecolor. Density (compact/standard/heavy) changes chrome geometry
// and row pitch only — never the keymap or information hierarchy (D-UI-6).
//
// Full-bleed port note (00-Shell-Chrome): Lip Gloss v2 child spans terminate in
// a full SGR reset (\x1b[m), so a wrapper Background does not survive nesting.
// Paint therefore pads each row to the frame width, prefixes the truecolor
// fg/bg sequences, and RE-APPLIES them after every reset.
package theme

import (
	"fmt"
	"image/color"
	"os"
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// PaletteID names a color palette.
type PaletteID int

// The bundled palettes (D-UI-7, D40).
const (
	Dark PaletteID = iota
	ModConsole
	Dracula
	Nord
	TokyoNight
	Monokai
	Light
)

// Palettes lists the bundled palettes in cycle order. Dark stays first so the
// terminal-respecting palette remains the test/fallback default; the application
// default is ModConsole (D40).
func Palettes() []PaletteID {
	return []PaletteID{Dark, ModConsole, Dracula, Nord, TokyoNight, Monokai, Light}
}

// String is the palette's display name.
func (p PaletteID) String() string {
	switch p {
	case ModConsole:
		return "mod console"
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

// Theme is a palette + density + border language + layout shape, resolved into
// colors and styles. Screens and widgets consume these tokens instead of raw
// colors; theme remains the only UI package importing Lip Gloss.
type Theme struct {
	Palette     PaletteID
	Density     Density
	BorderStyle BorderStyle
	Shape       LayoutShape
	Profile     ColorProfile
	Dark        bool
	noColor     bool

	// Surfaces and semantic colors (also the source for the widget styles).
	Canvas, Panel, PanelRaised                  color.Color
	Base, Heading, Dim, Faint                   color.Color
	Accent, AccentAlt, Link, OK, Warn, Err      color.Color
	Border, BorderFocus, SelectedBg, SelectedFg color.Color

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

	// Design-system type and surface roles (2.8.1). Casing is applied by the
	// *Text helpers so headings/labels cannot drift per screen.
	HeadingStyle, LabelStyle, BodyStyle, HintStyle, CodeStyle, LinkStyle lipgloss.Style
	PanelStyle, PanelTitleStyle, PanelBorderStyle, SelectedStyle         lipgloss.Style

	// Full-bleed paint sequences ("" for the terminal-background palette).
	fgSeq, bgSeq, statusSeq string
}

// New resolves a theme from a palette and density using the Direction B
// defaults for border language and layout shape. It is truecolor unless
// NO_COLOR is set; the application uses NewLookProfile(DetectColorProfile()).
func New(p PaletteID, d Density) *Theme {
	return NewLook(p, d, DefaultBorderStyle(), DefaultLayoutShape())
}

// NewLook resolves the complete look at truecolor, respecting NO_COLOR.
func NewLook(p PaletteID, d Density, bs BorderStyle, shape LayoutShape) *Theme {
	profile := ColorTrueColor
	if os.Getenv("NO_COLOR") != "" {
		profile = ColorNone
	}
	return NewLookProfile(p, d, bs, shape, profile)
}

// NewLookProfile resolves the complete look at an explicit color profile.
// Settings, the app boot path, and tests use this entry point.
func NewLookProfile(p PaletteID, d Density, bs BorderStyle, shape LayoutShape, profile ColorProfile) *Theme {
	def := paletteDefs[p]
	t := &Theme{
		Palette:     p,
		Density:     d,
		BorderStyle: bs,
		Shape:       shape,
		Profile:     profile,
		Dark:        def.dark,
		noColor:     profile == ColorNone,
		Canvas:      lipgloss.Color(def.bg),
		Panel:       lipgloss.Color(def.panel),
		PanelRaised: lipgloss.Color(def.raised),
		Base:        lipgloss.Color(def.fg),
		Heading:     lipgloss.Color(def.heading),
		Dim:         lipgloss.Color(def.dim),
		Faint:       lipgloss.Color(def.faint),
		Accent:      lipgloss.Color(def.accent),
		AccentAlt:   lipgloss.Color(def.accentAlt),
		Link:        lipgloss.Color(def.link),
		OK:          lipgloss.Color(def.ok),
		Warn:        lipgloss.Color(def.warn),
		Err:         lipgloss.Color(def.err),
		Border:      lipgloss.Color(def.border),
		BorderFocus: lipgloss.Color(def.borderFocus),
		SelectedBg:  lipgloss.Color(def.selectedBg),
		SelectedFg:  lipgloss.Color(def.selectedFg),
	}
	t.HeaderLines = 1
	t.RuleLines = 1
	t.PadX = 2
	if d == Compact {
		t.RuleLines = 0
		t.PadX = 1
	}

	t.AppTitle = t.fgStyle(t.Accent).Bold(true)
	t.CrumbDim = t.fgStyle(t.Dim)
	t.CrumbCur = t.fgStyle(t.Heading).Bold(true)
	t.HeaderMeta = t.fgStyle(t.Faint)
	t.Meta = t.fgStyle(t.Dim)
	t.Rule = t.fgStyle(t.Border)
	t.StatusBar = t.fgStyle(t.Base)
	t.CmdBar = t.fgStyle(t.Dim)
	t.AccentStyle = t.fgStyle(t.Accent)
	t.DimStyle = t.fgStyle(t.Dim)
	t.FaintStyle = t.fgStyle(t.Faint)
	t.OKStyle = t.fgStyle(t.OK)
	t.WarnStyle = t.fgStyle(t.Warn)
	t.ErrStyle = t.fgStyle(t.Err)

	t.HeadingStyle = t.fgStyle(t.Heading).Bold(true)
	t.LabelStyle = t.fgStyle(t.Dim).Bold(true)
	t.BodyStyle = t.fgStyle(t.Base)
	t.HintStyle = t.fgStyle(t.Faint)
	t.CodeStyle = t.fgStyle(t.AccentAlt)
	t.LinkStyle = t.fgStyle(t.Link)
	t.PanelBorderStyle = t.fgStyle(t.Border)
	t.PanelTitleStyle = t.fgStyle(t.Accent).Bold(true)
	t.PanelStyle = lipgloss.NewStyle().Border(t.lipBorder())
	if !t.noColor {
		t.PanelStyle = t.PanelStyle.BorderForeground(t.Border)
	}
	t.SelectedStyle = selectionStyle(t, def.selectedBg != "")
	t.Selected = t.SelectedStyle
	t.OverlayTitle = t.HeadingStyle
	t.OverlayDim = lipgloss.NewStyle().Faint(true)

	if p.FullBleed() && !t.noColor {
		t.fgSeq = seqFGProfile(def.fg, profile)
		t.bgSeq = seqBGProfile(def.bg, profile)
		t.statusSeq = seqBGProfile(def.statusBg, profile)
	}
	return t
}

// fgStyle builds a foreground style at the active profile. NoColor returns a
// plain style; ANSI profiles downgrade the token with the x/ansi quantizer.
func (t *Theme) fgStyle(c color.Color) lipgloss.Style {
	if t.noColor {
		return lipgloss.NewStyle()
	}
	switch t.Profile {
	case ColorANSI256:
		return lipgloss.NewStyle().Foreground(ansi.Convert256(c))
	case ColorANSI16:
		return lipgloss.NewStyle().Foreground(ansi.Convert16(c))
	default:
		return lipgloss.NewStyle().Foreground(c)
	}
}

// LookLabel is the status-line look indicator (D-UI-3 rightmost segment).
func (t *Theme) LookLabel() string {
	return fmt.Sprintf("%s · %s", t.Density, t.Palette)
}

// Paint applies the full-bleed background to every row of the frame, padding
// each row to width first. statusRow (0-based) is painted with the alternate
// status background. No-op for the terminal-background palette.
func (t *Theme) Paint(frame string, width, statusRow int) string {
	if !t.Palette.FullBleed() || t.noColor {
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

// paletteDef is the raw definition of a palette. Optional surface tokens fall
// back to the canvas/foreground roles for the terminal-background palette.
type paletteDef struct {
	dark bool

	bg, panel, raised                 string
	fg, heading, dim, faint           string
	accent, accentAlt, link, ok, warn string
	err, border, borderFocus          string
	selectedBg, selectedFg, statusBg  string
}

var paletteDefs = map[PaletteID]paletteDef{
	Dark: {
		dark: true,
		// The terminal palette: ANSI-256 indices, no bg. Surface/border roles
		// are deliberately empty so the user's terminal background shows.
		fg: "252", heading: "255", dim: "244", faint: "240",
		accent: "39", accentAlt: "45", link: "45", ok: "42", warn: "214", err: "203",
		border: "240", borderFocus: "39",
	},
	ModConsole: {
		dark: true,
		bg:   "#120C1A", panel: "#1D1329", raised: "#2A1A3B",
		fg: "#F1E9FF", heading: "#FFFFFF", dim: "#A896C2", faint: "#6E5A88",
		accent: "#FF4FD8", accentAlt: "#5EF2FF", link: "#5EF2FF",
		ok: "#B6FF5C", warn: "#FFB347", err: "#FF5C7A",
		border: "#5B3B8C", borderFocus: "#FF4FD8",
		selectedBg: "#4A1F5C", selectedFg: "#FFFFFF",
		statusBg: "#0D0812",
	},
	Dracula: {
		dark: true,
		bg:   "#282a36", panel: "#21222c", raised: "#343746",
		fg: "#f8f8f2", heading: "#ffffff", dim: "#6272a4", faint: "#44475a",
		accent: "#bd93f9", accentAlt: "#8be9fd", link: "#8be9fd",
		ok: "#50fa7b", warn: "#f1fa8c", err: "#ff5555",
		border: "#44475a", borderFocus: "#bd93f9",
		selectedBg: "#44475a", selectedFg: "#f8f8f2",
		statusBg: "#21222c",
	},
	Nord: {
		dark: true,
		bg:   "#2e3440", panel: "#3b4252", raised: "#434c5e",
		fg: "#d8dee9", heading: "#eceff4", dim: "#7b88a1", faint: "#4c566a",
		accent: "#88c0d0", accentAlt: "#8fbcbb", link: "#8fbcbb",
		ok: "#a3be8c", warn: "#ebcb8b", err: "#bf616a",
		border: "#4c566a", borderFocus: "#88c0d0",
		selectedBg: "#434c5e", selectedFg: "#eceff4",
		statusBg: "#272c36",
	},
	TokyoNight: {
		dark: true,
		bg:   "#1a1b26", panel: "#1f2335", raised: "#292e42",
		fg: "#c0caf5", heading: "#ffffff", dim: "#565f89", faint: "#3b4261",
		accent: "#7aa2f7", accentAlt: "#7dcfff", link: "#7dcfff",
		ok: "#9ece6a", warn: "#e0af68", err: "#f7768e",
		border: "#3b4261", borderFocus: "#7aa2f7",
		selectedBg: "#292e42", selectedFg: "#c0caf5",
		statusBg: "#16161e",
	},
	Monokai: {
		dark: true,
		bg:   "#272822", panel: "#2d2e27", raised: "#3e3d32",
		fg: "#f8f8f2", heading: "#ffffff", dim: "#75715e", faint: "#49483e",
		accent: "#66d9ef", accentAlt: "#66d9ef", link: "#66d9ef",
		ok: "#a6e22e", warn: "#e6db74", err: "#f92672",
		border: "#49483e", borderFocus: "#66d9ef",
		selectedBg: "#3e3d32", selectedFg: "#f8f8f2",
		statusBg: "#1e1f1c",
	},
	Light: {
		dark: false,
		bg:   "#f7f7f8", panel: "#ffffff", raised: "#eef0f2",
		fg: "#24292e", heading: "#111418", dim: "#6a737d", faint: "#d1d5da",
		accent: "#0366d6", accentAlt: "#0550ae", link: "#0969da",
		ok: "#22863a", warn: "#b08800", err: "#d73a49",
		border: "#d1d5da", borderFocus: "#0366d6",
		selectedBg: "#dbeafe", selectedFg: "#111418",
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

func seqFGProfile(c string, p ColorProfile) string {
	switch p {
	case ColorANSI256:
		return fmt.Sprintf("\x1b[38;5;%dm", ansi.Convert256(lipgloss.Color(c)))
	case ColorANSI16:
		n := int(ansi.Convert16(lipgloss.Color(c)))
		if n < 8 {
			return fmt.Sprintf("\x1b[3%dm", n)
		}
		return fmt.Sprintf("\x1b[9%dm", n-8)
	default:
		return seqFG(c)
	}
}

func seqBGProfile(c string, p ColorProfile) string {
	switch p {
	case ColorANSI256:
		return fmt.Sprintf("\x1b[48;5;%dm", ansi.Convert256(lipgloss.Color(c)))
	case ColorANSI16:
		n := int(ansi.Convert16(lipgloss.Color(c)))
		if n < 8 {
			return fmt.Sprintf("\x1b[4%dm", n)
		}
		return fmt.Sprintf("\x1b[10%dm", n-8)
	default:
		return seqBG(c)
	}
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
