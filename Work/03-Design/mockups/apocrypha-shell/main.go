// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors
//
// Interactive design-review mockup for Apocrypha.TUI (backlog task 2.0).
// Fake data, real navigation. Review toggles:
//
//	F8      cycle shell shape  A stack · B sidebar · C hybrid
//	F7      cycle style        compact · standard · heavy
//	F6      cycle theme        dark · dracula · nord · tokyo night · monokai · light
//	ctrl+P  command palette    F1 help    q quit
//
// This module is deliberately isolated from the main apocrypha-tui module:
// it is a design artifact, not production code, and never imports internal/.

package main

import (
	"flag"
	"fmt"
	"os"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// ---------- model types ----------

type screenID int

const (
	scrHome screenID = iota
	scrGames
	scrGame
	scrMods
	scrRevisions
	scrLibrary
	scrDownloads
	scrSettings
	scrDiagnostics
	scrApplyDiff
	scrRules
	scrCollection
	scrGroupFiles
	scrExternal
)

func (s screenID) label() string {
	switch s {
	case scrHome:
		return "Home"
	case scrGames:
		return "Games"
	case scrGame:
		return "Loadouts"
	case scrMods:
		return "Mods"
	case scrRevisions:
		return "Revisions"
	case scrLibrary:
		return "Library"
	case scrDownloads:
		return "Downloads"
	case scrSettings:
		return "Settings"
	case scrDiagnostics:
		return "Diagnostics"
	case scrApplyDiff:
		return "Apply diff"
	case scrRules:
		return "Rules"
	case scrCollection:
		return "Collection"
	case scrGroupFiles:
		return "Files"
	case scrExternal:
		return "External changes"
	}
	return "?"
}

type stackEntry struct {
	scr screenID
	gi  int // game index, -1 if none
	li  int // loadout index, -1 if none
	mi  int // mod index (scrGroupFiles) / collection index (scrCollection), -1 if none
}

type listState struct{ cur, off int }

type shapeKind int

const (
	shapeStack shapeKind = iota
	shapeSidebar
	shapeHybrid
)

func (s shapeKind) next() shapeKind { return (s + 1) % 3 }

func (s shapeKind) label() string {
	switch s {
	case shapeStack:
		return "A stack"
	case shapeSidebar:
		return "B sidebar"
	default:
		return "C hybrid"
	}
}

type sideItem struct {
	label  string
	indent int
	scr    screenID
	gi, li int
	game   bool
}

type rowRegion struct {
	top    int
	idxAtY []int
	scr    screenID
}

func (r rowRegion) hit(y int) int {
	dy := y - r.top
	if dy < 0 || dy >= len(r.idxAtY) {
		return -1
	}
	return r.idxAtY[dy]
}

type layout struct {
	sideVisible bool
	sideW       int
	sideTop     int
	sideYs      []int
	bodyX       int
	rows        rowRegion
}

type model struct {
	w, h  int
	ready bool

	shape     shapeKind
	variant   styleVariant
	pal       paletteID
	collapsed bool
	th        theme

	stack     []stackEntry
	lists     map[screenID]*listState
	focusSide bool

	sideItems  []sideItem
	sideCursor int
	menuN      int
	expanded   map[int]bool

	filter    string
	filtering bool

	// library filters/sort ("" = default: all games, any status, group by game)
	libGame   string
	libStatus string
	libSort   string

	games     []*game
	library   []libraryMod
	downloads []dlRow
	settings  []settingRow
	activity  []activityRow

	// Session-3 surfaces
	diagnostics   []diagRow
	diagSev       string
	diffNodes     []diffNode
	diffCollapsed map[int]bool
	jobs          []jobRow
	jobsSel       int
	loggedIn      bool
	messages      []msgRow
	msgSel        int
	msgOff        int
	fomod         *fomodState
	login         *loginState
	coll          *collState
	welcome       *welcomeState

	// Session-4 surfaces
	loadOrder   []pluginRow
	conflicts   []conflictRow
	rulesTab    int // 0 load order · 1 file conflicts
	collections []collEntry
	libTab      int // 0 mods · 1 collections
	groupFiles  []diffNode
	gfCollapsed map[int]bool
	extChanges  []extChangeRow

	overlay overlayKind
	palette paletteState
	dialog  *dialogSpec
	helpOff int

	toast    string
	toastSeq int

	lay layout
}

const sideInnerW = 26

func newModel() *model {
	m := &model{
		shape:         shapeHybrid, // D-UI-5: C hybrid is the decided shell shape
		variant:       styleStandard,
		pal:           palDark,
		lists:         map[screenID]*listState{},
		expanded:      map[int]bool{0: true},
		stack:         []stackEntry{{scr: scrHome, gi: -1, li: -1}},
		games:         fakeGames(),
		library:       fakeLibrary(),
		downloads:     fakeDownloads(),
		settings:      fakeSettings(),
		activity:      fakeActivity(),
		diagnostics:   fakeDiagnostics(),
		diffNodes:     fakeDiffTree(),
		diffCollapsed: map[int]bool{},
		jobs:          fakeJobs(),
		loggedIn:      true,
		messages:      fakeMessages(),
		loadOrder:     fakeLoadOrder(),
		conflicts:     fakeConflicts(),
		collections:   fakeCollections(),
		extChanges:    fakeExternalChanges(),
		gfCollapsed:   map[int]bool{},
	}
	m.th = newTheme(m.variant, m.pal)
	m.rebuildSidebar()
	return m
}

func (m *model) Init() tea.Cmd {
	return m.notify("Design mockup — ctrl+P palette · ctrl+J jobs · ctrl+L log · F1 help · F6/F7/F8 look")
}

// ---------- small helpers ----------

func (m *model) lst(s screenID) *listState {
	if m.lists[s] == nil {
		m.lists[s] = &listState{}
	}
	return m.lists[s]
}

func (m *model) top() stackEntry { return m.stack[len(m.stack)-1] }

func (m *model) push(e stackEntry) { m.stack = append(m.stack, e) }

func (m *model) pop() {
	if len(m.stack) > 1 {
		m.stack = m.stack[:len(m.stack)-1]
	}
}

func clampi(v, lo, hi int) int {
	if hi < lo {
		hi = lo
	}
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func repeatLines(s string, n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = s
	}
	return out
}

func trimLastRune(s string) string {
	r := []rune(s)
	if len(r) == 0 {
		return s
	}
	return string(r[:len(r)-1])
}

// ---------- sidebar ----------

func (m *model) rebuildSidebar() {
	m.sideItems = nil
	for _, nav := range []struct {
		label string
		scr   screenID
	}{
		{"Home", scrHome},
		{"Games", scrGames},
		{"Library", scrLibrary},
		{"Downloads", scrDownloads},
	} {
		m.sideItems = append(m.sideItems, sideItem{label: nav.label, scr: nav.scr, gi: -1, li: -1})
	}
	m.menuN = len(m.sideItems)
	for gi, g := range m.games {
		if !g.managed {
			continue
		}
		m.sideItems = append(m.sideItems, sideItem{label: g.name, scr: scrGame, gi: gi, li: -1, game: true})
		if m.expanded[gi] {
			for li, l := range g.loadouts {
				m.sideItems = append(m.sideItems, sideItem{label: l.name, scr: scrMods, gi: gi, li: li, indent: 1})
			}
		}
	}
	m.sideItems = append(m.sideItems, sideItem{label: "Settings", scr: scrSettings, gi: -1, li: -1})
	m.sideCursor = clampi(m.sideCursor, 0, len(m.sideItems)-1)
}

func (m *model) sideVisibleNow() bool {
	switch m.shape {
	case shapeSidebar:
		return m.w >= 94 && !m.collapsed
	case shapeHybrid:
		return m.w >= 110 && !m.collapsed
	}
	return false
}

func (m *model) sideGeom() (total, insetTop, panelW int) {
	padX, borderX, divX := 1, 0, 1
	if m.variant != styleCompact {
		borderX, divX = 1, 0
	}
	panelW = sideInnerW + 2*padX + 2*borderX
	total = panelW + divX
	insetTop = borderX
	return
}

func (m *model) sidebarLines(h int) []string {
	m.lay.sideYs = nil
	var lines []string
	addHeader := func(s string) {
		lines = append(lines, m.th.sideHead.Render(truncPad(s, sideInnerW)))
		m.lay.sideYs = append(m.lay.sideYs, -1)
	}
	addItem := func(i int) {
		it := m.sideItems[i]
		badgeW := 2
		labelW := sideInnerW - 2*it.indent - 2 - badgeW
		badge := ""
		if it.game && it.gi < len(m.games) && m.games[it.gi].applied >= 0 {
			badge = lipgloss.NewStyle().Foreground(m.th.ok).Render("●")
		}
		if it.scr == scrMods && it.gi < len(m.games) && it.li == m.games[it.gi].applied {
			badge = lipgloss.NewStyle().Foreground(m.th.ok).Render("✓")
		}
		if badge != "" {
			labelW-- // keep one cell of air between label and badge
		}
		marker := "  "
		line := strings.Repeat(" ", 2*it.indent) + marker + truncPad(it.label, labelW)
		line = padStyled(line, sideInnerW-badgeW) + badge
		switch {
		case i == m.sideCursor && m.focusSide:
			line = m.th.rowSel.Width(sideInnerW).Render(strings.Repeat(" ", 2*it.indent) + "▸ " + truncPad(it.label, labelW) + strings.Repeat(" ", max(0, sideInnerW-2*it.indent-2-lipgloss.Width(truncPad(it.label, labelW))-lipgloss.Width(badge))) + badge)
		case i == m.sideCursor:
			line = m.th.sideSelBlur.Render(strings.Repeat(" ", 2*it.indent) + "▸ " + truncPad(it.label, labelW))
			line = padStyled(line, sideInnerW-badgeW) + badge
		default:
			line = m.th.sideItem.Render(padStyled(line, sideInnerW))
		}
		lines = append(lines, line)
		m.lay.sideYs = append(m.lay.sideYs, i)
	}
	addHeader("MENU")
	for i := 0; i < m.menuN; i++ {
		addItem(i)
	}
	addHeader("GAMES")
	for i := m.menuN; i < len(m.sideItems)-1; i++ {
		addItem(i)
	}
	addHeader("SYSTEM")
	if len(m.sideItems) > 0 {
		addItem(len(m.sideItems) - 1)
	}
	if len(lines) > h {
		lines = lines[:h]
		m.lay.sideYs = m.lay.sideYs[:min(len(m.lay.sideYs), h)]
	}
	for len(lines) < h {
		lines = append(lines, m.th.sideItem.Render(strings.Repeat(" ", sideInnerW)))
	}
	return lines
}

func (m *model) activateSide() tea.Cmd {
	it := m.sideItems[m.sideCursor]
	switch {
	case it.game:
		m.expanded[it.gi] = true
		m.rebuildSidebar()
		m.gotoRoot(stackEntry{scr: scrGame, gi: it.gi, li: -1})
	case it.scr == scrMods:
		m.gotoRoot(stackEntry{scr: scrGame, gi: it.gi, li: -1}, stackEntry{scr: scrMods, gi: it.gi, li: it.li})
	default:
		m.gotoRoot(stackEntry{scr: it.scr, gi: -1, li: -1})
	}
	m.focusSide = false
	return nil
}

// ---------- chrome ----------

func (m *model) breadcrumb() string {
	t := m.top()
	var segs []string
	if t.gi >= 0 && t.gi < len(m.games) {
		segs = append(segs, m.games[t.gi].short)
	}
	if t.li >= 0 && t.gi < len(m.games) && t.li < len(m.games[t.gi].loadouts) {
		segs = append(segs, m.games[t.gi].loadouts[t.li].name)
	}
	segs = append(segs, t.scr.label())
	var b strings.Builder
	for i, s := range segs {
		if i > 0 {
			b.WriteString(m.th.crumbDim.Render("  ›  "))
		}
		if i == len(segs)-1 {
			b.WriteString(m.th.crumbCur.Render(s))
		} else {
			b.WriteString(m.th.crumbDim.Render(s))
		}
	}
	return b.String()
}

func (m *model) viewHeader() string {
	left := m.th.appTitle.Render("Apocrypha") + "   " + m.breadcrumb()
	right := m.th.headerMeta.Render(fmt.Sprintf("%d games · %d items", m.managedCount(), len(m.library)))
	pad := m.w - lipgloss.Width(left) - lipgloss.Width(right)
	if pad < 1 {
		left = ansi.Truncate(left, max(1, m.w-lipgloss.Width(right)-1), "…")
		pad = m.w - lipgloss.Width(left) - lipgloss.Width(right)
		if pad < 1 {
			pad = 1
		}
	}
	line := left + strings.Repeat(" ", pad) + right
	if m.variant == styleCompact {
		return line
	}
	return lipgloss.JoinVertical(lipgloss.Left, line, m.th.headerRule(m.w))
}

func (m *model) activeDownloads() (n int, first *dlRow) {
	for i := range m.downloads {
		if m.downloads[i].state == "downloading" {
			n++
			if first == nil {
				first = &m.downloads[i]
			}
		}
	}
	return
}

func (m *model) viewStatus() string {
	sep := m.th.meta.Render(" │ ")
	var segs []string
	if m.toast != "" {
		col := m.th.accent
		switch string([]rune(m.toast)[:1]) {
		case "✓":
			col = m.th.ok
		case "!":
			col = m.th.warn
		case "✗":
			col = m.th.errCol
		}
		segs = append(segs, lipgloss.NewStyle().Foreground(col).Bold(true).Render(m.toast))
	} else if n, first := m.activeDownloads(); n > 0 {
		segs = append(segs, lipgloss.NewStyle().Foreground(m.th.accent).Render(
			fmt.Sprintf("⇣ %d active · %d%% · %s", n, int(first.pct*100), first.rate)))
	} else {
		segs = append(segs, m.th.meta.Render("⇣ idle"))
	}
	if _, l := m.curLoadout(); l != nil {
		if n := l.pendingCount(); n > 0 {
			word := "pending changes"
			if n == 1 {
				word = "pending change"
			}
			segs = append(segs, lipgloss.NewStyle().Foreground(m.th.warn).Render(fmt.Sprintf("%s · %d %s", l.name, n, word)))
		} else {
			segs = append(segs, lipgloss.NewStyle().Foreground(m.th.ok).Render(fmt.Sprintf("%s ● rev %d", l.name, l.rev)))
		}
	}
	if m.loggedIn {
		segs = append(segs, m.th.meta.Render("⚡ Jaeger (premium)"))
	} else {
		segs = append(segs, lipgloss.NewStyle().Foreground(m.th.warn).Render("⚡ not logged in"))
	}
	rightFull := m.th.meta.Render(fmt.Sprintf("rl 180/200 · %s · %s · %s", m.shape.label(), m.variant.label(), m.pal.label()))
	rightShort := m.th.meta.Render(fmt.Sprintf("%s · %s · %s", m.shape.label(), m.variant.label(), m.pal.label()))
	fits := func(l, r string) bool { return lipgloss.Width(l)+lipgloss.Width(r)+3 <= m.w }
	left := strings.Join(segs, sep)
	right := rightFull
	if !fits(left, right) {
		right = rightShort
	}
	// drop the least important left segments (login first) before truncating
	for !fits(left, right) && len(segs) > 1 {
		segs = segs[:len(segs)-1]
		left = strings.Join(segs, sep)
	}
	if !fits(left, right) {
		left = ansi.Truncate(left, max(1, m.w-lipgloss.Width(right)-3), "…")
	}
	pad := m.w - lipgloss.Width(left) - lipgloss.Width(right) - 2
	if pad < 1 {
		pad = 1
	}
	inner := " " + left + strings.Repeat(" ", pad) + right
	if lipgloss.Width(inner) > m.w {
		inner = ansi.Truncate(inner, m.w, "")
	}
	return m.th.statusBar.Width(m.w).Render(inner)
}

type hint struct{ key, desc string }

func (m *model) renderHints(hs []hint) string {
	parts := make([]string, 0, len(hs))
	for _, h := range hs {
		parts = append(parts, m.th.cmdKey.Render(h.key)+" "+m.th.cmdText.Render(h.desc))
	}
	return strings.Join(parts, m.th.cmdText.Render(" · "))
}

func (m *model) viewCmdBar() string {
	var left []hint
	if m.filtering {
		left = []hint{{"type", "filter"}, {"enter", "done"}, {"esc", "clear"}}
	} else if m.sideVisibleNow() && m.focusSide {
		left = []hint{{"↑↓", "move"}, {"→", "expand"}, {"←", "collapse"}, {"enter", "open"}, {"tab", "content"}}
	} else {
		switch m.top().scr {
		case scrHome:
			left = []hint{{"enter", "open game"}}
		case scrGames:
			left = []hint{{"enter", "open/manage"}, {"x", "unmanage"}}
		case scrGame:
			left = []hint{{"enter", "open loadout"}, {"F2", "new loadout"}, {"F3", "external"}, {"F5", "diagnostics"}, {"x", "unmanage"}}
		case scrMods:
			left = []hint{{"space", "toggle"}, {"F9", "apply"}, {"F10", "launch"}, {"F4", "revisions"}, {"F5", "diagnostics"}, {"F3", "rules"}, {"v", "files"}}
		case scrRevisions:
			left = []hint{{"enter", "view diff"}, {"F5", "diagnostics"}}
		case scrLibrary:
			if m.libTab == 1 {
				left = []hint{{"enter", "open"}, {"←→", "mods/collections"}}
			} else {
				left = []hint{{"enter", "details"}, {"←→", "mods/collections"}, {"g", "game"}, {"i", "installed"}, {"o", "sort"}, {"/", "filter"}}
			}
		case scrDownloads:
			left = []hint{{"space", "pause/resume"}, {"x", "cancel"}}
		case scrSettings:
			left = []hint{{"enter", "change value"}}
		case scrDiagnostics:
			left = []hint{{"enter", "details"}, {"s", "severity filter"}}
		case scrApplyDiff:
			left = []hint{{"enter", "expand/collapse"}, {"F9", "apply"}}
		case scrRules:
			if m.rulesTab == 0 {
				left = []hint{{"←→", "tab"}, {"[ ]", "move plugin"}}
			} else {
				left = []hint{{"←→", "tab"}, {"enter", "conflict report"}, {"w", "cycle winner"}}
			}
		case scrCollection:
			left = []hint{{"enter", "run action"}}
		case scrGroupFiles:
			left = []hint{{"enter", "preview / expand"}}
		case scrExternal:
			left = []hint{{"enter", "preview"}, {"i", "ingest all"}, {"x", "keep all"}}
		}
		if len(m.stack) > 1 || m.sideVisibleNow() {
			left = append(left, hint{"esc", "back"})
		}
	}
	right := m.renderHints([]hint{{"F1", "help"}, {"ctrl+P", "palette"}, {"q", "quit"}})
	l, r := m.renderHints(left), right
	pad := m.w - lipgloss.Width(l) - lipgloss.Width(r) - 2
	if pad < 1 {
		l = ansi.Truncate(l, max(1, m.w-lipgloss.Width(r)-3), "")
		pad = m.w - lipgloss.Width(l) - lipgloss.Width(r) - 2
		if pad < 1 {
			pad = 1
		}
	}
	inner := " " + l + strings.Repeat(" ", pad) + r
	if lipgloss.Width(inner) > m.w {
		inner = ansi.Truncate(inner, m.w, "")
	}
	return lipgloss.NewStyle().Width(m.w).Render(inner)
}

// ---------- overlay composition ----------

func (m *model) composeOverlay(frame, ov string) string {
	fl := strings.Split(frame, "\n")
	ol := strings.Split(ov, "\n")
	ow, oh := lipgloss.Width(ov), len(ol)
	oy := max(0, (m.h-oh)/2)
	ox := max(0, (m.w-ow)/2)
	for i, l := range ol {
		y := oy + i
		if y >= len(fl) {
			break
		}
		fl[y] = ansi.Truncate(fl[y], ox, "") + l + ansi.TruncateLeft(fl[y], ox+lipgloss.Width(l), "")
	}
	return strings.Join(fl, "\n")
}

// ---------- View ----------

func (m *model) View() tea.View {
	if !m.ready {
		return tea.NewView("")
	}
	if m.w < 80 || m.h < 24 {
		msg := fmt.Sprintf("Apocrypha needs at least 80×24 (current %d×%d).\nResize the terminal to continue.", m.w, m.h)
		frame := lipgloss.Place(m.w, m.h, lipgloss.Center, lipgloss.Center, m.th.meta.Width(max(8, m.w-4)).Render(msg))
		if m.th.bgSeq != "" {
			frame = m.paintFrame(frame, -1)
		}
		v := tea.NewView(frame)
		v.AltScreen = true
		return v
	}
	m.lay = layout{}
	headerLines := 1
	if m.variant != styleCompact {
		headerLines = 2
	}
	bodyH := m.h - headerLines - 2 // status + cmd bar
	showSide := m.sideVisibleNow()
	sideTotal, sideInset, sidePanelW := m.sideGeom()
	if !showSide {
		sideTotal = 0
	}
	padX := 1
	if m.variant != styleCompact {
		padX = 2
	}
	contentW := max(30, m.w-sideTotal-2*padX)
	m.lay.sideVisible = showSide
	m.lay.sideW = sideTotal
	m.lay.sideTop = headerLines + sideInset
	m.lay.bodyX = sideTotal

	b := box{x: sideTotal + padX, y: headerLines, w: contentW, h: bodyH}
	screenLines := m.viewContent(b)
	// lipgloss v2: Width sizes the whole block (padding included) — text wraps
	// at Width−padding−border. So the block is contentW + 2*padX wide.
	contentStr := lipgloss.NewStyle().Width(contentW+2*padX).Padding(0, padX).Render(strings.Join(screenLines, "\n"))

	body := contentStr
	if showSide {
		sideLines := m.sidebarLines(bodyH - 2*sideInset)
		panel := m.th.panel
		if m.focusSide {
			panel = m.th.panelFocus
		}
		sideStr := panel.Width(sidePanelW).Height(bodyH).Render(strings.Join(sideLines, "\n"))
		if m.variant == styleCompact {
			dv := m.th.divider
			if m.focusSide {
				dv = lipgloss.NewStyle().Foreground(m.th.accent)
			}
			sideStr = lipgloss.JoinHorizontal(lipgloss.Top, sideStr, dv.Render(strings.Join(repeatLines("│", bodyH), "\n")))
		}
		body = lipgloss.JoinHorizontal(lipgloss.Top, sideStr, contentStr)
	}

	frame := lipgloss.JoinVertical(lipgloss.Left, m.viewHeader(), body, m.viewStatus(), m.viewCmdBar())

	// safety net: the frame must be exactly m.h lines of at most m.w cells —
	// any overflow would wrap on the alt screen and corrupt the layout.
	fl := strings.Split(frame, "\n")
	if len(fl) > m.h {
		fl = fl[:m.h]
	}
	for len(fl) < m.h {
		fl = append(fl, "")
	}
	for i, l := range fl {
		if lipgloss.Width(l) > m.w {
			fl[i] = ansi.Truncate(l, m.w, "")
		}
	}
	frame = strings.Join(fl, "\n")

	var ov string
	switch {
	case m.dialog != nil:
		ov = m.dialogView()
	case m.overlay == ovPalette:
		ov = m.paletteView()
	case m.overlay == ovHelp:
		ov = m.helpView()
	case m.overlay == ovFomod:
		ov = m.fomodView()
	case m.overlay == ovLogin:
		ov = m.loginView()
	case m.overlay == ovColl:
		ov = m.collView()
	case m.overlay == ovJobs:
		ov = m.jobsView()
	case m.overlay == ovWelcome:
		ov = m.welcomeView()
	case m.overlay == ovMessages:
		ov = m.messagesView()
	}
	if ov != "" {
		frame = m.composeOverlay(frame, ov)
	}

	// Full-bleed palettes paint every cell. This must happen after all
	// compositing: lipgloss child spans end in a full SGR reset, so wrapping
	// the frame once in Background() would leave unpainted holes wherever a
	// child style ended (visible as gaps in the status bar). Instead every
	// line gets bg+fg up front and after each reset, CSS-inheritance style.
	if m.th.bgSeq != "" {
		frame = m.paintFrame(frame, len(strings.Split(frame, "\n"))-2) // status row
	}

	v := tea.NewView(frame)
	v.AltScreen = true
	v.MouseMode = tea.MouseModeCellMotion
	return v
}

// paintFrame pads each line to the full width and re-applies the palette's
// background+base-foreground after every SGR reset. statusRow (if ≥ 0) uses
// the alternate status background instead.
func (m *model) paintFrame(frame string, statusRow int) string {
	lines := strings.Split(frame, "\n")
	for i, l := range lines {
		pre := m.th.bgSeq + m.th.fgSeq
		if i == statusRow && m.th.statusSeq != "" {
			pre = m.th.statusSeq + m.th.fgSeq
		}
		if w := lipgloss.Width(l); w < m.w {
			l += strings.Repeat(" ", m.w-w)
		}
		l = strings.ReplaceAll(l, "\x1b[m", "\x1b[m"+pre)
		l = strings.ReplaceAll(l, "\x1b[0m", "\x1b[0m"+pre)
		lines[i] = pre + l + "\x1b[m"
	}
	return strings.Join(lines, "\n")
}

// ---------- input routing ----------

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
		m.ready = true
		m.rebuildSidebar()
		return m, nil
	case tea.KeyPressMsg:
		return m.onKey(msg)
	case tea.MouseClickMsg:
		return m.onClick(msg.Mouse())
	case tea.MouseWheelMsg:
		return m.onWheel(msg.Mouse())
	case clearToastMsg:
		if msg.seq == m.toastSeq {
			m.toast = ""
		}
		return m, nil
	}
	return m, nil
}

func (m *model) onKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	k := msg.String()
	if k == "ctrl+c" {
		return m, tea.Quit
	}
	if m.dialog != nil {
		return m.dialogKey(k, msg)
	}
	switch m.overlay {
	case ovPalette:
		return m.paletteKey(k, msg)
	case ovHelp:
		switch k {
		case "up", "k":
			m.helpOff--
		case "down", "j":
			m.helpOff++
		case "pgup", "pageup":
			m.helpOff -= 10
		case "pgdn", "pgdown", "pagedown":
			m.helpOff += 10
		case "home":
			m.helpOff = 0
		case "end":
			m.helpOff = 1000
		default:
			m.overlay = ovNone
			m.helpOff = 0
		}
		return m, nil
	case ovFomod:
		return m.fomodKey(k, msg)
	case ovLogin:
		return m.loginKey(k, msg)
	case ovColl:
		return m.collKey(k, msg)
	case ovJobs:
		return m.jobsKey(k, msg)
	case ovWelcome:
		return m.welcomeKey(k, msg)
	case ovMessages:
		return m.messagesKey(k, msg)
	}
	if m.filtering {
		return m.filterKey(k, msg)
	}
	switch k {
	case "f1", "?":
		m.helpOff = 0
		m.overlay = ovHelp
		return m, nil
	case "ctrl+p":
		m.openPalette()
		return m, nil
	case "ctrl+j":
		m.openJobs()
		return m, nil
	case "ctrl+l":
		m.openMessages()
		return m, nil
	case "f6":
		m.cycleTheme()
		return m, nil
	case "f7":
		m.cycleStyle()
		return m, nil
	case "f8":
		m.cycleShape()
		return m, nil
	case "ctrl+b":
		if m.shape != shapeStack {
			m.collapsed = !m.collapsed
			m.focusSide = false
		}
		return m, nil
	case "q":
		return m, tea.Quit
	case "tab":
		if m.sideVisibleNow() {
			m.focusSide = !m.focusSide
		}
		return m, nil
	case "shift+tab":
		if m.sideVisibleNow() {
			m.focusSide = !m.focusSide
		}
		return m, nil
	}
	if m.sideVisibleNow() && m.focusSide {
		return m.sidebarKey(k)
	}
	return m.screenKey(k)
}

func (m *model) sidebarKey(k string) (tea.Model, tea.Cmd) {
	n := len(m.sideItems)
	switch k {
	case "up", "k":
		m.sideCursor = clampi(m.sideCursor-1, 0, n-1)
	case "down", "j":
		m.sideCursor = clampi(m.sideCursor+1, 0, n-1)
	case "home":
		m.sideCursor = 0
	case "end":
		m.sideCursor = n - 1
	case "left", "h":
		it := m.sideItems[m.sideCursor]
		if it.game && m.expanded[it.gi] {
			delete(m.expanded, it.gi)
			m.rebuildSidebar()
		} else if it.indent == 1 {
			for i, o := range m.sideItems {
				if o.game && o.gi == it.gi {
					m.sideCursor = i
					break
				}
			}
		}
	case "right", "l":
		it := m.sideItems[m.sideCursor]
		if it.game && !m.expanded[it.gi] {
			m.expanded[it.gi] = true
			m.rebuildSidebar()
			m.sideCursor = clampi(m.sideCursor+1, 0, len(m.sideItems)-1)
		}
	case "enter":
		cmd := m.activateSide()
		return m, cmd
	}
	return m, nil
}

func (m *model) screenKey(k string) (tea.Model, tea.Cmd) {
	t := m.top()
	lst := m.lst(t.scr)
	n := m.screenLen()
	page := max(1, m.h-10)
	switch k {
	case "up", "k":
		lst.cur = clampi(lst.cur-1, 0, max(0, n-1))
	case "down", "j":
		lst.cur = clampi(lst.cur+1, 0, max(0, n-1))
	case "pgup", "pageup":
		lst.cur = clampi(lst.cur-page, 0, max(0, n-1))
	case "pgdn", "pgdown", "pagedown":
		lst.cur = clampi(lst.cur+page, 0, max(0, n-1))
	case "home":
		lst.cur = 0
	case "end":
		lst.cur = max(0, n-1)
	case "esc":
		if m.filter != "" {
			m.filter = ""
			lst.cur, lst.off = 0, 0
		} else if len(m.stack) > 1 {
			m.pop()
		} else if m.sideVisibleNow() {
			m.focusSide = true
		}
	case "enter":
		return m.activate()
	case "space":
		return m.spaceAction()
	case "/":
		if t.scr == scrLibrary && m.libTab == 0 {
			m.filtering = true
		}
	case "x":
		return m.xAction()
	case "g":
		if t.scr == scrLibrary && m.libTab == 0 {
			m.cycleLibGame()
		}
	case "i":
		if t.scr == scrLibrary && m.libTab == 0 {
			m.cycleLibStatus()
		} else if t.scr == scrExternal {
			m.extIngestDialog()
		}
	case "o":
		if t.scr == scrLibrary && m.libTab == 0 {
			m.cycleLibSort()
		}
	case "s":
		if t.scr == scrDiagnostics {
			m.diagSev = cycleOption(diagSeverities, m.diagSev)
			m.lst(scrDiagnostics).cur, m.lst(scrDiagnostics).off = 0, 0
		}
	case "left":
		if t.scr == scrLibrary {
			m.libTab = 0
			lst.cur, lst.off = 0, 0
		} else if t.scr == scrRules {
			m.rulesTab = 0
			m.lst(scrRules).cur, m.lst(scrRules).off = 0, 0
		}
	case "right":
		if t.scr == scrLibrary {
			m.libTab = 1
			lst.cur, lst.off = 0, 0
		} else if t.scr == scrRules {
			m.rulesTab = 1
			m.lst(scrRules).cur, m.lst(scrRules).off = 0, 0
		}
	case "[":
		if t.scr == scrRules && m.rulesTab == 0 {
			m.moveLoadOrder(-1)
		}
	case "]":
		if t.scr == scrRules && m.rulesTab == 0 {
			m.moveLoadOrder(+1)
		}
	case "w":
		if t.scr == scrRules && m.rulesTab == 1 {
			return m, m.cycleConflictWinner()
		}
	case "v":
		if t.scr == scrMods {
			m.openGroupFiles(lst.cur)
		}
	case "f2":
		if t.scr == scrGame && t.gi >= 0 {
			m.newLoadoutDialog(t.gi)
		}
	case "f3":
		if t.scr == scrMods {
			m.push(stackEntry{scr: scrRules, gi: t.gi, li: t.li, mi: -1})
		} else if t.scr == scrGame {
			m.push(stackEntry{scr: scrExternal, gi: t.gi, li: t.li, mi: -1})
		}
	case "f4":
		if t.scr == scrMods {
			if gi, li, ok := m.topContext(); ok {
				m.push(stackEntry{scr: scrRevisions, gi: gi, li: li})
			}
		}
	case "f5":
		if t.scr == scrMods || t.scr == scrGame || t.scr == scrRevisions {
			m.push(stackEntry{scr: scrDiagnostics, gi: t.gi, li: t.li})
		}
	case "f9":
		if t.scr == scrMods || t.scr == scrApplyDiff {
			m.applyDialog()
		}
	case "f10":
		if t.scr == scrMods {
			return m, m.launchToast()
		}
	}
	return m, nil
}

func (m *model) activate() (tea.Model, tea.Cmd) {
	t := m.top()
	lst := m.lst(t.scr)
	switch t.scr {
	case scrHome:
		jumps := m.jumpGames()
		if lst.cur < len(jumps) {
			m.push(stackEntry{scr: scrGame, gi: jumps[lst.cur], li: -1})
		}
	case scrMods:
		m.openGroupFiles(lst.cur)
	case scrGames:
		if lst.cur < len(m.games) {
			g := m.games[lst.cur]
			if g.managed {
				m.push(stackEntry{scr: scrGame, gi: lst.cur, li: -1})
			} else {
				m.manageDialog(lst.cur)
			}
		}
	case scrGame:
		g := m.curGame()
		if g != nil && lst.cur < len(g.loadouts) {
			m.push(stackEntry{scr: scrMods, gi: t.gi, li: lst.cur})
		}
	case scrRevisions:
		if _, l := m.curLoadout(); l != nil {
			rows := revisionsFor(l)
			if lst.cur < len(rows) && !rows[lst.cur].pending {
				m.diffDialog(rows[lst.cur])
			}
		}
	case scrLibrary:
		if m.libTab == 1 {
			if lst.cur < len(m.collections) {
				m.push(stackEntry{scr: scrCollection, gi: -1, li: -1, mi: lst.cur})
				m.lst(scrCollection).cur, m.lst(scrCollection).off = 0, 0
			}
			break
		}
		idx := m.libIndices()
		if lst.cur < len(idx) {
			m.modDetailDialog(idx[lst.cur])
		}
	case scrSettings:
		return m, m.cycleSetting(lst.cur)
	case scrDiagnostics:
		idx := m.diagIndices()
		if lst.cur < len(idx) {
			m.diagDetailDialog(idx[lst.cur])
		}
	case scrApplyDiff:
		vis := m.diffVisible()
		if lst.cur < len(vis) {
			i := vis[lst.cur]
			if m.diffNodes[i].dir {
				m.diffCollapsed[i] = !m.diffCollapsed[i]
			}
		}
	case scrRules:
		if m.rulesTab == 1 && lst.cur < len(m.conflicts) {
			m.conflictDialog(lst.cur)
		}
	case scrCollection:
		return m, m.runCollAction(lst.cur)
	case scrGroupFiles:
		vis := m.gfVisible()
		if lst.cur < len(vis) {
			i := vis[lst.cur]
			n := m.groupFiles[i]
			if n.dir {
				m.gfCollapsed[i] = !m.gfCollapsed[i]
			} else {
				m.previewDialog(n.name)
			}
		}
	case scrExternal:
		if lst.cur < len(m.extChanges) {
			m.previewDialog(m.extChanges[lst.cur].path)
		}
	}
	return m, nil
}

// openGroupFiles seeds the per-mod file tree and pushes the group-files
// screen (spec: Analysis 03 p45; preview + $EDITOR handoff per D-UI-10).
func (m *model) openGroupFiles(mi int) {
	t := m.top()
	if _, l := m.curLoadout(); l != nil && mi >= 0 && mi < len(l.mods) {
		m.groupFiles = fakeGroupFiles(l.mods[mi].name)
		m.gfCollapsed = map[int]bool{}
		m.lst(scrGroupFiles).cur, m.lst(scrGroupFiles).off = 0, 0
		m.push(stackEntry{scr: scrGroupFiles, gi: t.gi, li: t.li, mi: mi})
	}
}

func (m *model) spaceAction() (tea.Model, tea.Cmd) {
	t := m.top()
	lst := m.lst(t.scr)
	switch t.scr {
	case scrMods:
		if _, l := m.curLoadout(); l != nil && lst.cur < len(l.mods) {
			l.mods[lst.cur].enabled = !l.mods[lst.cur].enabled
		}
	case scrDownloads:
		if lst.cur < len(m.downloads) {
			d := &m.downloads[lst.cur]
			switch d.state {
			case "downloading":
				d.state, d.rate = "paused", "—"
			case "paused":
				d.state, d.rate = "downloading", "3.2 MB/s"
			}
		}
	}
	return m, nil
}

func (m *model) xAction() (tea.Model, tea.Cmd) {
	t := m.top()
	lst := m.lst(t.scr)
	switch t.scr {
	case scrGames:
		if lst.cur < len(m.games) {
			g := m.games[lst.cur]
			if g.managed {
				m.unmanageDialog(lst.cur)
			} else {
				return m, m.notify("! " + g.name + " is not managed")
			}
		}
	case scrGame:
		if t.gi >= 0 && t.gi < len(m.games) && m.games[t.gi].managed {
			m.unmanageDialog(t.gi)
		}
	case scrDownloads:
		if lst.cur < len(m.downloads) {
			name := m.downloads[lst.cur].name
			m.downloads = append(m.downloads[:lst.cur], m.downloads[lst.cur+1:]...)
			lst.cur = clampi(lst.cur, 0, max(0, len(m.downloads)-1))
			lst.off = 0
			return m, m.notify("! Cancelled " + name)
		}
	case scrExternal:
		m.extKeepDialog()
	}
	return m, nil
}

func (m *model) cycleSetting(i int) tea.Cmd {
	if i >= len(m.settings) {
		return nil
	}
	s := &m.settings[i]
	switch s.kind {
	case "toggle":
		if s.value == "on" {
			s.value = "off"
		} else {
			s.value = "on"
		}
	case "combo":
		for j, o := range s.opts {
			if o == s.value {
				s.value = s.opts[(j+1)%len(s.opts)]
				break
			}
		}
		if s.name == "Theme" {
			m.setTheme(paletteFromLabel(s.value))
		}
	case "path":
		return m.notify("… storage path picker (mockup): " + s.value)
	}
	return nil
}

func (m *model) setTheme(p paletteID) {
	m.pal = p
	m.th = newTheme(m.variant, m.pal)
	m.syncThemeSetting()
}

func (m *model) cycleTheme() { m.setTheme(m.pal.next()) }

func (m *model) syncThemeSetting() {
	for i := range m.settings {
		if m.settings[i].name == "Theme" {
			m.settings[i].value = m.pal.label()
		}
	}
}

func (m *model) cycleStyle() {
	m.variant = m.variant.next()
	m.th = newTheme(m.variant, m.pal)
}

// ---------- library filter cycling ----------

func (m *model) cycleLibGame() {
	m.libGame = cycleOption(m.libGameFilter(), m.libGame)
	m.lst(scrLibrary).cur, m.lst(scrLibrary).off = 0, 0
}

func (m *model) cycleLibStatus() {
	m.libStatus = cycleOption(libStatusFilter, m.libStatus)
	m.lst(scrLibrary).cur, m.lst(scrLibrary).off = 0, 0
}

func (m *model) cycleLibSort() {
	m.libSort = cycleOption(libSortOptions, m.libSortLabel())
}

func (m *model) cycleShape() {
	m.shape = m.shape.next()
	m.collapsed = false
	if m.shape == shapeStack {
		m.focusSide = false
	}
	m.rebuildSidebar()
}

// ---------- overlay key handlers ----------

func (m *model) paletteKey(k string, msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	items := m.filteredPalette()
	switch k {
	case "esc":
		m.overlay = ovNone
	case "up":
		m.palette.sel = clampi(m.palette.sel-1, 0, max(0, len(items)-1))
	case "down":
		m.palette.sel = clampi(m.palette.sel+1, 0, max(0, len(items)-1))
	case "enter":
		return m, m.runPaletteSel()
	case "backspace":
		m.palette.query = trimLastRune(m.palette.query)
		m.palette.sel = 0
	default:
		if msg.Text != "" && !msg.Mod.Contains(tea.ModCtrl) && !msg.Mod.Contains(tea.ModAlt) {
			m.palette.query += msg.Text
			m.palette.sel = 0
		}
	}
	return m, nil
}

func (m *model) filterKey(k string, msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch k {
	case "esc":
		m.filtering, m.filter = false, ""
		m.lst(scrLibrary).cur, m.lst(scrLibrary).off = 0, 0
	case "enter":
		m.filtering = false
	case "backspace":
		m.filter = trimLastRune(m.filter)
		m.lst(scrLibrary).cur, m.lst(scrLibrary).off = 0, 0
	default:
		if msg.Text != "" && !msg.Mod.Contains(tea.ModCtrl) && !msg.Mod.Contains(tea.ModAlt) {
			m.filter += msg.Text
			m.lst(scrLibrary).cur, m.lst(scrLibrary).off = 0, 0
		}
	}
	return m, nil
}

func (m *model) dialogKey(k string, msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	d := m.dialog
	switch k {
	case "esc":
		m.dialog = nil
		return m, nil
	case "tab", "shift+tab":
		if d.input != nil && d.inputFocus {
			d.inputFocus = false
		} else if len(d.buttons) > 1 {
			if k == "tab" {
				d.sel = (d.sel + 1) % len(d.buttons)
			} else {
				d.sel = (d.sel + len(d.buttons) - 1) % len(d.buttons)
			}
		}
		return m, nil
	case "left", "up":
		d.sel = clampi(d.sel-1, 0, len(d.buttons)-1)
		return m, nil
	case "right", "down":
		d.sel = clampi(d.sel+1, 0, len(d.buttons)-1)
		return m, nil
	case "enter":
		if d.input != nil && d.inputFocus {
			d.inputFocus = false
			return m, nil
		}
		return m, m.runDialogSel()
	case "backspace":
		if d.input != nil && d.inputFocus {
			*d.input = trimLastRune(*d.input)
		}
		return m, nil
	}
	if d.input != nil && d.inputFocus && msg.Text != "" &&
		!msg.Mod.Contains(tea.ModCtrl) && !msg.Mod.Contains(tea.ModAlt) {
		*d.input += msg.Text
	}
	return m, nil
}

// ---------- mouse ----------

func (m *model) onClick(mo tea.Mouse) (tea.Model, tea.Cmd) {
	if mo.Button != tea.MouseLeft {
		return m, nil
	}
	if m.dialog != nil || m.overlay != ovNone || m.filtering {
		return m, nil // modal focus trap
	}
	if m.lay.sideVisible && mo.X < m.lay.sideW {
		dy := mo.Y - m.lay.sideTop
		if dy >= 0 && dy < len(m.lay.sideYs) {
			if it := m.lay.sideYs[dy]; it >= 0 {
				if m.sideCursor == it && m.focusSide {
					return m, m.activateSide()
				}
				m.sideCursor = it
				m.focusSide = true
			}
		}
		return m, nil
	}
	if mo.X >= m.lay.bodyX {
		if pos := m.lay.rows.hit(mo.Y); pos >= 0 {
			lst := m.lst(m.lay.rows.scr)
			if lst.cur == pos {
				return m.activate()
			}
			lst.cur = pos
		}
	}
	return m, nil
}

func (m *model) onWheel(mo tea.Mouse) (tea.Model, tea.Cmd) {
	dir := 0
	switch mo.Button {
	case tea.MouseWheelUp:
		dir = -1
	case tea.MouseWheelDown:
		dir = 1
	default:
		return m, nil
	}
	if m.dialog != nil || m.overlay != ovNone || m.filtering {
		return m, nil
	}
	if m.lay.sideVisible && mo.X < m.lay.sideW {
		m.focusSide = true
		m.sideCursor = clampi(m.sideCursor+dir, 0, len(m.sideItems)-1)
		return m, nil
	}
	lst := m.lst(m.top().scr)
	n := m.screenLen()
	lst.cur = clampi(lst.cur+dir, 0, max(0, n-1))
	return m, nil
}

func main() {
	if dumpFrame() {
		return
	}
	p := tea.NewProgram(newModel())
	if _, err := p.Run(); err != nil {
		fmt.Fprintln(os.Stderr, "apocrypha-shell mockup:", err)
		os.Exit(1)
	}
}

// ---------- headless dump mode (design review over SSH / CI / docs) ----------

func dumpFrame() bool {
	dump := flag.Bool("dump", false, "render one frame to stdout and exit")
	shape := flag.String("shape", "c", "a|b|c shell shape (default c = decided hybrid, D-UI-5)")
	style := flag.String("style", "standard", "compact|standard|heavy")
	themeName := flag.String("theme", "dark", "dark|dracula|nord|tokyonight|monokai|light")
	light := flag.Bool("light", false, "shorthand for -theme light")
	w := flag.Int("w", 120, "width")
	h := flag.Int("h", 32, "height")
	screen := flag.String("screen", "home", "home|games|game|mods|revisions|library|librarycoll|downloads|settings|diagnostics|diff|rules|conflicts|collection|files|external")
	dialog := flag.String("dialog", "", "apply|new|detail|unmanage|palette|help|fomod|login|collection|jobs|welcome|messages|conflict|preview|ingest|collupdate (optional)")
	step := flag.Int("step", -1, "wizard state override for -dialog fomod|login|welcome|collection")
	flag.Parse()
	if !*dump {
		return false
	}
	m := newModel()
	switch *shape {
	case "a":
		m.shape = shapeStack
	case "b":
		m.shape = shapeSidebar
	case "c":
		m.shape = shapeHybrid
	}
	switch *style {
	case "compact":
		m.variant = styleCompact
	case "heavy":
		m.variant = styleHeavy
	}
	m.pal = paletteFromLabel(*themeName)
	if *light {
		m.pal = palLight
	}
	m.th = newTheme(m.variant, m.pal)
	m.Update(tea.WindowSizeMsg{Width: *w, Height: *h})
	m.toast = ""
	switch *screen {
	case "games":
		m.gotoRoot(stackEntry{scr: scrGames, gi: -1, li: -1})
	case "game":
		m.gotoRoot(stackEntry{scr: scrGame, gi: 0, li: -1})
	case "mods":
		m.gotoRoot(stackEntry{scr: scrGame, gi: 0, li: -1}, stackEntry{scr: scrMods, gi: 0, li: 0})
	case "revisions":
		m.gotoRoot(stackEntry{scr: scrGame, gi: 0, li: -1}, stackEntry{scr: scrMods, gi: 0, li: 0}, stackEntry{scr: scrRevisions, gi: 0, li: 0})
	case "library":
		m.gotoRoot(stackEntry{scr: scrLibrary, gi: -1, li: -1})
	case "librarycoll":
		m.libTab = 1
		m.gotoRoot(stackEntry{scr: scrLibrary, gi: -1, li: -1})
	case "downloads":
		m.gotoRoot(stackEntry{scr: scrDownloads, gi: -1, li: -1})
	case "settings":
		m.gotoRoot(stackEntry{scr: scrSettings, gi: -1, li: -1})
	case "diagnostics":
		m.gotoRoot(stackEntry{scr: scrGame, gi: 0, li: -1}, stackEntry{scr: scrMods, gi: 0, li: 0}, stackEntry{scr: scrDiagnostics, gi: 0, li: 0})
	case "diff":
		m.gotoRoot(stackEntry{scr: scrGame, gi: 0, li: -1}, stackEntry{scr: scrMods, gi: 0, li: 0}, stackEntry{scr: scrApplyDiff, gi: 0, li: 0})
	case "rules":
		m.gotoRoot(stackEntry{scr: scrGame, gi: 0, li: -1}, stackEntry{scr: scrMods, gi: 0, li: 0}, stackEntry{scr: scrRules, gi: 0, li: 0, mi: -1})
	case "conflicts":
		m.rulesTab = 1
		m.gotoRoot(stackEntry{scr: scrGame, gi: 0, li: -1}, stackEntry{scr: scrMods, gi: 0, li: 0}, stackEntry{scr: scrRules, gi: 0, li: 0, mi: -1})
	case "collection":
		m.gotoRoot(stackEntry{scr: scrLibrary, gi: -1, li: -1}, stackEntry{scr: scrCollection, gi: -1, li: -1, mi: 0})
	case "files":
		m.groupFiles = fakeGroupFiles("SkyUI")
		m.gotoRoot(stackEntry{scr: scrGame, gi: 0, li: -1}, stackEntry{scr: scrMods, gi: 0, li: 0}, stackEntry{scr: scrGroupFiles, gi: 0, li: 0, mi: 1})
	case "external":
		m.gotoRoot(stackEntry{scr: scrGame, gi: 0, li: -1}, stackEntry{scr: scrExternal, gi: 0, li: -1, mi: -1})
	}
	switch *dialog {
	case "apply":
		m.applyDialog()
	case "new":
		m.newLoadoutDialog(0)
	case "detail":
		m.modDetailDialog(m.libIndices()[0])
	case "unmanage":
		m.unmanageDialog(0)
	case "palette":
		m.openPalette()
	case "help":
		m.overlay = ovHelp
	case "fomod":
		m.openFomod("Bijin Warmaidens")
	case "login":
		m.openLogin()
	case "collection":
		m.openCollection()
	case "jobs":
		m.openJobs()
	case "welcome":
		m.openWelcome()
	case "messages":
		m.openMessages()
	case "conflict":
		m.conflictDialog(0)
	case "preview":
		m.previewDialog("Skyrim.ini")
	case "ingest":
		m.extIngestDialog()
	case "collupdate":
		m.collUpdateDialog(&m.collections[0])
	}
	// -step exposes individual wizard states for wireframe dumps
	if *step >= 0 {
		switch *dialog {
		case "fomod":
			if m.fomod != nil && *step < len(m.fomod.steps) {
				m.fomod.step = *step
			}
		case "login":
			steps := []string{"start", "paste", "apikey", "success", "error"}
			if m.login != nil && *step < len(steps) {
				m.login.step = steps[*step]
				if steps[*step] == "success" {
					m.loggedIn = true
				}
			}
		case "welcome":
			if m.welcome != nil && *step <= 3 {
				m.welcome.step = *step
			}
		case "collection":
			if m.coll != nil && *step == 1 {
				for i, it := range m.coll.items {
					if it.status == "manual" {
						m.coll.manual = &manualState{idx: i}
						m.coll.btn = 2
						break
					}
				}
			}
		}
	}
	fmt.Println(m.View().Content)
	return true
}
