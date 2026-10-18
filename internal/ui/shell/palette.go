// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package shell

import (
	"sort"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/theme"
)

// Command is one palette entry: every action in the app is reachable through
// the palette (00-Shell-Chrome §Global keys, D-UI-11).
type Command struct {
	ID    string
	Title string
}

// Palette is the Ctrl+P command palette with a subsequence fuzzy filter.
type Palette struct {
	all    []Command
	filter string
	match  []Command
	sel    int
	off    int
	done   bool
	chosen string
	theme  *theme.Theme
}

// NewPalette builds a palette over the given commands.
func NewPalette(cmds []Command) *Palette {
	p := &Palette{all: cmds}
	p.recompute()
	return p
}

// Title implements Overlay.
func (p *Palette) Title() string { return "Command palette" }

// Done implements Overlay.
func (p *Palette) Done() bool { return p.done }

// Chosen returns the selected command id (valid once Done and not cancelled).
func (p *Palette) Chosen() (string, bool) { return p.chosen, p.chosen != "" }

// Filter returns the current filter text.
func (p *Palette) Filter() string { return p.filter }

// Matches returns the current filtered commands (for tests).
func (p *Palette) Matches() []Command { return p.match }

// SetTheme opts the palette into the design system.
func (p *Palette) SetTheme(th *theme.Theme) { p.theme = th }

// Update implements Overlay.
func (p *Palette) Update(msg tea.Msg) (Overlay, tea.Cmd) {
	key, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return p, nil
	}
	switch k := key.String(); k {
	case "esc":
		p.done = true
	case "enter":
		if p.sel >= 0 && p.sel < len(p.match) {
			p.chosen = p.match[p.sel].ID
		}
		p.done = true
	case "up", "k", "ctrl+p":
		p.move(-1)
	case "down", "j":
		p.move(1)
	case "backspace":
		if p.filter != "" {
			p.filter = dropLastRune(p.filter)
			p.recompute()
		}
	default:
		if key.Text != "" {
			p.filter += key.Text
			p.recompute()
		}
	}
	return p, nil
}

func (p *Palette) move(d int) {
	if len(p.match) == 0 {
		return
	}
	p.sel = ((p.sel+d)%len(p.match) + len(p.match)) % len(p.match)
}

// recompute refilters and re-ranks the commands.
func (p *Palette) recompute() {
	if p.filter == "" {
		p.match = append([]Command(nil), p.all...)
	} else {
		type scored struct {
			c     Command
			score int
			idx   int
		}
		var hits []scored
		for i, c := range p.all {
			if score, ok := fuzzyScore(p.filter, c.Title); ok {
				hits = append(hits, scored{c, score, i})
			}
		}
		sort.SliceStable(hits, func(i, j int) bool {
			if hits[i].score != hits[j].score {
				return hits[i].score < hits[j].score
			}
			return hits[i].idx < hits[j].idx
		})
		p.match = make([]Command, len(hits))
		for i, h := range hits {
			p.match[i] = h.c
		}
	}
	if p.sel >= len(p.match) {
		p.sel = len(p.match) - 1
	}
	if p.sel < 0 {
		p.sel = 0
	}
	p.off = 0
}

// fuzzyScore reports whether pattern is a subsequence of s (case-insensitive)
// and a rough score (lower is better: earlier start, tighter matches win).
func fuzzyScore(pattern, s string) (int, bool) {
	p := strings.ToLower(pattern)
	t := strings.ToLower(s)
	if p == "" {
		return 0, true
	}
	pi := 0
	start := -1
	prev := -1
	gaps := 0
	for ti := 0; ti < len(t) && pi < len(p); ti++ {
		if t[ti] == p[pi] {
			if start < 0 {
				start = ti
			}
			if prev >= 0 {
				gaps += ti - prev - 1
			}
			prev = ti
			pi++
		}
	}
	if pi < len(p) {
		return 0, false
	}
	return start*2 + gaps, true
}

// View implements Overlay.
func (p *Palette) View(width, height int) string {
	title, cursor := styleOverlayTitle.Render("Command palette"), "> "+p.filter+"█"
	if p.theme != nil {
		title = p.theme.HeadingText("Command palette")
		cursor = p.theme.AccentStyle.Render("> ") + p.theme.BodyText(p.filter) + p.theme.AccentStyle.Render("█")
	}
	body := []string{title}
	body = append(body, cursor)
	if height <= len(body) {
		return padFrame(body, width, height)
	}
	if len(p.match) == 0 {
		body = append(body, "  (no matches)")
		return padFrame(body, width, height)
	}
	rows := height - len(body)
	// Window the list around the selection (doc 16:57-59). Without this,
	// `down` moves an invisible selection and enter runs an unseen command.
	if p.sel < p.off {
		p.off = p.sel
	}
	if p.sel >= p.off+rows {
		p.off = p.sel - rows + 1
	}
	if maxOff := len(p.match) - rows; p.off > maxOff {
		p.off = maxOff
	}
	if p.off < 0 {
		p.off = 0
	}
	for i := p.off; i < len(p.match) && i < p.off+rows; i++ {
		line := "  " + p.match[i].Title
		if i == p.sel {
			if p.theme != nil {
				line = p.theme.SelectedStyle.Render(padRight("▸ "+p.match[i].Title, width))
			} else {
				line = styleSelected.Render(padRight("▸ "+p.match[i].Title, width))
			}
		}
		body = append(body, line)
	}
	return padFrame(body, width, height)
}
