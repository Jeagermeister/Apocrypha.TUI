// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors
//
// Headless smoke tests (no TTY): render matrix + navigation + mouse.
// Asserts the frame contract: exactly h rows, every row ≤ w cells —
// any violation means wrapping/corruption on a real alt screen.

package main

import (
	"strconv"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

func sized(t *testing.T, w, h int) *model {
	t.Helper()
	m := newModel()
	_ = m.Init() // sets the startup toast without running its sleep-cmd
	m.toast = "" // most tests want the jobs segment, not the toast
	m.Update(tea.WindowSizeMsg{Width: w, Height: h})
	return m
}

func assertFrame(t *testing.T, m *model, ctx string) {
	t.Helper()
	v := m.View()
	lines := strings.Split(v.Content, "\n")
	if len(lines) != m.h {
		t.Fatalf("%s: frame has %d rows, want %d", ctx, len(lines), m.h)
	}
	for i, l := range lines {
		if w := lipgloss.Width(l); w > m.w {
			t.Fatalf("%s: row %d is %d cells wide (max %d): %q", ctx, i, w, m.w, l)
		}
	}
	if !v.AltScreen {
		t.Fatalf("%s: alt screen not requested", ctx)
	}
}

var testStacks = [][]stackEntry{
	{{scr: scrHome, gi: -1, li: -1}},
	{{scr: scrGames, gi: -1, li: -1}},
	{{scr: scrGame, gi: 0, li: -1}},
	{{scr: scrGame, gi: 0, li: -1}, {scr: scrMods, gi: 0, li: 0}},
	{{scr: scrGame, gi: 0, li: -1}, {scr: scrMods, gi: 0, li: 0}, {scr: scrRevisions, gi: 0, li: 0}},
	{{scr: scrLibrary, gi: -1, li: -1}},
	{{scr: scrDownloads, gi: -1, li: -1}},
	{{scr: scrSettings, gi: -1, li: -1}},
}

func TestRenderMatrix(t *testing.T) {
	sizes := [][2]int{{80, 24}, {94, 26}, {100, 28}, {110, 30}, {140, 40}, {200, 50}}
	for _, shape := range []shapeKind{shapeStack, shapeSidebar, shapeHybrid} {
		for _, variant := range []styleVariant{styleCompact, styleStandard, styleHeavy} {
			for _, pal := range allPalettes {
				for _, sz := range sizes {
					for si, stack := range testStacks {
						m := sized(t, sz[0], sz[1])
						m.shape, m.variant, m.pal = shape, variant, pal
						m.th = newTheme(variant, pal)
						m.stack = append([]stackEntry(nil), stack...)
						for focus := 0; focus < 2; focus++ {
							m.focusSide = focus == 1 && m.sideVisibleNow()
							assertFrame(t, m, "shape="+shape.label()+" variant="+variant.label()+
								" theme="+pal.label()+
								" size="+strconv.Itoa(sz[0])+"x"+strconv.Itoa(sz[1])+
								" stack#"+strconv.Itoa(si)+" focusSide="+strconv.Itoa(focus))
						}
						// move cursors around, then re-render
						lst := m.lst(m.top().scr)
						lst.cur = m.screenLen() // past end → render must clamp
						assertFrame(t, m, "clamped-cursor")
					}
				}
			}
		}
	}
}

func TestOverlaysRender(t *testing.T) {
	m := sized(t, 120, 32)
	m.stack = []stackEntry{{scr: scrGame, gi: 0, li: -1}, {scr: scrMods, gi: 0, li: 0}}

	m.openPalette()
	assertFrame(t, m, "palette")
	m.palette.query = "app"
	assertFrame(t, m, "palette-filtered")
	m.palette.query = "zzz-no-match"
	assertFrame(t, m, "palette-empty")
	m.overlay = ovNone

	m.overlay = ovHelp
	assertFrame(t, m, "help")
	m.overlay = ovNone

	m.applyDialog() // pending changes exist in fake data
	if m.dialog == nil {
		t.Fatal("apply dialog did not open")
	}
	assertFrame(t, m, "apply-dialog")
	m.dialog = nil

	m.newLoadoutDialog(0) // input dialog
	if m.dialog == nil || m.dialog.input == nil {
		t.Fatal("new-loadout dialog did not open with input")
	}
	assertFrame(t, m, "input-dialog")
	// type into the input
	for _, r := range "Test Loadout" {
		m.Update(tea.KeyPressMsg{Text: string(r), Code: r})
	}
	if *m.dialog.input != "Test Loadout" {
		t.Fatalf("input = %q", *m.dialog.input)
	}
	m.dialog = nil

	idx := m.libIndices()
	m.modDetailDialog(idx[0])
	assertFrame(t, m, "detail-dialog")
	m.dialog = nil

	m.stack = []stackEntry{{scr: scrGames, gi: -1, li: -1}}
	m.Update(tea.WindowSizeMsg{Width: 40, Height: 12}) // below minimum
	assertFrame(t, m, "too-small")

	m.Update(tea.WindowSizeMsg{Width: 120, Height: 32})
	m.toast = "✓ Applied Vanilla+ — rev 43"
	assertFrame(t, m, "toast-status")
}

func TestKeyboardNavigation(t *testing.T) {
	m := sized(t, 120, 32)
	key := func(code rune) tea.KeyPressMsg { return tea.KeyPressMsg{Code: code} }
	text := func(s string) tea.KeyPressMsg { return tea.KeyPressMsg{Text: s, Code: []rune(s)[0]} }

	if m.top().scr != scrHome {
		t.Fatalf("start screen = %v", m.top().scr)
	}
	// Home → enter → game overview
	m.Update(key(tea.KeyEnter))
	if m.top().scr != scrGame {
		t.Fatalf("after enter on Home: %v", m.top().scr)
	}
	// game → down + enter → mods of second loadout
	m.Update(key(tea.KeyDown))
	m.Update(key(tea.KeyEnter))
	if m.top().scr != scrMods || m.top().li != 1 {
		t.Fatalf("after enter on loadout 2: %v li=%d", m.top().scr, m.top().li)
	}
	// esc pops back
	m.Update(key(tea.KeyEscape))
	if m.top().scr != scrGame {
		t.Fatalf("after esc: %v", m.top().scr)
	}
	// space toggles a mod on the mods screen
	m.Update(key(tea.KeyEnter)) // back into mods (loadout 2)
	lst := m.lst(scrMods)
	lst.cur = 0
	_, l := m.curLoadout()
	before := l.mods[0].enabled
	m.Update(text(" "))
	if l.mods[0].enabled == before {
		t.Fatal("space did not toggle mod")
	}
	// ctrl+p opens palette, esc closes
	m.Update(tea.KeyPressMsg{Code: 'p', Mod: tea.ModCtrl})
	if m.overlay != ovPalette {
		t.Fatal("ctrl+p did not open palette")
	}
	m.Update(key(tea.KeyEscape))
	if m.overlay != ovNone {
		t.Fatal("esc did not close palette")
	}
	// F1 opens help
	m.Update(key(tea.KeyF1))
	if m.overlay != ovHelp {
		t.Fatal("F1 did not open help")
	}
	m.Update(key(tea.KeyEscape))
	// library filter: / then type then enter
	m.gotoRoot(stackEntry{scr: scrLibrary, gi: -1, li: -1})
	m.Update(text("/"))
	if !m.filtering {
		t.Fatal("/ did not start filtering")
	}
	m.Update(text("s"))
	m.Update(text("k"))
	m.Update(text("y"))
	if got := len(m.libIndices()); got == 0 || got >= len(m.library) {
		t.Fatalf("filter 'sky' matched %d items", got)
	}
	m.Update(key(tea.KeyEnter))
	if m.filtering {
		t.Fatal("enter did not end filtering")
	}
	m.Update(key(tea.KeyEscape))
	if m.filter != "" {
		t.Fatal("esc did not clear filter")
	}
	// F8 cycles layout, F7 style, F6 theme
	shape0, variant0, pal0 := m.shape, m.variant, m.pal
	m.Update(key(tea.KeyF8))
	m.Update(key(tea.KeyF7))
	m.Update(key(tea.KeyF6))
	if m.shape == shape0 || m.variant == variant0 || m.pal == pal0 {
		t.Fatal("look toggles did not cycle")
	}
	// tab moves focus to sidebar when visible
	m.shape, m.variant, m.pal = shapeSidebar, styleStandard, pal0
	m.th = newTheme(m.variant, m.pal)
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 32})
	m.Update(key(tea.KeyTab))
	if !m.focusSide {
		t.Fatal("tab did not focus sidebar")
	}
	m.Update(key(tea.KeyDown))
	m.Update(key(tea.KeyEnter))
	if m.focusSide {
		t.Fatal("enter on sidebar item did not move focus to content")
	}
}

func TestMouse(t *testing.T) {
	m := sized(t, 120, 32)
	m.shape = shapeSidebar
	m.th = newTheme(m.variant, m.pal)
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 32})
	m.gotoRoot(stackEntry{scr: scrLibrary, gi: -1, li: -1})
	m.View() // populate lay

	// click a library row → selects; click again → opens detail dialog
	top := m.lay.rows.top
	if m.lay.rows.idxAtY == nil {
		t.Fatal("no row region recorded")
	}
	m.Update(tea.MouseClickMsg{X: m.lay.bodyX + 5, Y: top + 2, Button: tea.MouseLeft})
	if m.lst(scrLibrary).cur != m.lay.rows.hit(top+2) {
		t.Fatal("click did not select row")
	}
	m.Update(tea.MouseClickMsg{X: m.lay.bodyX + 5, Y: top + 2, Button: tea.MouseLeft})
	if m.dialog == nil {
		t.Fatal("second click did not open detail")
	}
	m.dialog = nil

	// wheel scrolls content list
	cur := m.lst(scrLibrary).cur
	m.Update(tea.MouseWheelMsg{X: m.lay.bodyX + 5, Y: top, Button: tea.MouseWheelDown})
	if m.lst(scrLibrary).cur != cur+1 {
		t.Fatal("wheel down did not move cursor")
	}

	// click a sidebar item
	sideY := m.lay.sideTop + 1 // first MENU item (Home)
	m.Update(tea.MouseClickMsg{X: 3, Y: sideY, Button: tea.MouseLeft})
	if !m.focusSide || m.sideCursor != m.lay.sideYs[1] {
		t.Fatalf("sidebar click: focus=%v cursor=%d", m.focusSide, m.sideCursor)
	}
	m.Update(tea.MouseClickMsg{X: 3, Y: sideY, Button: tea.MouseLeft})
	if m.top().scr != scrHome {
		t.Fatalf("sidebar double-click did not navigate: %v", m.top().scr)
	}
	assertFrame(t, m, "after-mouse")
}

func TestApplyFlow(t *testing.T) {
	m := sized(t, 120, 32)
	m.stack = []stackEntry{{scr: scrGame, gi: 0, li: -1}, {scr: scrMods, gi: 0, li: 0}}
	_, l := m.curLoadout()
	rev0 := l.rev
	if l.pendingCount() == 0 {
		t.Fatal("fake data should have pending changes")
	}
	m.applyDialog()
	if m.dialog == nil {
		t.Fatal("no dialog")
	}
	// select Apply (default sel=1) and confirm
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.dialog != nil {
		t.Fatal("dialog did not close")
	}
	if l.rev != rev0+1 || l.pendingCount() != 0 {
		t.Fatalf("apply did not commit: rev=%d pending=%d", l.rev, l.pendingCount())
	}
	if m.games[0].applied != 0 {
		t.Fatal("applied badge not set")
	}
	if m.toast == "" {
		t.Fatal("no toast after apply")
	}
}

func TestLibraryFilters(t *testing.T) {
	m := sized(t, 120, 32)
	m.gotoRoot(stackEntry{scr: scrLibrary, gi: -1, li: -1})
	text := func(s string) tea.KeyPressMsg { return tea.KeyPressMsg{Text: s, Code: []rune(s)[0]} }

	total := len(m.library)
	if got := len(m.libIndices()); got != total {
		t.Fatalf("unfiltered: %d indices, want %d", got, total)
	}

	// g cycles the game filter: All → first game → … → All
	m.Update(text("g"))
	if m.libGame == "" {
		t.Fatal("g did not set a game filter")
	}
	for _, i := range m.libIndices() {
		if m.library[i].game != m.libGame {
			t.Fatalf("game filter %q leaked item %q (%q)", m.libGame, m.library[i].name, m.library[i].game)
		}
	}
	games := m.libGames()
	for range games { // cycle through every game back to All
		m.Update(text("g"))
	}
	if m.libGame != "" {
		t.Fatalf("game filter did not wrap to All (got %q)", m.libGame)
	}

	// i cycles the installed filter
	m.Update(text("i"))
	if m.libStatus != "installed" {
		t.Fatalf("i: status = %q", m.libStatus)
	}
	for _, i := range m.libIndices() {
		if m.library[i].installed == 0 {
			t.Fatal("installed filter leaked a not-installed item")
		}
	}
	m.Update(text("i")) // → not installed
	for _, i := range m.libIndices() {
		if m.library[i].installed > 0 {
			t.Fatal("not-installed filter leaked an installed item")
		}
	}
	m.Update(text("i")) // → all
	if m.libStatus != "" || len(m.libIndices()) != total {
		t.Fatal("installed filter did not wrap to all")
	}

	// o cycles the sort; "name" must come out alphabetically
	m.Update(text("o"))
	if m.libSort != "name" {
		t.Fatalf("o: sort = %q", m.libSort)
	}
	idx := m.libIndices()
	for j := 1; j < len(idx); j++ {
		if m.library[idx[j-1]].name > m.library[idx[j]].name {
			t.Fatalf("name sort out of order at %d: %q > %q", j, m.library[idx[j-1]].name, m.library[idx[j]].name)
		}
	}

	// game filter + text filter combine
	m.Update(text("g")) // → first game
	m.Update(text("/"))
	m.Update(text("p"))
	m.Update(text("a"))
	m.Update(text("t"))
	m.Update(text("c"))
	m.Update(text("h"))
	for _, i := range m.libIndices() {
		md := m.library[i]
		if md.game != m.libGame {
			t.Fatal("combined: wrong game")
		}
		if !strings.Contains(strings.ToLower(md.game+" "+md.name+" "+md.version+" "+md.source), "patch") {
			t.Fatalf("combined: %q does not match 'patch'", md.name)
		}
	}

	// filters must not break the frame contract at any size
	for _, sz := range [][2]int{{80, 24}, {120, 32}, {200, 50}} {
		m.Update(tea.WindowSizeMsg{Width: sz[0], Height: sz[1]})
		assertFrame(t, m, "library-filtered")
	}
}

func TestPaintedPalettes(t *testing.T) {
	for _, pal := range allPalettes {
		m := sized(t, 110, 30)
		m.pal = pal
		m.th = newTheme(m.variant, pal)
		m.gotoRoot(stackEntry{scr: scrLibrary, gi: -1, li: -1})
		v := m.View()
		if pal == palDark || pal == palLight {
			if m.th.bgSeq != "" {
				t.Fatalf("%s: default palettes must keep the terminal background", pal.label())
			}
			continue
		}
		// every row of a full-bleed palette starts with its bg sequence
		for i, l := range strings.Split(v.Content, "\n") {
			if !strings.HasPrefix(l, m.th.bgSeq) && !strings.HasPrefix(l, m.th.statusSeq) {
				t.Fatalf("%s: row %d not painted: %q", pal.label(), i, l[:min(24, len(l))])
			}
		}
		assertFrame(t, m, "palette="+pal.label())
	}
}
