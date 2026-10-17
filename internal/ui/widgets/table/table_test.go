// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package table

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// sliceSource is the in-memory paged source: it owns filtering + ordering (as a
// production SQL source would) and records how much the widget asked for, so
// tests can prove virtualization.
type sliceSource struct {
	rows [][]string

	countCalls int
	pageCalls  int
	maxLimit   int // largest Page limit ever requested
	rowsServed int // total rows returned across all Page calls
}

func (s *sliceSource) Count(_ context.Context, q Query) (int, error) {
	s.countCalls++
	return len(s.view(q)), nil
}

func (s *sliceSource) Page(_ context.Context, q Query, offset, limit int) ([]Row, error) {
	s.pageCalls++
	if limit > s.maxLimit {
		s.maxLimit = limit
	}
	all := s.view(q)
	if offset >= len(all) {
		return nil, nil
	}
	end := offset + limit
	if end > len(all) {
		end = len(all)
	}
	out := make([]Row, 0, end-offset)
	for _, r := range all[offset:end] {
		out = append(out, Row(r))
	}
	s.rowsServed += len(out)
	return out, nil
}

func (s *sliceSource) view(q Query) [][]string {
	rows := s.rows
	if q.Filter != "" {
		f := strings.ToLower(q.Filter)
		var fl [][]string
		for _, r := range rows {
			for _, c := range r {
				if strings.Contains(strings.ToLower(c), f) {
					fl = append(fl, r)
					break
				}
			}
		}
		rows = fl
	}
	if q.Sort >= 0 {
		idx := q.Sort
		rows = append([][]string(nil), rows...) // copy before sorting
		sort.SliceStable(rows, func(i, j int) bool {
			a, b := cellAt(rows[i], idx), cellAt(rows[j], idx)
			if q.Desc {
				return a > b
			}
			return a < b
		})
	}
	return rows
}

func cellAt(r []string, i int) string {
	if i < len(r) {
		return r[i]
	}
	return ""
}

func makeRows(n int) [][]string {
	out := make([][]string, n)
	for i := range out {
		name := fmt.Sprintf("row-%05d", i)
		if i == 4242 {
			name = "needle-mod"
		}
		out[i] = []string{fmt.Sprintf("%d", i), name, fmt.Sprintf("%d B", (i%99+1)*1000)}
	}
	return out
}

func cols3() []Column {
	return []Column{
		{Title: "#", Width: 6, Right: true},
		{Title: "Name", Width: 0}, // flexible
		{Title: "Size", Width: 8, Right: true},
	}
}

func downKey() tea.KeyPressMsg { return tea.KeyPressMsg{Code: tea.KeyDown} }
func runeKey(r rune) tea.KeyPressMsg {
	return tea.KeyPressMsg{Text: string(r), Code: r}
}

func newSized(t *testing.T, rows, w, h int) (*Model, *sliceSource) {
	t.Helper()
	src := &sliceSource{rows: makeRows(rows)}
	m := New(cols3(), src)
	m.SetSize(w, h)
	return m, src
}

// TestVirtualization — the spike's core claim: the widget asks the source only
// for a small buffer (3× the viewport), never for the dataset; a move the
// buffer already covers needs no query, and Render never touches the source.
func TestVirtualization(t *testing.T) {
	m, src := newSized(t, 10000, 40, 8) // vis = 8-1 = 7, buffer = 21
	if m.Total() != 10000 {
		t.Fatalf("total = %d, want 10000", m.Total())
	}
	if m.vis != 7 {
		t.Fatalf("vis = %d, want 7", m.vis)
	}
	const wantBuf = 21
	if src.maxLimit != wantBuf {
		t.Fatalf("first fetch limit = %d, want the buffer size %d", src.maxLimit, wantBuf)
	}
	if len(m.buf) != wantBuf {
		t.Fatalf("cached buffer = %d rows, want %d (never the whole dataset)", len(m.buf), wantBuf)
	}

	before := src.pageCalls
	_ = m.Render()
	if src.pageCalls != before {
		t.Fatalf("Render queried the source (%d -> %d)", before, src.pageCalls)
	}

	for i := 0; i < 3; i++ { // cursor 0 -> 3, inside the buffer
		m.Update(downKey())
	}
	if m.Selected() != 3 || m.off != 0 {
		t.Fatalf("selected/off = %d/%d, want 3/0", m.Selected(), m.off)
	}
	if src.pageCalls != before {
		t.Fatalf("a buffered move refetched (%d -> %d)", before, src.pageCalls)
	}

	// 100 further moves cost at most ~one fetch per viewport, not one per key
	for i := 0; i < 100; i++ {
		m.Update(downKey())
	}
	if m.Selected() != 103 {
		t.Fatalf("selected = %d, want 103", m.Selected())
	}
	if got := src.pageCalls - before; got > 100/m.vis+2 {
		t.Fatalf("100 moves issued %d fetches (want <= %d)", got, 100/m.vis+2)
	}
	if src.maxLimit != wantBuf {
		t.Fatalf("later fetch limit grew to %d, want %d", src.maxLimit, wantBuf)
	}
	if len(m.buf) > wantBuf {
		t.Fatalf("cached %d rows, want <= %d", len(m.buf), wantBuf)
	}
}

// TestEndFetchesOnlyLastBuffer — jumping to the end of 10k rows materializes
// one buffer, not the table.
func TestEndFetchesOnlyLastBuffer(t *testing.T) {
	m, src := newSized(t, 10000, 40, 8)
	src.pageCalls, src.rowsServed, src.maxLimit = 0, 0, 0

	m.Update(runeKey('G'))
	if m.Selected() != 9999 {
		t.Fatalf("selected = %d, want 9999", m.Selected())
	}
	if m.off != 9993 {
		t.Fatalf("off = %d, want 9993", m.off)
	}
	if src.rowsServed != 21 {
		t.Fatalf("served %d rows to jump to the end, want 21 (one buffer)", src.rowsServed)
	}
	if got := m.bufAt(9999); got == nil || got[0] != "9999" {
		t.Fatalf("last row not in buffer: %v", got)
	}
	if len(m.buf) != 21 {
		t.Fatalf("buffer = %d rows, want 21", len(m.buf))
	}
}

// TestFullScrollStaysBounded — scrolling the whole 10k table never pulls the
// dataset into the widget and never requests more than one buffer per fetch.
func TestFullScrollStaysBounded(t *testing.T) {
	m, src := newSized(t, 10000, 40, 8)
	src.pageCalls, src.rowsServed, src.maxLimit = 0, 0, 0

	for m.Selected() < 9999 {
		m.Update(tea.KeyPressMsg{Code: tea.KeyPgDown})
		if len(m.buf) > 21 {
			t.Fatalf("cached %d rows > buffer 21 mid-scroll", len(m.buf))
		}
	}
	if src.maxLimit > 21 {
		t.Fatalf("max Page limit = %d > buffer 21", src.maxLimit)
	}
	if want := 10000/m.vis + 2; src.pageCalls > want {
		t.Fatalf("page calls = %d, want <= %d (one buffer per viewport)", src.pageCalls, want)
	}
}

// TestFrameContract — exactly h rows, each ≤ w cells, at assorted sizes
// (the app frame contract, D-UI-4).
func TestFrameContract(t *testing.T) {
	for _, sz := range [][2]int{{80, 24}, {40, 8}, {20, 3}, {12, 1}, {200, 50}, {6, 2}} {
		w, h := sz[0], sz[1]
		m, _ := newSized(t, 100, w, h)
		m.Update(runeKey('G'))
		lines := strings.Split(m.Render(), "\n")
		if len(lines) != h {
			t.Fatalf("%dx%d: %d rows, want %d", w, h, len(lines), h)
		}
		for i, l := range lines {
			if got := lipgloss.Width(l); got > w {
				t.Fatalf("%dx%d: row %d is %d cells: %q", w, h, i, got, ansi.Strip(l))
			}
		}
	}
}

// TestSortCycle — `s` cycles the sort column then back to natural; `S` flips
// direction; the source observes the query.
func TestSortCycle(t *testing.T) {
	m, _ := newSized(t, 100, 40, 8)
	if m.Query().Sort != -1 {
		t.Fatalf("initial sort = %d, want -1", m.Query().Sort)
	}
	for _, want := range []int{0, 1, 2, -1} { // 3 columns, then natural
		m.Update(runeKey('s'))
		if got := m.Query().Sort; got != want {
			t.Fatalf("sort after cycle = %d, want %d", got, want)
		}
	}
	m.Update(runeKey('S'))
	if !m.Query().Desc {
		t.Fatal("S did not set descending")
	}
}

// TestFilter — SetFilter re-queries through the source and re-clamps selection.
func TestFilter(t *testing.T) {
	m, src := newSized(t, 10000, 40, 8)
	m.Update(runeKey('G')) // select the last row, then filter to 1

	m.SetFilter("needle")
	if m.Total() != 1 {
		t.Fatalf("filtered total = %d, want 1", m.Total())
	}
	if m.Selected() != 0 || m.off != 0 {
		t.Fatalf("after filter selected/off = %d/%d, want 0/0", m.Selected(), m.off)
	}
	if len(m.buf) != 1 || m.buf[0][1] != "needle-mod" {
		t.Fatalf("filtered window = %v, want the single needle row", m.buf)
	}
	_ = src

	m.SetFilter("")
	if m.Total() != 10000 {
		t.Fatalf("cleared total = %d, want 10000", m.Total())
	}
}

// TestEmpty — an empty source renders the placeholder and selects nothing.
func TestEmpty(t *testing.T) {
	m := New(cols3(), &sliceSource{})
	m.SetSize(40, 8)
	if m.Total() != 0 || m.Selected() != -1 {
		t.Fatalf("empty: total=%d selected=%d, want 0/-1", m.Total(), m.Selected())
	}
	if !strings.Contains(ansi.Strip(m.Render()), "(no rows)") {
		t.Fatalf("empty render = %q, want the placeholder", ansi.Strip(m.Render()))
	}
}

func BenchmarkRender10k(b *testing.B) {
	src := &sliceSource{rows: makeRows(10000)}
	m := New(cols3(), src)
	m.SetSize(120, 40)
	m.Update(runeKey('G'))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = m.Render()
	}
}

func BenchmarkScroll10k(b *testing.B) {
	src := &sliceSource{rows: makeRows(10000)}
	m := New(cols3(), src)
	m.SetSize(120, 40)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		m.Update(downKey())
	}
}
