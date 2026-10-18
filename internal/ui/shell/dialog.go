// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package shell

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/theme"
)

// Button is one dialog button (the C# DialogButtonDefinition roles collapse
// into Default / Danger — Analysis 03 §b20). Destructive buttons are styled and
// are never selected by default.
type Button struct {
	ID      string
	Label   string
	Default bool
	Danger  bool
}

// InputField is an optional single-line labelled field on a dialog.
type InputField struct {
	Label string
	Value string
}

// Spec describes a dialog. It maps 1:1 onto Plan 02 §4's
// `Prompt(spec) → (buttonID, inputText)` and covers every dialog in
// 18-Dialogs §inventory.
type Spec struct {
	Title   string
	Body    []string
	Buttons []Button
	Input   *InputField
}

// Result is what a closed dialog reports.
type Result struct {
	ButtonID  string
	Input     string
	Cancelled bool // true when closed via esc — "nothing written"
}

// Dialog is the modal primitive. It is focus-trapping by construction: the
// shell routes every key here while a dialog is open, so `q` can never quit
// through it.
type Dialog struct {
	spec  Spec
	value string
	sel   int
	field bool // input field focused
	done  bool
	res   Result
	theme *theme.Theme
}

// SetTheme applies the active look to an open dialog. nil keeps the legacy
// rounded/red defaults for direct tests.
func (d *Dialog) SetTheme(th *theme.Theme) { d.theme = th }

// NewDialog builds a dialog from a spec: the default button (or the first
// non-dangerous one, or button 0) starts selected, and an input field starts
// focused (18-Dialogs §The primitive).
func NewDialog(spec Spec) *Dialog {
	d := &Dialog{spec: spec, sel: defaultButton(spec.Buttons)}
	if spec.Input != nil {
		d.value = spec.Input.Value
		d.field = true
	}
	return d
}

func defaultButton(btns []Button) int {
	for i, b := range btns {
		if b.Default {
			return i
		}
	}
	for i, b := range btns {
		if !b.Danger {
			return i
		}
	}
	return 0
}

// Done reports whether the dialog has closed.
func (d *Dialog) Done() bool { return d.done }

// Result returns the close result (valid once Done).
func (d *Dialog) Result() Result { return d.res }

// Spec returns the dialog's spec.
func (d *Dialog) Spec() Spec { return d.spec }

// Input returns the current field value.
func (d *Dialog) Input() string { return d.value }

// Selected returns the selected button index.
func (d *Dialog) Selected() int { return d.sel }

// FieldFocused reports whether the input field has focus.
func (d *Dialog) FieldFocused() bool { return d.field }

// Update implements the dialog keymap (18-Dialogs §Keys).
func (d *Dialog) Update(msg tea.Msg) tea.Cmd {
	key, ok := msg.(tea.KeyPressMsg)
	if !ok || d.done {
		return nil
	}
	k := key.String()
	switch k {
	case "esc":
		d.close(Result{ButtonID: "cancel", Cancelled: true})
	case "tab":
		d.advance(1)
	case "shift+tab":
		d.advance(-1)
	case "left", "up":
		d.cycleButton(-1)
	case "right", "down":
		d.cycleButton(1)
	case "enter":
		if d.field {
			d.field = false // first enter blurs; a second confirms
		} else {
			d.confirm()
		}
	case "backspace":
		if d.field {
			d.value = dropLastRune(d.value)
		}
	default:
		if d.field && key.Text != "" { // printable while focused
			d.value += key.Text
		}
	}
	return nil
}

// advance moves focus out of the input first, then cycles buttons.
func (d *Dialog) advance(dir int) {
	if d.field {
		d.field = false
		return
	}
	d.cycleButton(dir)
}

func (d *Dialog) cycleButton(dir int) {
	n := len(d.spec.Buttons)
	if n == 0 {
		return
	}
	d.sel = ((d.sel+dir)%n + n) % n
}

func (d *Dialog) confirm() {
	if len(d.spec.Buttons) == 0 {
		d.close(Result{ButtonID: "cancel", Cancelled: true})
		return
	}
	if d.spec.Input != nil {
		d.value = strings.TrimSpace(d.value)
	}
	d.close(Result{ButtonID: d.spec.Buttons[d.sel].ID, Input: d.value})
}

func (d *Dialog) close(r Result) {
	d.res = r
	d.done = true
}

func dropLastRune(s string) string {
	r := []rune(s)
	if len(r) == 0 {
		return s
	}
	return string(r[:len(r)-1])
}

// Box renders the framed dialog, clipped to at most maxH rows and maxW cells
// (18-Dialogs §The primitive geometry: width min(58, w−14); body clipped so
// the box never breaks the D-UI-4 frame contract).
func (d *Dialog) Box(maxW, maxH int) string {
	if maxW <= 0 || maxH <= 0 {
		return ""
	}
	w := 58
	if m := maxW - 14; m < w {
		w = m
	}
	if w < 12 {
		w = maxW
	}
	inner := w - 4 // border (2) + horizontal padding (2)
	if inner < 4 {
		inner = 4
	}

	lines := d.content(inner)
	// Bound every line to the inner width so the bordered render never wraps a
	// line and silently grows the box past maxH.
	for i := range lines {
		lines[i] = clip(lines[i], inner)
	}
	if limit := maxH - 2; limit >= 0 && len(lines) > limit { // border adds 2 rows
		lines = lines[:limit]
	}

	st := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		Padding(0, 1).
		Width(w)
	if d.theme != nil {
		st = st.Border(d.theme.BorderBox()).BorderForeground(d.theme.Border)
	}
	return st.Render(strings.Join(lines, "\n"))
}

// content builds the dialog's inner lines at the given inner width.
func (d *Dialog) content(inner int) []string {
	title := d.spec.Title
	if d.theme != nil {
		title = d.theme.HeadingText(title)
	}
	var lines []string
	lines = append(lines, title, "")

	wrap := lipgloss.NewStyle().Width(inner)
	for _, para := range d.spec.Body {
		if d.theme != nil {
			para = d.theme.BodyText(para)
		}
		lines = append(lines, strings.Split(wrap.Render(para), "\n")...)
	}

	if d.spec.Input != nil {
		lines = append(lines, "")
		caret := ""
		if d.field {
			caret = "█"
		}
		label := d.spec.Input.Label + ": [ " + d.value + caret + " ]"
		if d.theme != nil {
			label = d.theme.LabelText(d.spec.Input.Label) + ": [ " + d.theme.BodyText(d.value+caret) + " ]"
		}
		lines = append(lines, padRight(label, inner))
	}

	lines = append(lines, "")
	lines = append(lines, padLeft(d.buttonRow(), inner))
	lines = append(lines, "")
	hint := "tab move · enter confirm · esc cancel"
	if d.theme != nil {
		hint = d.theme.HintText(hint)
	}
	lines = append(lines, hint)
	return lines
}

func (d *Dialog) buttonRow() string {
	parts := make([]string, len(d.spec.Buttons))
	for i, b := range d.spec.Buttons {
		st := lipgloss.NewStyle()
		if b.Danger {
			if d.theme != nil {
				st = d.theme.ErrStyle
			} else {
				st = st.Foreground(lipgloss.Color("9"))
			}
		}
		if i == d.sel {
			if d.theme != nil {
				st = d.theme.SelectedStyle
			} else {
				st = st.Reverse(true).Bold(true)
			}
		}
		parts[i] = st.Render("[ " + b.Label + " ]")
	}
	return strings.Join(parts, "  ")
}

// padRight pads s to w display cells (ANSI-aware) with spaces.
func padRight(s string, w int) string {
	if gap := w - lipgloss.Width(s); gap > 0 {
		return s + strings.Repeat(" ", gap)
	}
	return clip(s, w)
}

// padLeft pads s to w display cells, right-aligned.
func padLeft(s string, w int) string {
	if gap := w - lipgloss.Width(s); gap > 0 {
		return strings.Repeat(" ", gap) + s
	}
	return clip(s, w)
}
