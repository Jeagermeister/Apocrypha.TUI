// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package shell

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"

	fomodengine "github.com/Jeagermeister/Apocrypha.TUI/internal/games/fomod"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/theme"
)

// FomodSelectionMsg is emitted when the wizard closes. Cancelled means esc was
// pressed and nothing should be installed.
type FomodSelectionMsg struct {
	Selection fomodengine.Selection
	Cancelled bool
}

type fomodRef struct{ group, option int }

// FomodOverlay is the step-walker for one ModuleConfig.xml. The engine owns
// validation/defaults; this type only owns presentation and focus.
type FomodOverlay struct {
	cfg     *fomodengine.Config
	sel     fomodengine.Selection
	modName string
	target  string

	step   int
	cursor int
	btns   bool
	btn    int // 0 cancel · 1 back · 2 next/install
	err    string
	done   bool
	theme  *theme.Theme

	// presetReport is non-nil when a saved preset prefilled this wizard; it
	// drives the notice line (report summary) and disappears on reset.
	presetReport *fomodengine.PresetReport
	defaulted    bool
}

// NewFomodOverlay builds the wizard. A non-empty preset prefills the selection
// (4.4); the restore report is shown above the step body.
func NewFomodOverlay(cfg *fomodengine.Config, modName, target string, preset *fomodengine.Preset) *FomodOverlay {
	o := &FomodOverlay{cfg: cfg, modName: modName, target: target, btn: 2}
	o.sel = cfg.DefaultSelection()
	if preset != nil && !preset.Empty() {
		applied, report := cfg.ApplyPreset(*preset)
		o.sel = applied
		o.presetReport = &report
	}
	return o
}

// Title implements Overlay.
func (o *FomodOverlay) Title() string { return "FOMOD installer" }

// Done implements Overlay.
func (o *FomodOverlay) Done() bool { return o.done }

// Selection returns the current choices (a copy).
func (o *FomodOverlay) Selection() fomodengine.Selection { return o.sel }

// SetTheme opts the wizard into the design system.
func (o *FomodOverlay) SetTheme(th *theme.Theme) { o.theme = th }

func (o *FomodOverlay) flat() []fomodRef {
	if o.cfg == nil || o.step < 0 || o.step >= len(o.cfg.Steps) {
		return nil
	}
	var out []fomodRef
	for gi := range o.cfg.Steps[o.step].Groups {
		for oi := range o.cfg.Steps[o.step].Groups[gi].Options {
			out = append(out, fomodRef{gi, oi})
		}
	}
	return out
}

// Update implements Overlay.
func (o *FomodOverlay) Update(msg tea.Msg) (Overlay, tea.Cmd) {
	key, ok := msg.(tea.KeyPressMsg)
	if !ok || o.done {
		return o, nil
	}
	switch key.String() {
	case "esc":
		o.done = true
		return o, fomodResult(o.sel, true)
	case "tab", "shift+tab":
		o.btns = !o.btns
	case "up", "k":
		if !o.btns {
			o.move(-1)
		}
	case "down", "j":
		if !o.btns {
			o.move(1)
		}
	case "left", "h":
		if o.btns {
			o.btn = clampInt(o.btn-1, 0, 2)
		} else {
			o.focusButtons()
		}
	case "right", "l":
		if o.btns {
			o.btn = clampInt(o.btn+1, 0, 2)
		} else {
			o.focusButtons()
		}
	case "d":
		if !o.btns {
			o.sel = o.cfg.DefaultSelection()
			o.presetReport = nil
			o.defaulted = true
			o.err = ""
		}
	case "space":
		if !o.btns {
			o.toggle()
		}
	case "enter":
		if o.btns {
			return o.activate()
		}
		o.toggle()
	}
	return o, nil
}

func (o *FomodOverlay) move(d int) {
	flat := o.flat()
	if len(flat) == 0 {
		return
	}
	o.cursor = clampInt(o.cursor+d, 0, len(flat)-1)
}

// focusButtons steps from the option list onto the button row, landing on the
// primary action (Next/Install). Arrow keys carry the muscle memory of the
// confirm dialog that opens this wizard — where ←/→ choose the button — and
// Tab is not delivered by every terminal, so ←/→ must reach Install without a
// tab first. Landing on the primary (never Cancel) keeps an accidental press
// harmless: Enter still installs.
func (o *FomodOverlay) focusButtons() {
	o.btns = true
	o.btn = 2
}

func (o *FomodOverlay) toggle() {
	flat := o.flat()
	if o.cursor < 0 || o.cursor >= len(flat) {
		return
	}
	ref := flat[o.cursor]
	g := &o.cfg.Steps[o.step].Groups[ref.group]
	opt := &g.Options[ref.option]
	if !opt.Selectable() || opt.Type == fomodengine.TypeRequired {
		return
	}
	if g.IsRadio() {
		for i := range g.Options {
			o.sel.Steps[o.step].Groups[ref.group].Options[i] = false
		}
		o.sel.Steps[o.step].Groups[ref.group].Options[ref.option] = true
	} else {
		o.sel.Steps[o.step].Groups[ref.group].Options[ref.option] = !o.sel.Steps[o.step].Groups[ref.group].Options[ref.option]
	}
	o.err = ""
}

func (o *FomodOverlay) activate() (Overlay, tea.Cmd) {
	switch o.btn {
	case 0:
		o.done = true
		return o, fomodResult(o.sel, true)
	case 1:
		if o.step > 0 {
			o.step--
			o.cursor, o.btns, o.btn, o.err = 0, false, 2, ""
		}
		return o, nil
	default:
		if err := o.cfg.Validate(o.sel); err != nil {
			o.err = err.Error()
			return o, nil
		}
		if o.step < len(o.cfg.Steps)-1 {
			o.step++
			o.cursor, o.btns, o.btn, o.err = 0, false, 2, ""
			return o, nil
		}
		o.done = true
		return o, fomodResult(o.sel, false)
	}
}

func fomodResult(sel fomodengine.Selection, cancelled bool) tea.Cmd {
	return func() tea.Msg { return FomodSelectionMsg{Selection: sel, Cancelled: cancelled} }
}

// View implements Overlay.
func (o *FomodOverlay) View(width, height int) string {
	th := o.theme
	title := styleOverlayTitle.Render("FOMOD installer — " + o.modName)
	meta := styleOverlayDim.Render(fmt.Sprintf("step %d of %d · target: %s", o.step+1, len(o.cfg.Steps), o.target))
	if th != nil {
		title = th.HeadingText("Fomod installer — " + o.modName)
		meta = th.MetaText(fmt.Sprintf("step %d of %d · target: %s", o.step+1, len(o.cfg.Steps), o.target))
	}
	lines := []string{title, meta}
	if notice := o.presetLine(); notice != "" {
		lines = append(lines, notice)
	}

	progW := 28
	if width-8 < progW {
		progW = maxInt(4, width-8)
	}
	lines = append(lines, o.progress(progW), "")

	pos := 0
	for gi, g := range o.cfg.Steps[o.step].Groups {
		lines = append(lines, o.label(g.Name))
		for oi, opt := range g.Options {
			marker := "( )"
			if !g.IsRadio() {
				marker = "[ ]"
			}
			if o.sel.Steps[o.step].Groups[gi].Options[oi] {
				marker = "(•)"
				if !g.IsRadio() {
					marker = "[✓]"
				}
			}
			name := opt.Name
			if opt.Type == fomodengine.TypeRequired {
				name += "  (Required)"
			}
			if opt.Type == fomodengine.TypeNotUsable {
				name += "  (Unavailable)"
			}
			mark := "  "
			if pos == o.cursor && !o.btns {
				mark = "▸ "
			}
			line := mark + marker + " " + name
			if pos == o.cursor && !o.btns {
				if th != nil {
					line = th.SelectedStyle.Render(padRight(line, width))
				} else {
					line = styleSelected.Render(padRight(line, width))
				}
			}
			lines = append(lines, clip(line, width))
			if pos == o.cursor && opt.Description != "" {
				desc := "      " + opt.Description
				if th != nil {
					desc = "      " + th.MetaText(opt.Description)
				}
				lines = append(lines, clip(desc, width))
			}
			pos++
		}
		lines = append(lines, "")
	}
	if o.err != "" {
		if th != nil {
			lines = append(lines, "  "+th.WarnStyle.Render(o.err))
		} else {
			lines = append(lines, "  "+o.err)
		}
	}
	next := "Next →"
	if o.step == len(o.cfg.Steps)-1 {
		next = "Install ✓"
	}
	buttons := []string{"[ Cancel ]", "[ Back ]", "[ " + next + " ]"}
	for i := range buttons {
		if i == o.btn && o.btns {
			if th != nil {
				buttons[i] = th.SelectedStyle.Render(buttons[i])
			} else {
				buttons[i] = styleSelected.Render(buttons[i])
			}
		}
	}
	lines = append(lines, "", "  "+strings.Join(buttons, "  "), "", o.hint("↑↓ option · space select · d defaults · tab/→ buttons · esc cancel"))
	return padFrame(lines, width, height)
}

// presetLine renders the restore notice (empty when there is nothing to say).
func (o *FomodOverlay) presetLine() string {
	switch {
	case o.presetReport != nil:
		summary := o.presetReport.Summary()
		if o.theme != nil {
			if o.presetReport.Clean() {
				return "  " + o.theme.OKStyle.Render("✓ "+summary)
			}
			return "  " + o.theme.WarnStyle.Render("! "+summary)
		}
		return "  " + summary
	case o.defaulted:
		if o.theme != nil {
			return "  " + o.theme.MetaText("defaults restored")
		}
		return "  defaults restored"
	}
	return ""
}

func (o *FomodOverlay) label(s string) string {
	if o.theme != nil {
		return o.theme.LabelText(s)
	}
	return strings.ToUpper(s)
}

func (o *FomodOverlay) hint(s string) string {
	if o.theme != nil {
		return o.theme.HintText(s)
	}
	return styleOverlayDim.Render(s)
}

func (o *FomodOverlay) progress(width int) string {
	p := float64(o.step+1) / float64(maxInt(1, len(o.cfg.Steps)))
	n := int(p*float64(width) + 0.5)
	if n > width {
		n = width
	}
	bar := thBar(o.theme, n, width)
	if o.theme == nil {
		return "[" + strings.Repeat("█", n) + strings.Repeat("░", width-n) + "]"
	}
	return "[" + bar + "]"
}

func thBar(th *theme.Theme, n, width int) string {
	if th == nil {
		return strings.Repeat("█", n) + strings.Repeat("░", width-n)
	}
	return th.AccentStyle.Render(strings.Repeat("█", n)) + th.FaintStyle.Render(strings.Repeat("░", width-n))
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
