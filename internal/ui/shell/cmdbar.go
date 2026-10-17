// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package shell

import (
	"strings"

	"charm.land/lipgloss/v2"
)

// RenderCmdBar composes the command bar (00-Shell-Chrome §Anatomy): the
// contextual `key action · …` hints on the left and the permanent global trio
// on the right. Contextual hints shed from their end first — left-first
// truncation — and always yield before the globals (D-UI-8/11).
func RenderCmdBar(width int, hints []Hint) string {
	if width <= 0 {
		return ""
	}
	right := FormatHints(GlobalHints)
	if lipgloss.Width(right) >= width {
		return clip(right, width)
	}
	avail := width - lipgloss.Width(right) - 1 // leave at least one gap
	left := FormatHints(hints)
	for lipgloss.Width(left) > avail && len(hints) > 0 {
		hints = hints[:len(hints)-1]
		left = FormatHints(hints)
	}
	gap := width - lipgloss.Width(left) - lipgloss.Width(right)
	if gap < 1 {
		gap = 1
	}
	return clip(left+strings.Repeat(" ", gap)+right, width)
}

// FormatHints renders hints as `key action · key action`.
func FormatHints(hints []Hint) string {
	parts := make([]string, len(hints))
	for i, h := range hints {
		if h.Key == "" {
			parts[i] = h.Action
		} else {
			parts[i] = h.Key + " " + h.Action
		}
	}
	return strings.Join(parts, " · ")
}
