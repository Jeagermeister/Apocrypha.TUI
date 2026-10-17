// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

// Package tree is the collapsible tree widget from the D4/2.1 spike gate
// (Plan 03 Phase 2.1). It backs the file-tree surfaces: the apply-diff tree
// (12-Apply-Diff), group files (14-Group-Files), and the conflict tree
// (13-Rules).
//
// Unlike the table (paged, windowed from a Source), a tree's data is already
// in memory — flattening it is a cheap O(nodes) walk, so windowing is purely a
// render-cost concern: View materializes only `h` rows even for a 10k-node
// tree. Flatten honours each node's Expanded state, so collapse/expand is just
// a re-flatten plus a cursor re-clamp.
//
// Contract: View renders exactly h rows, each ≤ w cells (D-UI-4).
package tree

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// Node is a tree node. Expanded controls whether its children are visible.
type Node struct {
	Text     string
	Expanded bool
	Children []*Node
}

// Leaf reports whether the node has no children.
func (n *Node) Leaf() bool { return len(n.Children) == 0 }

// Styles carries the widget's lipgloss styles.
type Styles struct {
	Cursor lipgloss.Style
	Marker lipgloss.Style
}

// DefaultStyles returns the spike's terminal-colour default styles.
func DefaultStyles() Styles {
	return Styles{
		Cursor: lipgloss.NewStyle().Reverse(true),
		Marker: lipgloss.NewStyle().Faint(true),
	}
}

type flatRow struct {
	node  *Node
	depth int
}

// Model is the tree widget (a tea.Model, driven headlessly in tests).
type Model struct {
	roots []*Node
	st    Styles

	rows   []flatRow
	cursor int // index into rows, -1 when empty
	off    int // first visible flattened row

	w, h int
}

// New builds a tree over the given roots.
func New(roots []*Node) *Model {
	m := &Model{roots: roots, st: DefaultStyles(), cursor: -1}
	m.flatten()
	return m
}

// SetStyles swaps the widget's styles.
func (m *Model) SetStyles(s Styles) { m.st = s }

// SetSize sets the render box and re-clamps the cursor/scrolling.
func (m *Model) SetSize(w, h int) {
	m.w, m.h = w, h
	m.clamp()
}

// Init implements tea.Model.
func (m *Model) Init() tea.Cmd { return nil }

// Update implements tea.Model: resizes plus tree navigation/expansion keys.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.SetSize(msg.Width, msg.Height)
	case tea.KeyPressMsg:
		m.handleKey(msg.String())
	}
	return m, nil
}

func (m *Model) handleKey(k string) {
	switch k {
	case "up", "k":
		m.move(-1)
	case "down", "j":
		m.move(1)
	case "pgup", "pageup":
		m.move(-(m.h - 1))
	case "pgdn", "pgdown", "pagedown":
		m.move(m.h - 1)
	case "home", "g":
		m.selectRow(0)
	case "end", "G":
		m.selectRow(len(m.rows) - 1)
	case "right", "l", "enter":
		m.expand()
	case "left", "h":
		m.collapse()
	}
}

// Selected returns the selected node, or nil when empty.
func (m *Model) Selected() *Node {
	if m.cursor < 0 || m.cursor >= len(m.rows) {
		return nil
	}
	return m.rows[m.cursor].node
}

// expand opens the selected node (or is a no-op on a leaf).
func (m *Model) expand() {
	n := m.Selected()
	if n == nil || n.Leaf() || n.Expanded {
		return
	}
	n.Expanded = true
	m.reflattenKeepingCursor()
}

// collapse closes the selected node, or jumps to its parent when already
// closed (the conventional tree behaviour).
func (m *Model) collapse() {
	if m.cursor < 0 || m.cursor >= len(m.rows) {
		return
	}
	n := m.rows[m.cursor].node
	if !n.Leaf() && n.Expanded {
		n.Expanded = false
		m.reflattenKeepingCursor()
		return
	}
	// already collapsed/leaf: move to the parent (nearest preceding shallower row)
	depth := m.rows[m.cursor].depth
	for i := m.cursor - 1; i >= 0; i-- {
		if m.rows[i].depth < depth {
			m.selectRow(i)
			return
		}
	}
}

// reflattenKeepingCursor re-walks the tree after an expand/collapse and keeps
// the selection on the same node.
func (m *Model) reflattenKeepingCursor() {
	sel := m.Selected()
	m.flatten()
	m.cursor = 0
	for i := range m.rows {
		if m.rows[i].node == sel {
			m.cursor = i
			break
		}
	}
	m.clamp()
}

// flatten rebuilds the visible row list (DFS honouring Expanded).
func (m *Model) flatten() {
	m.rows = m.rows[:0]
	var walk func(nodes []*Node, depth int)
	walk = func(nodes []*Node, depth int) {
		for _, n := range nodes {
			m.rows = append(m.rows, flatRow{node: n, depth: depth})
			if n.Expanded && !n.Leaf() {
				walk(n.Children, depth+1)
			}
		}
	}
	walk(m.roots, 0)
}

func (m *Model) move(delta int) {
	if len(m.rows) == 0 || delta == 0 {
		return
	}
	m.selectRow(m.cursor + delta)
}

func (m *Model) selectRow(i int) {
	if len(m.rows) == 0 {
		m.cursor = -1
		return
	}
	if i < 0 {
		i = 0
	}
	if i > len(m.rows)-1 {
		i = len(m.rows) - 1
	}
	m.cursor = i
	m.scrollToCursor()
}

func (m *Model) scrollToCursor() {
	vis := m.h
	if vis <= 0 {
		return
	}
	if m.cursor < m.off {
		m.off = m.cursor
	}
	if m.cursor >= m.off+vis {
		m.off = m.cursor - vis + 1
	}
	m.clampOff()
}

// clamp re-ranges the cursor after a flatten/size change and scrolls it in.
func (m *Model) clamp() {
	if len(m.rows) == 0 {
		m.cursor, m.off = -1, 0
		return
	}
	if m.cursor < 0 {
		m.cursor = 0
	}
	if m.cursor > len(m.rows)-1 {
		m.cursor = len(m.rows) - 1
	}
	m.scrollToCursor()
}

func (m *Model) clampOff() {
	if m.off < 0 {
		m.off = 0
	}
	if maxOff := len(m.rows) - m.h; m.off > maxOff {
		m.off = maxOff
	}
	if m.off < 0 {
		m.off = 0
	}
}

// View implements tea.Model.
func (m *Model) View() tea.View { return tea.NewView(m.Render()) }

// Render returns the widget's frame (exactly h rows, each ≤ w cells).
func (m *Model) Render() string {
	if m.h <= 0 || m.w <= 0 {
		return ""
	}
	lines := make([]string, 0, m.h)
	end := m.off + m.h
	if end > len(m.rows) {
		end = len(m.rows)
	}
	for i := m.off; i < end; i++ {
		line := m.renderRow(m.rows[i])
		if i == m.cursor {
			line = m.st.Cursor.Render(line)
		}
		lines = append(lines, line)
	}
	for len(lines) < m.h {
		lines = append(lines, "")
	}
	if len(lines) > m.h {
		lines = lines[:m.h]
	}
	return strings.Join(lines, "\n")
}

// renderRow draws indent + expand/collapse marker + text, clipped to w.
func (m *Model) renderRow(r flatRow) string {
	indent := strings.Repeat("  ", r.depth)
	marker := "  "
	switch {
	case r.node.Leaf():
		marker = "  "
	case r.node.Expanded:
		marker = "▾ "
	default:
		marker = "▸ "
	}
	return ansi.Truncate(indent+marker+r.node.Text, m.w, "")
}
