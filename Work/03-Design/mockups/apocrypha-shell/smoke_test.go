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
	"github.com/charmbracelet/x/ansi"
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
	// the bottom row is always the command bar with its global right segment;
	// a row that wrapped inside the content block gets eaten by the frame
	// safety-net clip instead (regression guard for the settings hintW and
	// library tabs-line overflows, D-UI-4). Below the 80×24 floor the polite
	// "too small" message replaces the whole UI — no chrome to check.
	if m.w >= 80 && m.h >= 24 {
		if last := ansi.Strip(lines[len(lines)-1]); !strings.Contains(last, "q quit") {
			t.Fatalf("%s: last row is not the command bar: %q", ctx, last)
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
	{{scr: scrGame, gi: 0, li: -1}, {scr: scrMods, gi: 0, li: 0}, {scr: scrDiagnostics, gi: 0, li: 0}},
	{{scr: scrGame, gi: 0, li: -1}, {scr: scrMods, gi: 0, li: 0}, {scr: scrApplyDiff, gi: 0, li: 0}},
	{{scr: scrGame, gi: 0, li: -1}, {scr: scrMods, gi: 0, li: 0}, {scr: scrRules, gi: 0, li: 0, mi: -1}},
	{{scr: scrLibrary, gi: -1, li: -1}, {scr: scrCollection, gi: -1, li: -1, mi: 0}},
	{{scr: scrGame, gi: 0, li: -1}, {scr: scrMods, gi: 0, li: 0}, {scr: scrGroupFiles, gi: 0, li: 0, mi: 1}},
	{{scr: scrGame, gi: 0, li: -1}, {scr: scrExternal, gi: 0, li: -1, mi: -1}},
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

// key helpers for the wizard tests
func wk(code rune) tea.KeyPressMsg { return tea.KeyPressMsg{Code: code} }
func wt(s string) tea.KeyPressMsg  { return tea.KeyPressMsg{Text: s, Code: []rune(s)[0]} }

func TestWizardOverlays(t *testing.T) {
	m := sized(t, 120, 32)
	m.stack = []stackEntry{{scr: scrGame, gi: 0, li: -1}, {scr: scrMods, gi: 0, li: 0}}

	// --- FOMOD wizard: walk all steps and install ---
	m.openFomod("Bijin Warmaidens")
	assertFrame(t, m, "fomod-step1")
	m.Update(wk(tea.KeyDown)) // move within radio group
	m.Update(wt(" "))         // select "Vanilla styles"
	if !m.fomod.steps[0].groups[0].opts[1].checked {
		t.Fatal("space did not select radio option")
	}
	if m.fomod.steps[0].groups[0].opts[0].checked {
		t.Fatal("radio group allowed two selections")
	}
	m.Update(wk(tea.KeyTab)) // focus buttons
	m.Update(wk(tea.KeyEnter))
	if m.fomod.step != 1 {
		t.Fatalf("next did not advance: step=%d", m.fomod.step)
	}
	assertFrame(t, m, "fomod-step2")
	// cursor starts on the required (locked) option — space must not uncheck it
	m.Update(wt(" "))
	if !m.fomod.steps[1].groups[0].opts[0].checked {
		t.Fatal("required option lost its locked-checked state")
	}
	m.Update(wk(tea.KeyTab))
	m.Update(wk(tea.KeyEnter)) // → step 3
	m.Update(wk(tea.KeyTab))
	m.Update(wk(tea.KeyEnter)) // Install
	if m.overlay != ovNone || m.toast == "" {
		t.Fatal("FOMOD install did not complete")
	}

	// --- login overlay: paste-callback success path ---
	m.loggedIn = false
	m.openLogin()
	assertFrame(t, m, "login-start")
	m.Update(wk(tea.KeyTab)) // → Paste callback button? sel starts 0; tab moves right
	m.login.sel = 2
	m.Update(wk(tea.KeyEnter))
	if m.login.step != "paste" {
		t.Fatalf("login step = %s", m.login.step)
	}
	for _, r := range "nxm://oauth/callback?code=abc123&state=8f3ac1" {
		m.Update(wt(string(r)))
	}
	m.Update(wk(tea.KeyEnter))
	if m.login.step != "success" || !m.loggedIn {
		t.Fatalf("login did not succeed: step=%s loggedIn=%v", m.login.step, m.loggedIn)
	}
	assertFrame(t, m, "login-success")
	m.Update(wk(tea.KeyEnter)) // Close
	if m.overlay != ovNone {
		t.Fatal("login success did not close")
	}
	// error path: bad callback URL
	m.openLogin()
	m.login.step, m.login.sel = "paste", 1
	m.Update(wt("x"))
	m.Update(wk(tea.KeyEnter))
	if m.login.step != "error" && m.login.err == "" {
		t.Fatal("invalid callback did not produce an error")
	}
	assertFrame(t, m, "login-error")
	m.overlay = ovNone

	// --- collection wizard: tabs, bulk download, manual verify, install ---
	m.openCollection()
	assertFrame(t, m, "collection")
	m.Update(wk(tea.KeyRight)) // → optional tab
	if m.coll.tab != 1 {
		t.Fatal("right did not switch tab")
	}
	m.Update(wk(tea.KeyLeft))
	m.Update(wt("d")) // first item is 'downloaded' — no-op, must not crash
	// bulk download: button 1
	m.coll.btns, m.coll.btn = true, 1
	m.Update(wk(tea.KeyEnter))
	dl := 0
	for _, it := range m.coll.items {
		if it.status == "downloading" {
			dl++
		}
	}
	if dl < 2 {
		t.Fatalf("bulk download queued %d items", dl)
	}
	// manual download flow
	manualIdx := -1
	for i, it := range m.coll.items {
		if it.status == "manual" {
			manualIdx = i
			break
		}
	}
	if manualIdx < 0 {
		t.Fatal("no manual item in fake collection")
	}
	m.coll.manual = &manualState{idx: manualIdx}
	assertFrame(t, m, "manual-download")
	for _, r := range "/home/jaeger/Downloads/skse64.7z" {
		m.Update(wt(string(r)))
	}
	m.coll.btn = 2
	m.Update(wk(tea.KeyEnter)) // Verify
	if m.coll.manual != nil || m.coll.items[manualIdx].status != "downloaded" {
		t.Fatal("manual verify did not ingest the file")
	}
	// bad path → mismatch error
	m.coll.manual = &manualState{idx: manualIdx}
	for _, r := range "/tmp/wrong.txt" {
		m.Update(wt(string(r)))
	}
	m.coll.btn = 2
	m.Update(wk(tea.KeyEnter))
	if m.coll.manual == nil || m.coll.manual.err == "" {
		t.Fatal("MD5 mismatch was not reported")
	}
	m.coll.manual = nil
	// install required
	m.coll.btns, m.coll.btn = true, 2
	m.Update(wk(tea.KeyEnter))
	installed := 0
	for _, it := range m.coll.items {
		if it.required && it.status == "installed" {
			installed++
		}
	}
	if installed < 2 {
		t.Fatalf("install required produced %d installed", installed)
	}
	m.overlay = ovNone

	// --- jobs panel: pause/resume/cancel ---
	m.openJobs()
	assertFrame(t, m, "jobs")
	n0 := len(m.jobs)
	m.Update(wt(" ")) // pause/resume first job
	m.Update(wt("x")) // cancel it
	if len(m.jobs) != n0-1 {
		t.Fatal("x did not cancel the job")
	}
	m.Update(wk(tea.KeyEscape))
	if m.overlay != ovNone {
		t.Fatal("esc did not close jobs")
	}

	// --- welcome tour: walk all four steps, theme preview applies live ---
	pal0 := m.pal
	m.openWelcome()
	assertFrame(t, m, "welcome-0")
	m.Update(wk(tea.KeyEnter)) // → storage
	m.Update(wk(tea.KeyEnter)) // → theme
	m.Update(wk(tea.KeyDown))  // live theme preview
	if m.pal == pal0 {
		t.Fatal("welcome theme step did not apply a live preview")
	}
	assertFrame(t, m, "welcome-2")
	m.Update(wk(tea.KeyEnter)) // → done
	m.Update(wk(tea.KeyEnter)) // Finish
	if m.overlay != ovNone {
		t.Fatal("welcome did not finish")
	}
	m.setTheme(pal0)

	// --- message log ---
	m.openMessages()
	assertFrame(t, m, "messages")
	m.Update(wk(tea.KeyDown))
	m.Update(wk(tea.KeyPgDown))
	m.Update(wk(tea.KeyEscape))
	if m.overlay != ovNone {
		t.Fatal("esc did not close message log")
	}

	// all overlays must hold the frame contract at the minimum size
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	m.openFomod("Bijin Warmaidens")
	assertFrame(t, m, "fomod-80x24")
	m.overlay = ovNone
	m.openLogin()
	assertFrame(t, m, "login-80x24")
	m.overlay = ovNone
	m.openCollection()
	assertFrame(t, m, "collection-80x24")
	m.overlay = ovNone
	m.openJobs()
	assertFrame(t, m, "jobs-80x24")
	m.overlay = ovNone
	m.openWelcome()
	assertFrame(t, m, "welcome-80x24")
	m.overlay = ovNone
	m.openMessages()
	assertFrame(t, m, "messages-80x24")
}

func TestDiagnosticsAndDiffScreens(t *testing.T) {
	m := sized(t, 120, 32)
	m.stack = []stackEntry{{scr: scrGame, gi: 0, li: -1}, {scr: scrMods, gi: 0, li: 0}}

	// F5 from mods pushes diagnostics
	m.Update(wk(tea.KeyF5))
	if m.top().scr != scrDiagnostics {
		t.Fatalf("F5 did not push diagnostics: %v", m.top().scr)
	}
	all := len(m.diagIndices())
	m.Update(wt("s")) // severity → error
	if m.diagSev != "error" {
		t.Fatalf("s did not cycle severity: %q", m.diagSev)
	}
	if got := len(m.diagIndices()); got >= all {
		t.Fatalf("error filter returned %d of %d", got, all)
	}
	assertFrame(t, m, "diagnostics-filtered")
	m.Update(wk(tea.KeyEnter)) // detail dialog
	if m.dialog == nil {
		t.Fatal("enter did not open the diagnostic detail")
	}
	assertFrame(t, m, "diagnostic-detail")
	m.dialog = nil
	m.Update(wk(tea.KeyEscape)) // back to mods

	// apply dialog → Show diff pushes the diff screen
	m.applyDialog()
	m.dialog.sel = 1 // Show diff
	m.Update(wk(tea.KeyEnter))
	if m.top().scr != scrApplyDiff {
		t.Fatalf("Show diff did not push apply-diff: %v", m.top().scr)
	}
	vis0 := len(m.diffVisible())
	// collapse the first directory
	m.lst(scrApplyDiff).cur = 0
	m.Update(wk(tea.KeyEnter))
	if !m.diffCollapsed[0] {
		t.Fatal("enter did not collapse the root directory")
	}
	if len(m.diffVisible()) >= vis0 {
		t.Fatal("collapse did not reduce visible nodes")
	}
	assertFrame(t, m, "diff-collapsed")
	m.Update(wk(tea.KeyEnter)) // expand again
	if m.diffCollapsed[0] {
		t.Fatal("enter did not expand the directory")
	}
	// F9 from the diff screen opens the apply dialog
	m.Update(wk(tea.KeyF9))
	if m.dialog == nil {
		t.Fatal("F9 on diff screen did not open apply dialog")
	}
}

func TestSession4Screens(t *testing.T) {
	m := sized(t, 120, 32)
	m.stack = []stackEntry{{scr: scrGame, gi: 0, li: -1}, {scr: scrMods, gi: 0, li: 0}}

	// --- rules: F3 from mods, load-order moves, conflicts tab, winner cycle, report ---
	m.Update(wk(tea.KeyF3))
	if m.top().scr != scrRules {
		t.Fatalf("F3 did not push rules: %v", m.top().scr)
	}
	m.lst(scrRules).cur = 5
	before := m.loadOrder[5].name
	m.Update(wt("["))
	if m.loadOrder[4].name != before || m.lst(scrRules).cur != 4 {
		t.Fatal("[ did not move the plugin up")
	}
	m.Update(wt("]"))
	if m.loadOrder[5].name != before {
		t.Fatal("] did not move the plugin back down")
	}
	assertFrame(t, m, "rules-loadorder")
	m.Update(wk(tea.KeyRight))
	if m.rulesTab != 1 {
		t.Fatal("right did not switch to conflicts tab")
	}
	w0 := m.conflicts[0].mods[0]
	m.lst(scrRules).cur = 0
	m.Update(wt("w"))
	if m.conflicts[0].mods[0] == w0 {
		t.Fatal("w did not cycle the conflict winner")
	}
	assertFrame(t, m, "rules-conflicts")
	m.Update(wk(tea.KeyEnter))
	if m.dialog == nil {
		t.Fatal("enter did not open the conflict report")
	}
	assertFrame(t, m, "conflict-dialog")
	m.dialog = nil
	m.Update(wk(tea.KeyLeft))
	if m.rulesTab != 0 {
		t.Fatal("left did not switch back to load order")
	}
	m.Update(wk(tea.KeyEscape))
	if m.top().scr != scrMods {
		t.Fatal("esc did not pop back to mods")
	}

	// --- group files: v from mods, collapse, preview dialog ---
	m.lst(scrMods).cur = 1
	m.Update(wt("v"))
	if m.top().scr != scrGroupFiles || m.top().mi != 1 {
		t.Fatalf("v did not push group files with mod index: %+v", m.top())
	}
	assertFrame(t, m, "group-files")
	m.lst(scrGroupFiles).cur = 0
	m.Update(wk(tea.KeyEnter))
	if !m.gfCollapsed[0] {
		t.Fatal("enter did not collapse the root directory")
	}
	m.Update(wk(tea.KeyEnter))
	if m.gfCollapsed[0] {
		t.Fatal("enter did not expand the root directory")
	}
	m.lst(scrGroupFiles).cur = 3 // steelhelmet.nif in the fully expanded tree
	m.Update(wk(tea.KeyEnter))
	if m.dialog == nil {
		t.Fatal("enter on a file did not open the preview")
	}
	assertFrame(t, m, "file-preview")
	m.dialog = nil
	m.Update(wk(tea.KeyEscape))

	// --- library collections tab → collection detail → actions ---
	m.gotoRoot(stackEntry{scr: scrLibrary, gi: -1, li: -1})
	m.lst(scrLibrary).cur, m.lst(scrLibrary).off = 0, 0
	m.Update(wk(tea.KeyRight))
	if m.libTab != 1 {
		t.Fatal("right did not switch to the collections tab")
	}
	assertFrame(t, m, "library-collections")
	m.Update(wk(tea.KeyEnter))
	if m.top().scr != scrCollection {
		t.Fatal("enter did not open the collection detail")
	}
	assertFrame(t, m, "collection-detail")
	m.lst(scrCollection).cur = 1 // update action (status: update available)
	m.Update(wk(tea.KeyEnter))
	if m.dialog == nil {
		t.Fatal("update action did not open a confirm dialog")
	}
	m.Update(wk(tea.KeyEnter)) // default sel = Update
	if m.collections[0].rev != 18 || m.collections[0].status != "installed" {
		t.Fatalf("update did not apply: r%d %s", m.collections[0].rev, m.collections[0].status)
	}
	m.lst(scrCollection).cur = 0 // toggle action
	m.Update(wk(tea.KeyEnter))
	if m.collections[0].status != "disabled" {
		t.Fatalf("toggle did not disable: %s", m.collections[0].status)
	}
	m.Update(wk(tea.KeyEnter))
	if m.collections[0].status != "disabled" && m.collections[0].status != "installed" {
		t.Fatal("toggle produced an invalid status")
	}

	// --- external changes: F3 from game, ingest/keep/preview ---
	m.gotoRoot(stackEntry{scr: scrGame, gi: 0, li: -1})
	m.Update(wk(tea.KeyF3))
	if m.top().scr != scrExternal {
		t.Fatalf("F3 on game did not push external changes: %v", m.top().scr)
	}
	assertFrame(t, m, "external")
	m.Update(wt("i"))
	if m.dialog == nil {
		t.Fatal("i did not open the ingest dialog")
	}
	assertFrame(t, m, "ingest-dialog")
	m.dialog = nil
	m.Update(wt("x"))
	if m.dialog == nil {
		t.Fatal("x did not open the keep dialog")
	}
	m.dialog = nil
	m.Update(wk(tea.KeyEnter))
	if m.dialog == nil {
		t.Fatal("enter did not open the file preview")
	}
	m.dialog = nil

	// --- frame contract at the minimum size for every new screen ---
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	for _, st := range [][]stackEntry{
		{{scr: scrGame, gi: 0, li: -1}, {scr: scrMods, gi: 0, li: 0}, {scr: scrRules, gi: 0, li: 0, mi: -1}},
		{{scr: scrLibrary, gi: -1, li: -1}, {scr: scrCollection, gi: -1, li: -1, mi: 0}},
		{{scr: scrGame, gi: 0, li: -1}, {scr: scrMods, gi: 0, li: 0}, {scr: scrGroupFiles, gi: 0, li: 0, mi: 1}},
		{{scr: scrGame, gi: 0, li: -1}, {scr: scrExternal, gi: 0, li: -1, mi: -1}},
	} {
		m.stack = st
		assertFrame(t, m, "session4-80x24")
	}
}

func TestGlobalOverlayKeys(t *testing.T) {
	m := sized(t, 120, 32)
	m.Update(tea.KeyPressMsg{Code: 'j', Mod: tea.ModCtrl})
	if m.overlay != ovJobs {
		t.Fatal("ctrl+j did not open jobs")
	}
	assertFrame(t, m, "jobs-open")
	m.overlay = ovNone
	m.Update(tea.KeyPressMsg{Code: 'l', Mod: tea.ModCtrl})
	if m.overlay != ovMessages {
		t.Fatal("ctrl+l did not open message log")
	}
	m.overlay = ovNone

	// help sheet scrolls at short heights and closes on esc
	m.Update(tea.WindowSizeMsg{Width: 90, Height: 24})
	m.Update(wk(tea.KeyF1))
	if m.overlay != ovHelp {
		t.Fatal("F1 did not open help")
	}
	assertFrame(t, m, "help-90x24")
	m.Update(wk(tea.KeyPgDown))
	if m.helpOff <= 0 {
		t.Fatal("pgdn did not scroll the help sheet")
	}
	assertFrame(t, m, "help-scrolled")
	m.Update(wk(tea.KeyEscape))
	if m.overlay != ovNone || m.helpOff != 0 {
		t.Fatal("esc did not close/reset help")
	}

	// modal focus trap: q must NOT quit while a wizard overlay is open
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 32})
	m.openCollection()
	_, cmd := m.Update(wt("q"))
	if cmd != nil {
		t.Fatal("q quit while collection overlay was open (focus trap broken)")
	}
}
