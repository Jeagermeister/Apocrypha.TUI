// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package theme

import (
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// BorderStyle is the design system's border language (2.8.1). The geometry of a
// screen never depends on it, so switching styles cannot break the frame
// contract.
type BorderStyle int

// Border languages. Heavy is the Direction B default (double-line chrome).
const (
	BorderRounded BorderStyle = iota
	BorderHeavy
	BorderASCII
	BorderNone
)

// BorderStyles lists the languages in cycle order.
func BorderStyles() []BorderStyle {
	return []BorderStyle{BorderRounded, BorderHeavy, BorderASCII, BorderNone}
}

// String is the style's config/status name.
func (b BorderStyle) String() string {
	switch b {
	case BorderHeavy:
		return "heavy"
	case BorderASCII:
		return "ascii"
	case BorderNone:
		return "none"
	default:
		return "rounded"
	}
}

// ParseBorderStyle matches a border style by loose name. "double" is accepted
// as a synonym for heavy.
func ParseBorderStyle(s string) (BorderStyle, bool) {
	switch normalize(s) {
	case "rounded", "round":
		return BorderRounded, true
	case "heavy", "double", "doubleline":
		return BorderHeavy, true
	case "ascii", "plain":
		return BorderASCII, true
	case "none", "off":
		return BorderNone, true
	}
	return BorderHeavy, false
}

// DefaultBorderStyle is the owner-selected Direction B default.
func DefaultBorderStyle() BorderStyle { return BorderHeavy }

// LayoutShape names the responsive composition (2.8/D-UI-13): A is the
// nav-rail panel, B is the card/tab console, C is the editorial master–detail.
type LayoutShape int

// Layout shapes.
const (
	ShapeA LayoutShape = iota
	ShapeB
	ShapeC
)

// LayoutShapes lists the shapes in cycle order.
func LayoutShapes() []LayoutShape { return []LayoutShape{ShapeA, ShapeB, ShapeC} }

// String is the shape's config/status name.
func (s LayoutShape) String() string {
	switch s {
	case ShapeA:
		return "A"
	case ShapeC:
		return "C"
	default:
		return "B"
	}
}

// ParseLayoutShape matches A/B/C by loose name or direction nickname.
func ParseLayoutShape(s string) (LayoutShape, bool) {
	switch normalize(s) {
	case "a", "shapea", "controlroom":
		return ShapeA, true
	case "b", "shapeb", "modconsole":
		return ShapeB, true
	case "c", "shapec", "editorial":
		return ShapeC, true
	}
	return ShapeB, false
}

// DefaultLayoutShape is the owner-selected Direction B default.
func DefaultLayoutShape() LayoutShape { return ShapeB }

// DefaultPalette is the application default after the 2.8 design review (D40).
func DefaultPalette() PaletteID { return ModConsole }

// DefaultDensity is the standard row pitch.
func DefaultDensity() Density { return Standard }

// WithPalette returns the same look in another palette. It is the runtime/
// settings seam for switching themes without changing density, border, or
// layout shape.
func (t *Theme) WithPalette(p PaletteID) *Theme {
	return NewLook(p, t.Density, t.BorderStyle, t.Shape)
}

// WithDensity returns the same look at another row pitch.
func (t *Theme) WithDensity(d Density) *Theme {
	return NewLook(t.Palette, d, t.BorderStyle, t.Shape)
}

// WithBorderStyle returns the same look with another border language.
func (t *Theme) WithBorderStyle(bs BorderStyle) *Theme {
	return NewLook(t.Palette, t.Density, bs, t.Shape)
}

// WithShape returns the same look with another responsive layout shape.
func (t *Theme) WithShape(shape LayoutShape) *Theme {
	return NewLook(t.Palette, t.Density, t.BorderStyle, shape)
}

// WithLook returns the same palette in a complete alternate look.
func (t *Theme) WithLook(p PaletteID, d Density, bs BorderStyle, shape LayoutShape) *Theme {
	return NewLook(p, d, bs, shape)
}

// PalettesByName returns the canonical names for settings/help output.
func PalettesByName() []string {
	ps := Palettes()
	names := make([]string, len(ps))
	for i, p := range ps {
		names[i] = p.String()
	}
	return names
}

// selectionStyle resolves the selection token. The terminal-background palette
// has no surface colors, so it falls back to reverse video; full palettes use
// an explicit selected background/foreground.
func selectionStyle(t *Theme, explicit bool) lipgloss.Style {
	if explicit && !t.noColor {
		return lipgloss.NewStyle().Background(t.SelectedBg).Foreground(t.SelectedFg).Bold(true)
	}
	return lipgloss.NewStyle().Reverse(true)
}

// BorderBox returns the Lip Gloss border for the active border language. It is
// the seam for widgets (dialogs) that render with Lip Gloss directly rather
// than through PanelBox.
func (t *Theme) BorderBox() lipgloss.Border { return t.lipBorder() }

// lipBorder maps the design token to a Lip Gloss border.
func (t *Theme) lipBorder() lipgloss.Border {
	switch t.BorderStyle {
	case BorderRounded:
		return lipgloss.RoundedBorder()
	case BorderASCII:
		return lipgloss.ASCIIBorder()
	case BorderNone:
		return lipgloss.HiddenBorder()
	default:
		return lipgloss.DoubleBorder()
	}
}

// frameChars returns the raw characters for panel rendering.
func (t *Theme) frameChars() (tl, tr, bl, br, h, v string) {
	switch t.BorderStyle {
	case BorderRounded:
		return "╭", "╮", "╰", "╯", "─", "│"
	case BorderASCII:
		return "+", "+", "+", "+", "-", "|"
	case BorderNone:
		return "", "", "", "", "", ""
	default:
		return "╔", "╗", "╚", "╝", "═", "║"
	}
}

// Caps is the casing helper for headings, labels, and column headers. Body
// text and authored names must NOT be passed through it.
func Caps(s string) string { return strings.ToUpper(s) }

// HeadingText renders a CAPS section/panel title.
func (t *Theme) HeadingText(s string) string { return t.HeadingStyle.Render(Caps(s)) }

// LabelText renders a CAPS column/eyebrow label.
func (t *Theme) LabelText(s string) string { return t.LabelStyle.Render(Caps(s)) }

// BodyText renders mixed-case body text.
func (t *Theme) BodyText(s string) string { return t.BodyStyle.Render(s) }

// MetaText renders secondary mixed-case text.
func (t *Theme) MetaText(s string) string { return t.Meta.Render(s) }

// HintText renders lowercase command-bar hints without changing their case.
func (t *Theme) HintText(s string) string { return t.HintStyle.Render(s) }

// CodeText renders versions, IDs, and paths.
func (t *Theme) CodeText(s string) string { return t.CodeStyle.Render(s) }

// LinkText renders links and protocol/online affordances.
func (t *Theme) LinkText(s string) string { return t.LinkStyle.Render(s) }

// SelectedText renders one selected row/cell using the selection token.
func (t *Theme) SelectedText(s string) string { return t.SelectedStyle.Render(s) }

// RuleLine renders a horizontal rule in the active border language.
func (t *Theme) RuleLine(width int) string {
	if width <= 0 {
		return ""
	}
	ch := "─"
	switch t.BorderStyle {
	case BorderHeavy:
		ch = "═"
	case BorderASCII:
		ch = "-"
	}
	return t.Rule.Render(strings.Repeat(ch, width))
}

// Divider is the lighter content divider (always a single rule, even in heavy
// chrome) used between list/detail sections.
func (t *Theme) Divider(width int) string {
	if width <= 0 {
		return ""
	}
	return t.Rule.Render(strings.Repeat("─", width))
}

// Section renders a CAPS heading followed by a rule that fills width.
func (t *Theme) Section(title string, width int) string {
	h := t.HeadingText(title)
	gap := width - lipgloss.Width(h) - 1
	if gap <= 0 {
		return h
	}
	return h + " " + t.Divider(gap)
}

// PanelBox renders a bordered surface in the active border language. width is
// the outer width; every returned row is exactly width cells. Body lines are
// clipped, never wrapped, so the frame contract holds. BorderNone returns the
// body padded to width without chrome.
func (t *Theme) PanelBox(title string, lines []string, width int) string {
	if width <= 0 {
		return ""
	}
	if width < 5 {
		out := make([]string, len(lines))
		for i, l := range lines {
			out[i] = padTo(ansi.Truncate(l, width, ""), width)
		}
		return strings.Join(out, "\n")
	}
	inner := width - 4 // two borders + one cell of padding each side
	if t.BorderStyle == BorderNone {
		out := make([]string, len(lines))
		for i, l := range lines {
			out[i] = padTo(ansi.Truncate(l, width, ""), width)
		}
		return strings.Join(out, "\n")
	}

	tl, tr, bl, br, h, v := t.frameChars()
	titleText := ""
	if title != "" {
		titleText = t.PanelTitleStyle.Render(Caps(title))
	}
	top := ""
	if titleText != "" && width >= lipgloss.Width(titleText)+7 {
		fill := width - 5 - lipgloss.Width(titleText)
		top = t.PanelBorderStyle.Render(tl+h+" ") + titleText +
			t.PanelBorderStyle.Render(" "+strings.Repeat(h, fill)+tr)
	} else {
		top = t.PanelBorderStyle.Render(tl + strings.Repeat(h, width-2) + tr)
	}

	out := make([]string, 0, len(lines)+2)
	out = append(out, top)
	for _, l := range lines {
		out = append(out, t.PanelBorderStyle.Render(v+" ")+
			padTo(ansi.Truncate(l, inner, ""), inner)+
			t.PanelBorderStyle.Render(" "+v))
	}
	out = append(out, t.PanelBorderStyle.Render(bl+strings.Repeat(h, width-2)+br))
	return strings.Join(out, "\n")
}

// BorderPreview renders a small two-line border sample for the design docs and
// tests. The label is deliberately CAPS.
func (t *Theme) BorderPreview(label string, width int) string {
	return t.PanelBox(Caps(label), []string{"selected row"}, width)
}
