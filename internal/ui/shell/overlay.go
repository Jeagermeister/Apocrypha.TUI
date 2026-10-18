// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package shell

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/theme"
)

// Overlay is a full-content modal surface: the palette, the help sheet, the
// jobs panel, the message log, and (later) the login/FOMOD/collection wizards
// are all Overlays (D-UI-2: the overlay host is the second of the two modal
// primitives). An overlay reports Done when it wants the host to close it.
type Overlay interface {
	Update(msg tea.Msg) (Overlay, tea.Cmd)
	// View renders into exactly height rows, each ≤ width cells.
	View(width, height int) string
	Title() string
	Done() bool
}

// OverlayHost holds at most one overlay at a time (18-Dialogs: surfaces never
// stack).
type OverlayHost struct{ cur Overlay }

// Active reports whether an overlay is open.
func (h *OverlayHost) Active() bool { return h.cur != nil }

// Current returns the open overlay (nil when none).
func (h *OverlayHost) Current() Overlay { return h.cur }

// Open replaces any current overlay.
func (h *OverlayHost) Open(o Overlay) { h.cur = o }

// Close dismisses the current overlay.
func (h *OverlayHost) Close() { h.cur = nil }

// Update routes a message to the current overlay and closes it when it reports
// Done.
func (h *OverlayHost) Update(msg tea.Msg) tea.Cmd {
	if h.cur == nil {
		return nil
	}
	o, cmd := h.cur.Update(msg)
	h.cur = o
	if h.cur.Done() {
		h.cur = nil
	}
	return cmd
}

// TextOverlay is a scrollable list of plain-text lines — the help sheet and the
// message log.
type TextOverlay struct {
	title string
	lines []string
	off   int
	done  bool
	theme *theme.Theme
}

// NewTextOverlay builds a scrollable overlay.
func NewTextOverlay(title string, lines []string) *TextOverlay {
	return &TextOverlay{title: title, lines: lines}
}

// Title implements Overlay.
func (o *TextOverlay) Title() string { return o.title }

// Done implements Overlay.
func (o *TextOverlay) Done() bool { return o.done }

// Update implements Overlay (scroll + esc to close).
func (o *TextOverlay) Update(msg tea.Msg) (Overlay, tea.Cmd) {
	key, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return o, nil
	}
	switch key.String() {
	case "esc", "q":
		o.done = true
	case "up", "k":
		o.scroll(-1)
	case "down", "j":
		o.scroll(1)
	case "pgup", "pageup":
		o.scroll(-10)
	case "pgdn", "pgdown", "pagedown":
		o.scroll(10)
	case "home", "g":
		o.off = 0
	case "end", "G":
		o.off = len(o.lines)
	}
	return o, nil
}

func (o *TextOverlay) scroll(d int) {
	o.off += d
	if o.off < 0 {
		o.off = 0
	}
	if o.off > len(o.lines) {
		o.off = len(o.lines)
	}
}

// SetLines replaces the overlay's content (the message log refreshes live).
func (o *TextOverlay) SetLines(lines []string) { o.lines = lines }

// SetTheme opts the overlay into the design system.
func (o *TextOverlay) SetTheme(th *theme.Theme) { o.theme = th }

// View implements Overlay.
func (o *TextOverlay) View(width, height int) string {
	title, divider := styleOverlayTitle.Render(o.title),
		styleOverlayDim.Render(strings.Repeat("─", maxInt(0, width)))
	if o.theme != nil {
		title = o.theme.HeadingText(o.title)
		divider = o.theme.Divider(maxInt(0, width))
	}
	body := make([]string, 0, height)
	body = append(body, title)
	if height > 1 {
		body = append(body, divider)
	}
	start := o.off
	end := start + height - len(body)
	if end > len(o.lines) {
		end = len(o.lines)
	}
	for i := start; i < end; i++ {
		body = append(body, clip(o.lines[i], width))
	}
	return padFrame(body, width, height)
}

var (
	styleOverlayTitle = lipgloss.NewStyle().Bold(true)
	styleOverlayDim   = lipgloss.NewStyle().Faint(true)
	styleSelected     = lipgloss.NewStyle().Reverse(true)
)

// padFrame pads lines to exactly height rows, each ≤ width cells.
func padFrame(lines []string, width, height int) string {
	out := make([]string, 0, height)
	for _, l := range lines {
		if len(out) == height {
			break
		}
		out = append(out, clip(l, width))
	}
	for len(out) < height {
		out = append(out, "")
	}
	return strings.Join(out, "\n")
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
