// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package shell

import (
	"sort"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// Prio is a status-segment priority. Lower = more important; when the line is
// too narrow the highest number yields first (D-UI-3: right-hand segments drop,
// the toast always wins).
type Prio int

// Status segment priorities (D-UI-3, left → right).
const (
	PrioToast Prio = iota
	PrioJobs
	PrioLoadout
	PrioLogin
	PrioRate
	PrioLook
)

// Segment is one status-line segment.
type Segment struct {
	Prio Prio
	Text string
}

const statusSep = " │ "

// RenderStatus composes the status line to fit width, dropping the
// least-important segments (highest Prio) until it fits, then clipping.
func RenderStatus(width int, segs []Segment) string {
	if width <= 0 {
		return ""
	}
	active := make([]Segment, len(segs))
	copy(active, segs)
	sort.SliceStable(active, func(i, j int) bool { return active[i].Prio < active[j].Prio })
	line := joinSegments(active)
	for lipgloss.Width(line) > width && len(active) > 1 {
		active = active[:len(active)-1] // drop the least important
		line = joinSegments(active)
	}
	return clip(line, width)
}

func joinSegments(segs []Segment) string {
	parts := make([]string, len(segs))
	for i, s := range segs {
		parts[i] = s.Text
	}
	return strings.Join(parts, statusSep)
}

// clip truncates s to at most w display cells, ANSI-aware.
func clip(s string, w int) string {
	if w <= 0 {
		return ""
	}
	return ansi.Truncate(s, w, "")
}
