// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

// Package table is the virtualized data-table widget produced by the
// D4/2.1 spike gate (Plan 03 Phase 2.1; D4 warning: Bubble Tea v2 ships no
// first-class data table for 10k-row libraries).
//
// The spike's question is narrow: can a hand-rolled widget render a 10k-row
// library from a *paged* source while materializing only a small window — O(1)
// work per keystroke regardless of total row count — and stay testable without
// a terminal? The answer (recorded in D4) is yes. This widget never holds more
// than a few viewports of rows; a Source is a Count plus a windowed Page query,
// so a production source is a single SQLite `ORDER BY … LIMIT … OFFSET …`.
//
// Buffer: the widget fetches a buffer of bufCount = 3×viewport rows and slides
// the visible window inside it, re-querying only when the cursor leaves the
// buffer. This matters because SQLite `OFFSET n` is itself O(n): fetching one
// row per keystroke would make a full scroll O(n²). With the buffer a steady
// scroll issues one query per ~2 viewports, and 10k rows cost the same as 10.
//
// Contract:
//   - View renders exactly h rows (header + window) and every row is clipped
//     to ≤ w display cells — the app frame contract (D-UI-4).
//   - Render reads only the cached buffer; it never queries the Source.
//   - The Source owns ordering/filtering (it is the paged query); the widget
//     owns selection, scroll geometry, and presentation.
package table

import (
	"context"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// sep is the inter-column separator. Column widths + separators fill exactly
// the available width (see widths).
const sep = "  "

// Row is one table row: one cell per column. Cells are plain text; styling is
// the widget's job.
type Row []string

// Column describes one column. Width 0 marks a flexible column that shares the
// leftover width; a positive Width is fixed (shrunk proportionally only when
// fixed columns overflow the frame).
type Column struct {
	Title string
	Width int
	Right bool
}

// Query is the paged-query state. The widget never reads the dataset directly;
// it hands a Query to the Source and receives windows. Sort = -1 means the
// source's natural order (e.g. insertion order).
type Query struct {
	Sort   int // column index; -1 = natural order
	Desc   bool
	Filter string
}

// Source is the paged data provider — the heart of the spike. A production
// Source runs a windowed SQL query; tests use an in-memory slice. It MUST
// honour offset/limit and never be asked for more than the buffer.
type Source interface {
	Count(ctx context.Context, q Query) (int, error)
	Page(ctx context.Context, q Query, offset, limit int) ([]Row, error)
}

// Model is the table widget. It implements tea.Model so screens can embed it,
// but it is driven headlessly in tests (Update/View without a terminal).
type Model struct {
	cols []Column
	src  Source
	q    Query
	st   Styles

	total  int
	cursor int // absolute selected row index, -1 when empty
	off    int // absolute index of the first visible data row
	vis    int // visible data rows (m.h - header rows)

	buf    []Row // cached buffer: buf[i] is absolute row bufOff+i
	bufOff int   // absolute index of buf[0]
	last   int   // Page limit of the most recent fetch (test seam)
	err    error

	w, h int
}

// New builds a table over src with the given columns.
func New(cols []Column, src Source) *Model {
	return &Model{cols: cols, src: src, st: DefaultStyles(), q: Query{Sort: -1}, cursor: -1}
}

// Styles carries the widget's lipgloss styles (theme wiring lands with 2.2's
// theme package; the defaults are terminal-colour safe).
type Styles struct {
	Header lipgloss.Style
	Row    lipgloss.Style
	Cursor lipgloss.Style
	Empty  lipgloss.Style
	Err    lipgloss.Style
}

// DefaultStyles returns the spike's terminal-colour default styles.
func DefaultStyles() Styles {
	return Styles{
		Header: lipgloss.NewStyle().Bold(true),
		Cursor: lipgloss.NewStyle().Reverse(true),
		Empty:  lipgloss.NewStyle().Faint(true),
		Err:    lipgloss.NewStyle().Foreground(lipgloss.Color("9")),
	}
}

// SetStyles swaps the widget's styles (the 2.2 theme hook).
func (m *Model) SetStyles(s Styles) { m.st = s; m.refresh() }

// SetSize sets the render box; the widget refetches its buffer and scrolls the
// cursor back into view.
func (m *Model) SetSize(w, h int) {
	m.w, m.h = w, h
	m.vis = h - 1 // one header row
	if m.vis < 0 {
		m.vis = 0
	}
	m.refresh()
}

// Init implements tea.Model. Nothing to do; the first refresh happens on size.
func (m *Model) Init() tea.Cmd { return nil }

// Update implements tea.Model. It handles resizes and the navigation/sort keys;
// unhandled messages pass through.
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
		m.move(-m.vis)
	case "pgdn", "pgdown", "pagedown":
		m.move(m.vis)
	case "home", "g":
		m.selectRow(0)
	case "end", "G":
		m.selectRow(m.total - 1)
	case "s": // cycle sort column: natural → 0 → 1 → … → natural
		n := len(m.cols)
		if n == 0 {
			return
		}
		m.q.Sort++
		if m.q.Sort >= n {
			m.q.Sort = -1
		}
		m.refresh()
	case "S": // toggle direction
		m.q.Desc = !m.q.Desc
		m.refresh()
	}
}

// SetFilter sets the free-text filter and refetches (text entry is the screen's
// concern — the mockup's library `/` line — so the widget only owns the value).
func (m *Model) SetFilter(f string) {
	if m.q.Filter == f {
		return
	}
	m.q.Filter = f
	m.refresh()
}

// SetQuery replaces the whole query and refetches.
func (m *Model) SetQuery(q Query) { m.q = q; m.refresh() }

// Selected returns the absolute index of the selected row, or -1 when empty.
func (m *Model) Selected() int { return m.cursor }

// Total returns the number of rows matching the current query.
func (m *Model) Total() int { return m.total }

// Query returns the current query (read-only for tests/screens).
func (m *Model) Query() Query { return m.q }

// Refresh re-queries the source and re-clamps the selection. Screens call it
// after mutating the underlying data.
func (m *Model) Refresh() { m.refresh() }

func (m *Model) move(delta int) {
	if m.total == 0 || delta == 0 {
		return
	}
	m.selectRow(m.cursor + delta)
}

// bufCount is the prefetch buffer size: 3 viewports (at least 1).
func (m *Model) bufCount() int {
	if m.vis <= 0 {
		return 0
	}
	return m.vis * 3
}

// buffered reports whether the whole visible window [start, start+n) is already
// inside the cached buffer.
func (m *Model) buffered(start, n int) bool {
	return start >= m.bufOff && start+n <= m.bufOff+len(m.buf)
}

// selectRow clamps the cursor into range, scrolls it into the window, and
// refetches only if the visible window leaves the prefetch buffer.
func (m *Model) selectRow(i int) {
	if m.total == 0 {
		m.cursor = -1
		return
	}
	if i < 0 {
		i = 0
	}
	if i > m.total-1 {
		i = m.total - 1
	}
	if i == m.cursor {
		return
	}
	m.cursor = i
	m.scrollToCursor()
	if m.vis > 0 && !m.buffered(m.off, m.vis) {
		m.fetchBuffer(context.Background())
	}
}

// scrollToCursor keeps the cursor inside [off, off+vis).
func (m *Model) scrollToCursor() {
	if m.vis <= 0 {
		return
	}
	if m.cursor < m.off {
		m.off = m.cursor
	}
	if m.cursor >= m.off+m.vis {
		m.off = m.cursor - m.vis + 1
	}
	m.clampOff()
}

func (m *Model) clampOff() {
	if m.off < 0 {
		m.off = 0
	}
	if maxOff := m.total - m.vis; m.off > maxOff {
		m.off = maxOff
	}
	if m.off < 0 {
		m.off = 0
	}
}

// refresh re-counts, re-clamps, and fetches a fresh buffer.
func (m *Model) refresh() {
	if m.src == nil {
		return
	}
	ctx := context.Background()
	total, err := m.src.Count(ctx, m.q)
	if err != nil {
		m.err = err
		m.total, m.buf, m.bufOff, m.cursor, m.off, m.last = 0, nil, 0, -1, 0, 0
		return
	}
	m.err = nil
	m.total = total
	if total == 0 {
		m.buf, m.bufOff, m.cursor, m.off, m.last = nil, 0, -1, 0, 0
		return
	}
	if m.cursor < 0 || m.cursor > total-1 {
		m.cursor = m.off
		if m.cursor > total-1 {
			m.cursor = total - 1
		}
	}
	// SetSize/refresh must scroll the cursor back into view — its doc
	// comment promised this but only selectRow did it (P2-14).
	m.scrollToCursor()
	m.fetchBuffer(ctx)
}

// fetchBuffer loads bufCount rows starting near the visible window.
func (m *Model) fetchBuffer(ctx context.Context) {
	n := m.bufCount()
	if n == 0 {
		m.buf, m.bufOff, m.last = nil, 0, 0
		return
	}
	start := m.off - m.vis // one viewport of margin above
	if maxStart := m.total - n; start > maxStart {
		start = maxStart
	}
	if start < 0 {
		start = 0
	}
	count := n
	if start+count > m.total {
		count = m.total - start
	}
	if count <= 0 {
		m.buf, m.bufOff, m.last = nil, start, 0
		return
	}
	rows, err := m.src.Page(ctx, m.q, start, count)
	if err != nil {
		m.err = err
		m.buf, m.bufOff, m.last = nil, start, 0
		return
	}
	m.err = nil
	m.buf, m.bufOff, m.last = rows, start, count
}

// View implements tea.Model. It renders the header plus the visible window —
// never more than a few viewports, regardless of Total.
func (m *Model) View() tea.View {
	return tea.NewView(m.Render())
}

// Render returns the widget's frame (exactly h rows, each ≤ w cells).
func (m *Model) Render() string {
	if m.h <= 0 || m.w <= 0 {
		return ""
	}
	widths := m.widths()
	header := m.st.Header.Render(m.renderRow(m.columnTitles(), widths))

	lines := make([]string, 0, m.h)
	lines = append(lines, header)
	if m.err != nil {
		lines = append(lines, m.st.Err.Render("error: "+m.err.Error()))
	} else if m.total == 0 {
		lines = append(lines, m.st.Empty.Render("(no rows)"))
	}
	// the visible window: absolute rows [off, off+vis), sliced from the buffer
	last := m.off + m.vis
	if last > m.total {
		last = m.total
	}
	for abs := m.off; abs < last; abs++ {
		line := m.renderRow(m.bufAt(abs), widths)
		if abs == m.cursor {
			line = m.st.Cursor.Render(line)
		}
		lines = append(lines, line)
	}
	// pad to exactly h rows so embedding screens get a stable frame
	for len(lines) < m.h {
		lines = append(lines, "")
	}
	if len(lines) > m.h {
		lines = lines[:m.h]
	}
	return strings.Join(lines, "\n")
}

// bufAt returns the buffer contents for an absolute row index (nil if it fell
// outside the cached buffer — the render simply shows a blank line).
func (m *Model) bufAt(abs int) Row {
	if i := abs - m.bufOff; i >= 0 && i < len(m.buf) {
		return m.buf[i]
	}
	return nil
}

func (m *Model) columnTitles() []string {
	out := make([]string, len(m.cols))
	for i, c := range m.cols {
		out[i] = c.Title
	}
	return out
}

// renderRow lays cells out at the resolved widths, clipping the joined line to
// the frame width (D-UI-4 no-wrap).
func (m *Model) renderRow(r Row, widths []int) string {
	var b strings.Builder
	for i, w := range widths {
		if i > 0 {
			b.WriteString(sep)
		}
		var cell string
		if i < len(r) {
			cell = r[i]
		}
		b.WriteString(fit(cell, w, m.cols[i].Right))
	}
	return clip(b.String(), m.w)
}

// widths resolves the column widths so that (when possible) fixed widths plus
// equally shared flexible widths plus separators fill the frame exactly.
func (m *Model) widths() []int {
	n := len(m.cols)
	if n == 0 {
		return nil
	}
	out := make([]int, n)
	avail := m.w - len(sep)*(n-1)
	if avail < n {
		avail = n
	}
	fixed, flex := 0, 0
	for i, c := range m.cols {
		if c.Width > 0 {
			out[i] = c.Width
			fixed += c.Width
		} else {
			flex++
		}
	}
	switch {
	case fixed > avail:
		// fixed columns overflow: shrink them proportionally (min 1 cell)
		scale := float64(avail) / float64(fixed)
		used := 0
		lastFixed := -1
		for i, c := range m.cols {
			if c.Width == 0 {
				continue
			}
			out[i] = int(float64(c.Width)*scale + 0.5)
			if out[i] < 1 {
				out[i] = 1
			}
			used += out[i]
			lastFixed = i
		}
		if lastFixed >= 0 && used != avail { // absorb rounding drift
			out[lastFixed] += avail - used
			if out[lastFixed] < 1 {
				out[lastFixed] = 1
			}
		}
	case flex > 0:
		rem := avail - fixed
		base, extra := rem/flex, rem%flex
		if base < 1 {
			base, extra = 1, 0
		}
		for i, c := range m.cols {
			if c.Width != 0 {
				continue
			}
			out[i] = base
			if extra > 0 {
				out[i]++
				extra--
			}
		}
	}
	return out
}

// fit pads/truncates cell to exactly w display cells (right-aligned when right).
func fit(s string, w int, right bool) string {
	if w <= 0 {
		return ""
	}
	s = clip(s, w)
	pad := w - lipgloss.Width(s)
	if pad <= 0 {
		return s
	}
	if right {
		return strings.Repeat(" ", pad) + s
	}
	return s + strings.Repeat(" ", pad)
}

// clip truncates s to at most w display cells, ANSI-aware.
func clip(s string, w int) string {
	if w <= 0 {
		return ""
	}
	return ansi.Truncate(s, w, "")
}
