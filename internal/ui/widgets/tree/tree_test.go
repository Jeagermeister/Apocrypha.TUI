// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package tree

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

func sampleTree() []*Node {
	file1 := &Node{Text: "file1.txt"}
	file2 := &Node{Text: "file2.txt"}
	file3 := &Node{Text: "file3.txt"}
	dirA := &Node{Text: "dirA", Expanded: true, Children: []*Node{file1, file2}}
	dirB := &Node{Text: "dirB", Expanded: false, Children: []*Node{file3}}
	root := &Node{Text: "root", Expanded: true, Children: []*Node{dirA, dirB}}
	return []*Node{root}
}

func downKey() tea.KeyPressMsg { return tea.KeyPressMsg{Code: tea.KeyDown} }
func runeKey(r rune) tea.KeyPressMsg {
	return tea.KeyPressMsg{Text: string(r), Code: r}
}

func texts(m *Model) []string {
	out := make([]string, len(m.rows))
	for i, r := range m.rows {
		out[i] = r.node.Text
	}
	return out
}

func TestFlattenVisibility(t *testing.T) {
	m := New(sampleTree())
	got := strings.Join(texts(m), ",")
	if want := "root,dirA,file1.txt,file2.txt,dirB"; got != want {
		t.Fatalf("visible = %q, want %q (dirB is collapsed)", got, want)
	}
	if d := m.rows[2].depth; d != 2 {
		t.Fatalf("file1 depth = %d, want 2", d)
	}
}

func TestExpandCollapse(t *testing.T) {
	m := New(sampleTree())
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnd}) // select dirB (collapsed)
	if n := m.Selected(); n == nil || n.Text != "dirB" {
		t.Fatalf("selected = %v, want dirB", n)
	}
	m.Update(runeKey('l')) // expand
	if n := m.Selected(); !n.Expanded || len(m.rows) != 6 {
		t.Fatalf("after expand: expanded=%v rows=%d, want true/6", n.Expanded, len(m.rows))
	}
	if last := m.rows[5].node.Text; last != "file3.txt" {
		t.Fatalf("last row = %q, want file3.txt", last)
	}
	m.Update(runeKey('h')) // collapse
	if n := m.Selected(); n.Expanded || len(m.rows) != 5 {
		t.Fatalf("after collapse: expanded=%v rows=%d, want false/5", n.Expanded, len(m.rows))
	}
}

func TestCollapseJumpsToParent(t *testing.T) {
	m := New(sampleTree())
	// select file1.txt (a leaf, index 2) then "left" -> parent dirA (index 1)
	m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	m.Update(runeKey('h'))
	if n := m.Selected(); n == nil || n.Text != "dirA" {
		t.Fatalf("selected = %v, want dirA (collapsed to parent)", n)
	}
}

func TestFrameContract(t *testing.T) {
	for _, sz := range [][2]int{{80, 24}, {40, 8}, {20, 3}, {12, 1}, {6, 2}, {200, 50}} {
		w, h := sz[0], sz[1]
		m := New(sampleTree())
		m.SetSize(w, h)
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

// TestWindowing10k — a 10k-leaf tree renders only its viewport.
func TestWindowing10k(t *testing.T) {
	kids := make([]*Node, 10000)
	for i := range kids {
		kids[i] = &Node{Text: fmt.Sprintf("file-%05d", i)}
	}
	m := New([]*Node{{Text: "root", Expanded: true, Children: kids}})
	if len(m.rows) != 10001 {
		t.Fatalf("visible rows = %d, want 10001", len(m.rows))
	}
	m.SetSize(60, 20)
	lines := strings.Split(m.Render(), "\n")
	if len(lines) != 20 {
		t.Fatalf("rendered %d rows, want the 20-row viewport", len(lines))
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnd})
	if n := m.Selected(); n.Text != "file-09999" {
		t.Fatalf("selected = %q, want file-09999", n.Text)
	}
	if m.off != 10001-20 {
		t.Fatalf("off = %d, want %d", m.off, 10001-20)
	}
	if len(strings.Split(m.Render(), "\n")) != 20 {
		t.Fatalf("post-end render is not one viewport")
	}
}

func BenchmarkTreeRender10k(b *testing.B) {
	kids := make([]*Node, 10000)
	for i := range kids {
		kids[i] = &Node{Text: fmt.Sprintf("file-%05d", i)}
	}
	m := New([]*Node{{Text: "root", Expanded: true, Children: kids}})
	m.SetSize(60, 40)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = m.Render()
	}
}
