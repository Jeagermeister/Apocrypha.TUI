// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors
//
// Mockup screens: Home, Games, Game(loadouts), Mods, Revisions, Library,
// Downloads, Settings. All data is fake (fake.go). Each view records its
// clickable row region into m.lay so mouse clicks map to list positions.

package main

import (
	"fmt"
	"image/color"
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// ---------- shared list/table plumbing ----------

type box struct{ x, y, w, h int }

type tcol struct {
	name  string
	w     int // 0 = flexible (at most one per table)
	right bool
}

type cellStr struct {
	s    string
	col  color.Color
	bold bool
}

func cell(s string) cellStr                { return cellStr{s: s} }
func ccol(s string, c color.Color) cellStr { return cellStr{s: s, col: c} }

// truncPad truncates (with ellipsis) or right-pads a *plain* string to w cells.
func truncPad(s string, w int) string {
	if w <= 0 {
		return ""
	}
	sw := lipgloss.Width(s)
	if sw == w {
		return s
	}
	if sw < w {
		return s + strings.Repeat(" ", w-sw)
	}
	if w == 1 {
		return "…"
	}
	r := []rune(s)
	for len(r) > 0 && lipgloss.Width(string(r))+1 > w {
		r = r[:len(r)-1]
	}
	return string(r) + "…"
}

func padLeft(s string, w int) string {
	sw := lipgloss.Width(s)
	if sw >= w {
		return truncPad(s, w)
	}
	return strings.Repeat(" ", w-sw) + s
}

// padStyled pads an already-styled string using display width.
func padStyled(s string, w int) string {
	sw := lipgloss.Width(s)
	if sw >= w {
		return s
	}
	return s + strings.Repeat(" ", w-sw)
}

func fitLines(lines []string, h int) []string {
	if h < 0 {
		h = 0
	}
	if len(lines) > h {
		lines = lines[:h]
	}
	for len(lines) < h {
		lines = append(lines, "")
	}
	return lines
}

func seq(off, n int) []int {
	out := make([]int, n)
	for i := range out {
		out[i] = off + i
	}
	return out
}

func (m *model) colWidths(w int, cols []tcol) []int {
	fixed, flexI := 0, -1
	for i, c := range cols {
		if c.w == 0 {
			flexI = i
		} else {
			fixed += c.w
		}
	}
	out := make([]int, len(cols))
	for i, c := range cols {
		out[i] = c.w
	}
	if flexI >= 0 {
		avail := w - 2 - fixed - 2*(len(cols)-1)
		if avail < 10 {
			avail = 10
		}
		out[flexI] = avail
	}
	return out
}

func (m *model) headerLine(w int, cols []tcol) string {
	widths := m.colWidths(w, cols)
	parts := make([]string, len(cols))
	for i, c := range cols {
		if c.right {
			parts[i] = padLeft(c.name, widths[i])
		} else {
			parts[i] = truncPad(c.name, widths[i])
		}
	}
	line := "  " + strings.Join(parts, "  ")
	if lipgloss.Width(line) > w {
		line = ansi.Truncate(line, w, "")
	}
	return m.th.colHead.Render(line)
}

func (m *model) rowLine(w int, cols []tcol, cells []cellStr, sel bool) string {
	widths := m.colWidths(w, cols)
	parts := make([]string, len(cols))
	for i := range cols {
		var c cellStr
		if i < len(cells) {
			c = cells[i]
		}
		var s string
		if cols[i].right {
			s = padLeft(truncPad(c.s, widths[i]), widths[i])
		} else {
			s = truncPad(c.s, widths[i])
		}
		if c.col != nil {
			st := lipgloss.NewStyle().Foreground(c.col)
			if c.bold {
				st = st.Bold(true)
			}
			s = st.Render(s)
		} else if c.bold {
			s = lipgloss.NewStyle().Bold(true).Render(s)
		}
		parts[i] = s
	}
	marker := "  "
	if sel {
		marker = "▸ "
	}
	line := marker + strings.Join(parts, "  ")
	if lipgloss.Width(line) > w {
		line = ansi.Truncate(line, w, "")
	}
	if sel {
		return m.th.rowSel.Width(w).Render(line)
	}
	return padStyled(line, w)
}

// renderRows computes the scroll window and renders visible rows.
func (m *model) renderRows(w, avail, n int, lst *listState, row func(i int, sel bool) string) ([]string, int) {
	if n == 0 {
		return []string{m.th.meta.Render("  (nothing here yet)")}, 0
	}
	if lst.cur >= n {
		lst.cur = n - 1
	}
	if lst.cur < 0 {
		lst.cur = 0
	}
	if lst.off > lst.cur {
		lst.off = lst.cur
	}
	if lst.off < 0 {
		lst.off = 0
	}
	rows := avail
	if rows > n {
		rows = n
	}
	if rows < 1 {
		rows = 1
	}
	for lst.cur >= lst.off+rows {
		lst.off = lst.cur - rows + 1
	}
	lines := make([]string, 0, rows)
	for i := lst.off; i < lst.off+rows && i < n; i++ {
		lines = append(lines, row(i, i == lst.cur))
	}
	return lines, lst.off
}

func (m *model) titleLine(w int, title, meta string) string {
	mt := ""
	if meta != "" {
		mt = m.th.meta.Render(meta)
	}
	mw := lipgloss.Width(mt)
	maxT := w - mw - 1
	if maxT < 6 {
		mt, mw = "", 0
		maxT = max(1, w-1)
	}
	tl := m.th.screenTitle.Render(truncPad(title, maxT))
	pad := w - lipgloss.Width(tl) - mw
	if pad < 1 {
		pad = 1
	}
	return tl + strings.Repeat(" ", pad) + mt
}

func (m *model) blank() []string {
	n := m.th.sectionGapLines()
	out := make([]string, n)
	for i := range out {
		out[i] = ""
	}
	return out
}

// ---------- context helpers ----------

func (m *model) jumpGames() []int {
	var out []int
	for gi, g := range m.games {
		if g.managed {
			out = append(out, gi)
			if len(out) == 3 {
				break
			}
		}
	}
	return out
}

func (m *model) managedCount() int {
	n := 0
	for _, g := range m.games {
		if g.managed {
			n++
		}
	}
	return n
}

// libGames lists the distinct games present in the library, in first-seen order.
func (m *model) libGames() []string {
	var out []string
	seen := map[string]bool{}
	for _, md := range m.library {
		if !seen[md.game] {
			seen[md.game] = true
			out = append(out, md.game)
		}
	}
	return out
}

// libGameFilter cycles "" (All) → each game → "" again.
func (m *model) libGameFilter() []string { return append([]string{""}, m.libGames()...) }

var libStatusFilter = []string{"", "installed", "not installed"}

var libSortOptions = []string{"game", "name", "size", "source"}

func cycleOption(opts []string, cur string) string {
	for i, o := range opts {
		if o == cur {
			return opts[(i+1)%len(opts)]
		}
	}
	return opts[0]
}

// sizeMB parses fake size strings like "12 MB" / "900 KB" for sorting.
func sizeMB(s string) float64 {
	f := strings.Fields(s)
	if len(f) != 2 {
		return 0
	}
	v, _ := strconv.ParseFloat(f[0], 64)
	switch f[1] {
	case "KB":
		return v / 1024
	case "GB":
		return v * 1024
	}
	return v
}

// libIndices applies the game/status/text filters, then the sort option.
func (m *model) libIndices() []int {
	q := strings.ToLower(m.filter)
	var out []int
	for i, md := range m.library {
		if m.libGame != "" && md.game != m.libGame {
			continue
		}
		switch m.libStatus {
		case "installed":
			if md.installed == 0 {
				continue
			}
		case "not installed":
			if md.installed > 0 {
				continue
			}
		}
		if q != "" && !strings.Contains(strings.ToLower(md.game+" "+md.name+" "+md.version+" "+md.source), q) {
			continue
		}
		out = append(out, i)
	}
	lib := m.library
	less := func(a, b int) bool {
		ma, mb := lib[a], lib[b]
		switch m.libSort {
		case "name":
			return ma.name < mb.name
		case "size":
			return sizeMB(ma.size) > sizeMB(mb.size) // biggest first
		case "source":
			if ma.source != mb.source {
				return ma.source < mb.source
			}
			return ma.name < mb.name
		default: // "game": group by game, then keep curated order
			if ma.game != mb.game {
				return ma.game < mb.game
			}
			return a < b
		}
	}
	slices.SortStableFunc(out, func(a, b int) int {
		if less(a, b) {
			return -1
		}
		if less(b, a) {
			return 1
		}
		return 0
	})
	return out
}

func (m *model) curGame() *game {
	for i := len(m.stack) - 1; i >= 0; i-- {
		e := m.stack[i]
		if e.gi >= 0 && e.gi < len(m.games) {
			return m.games[e.gi]
		}
	}
	return nil
}

func (m *model) curLoadout() (*game, *loadout) {
	for i := len(m.stack) - 1; i >= 0; i-- {
		e := m.stack[i]
		if e.li >= 0 && e.gi >= 0 && e.gi < len(m.games) {
			g := m.games[e.gi]
			if e.li < len(g.loadouts) {
				return g, g.loadouts[e.li]
			}
			return g, nil
		}
	}
	return nil, nil
}

func (m *model) screenLen() int {
	t := m.top()
	switch t.scr {
	case scrHome:
		return len(m.jumpGames())
	case scrGames:
		return len(m.games)
	case scrGame:
		if g := m.curGame(); g != nil {
			return len(g.loadouts)
		}
	case scrMods:
		if _, l := m.curLoadout(); l != nil {
			return len(l.mods)
		}
	case scrRevisions:
		if _, l := m.curLoadout(); l != nil {
			return len(revisionsFor(l))
		}
	case scrLibrary:
		if m.libTab == 1 {
			return len(m.collections)
		}
		return len(m.libIndices())
	case scrDownloads:
		return len(m.downloads)
	case scrSettings:
		return len(m.settings)
	case scrDiagnostics:
		return len(m.diagIndices())
	case scrApplyDiff:
		return len(m.diffVisible())
	case scrRules:
		if m.rulesTab == 1 {
			return len(m.conflicts)
		}
		return len(m.loadOrder)
	case scrCollection:
		return len(collActions)
	case scrGroupFiles:
		return len(m.gfVisible())
	case scrExternal:
		return len(m.extChanges)
	}
	return 0
}

// ---------- screens ----------

func (m *model) viewContent(b box) []string {
	m.lay.rows = rowRegion{}
	var lines []string
	switch m.top().scr {
	case scrHome:
		lines = m.viewHome(b)
	case scrGames:
		lines = m.viewGames(b)
	case scrGame:
		lines = m.viewGame(b)
	case scrMods:
		lines = m.viewMods(b)
	case scrRevisions:
		lines = m.viewRevisions(b)
	case scrLibrary:
		lines = m.viewLibrary(b)
	case scrDownloads:
		lines = m.viewDownloads(b)
	case scrSettings:
		lines = m.viewSettings(b)
	case scrDiagnostics:
		lines = m.viewDiagnostics(b)
	case scrApplyDiff:
		lines = m.viewApplyDiff(b)
	case scrRules:
		lines = m.viewRules(b)
	case scrCollection:
		lines = m.viewCollection(b)
	case scrGroupFiles:
		lines = m.viewGroupFiles(b)
	case scrExternal:
		lines = m.viewExternal(b)
	}
	return fitLines(lines, b.h)
}

func (m *model) viewHome(b box) []string {
	jumps := m.jumpGames()
	lst := m.lst(scrHome)
	lines := []string{m.titleLine(b.w, "Home", fmt.Sprintf("%d games managed · %d library items", m.managedCount(), len(m.library)))}
	lines = append(lines, m.blank()...)
	lines = append(lines, m.th.section.Render("JUMP BACK IN"))
	cols := []tcol{{"GAME", 0, false}, {"", 44, true}}
	rows, off := m.renderRows(b.w, b.h-len(lines)-1, len(jumps), lst, func(i int, sel bool) string {
		g := m.games[jumps[i]]
		st := "no loadouts"
		if g.applied >= 0 && g.applied < len(g.loadouts) {
			l := g.loadouts[g.applied]
			st = l.name + " · applied " + l.lastApplied
		}
		return m.rowLine(b.w, cols, []cellStr{cell(g.name), ccol(st, m.th.dim)}, sel)
	})
	m.lay.rows = rowRegion{top: b.y + len(lines), idxAtY: seq(off, len(rows)), scr: scrHome}
	lines = append(lines, rows...)
	lines = append(lines, m.blank()...)
	lines = append(lines, m.th.section.Render("RECENT ACTIVITY"))
	whenW := 9
	for _, a := range m.activity {
		ic := m.th.dim
		switch a.col {
		case "ok":
			ic = m.th.ok
		case "warn":
			ic = m.th.warn
		case "err":
			ic = m.th.errCol
		case "accent":
			ic = m.th.accent
		}
		icon := lipgloss.NewStyle().Foreground(ic).Render(a.icon)
		text := m.th.meta.Render(truncPad(a.text, b.w-2-3-whenW))
		when := m.th.meta.Render(padLeft(a.when, whenW))
		lines = append(lines, padStyled("  "+icon+" "+text, b.w-whenW)+when)
	}
	return lines
}

func (m *model) viewGames(b box) []string {
	lst := m.lst(scrGames)
	lines := []string{m.titleLine(b.w, "Games", fmt.Sprintf("%d detected · %d managed", len(m.games), m.managedCount()))}
	lines = append(lines, m.blank()...)
	cols := []tcol{{"NAME", 0, false}, {"STORE", 6, false}, {"LOADOUTS", 8, true}, {"STATUS", 12, false}, {"PATH", 44, false}}
	lines = append(lines, m.headerLine(b.w, cols))
	rows, off := m.renderRows(b.w, b.h-len(lines)-1, len(m.games), lst, func(i int, sel bool) string {
		g := m.games[i]
		los := "—"
		if g.managed {
			los = fmt.Sprint(len(g.loadouts))
		}
		status := ccol("detected", m.th.warn)
		if g.managed {
			status = ccol("● managed", m.th.ok)
		}
		return m.rowLine(b.w, cols, []cellStr{cell(g.name), ccol(g.store, m.th.dim), ccol(los, m.th.dim), status, ccol(g.path, m.th.dim)}, sel)
	})
	m.lay.rows = rowRegion{top: b.y + len(lines), idxAtY: seq(off, len(rows)), scr: scrGames}
	lines = append(lines, rows...)
	return lines
}

func (m *model) viewGame(b box) []string {
	g := m.curGame()
	if g == nil || !g.managed {
		return []string{m.titleLine(b.w, "Games", ""), m.th.meta.Render("  not managed")}
	}
	lst := m.lst(scrGame)
	lines := []string{m.titleLine(b.w, g.name, fmt.Sprintf("%s · appid %s", g.store, g.appid))}
	lines = append(lines, m.blank()...)
	lines = append(lines, "  "+m.th.meta.Render(truncPad(g.path, b.w-4)))
	lines = append(lines, "  "+m.th.meta.Render(truncPad("proton: "+g.proton, b.w-4)))
	syncLine := "  " + m.th.meta.Render("last sync: never")
	if g.applied >= 0 && g.applied < len(g.loadouts) {
		l := g.loadouts[g.applied]
		syncLine = "  " + lipgloss.NewStyle().Foreground(m.th.ok).Render(fmt.Sprintf("● %s applied · rev %d · %s", l.name, l.rev, l.lastApplied))
	}
	lines = append(lines, syncLine)
	lines = append(lines, m.blank()...)
	lines = append(lines, m.th.section.Render(fmt.Sprintf("LOADOUTS (%d)", len(g.loadouts))))
	cols := []tcol{{"NAME", 0, false}, {"MODS", 5, true}, {"ENABLED", 8, true}, {"STATUS", 11, false}, {"LAST APPLIED", 16, false}}
	lines = append(lines, m.headerLine(b.w, cols))
	rows, off := m.renderRows(b.w, b.h-len(lines)-1, len(g.loadouts), lst, func(i int, sel bool) string {
		l := g.loadouts[i]
		st := ccol("—", m.th.dim)
		if i == g.applied {
			st = ccol("● applied", m.th.ok)
		}
		pend := ""
		if n := l.pendingCount(); n > 0 {
			pend = fmt.Sprintf(" (%d⚠)", n)
		}
		return m.rowLine(b.w, cols, []cellStr{
			cellStr{s: l.name + pend, bold: i == g.applied},
			ccol(fmt.Sprint(len(l.mods)), m.th.dim),
			ccol(fmt.Sprint(l.enabledCount()), m.th.dim),
			st,
			ccol(l.lastApplied, m.th.dim),
		}, sel)
	})
	m.lay.rows = rowRegion{top: b.y + len(lines), idxAtY: seq(off, len(rows)), scr: scrGame}
	lines = append(lines, rows...)
	return lines
}

func (m *model) viewMods(b box) []string {
	g, l := m.curLoadout()
	if l == nil {
		return []string{m.titleLine(b.w, "Mods", ""), m.th.meta.Render("  no loadout context")}
	}
	lst := m.lst(scrMods)
	lines := []string{m.titleLine(b.w, "Mods", fmt.Sprintf("%s · %s · %d mods · %d enabled", l.name, g.name, len(l.mods), l.enabledCount()))}
	lines = append(lines, m.blank()...)
	cols := []tcol{{"ON", 4, false}, {"NAME", 0, false}, {"VERSION", 12, false}}
	rows, off := m.renderRows(b.w, b.h-len(lines)-2, len(l.mods), lst, func(i int, sel bool) string {
		md := l.mods[i]
		ck := ccol("[ ]", m.th.dim)
		name := cellStr{s: md.name}
		if md.enabled {
			ck = ccol("[✓]", m.th.ok)
		} else {
			name = ccol(md.name, m.th.dim)
		}
		if md.isPending() {
			name.bold = true
		}
		return m.rowLine(b.w, cols, []cellStr{ck, name, ccol(md.version, m.th.dim)}, sel)
	})
	m.lay.rows = rowRegion{top: b.y + len(lines), idxAtY: seq(off, len(rows)), scr: scrMods}
	lines = append(lines, rows...)
	lines = append(lines, m.blank()...)
	if n := l.pendingCount(); n > 0 {
		word := "pending changes"
		if n == 1 {
			word = "pending change"
		}
		lines = append(lines, "  "+lipgloss.NewStyle().Foreground(m.th.warn).Render(fmt.Sprintf("⚠ %d %s · applied rev %d (%s)", n, word, l.rev, l.lastApplied)))
	} else {
		lines = append(lines, "  "+lipgloss.NewStyle().Foreground(m.th.ok).Render(fmt.Sprintf("✓ in sync · rev %d (%s)", l.rev, l.lastApplied)))
	}
	return lines
}

func (m *model) viewRevisions(b box) []string {
	_, l := m.curLoadout()
	if l == nil {
		return []string{m.titleLine(b.w, "Revisions", "")}
	}
	rowsData := revisionsFor(l)
	lst := m.lst(scrRevisions)
	lines := []string{m.titleLine(b.w, "Revisions", fmt.Sprintf("%s · %d revisions", l.name, len(rowsData)))}
	lines = append(lines, m.blank()...)
	cols := []tcol{{"REV", 5, true}, {"LABEL", 0, false}, {"WHEN", 16, false}, {"CHANGES", 9, true}}
	rows, off := m.renderRows(b.w, b.h-len(lines)-1, len(rowsData), lst, func(i int, sel bool) string {
		r := rowsData[i]
		lc := cellStr{s: r.label}
		cc := ccol(r.changes, m.th.dim)
		if r.pending {
			lc = ccol(r.label, m.th.warn)
			cc = ccol(r.changes, m.th.warn)
		}
		return m.rowLine(b.w, cols, []cellStr{ccol(fmt.Sprint(r.rev), m.th.dim), lc, ccol(r.when, m.th.dim), cc}, sel)
	})
	m.lay.rows = rowRegion{top: b.y + len(lines), idxAtY: seq(off, len(rows)), scr: scrRevisions}
	lines = append(lines, rows...)
	return lines
}

func (m *model) viewLibrary(b box) []string {
	if m.libTab == 1 {
		return m.viewLibraryCollections(b)
	}
	idx := m.libIndices()
	lst := m.lst(scrLibrary)
	meta := fmt.Sprintf("%d items", len(m.library))
	if len(idx) != len(m.library) {
		meta = fmt.Sprintf("%d of %d items", len(idx), len(m.library))
	}
	lines := []string{m.titleLine(b.w, "Library", meta)}
	lines = append(lines, m.libTabsLine(b.w))
	lines = append(lines, m.blank()...)
	// The GAME column is redundant once a specific game is filtered, and is
	// dropped on narrow terminals so the important columns survive.
	showGame := m.libGame == "" && b.w >= 96
	cols := []tcol{{"NAME", 0, false}}
	if showGame {
		cols = append(cols, tcol{"GAME", 13, false})
	}
	cols = append(cols, tcol{"VERSION", 10, false}, tcol{"SIZE", 8, true}, tcol{"SOURCE", 11, false}, tcol{"INSTALLED", 12, true})
	lines = append(lines, m.headerLine(b.w, cols))
	rows, off := m.renderRows(b.w, b.h-len(lines)-1, len(idx), lst, func(i int, sel bool) string {
		md := m.library[idx[i]]
		inst := ccol("—", m.th.dim)
		if md.installed > 0 {
			noun := "loadouts"
			if md.installed == 1 {
				noun = "loadout"
			}
			inst = ccol(fmt.Sprintf("%d %s", md.installed, noun), m.th.ok)
		}
		cells := []cellStr{cell(md.name)}
		if showGame {
			cells = append(cells, ccol(md.game, m.th.dim))
		}
		cells = append(cells, ccol(md.version, m.th.dim), ccol(md.size, m.th.dim), ccol(md.source, m.th.dim), inst)
		return m.rowLine(b.w, cols, cells, sel)
	})
	m.lay.rows = rowRegion{top: b.y + len(lines), idxAtY: seq(off, len(rows)), scr: scrLibrary}
	lines = append(lines, rows...)
	return lines
}

// libOptionsLine renders the always-visible filter/sort state of the Library:
// values that differ from the default are highlighted so active filters are
// impossible to miss; the text filter shows its caret while editing.
func (m *model) libOptionsLine(w int) string {
	opt := func(label, val, def string) string {
		v := m.th.meta.Render(val)
		if val != def {
			v = lipgloss.NewStyle().Foreground(m.th.accent).Bold(true).Render(val)
		}
		return m.th.section.Render(label+": ") + v
	}
	gameVal := "All"
	if m.libGame != "" {
		gameVal = m.libGame
	}
	statusVal := "all"
	if m.libStatus != "" {
		statusVal = m.libStatus
	}
	parts := []string{opt("game", gameVal, "All"), opt("installed", statusVal, "all"), opt("sort", m.libSortLabel(), "game")}
	switch {
	case m.filtering:
		parts = append(parts, m.th.section.Render("filter: ")+m.th.inputBox.Render(m.filter+"█"))
	case m.filter != "":
		parts = append(parts, opt("filter", "“"+m.filter+"”", ""))
	}
	line := "  " + strings.Join(parts, m.th.meta.Render(" · "))
	if lipgloss.Width(line) > w {
		line = ansi.Truncate(line, w, "")
	}
	return line
}

func (m *model) libSortLabel() string {
	if m.libSort == "" {
		return "game"
	}
	return m.libSort
}

// libTabsLine renders the Mods | Collections sub-tab strip plus the options
// line, guaranteeing the combined row fits totalW — an options line truncated
// only to the full content width overflows once the tab prefix is prepended,
// wraps, and pushes the command bar off-frame (D-UI-4 violation caught by the
// assertFrame cmd-bar guard).
func (m *model) libTabsLine(totalW int) string {
	prefix := "  " + m.subTabs([]string{"Mods", "Collections"}, m.libTab) + " " + m.th.meta.Render("· ←→ tab")
	if m.libTab == 1 {
		// the filter/sort options belong to the Mods tab only
		return ansi.Truncate(prefix, totalW, "")
	}
	line := prefix + " " + m.libOptionsLine(totalW-lipgloss.Width(prefix)-1)
	if lipgloss.Width(line) > totalW {
		line = ansi.Truncate(line, totalW, "")
	}
	return line
}

// subTabs renders a tab strip with the active tab underlined.
func (m *model) subTabs(names []string, active int) string {
	out := ""
	for i, n := range names {
		s := " " + n + " "
		if i == active {
			out += lipgloss.NewStyle().Foreground(m.th.base).Bold(true).Underline(true).UnderlineSpaces(true).Render(s)
		} else {
			out += m.th.meta.Render(s)
		}
	}
	return out
}

// viewLibraryCollections renders the Collections tab of the Library
// (spec: Analysis 03 page 39 — downloaded revision cards, add-from-link).
func (m *model) viewLibraryCollections(b box) []string {
	lst := m.lst(scrLibrary)
	lines := []string{m.titleLine(b.w, "Library", fmt.Sprintf("%d collections", len(m.collections)))}
	lines = append(lines, m.libTabsLine(b.w))
	lines = append(lines, m.blank()...)
	cols := []tcol{{"NAME", 0, false}, {"GAME", 13, false}, {"REV", 5, true}, {"MODS", 6, true}, {"SIZE", 8, true}, {"STATUS", 17, false}}
	lines = append(lines, m.headerLine(b.w, cols))
	rows, off := m.renderRows(b.w, b.h-len(lines)-1, len(m.collections), lst, func(i int, sel bool) string {
		c := m.collections[i]
		st, sc := c.status, colDim
		switch c.status {
		case "installed":
			st, sc = "✓ installed", colOk
		case "update available":
			st, sc = "⇡ update r"+fmt.Sprint(c.rev+1), colWarn
		}
		return m.rowLine(b.w, cols, []cellStr{
			cell(c.name), ccol(c.game, m.th.dim), ccol(fmt.Sprint(c.rev), m.th.dim),
			ccol(fmt.Sprintf("%d+%d", c.mods, c.optional), m.th.dim), ccol(c.size, m.th.dim),
			ccol(st, m.alias(sc)),
		}, sel)
	})
	m.lay.rows = rowRegion{top: b.y + len(lines), idxAtY: seq(off, len(rows)), scr: scrLibrary}
	lines = append(lines, rows...)
	return lines
}

// ---------- rules: load order + file conflicts (spec: Analysis 03 §b13) ----------

func (m *model) viewRules(b box) []string {
	lst := m.lst(scrRules)
	title := "Rules"
	if _, l := m.curLoadout(); l != nil {
		title = "Rules — " + l.name
	}
	lines := []string{m.titleLine(b.w, title, "")}
	lines = append(lines, ansi.Truncate("  "+m.subTabs([]string{
		fmt.Sprintf("Load order (%d)", len(m.loadOrder)),
		fmt.Sprintf("File conflicts (%d)", len(m.conflicts)),
	}, m.rulesTab)+" "+m.th.meta.Render("· ←→ tab"), b.w, ""))
	lines = append(lines, m.blank()...)
	var rows []string
	var off int
	if m.rulesTab == 0 {
		cols := []tcol{{"#", 4, true}, {"PLUGIN", 0, false}, {"KIND", 5, false}, {"FROM MOD", 28, false}}
		rows, off = m.renderRows(b.w, b.h-len(lines)-1, len(m.loadOrder), lst, func(i int, sel bool) string {
			p := m.loadOrder[i]
			return m.rowLine(b.w, cols, []cellStr{
				ccol(fmt.Sprint(i+1), m.th.dim), cell(p.name), ccol(p.kind, m.th.dim), ccol(p.mod, m.th.dim),
			}, sel)
		})
	} else {
		cols := []tcol{{"PATH", 0, false}, {"WINS", 26, false}, {"FILES", 6, true}}
		rows, off = m.renderRows(b.w, b.h-len(lines)-1, len(m.conflicts), lst, func(i int, sel bool) string {
			c := m.conflicts[i]
			return m.rowLine(b.w, cols, []cellStr{
				cell(c.path), ccol(c.mods[0], m.th.ok), ccol(fmt.Sprint(c.files), m.th.dim),
			}, sel)
		})
	}
	m.lay.rows = rowRegion{top: b.y + len(lines), idxAtY: seq(off, len(rows)), scr: scrRules}
	lines = append(lines, rows...)
	return lines
}

// moveLoadOrder swaps the selected plugin with its neighbor ([ up, ] down).
// Real app: MoveItems/MoveItemDelta (Analysis 03 §b13).
func (m *model) moveLoadOrder(delta int) {
	lst := m.lst(scrRules)
	i := lst.cur
	j := i + delta
	if i < 0 || j < 0 || i >= len(m.loadOrder) || j >= len(m.loadOrder) {
		return
	}
	m.loadOrder[i], m.loadOrder[j] = m.loadOrder[j], m.loadOrder[i]
	lst.cur = j
}

// cycleConflictWinner rotates the priority list — first entry wins
// (real app: ILoadoutManager.ResolveFileConflicts, Analysis 03 §b13).
func (m *model) cycleConflictWinner() tea.Cmd {
	lst := m.lst(scrRules)
	if lst.cur >= len(m.conflicts) {
		return nil
	}
	c := &m.conflicts[lst.cur]
	if len(c.mods) < 2 {
		return nil
	}
	c.mods = append(c.mods[1:], c.mods[0])
	return m.notify("⇅ " + c.mods[0] + " now wins " + c.path + " (mockup)")
}

// ---------- collection detail (spec: Analysis 03 page 41 — read-only Nexus collection) ----------

var collActions = []struct {
	label  string
	danger bool
}{
	{label: "Disable whole collection"},
	{label: "Update to newer revision"},
	{label: "Make local editable copy"},
	{label: "View on Nexus"},
	{label: "Uninstall collection", danger: true},
}

func (m *model) curCollection() *collEntry {
	t := m.top()
	if t.mi >= 0 && t.mi < len(m.collections) {
		return &m.collections[t.mi]
	}
	if len(m.collections) > 0 {
		return &m.collections[0]
	}
	return nil
}

func (m *model) viewCollection(b box) []string {
	c := m.curCollection()
	if c == nil {
		return []string{m.titleLine(b.w, "Collection", ""), m.th.meta.Render("  (none selected)")}
	}
	lst := m.lst(scrCollection)
	lines := []string{m.titleLine(b.w, c.name, c.game)}
	lines = append(lines, "  "+m.th.meta.Render(fmt.Sprintf("revision %d · %d mods (+%d optional) · %s", c.rev, c.mods, c.optional, c.size)))
	lines = append(lines, "  "+m.th.meta.Render(fmt.Sprintf("endorsed %s · %s downloads · %s positive", c.endorse, c.downloads, c.rating)))
	st, sc := c.status, colDim
	switch c.status {
	case "installed":
		st, sc = "✓ installed", colOk
	case "update available":
		st, sc = fmt.Sprintf("⇡ update available → r%d", c.rev+1), colWarn
	}
	lines = append(lines, "  "+m.th.section.Render("status: ")+ccolS(st, m.alias(sc)))
	lines = append(lines, m.blank()...)
	for _, wl := range wrapPlain(c.desc, b.w-4) {
		lines = append(lines, "  "+m.th.meta.Render(wl))
	}
	lines = append(lines, m.blank()...)
	lines = append(lines, m.th.section.Render("ACTIONS"))
	rowTop := b.y + len(lines)
	for i, a := range collActions {
		label := a.label
		if i == 0 && c.status == "disabled" {
			label = "Enable whole collection"
		}
		if i == 1 && c.status == "update available" {
			label = fmt.Sprintf("Update to revision %d (current r%d)", c.rev+1, c.rev)
		}
		line := "  " + truncPad(label, b.w-6)
		if i == lst.cur {
			st := m.th.rowSel
			if a.danger {
				st = lipgloss.NewStyle().Reverse(true)
			}
			line = st.Width(b.w).Render("▸ " + truncPad(label, b.w-6))
		} else if a.danger {
			line = "  " + m.th.btnDanger.Render(truncPad(label, b.w-6))
		}
		lines = append(lines, padStyled(line, b.w))
	}
	m.lay.rows = rowRegion{top: rowTop, idxAtY: seq(0, len(collActions)), scr: scrCollection}
	return lines
}

// ---------- group files (spec: Analysis 03 page 45; preview + $EDITOR per D-UI-10) ----------

func (m *model) gfVisible() []int {
	var out []int
	skipBelow := -1
	for i, n := range m.groupFiles {
		if skipBelow >= 0 {
			if n.depth > skipBelow {
				continue
			}
			skipBelow = -1
		}
		out = append(out, i)
		if n.dir && m.gfCollapsed[i] {
			skipBelow = n.depth
		}
	}
	return out
}

func (m *model) viewGroupFiles(b box) []string {
	t := m.top()
	modName := "Mod"
	if _, l := m.curLoadout(); l != nil && t.mi >= 0 && t.mi < len(l.mods) {
		modName = l.mods[t.mi].name
	}
	if len(m.groupFiles) == 0 {
		m.groupFiles = fakeGroupFiles(modName)
	}
	vis := m.gfVisible()
	lst := m.lst(scrGroupFiles)
	files := 0
	for _, n := range m.groupFiles {
		if !n.dir {
			files++
		}
	}
	lines := []string{m.titleLine(b.w, "Files — "+modName, fmt.Sprintf("%d files", files))}
	lines = append(lines, ansi.Truncate("  "+m.th.meta.Render("enter: expand/collapse · files preview read-only · edit via $EDITOR"), b.w, ""))
	lines = append(lines, m.blank()...)
	nameW := b.w - 2 - 10
	if nameW < 20 {
		nameW = 20
	}
	rows, off := m.renderRows(b.w, b.h-len(lines)-1, len(vis), lst, func(i int, sel bool) string {
		n := m.groupFiles[vis[i]]
		name := m.th.meta.Render(strings.Repeat(" ", 2*n.depth)) +
			lipgloss.NewStyle().Foreground(m.th.base).Bold(n.dir).Render(m.diffMark(vis[i], n)+" "+n.name)
		styled := "  " + padStyled(name, nameW) + m.th.meta.Render(padLeft(n.size, 10))
		if lipgloss.Width(styled) > b.w {
			styled = ansi.Truncate(styled, b.w, "")
		}
		if sel {
			return m.th.rowSel.Width(b.w).Render(styled)
		}
		return padStyled(styled, b.w)
	})
	m.lay.rows = rowRegion{top: b.y + len(lines), idxAtY: seq(off, len(rows)), scr: scrGroupFiles}
	lines = append(lines, rows...)
	return lines
}

// ---------- external changes (spec: Analysis 03 §b3 — ingest/keep, 3-way semantics) ----------

func (m *model) viewExternal(b box) []string {
	lst := m.lst(scrExternal)
	g := m.curGame()
	title := "External changes"
	if g != nil {
		title = "External changes — " + g.short
	}
	lines := []string{m.titleLine(b.w, title, fmt.Sprintf("%d since last apply", len(m.extChanges)))}
	lines = append(lines, ansi.Truncate("  "+m.th.meta.Render("i ingest all → CAS + journal · x keep (ignore)"), b.w, ""))
	lines = append(lines, m.blank()...)
	cols := []tcol{{"PATH", 0, false}, {"CHANGE", 10, false}, {"WHEN", 12, false}, {"SIZE", 8, true}}
	rows, off := m.renderRows(b.w, b.h-len(lines)-1, len(m.extChanges), lst, func(i int, sel bool) string {
		r := m.extChanges[i]
		cc := colWarn
		switch r.change {
		case "added":
			cc = colOk
		case "deleted":
			cc = colErr
		}
		return m.rowLine(b.w, cols, []cellStr{cell(r.path), ccol(r.change, m.alias(cc)), ccol(r.when, m.th.dim), ccol(r.size, m.th.dim)}, sel)
	})
	m.lay.rows = rowRegion{top: b.y + len(lines), idxAtY: seq(off, len(rows)), scr: scrExternal}
	lines = append(lines, rows...)
	return lines
}

func (m *model) viewDownloads(b box) []string {
	lst := m.lst(scrDownloads)
	active, paused := 0, 0
	for _, d := range m.downloads {
		switch d.state {
		case "downloading":
			active++
		case "paused":
			paused++
		}
	}
	lines := []string{m.titleLine(b.w, "Downloads", fmt.Sprintf("%d active · %d paused · %d total", active, paused, len(m.downloads)))}
	lines = append(lines, m.blank()...)
	cols := []tcol{{"NAME", 0, false}, {"SIZE", 7, true}, {"PROGRESS", 20, false}, {"RATE", 10, true}, {"STATE", 12, false}}
	barW := 12
	rows, off := m.renderRows(b.w, b.h-len(lines)-1, len(m.downloads), lst, func(i int, sel bool) string {
		d := m.downloads[i]
		filled := int(d.pct*float64(barW) + 0.5)
		bar := strings.Repeat("█", filled) + strings.Repeat("░", barW-filled) + fmt.Sprintf(" %3d%%", int(d.pct*100))
		bc, st := m.th.accent, ccol("downloading", m.th.accent)
		switch d.state {
		case "paused":
			bc, st = m.th.warn, ccol("paused", m.th.warn)
		case "done":
			bc, st = m.th.ok, ccol("✓ done", m.th.ok)
			bar = strings.Repeat("█", barW) + " 100%"
		}
		return m.rowLine(b.w, cols, []cellStr{cell(d.name), ccol(d.size, m.th.dim), ccol(bar, bc), ccol(d.rate, m.th.dim), st}, sel)
	})
	m.lay.rows = rowRegion{top: b.y + len(lines), idxAtY: seq(off, len(rows)), scr: scrDownloads}
	lines = append(lines, rows...)
	return lines
}

func (m *model) viewSettings(b box) []string {
	lst := m.lst(scrSettings)
	lines := []string{m.titleLine(b.w, "Settings", "data-driven · mirrors config inventory")}
	lines = append(lines, m.blank()...)
	var idxAtY []int
	last := ""
	rowTop := b.y + len(lines)
	nameW, ctlW := 32, 20
	for i, s := range m.settings {
		if s.section != last {
			if last != "" {
				lines = append(lines, m.blank()...)
				idxAtY = append(idxAtY, -1)
			}
			lines = append(lines, m.th.section.Render(strings.ToUpper(s.section)))
			idxAtY = append(idxAtY, -1)
			last = s.section
		}
		sel := lst.cur == i
		ctl := ""
		switch s.kind {
		case "toggle":
			if s.value == "on" {
				ctl = lipgloss.NewStyle().Foreground(m.th.ok).Render(truncPad("[✓] on", ctlW))
			} else {
				ctl = lipgloss.NewStyle().Foreground(m.th.dim).Render(truncPad("[ ] off", ctlW))
			}
		case "combo":
			ctl = lipgloss.NewStyle().Foreground(m.th.accent).Render(truncPad("< "+s.value+" >", ctlW))
		case "path":
			ctl = lipgloss.NewStyle().Foreground(m.th.dim).Render(truncPad(s.value, ctlW))
		}
		marker := "  "
		if sel {
			marker = "▸ "
		}
		name := truncPad(s.name, nameW)
		// marker(2) + name + gap(2) + ctl + gap(2) + hint must equal exactly
		// b.w — the old formula forgot one gap, overflowing 2 cells and
		// wrapping (D-UI-4 violation found by wireframe extraction).
		hintW := b.w - 2 - nameW - 2 - ctlW - 2
		hint := ""
		if hintW > 4 {
			hint = m.th.meta.Render(truncPad(s.hint, hintW))
		}
		if sel {
			// reverse-video block covers only the non-hint part, so the total
			// line stays exactly b.w cells wide.
			line := m.th.rowSel.Width(b.w - lipgloss.Width(hint)).Render(marker + name + "  " + ctl)
			line = padStyled(line, b.w-lipgloss.Width(hint)) + hint
			lines = append(lines, line)
		} else {
			lines = append(lines, padStyled(marker+name+"  "+ctl+"  "+hint, b.w))
		}
		idxAtY = append(idxAtY, i)
	}
	m.lay.rows = rowRegion{top: rowTop, idxAtY: idxAtY, scr: scrSettings}
	return lines
}

// ---------- diagnostics (spec: Analysis 03 — severity filters + counts + plaintext details) ----------

var diagSeverities = []string{"", "error", "warn", "info"}

func (m *model) diagIndices() []int {
	var out []int
	for i, d := range m.diagnostics {
		if m.diagSev == "" || d.sev == m.diagSev {
			out = append(out, i)
		}
	}
	return out
}

func (m *model) sevCell(sev string) cellStr {
	switch sev {
	case "error":
		return cellStr{s: "✗ error", col: m.th.errCol, bold: true}
	case "warn":
		return cellStr{s: "! warn", col: m.th.warn}
	default:
		return cellStr{s: "· info", col: m.th.dim}
	}
}

func (m *model) viewDiagnostics(b box) []string {
	idx := m.diagIndices()
	lst := m.lst(scrDiagnostics)
	counts := map[string]int{}
	for _, d := range m.diagnostics {
		counts[d.sev]++
	}
	meta := fmt.Sprintf("%d error · %d warn · %d info", counts["error"], counts["warn"], counts["info"])
	g, l := m.curLoadout()
	title := "Diagnostics"
	if g != nil {
		title = "Diagnostics — " + g.short
		if l != nil {
			title += " · " + l.name
		}
	}
	lines := []string{m.titleLine(b.w, title, meta)}
	sevVal := "all"
	if m.diagSev != "" {
		sevVal = m.diagSev
	}
	sevStyle := m.th.meta
	if m.diagSev != "" {
		sevStyle = lipgloss.NewStyle().Foreground(m.th.accent).Bold(true)
	}
	optLine := "  " + m.th.section.Render("severity: ") + sevStyle.Render(sevVal) + m.th.meta.Render("   (s cycles)")
	if lipgloss.Width(optLine) > b.w {
		optLine = ansi.Truncate(optLine, b.w, "")
	}
	lines = append(lines, optLine)
	lines = append(lines, m.blank()...)
	cols := []tcol{{"", 8, false}, {"TITLE", 0, false}, {"SOURCE", 30, false}}
	rows, off := m.renderRows(b.w, b.h-len(lines)-1, len(idx), lst, func(i int, sel bool) string {
		d := m.diagnostics[idx[i]]
		return m.rowLine(b.w, cols, []cellStr{m.sevCell(d.sev), cell(d.title), ccol(d.source, m.th.dim)}, sel)
	})
	m.lay.rows = rowRegion{top: b.y + len(lines), idxAtY: seq(off, len(rows)), scr: scrDiagnostics}
	lines = append(lines, rows...)
	return lines
}

// ---------- apply diff file tree (spec: Analysis 03 §b12 — ApplyDiffPage / DiffTreeViewModel) ----------

// diffVisible flattens the tree honoring collapsed directories.
func (m *model) diffVisible() []int {
	nodes := m.diffNodes
	var out []int
	skipBelow := -1
	for i, n := range nodes {
		if skipBelow >= 0 {
			if n.depth > skipBelow {
				continue
			}
			skipBelow = -1
		}
		out = append(out, i)
		if n.dir && m.diffCollapsed[i] {
			skipBelow = n.depth
		}
	}
	return out
}

func (m *model) diffStats() (add, del, rep int, size string) {
	var total float64
	for _, n := range m.diffNodes {
		if n.dir {
			continue
		}
		total += sizeMB(n.size)
		switch n.state {
		case '+':
			add++
		case '−':
			del++
		case '~':
			rep++
		}
	}
	size = fmt.Sprintf("%.1f MB", total)
	return
}

func (m *model) viewApplyDiff(b box) []string {
	vis := m.diffVisible()
	lst := m.lst(scrApplyDiff)
	add, del, rep, size := m.diffStats()
	meta := fmt.Sprintf("+%d −%d ~%d files · %s", add, del, rep, size)
	title := "Apply diff"
	if _, l := m.curLoadout(); l != nil {
		title = "Apply diff — " + l.name
	}
	lines := []string{m.titleLine(b.w, title, meta)}
	lines = append(lines, ansi.Truncate("  "+
		ccolS("+ add", m.th.ok)+"  "+
		ccolS("− remove", m.th.errCol)+"  "+
		ccolS("~ replace", m.th.warn)+"  "+
		m.th.meta.Render("enter expand/collapse · F9 apply"), b.w, ""))
	lines = append(lines, m.blank()...)
	nameW := b.w - 2 - 3 - 10
	if nameW < 20 {
		nameW = 20
	}
	rows, off := m.renderRows(b.w, b.h-len(lines)-1, len(vis), lst, func(i int, sel bool) string {
		n := m.diffNodes[vis[i]]
		icon, ic := " ", m.th.dim
		switch n.state {
		case '+':
			icon, ic = "+", m.th.ok
		case '−':
			icon, ic = "−", m.th.errCol
		case '~':
			icon, ic = "~", m.th.warn
		}
		indent := m.th.meta.Render(strings.Repeat(" ", 2*n.depth))
		name := indent + lipgloss.NewStyle().Foreground(ic).Bold(n.dir).Render(icon+" "+m.diffMark(vis[i], n)+" "+n.name)
		styled := "  " + padStyled(name, nameW) + m.th.meta.Render(padLeft(n.size, 10))
		if lipgloss.Width(styled) > b.w {
			styled = ansi.Truncate(styled, b.w, "")
		}
		if sel {
			return m.th.rowSel.Width(b.w).Render(styled)
		}
		return padStyled(styled, b.w)
	})
	m.lay.rows = rowRegion{top: b.y + len(lines), idxAtY: seq(off, len(rows)), scr: scrApplyDiff}
	lines = append(lines, rows...)
	return lines
}

// diffMark returns the expand/collapse marker for a diff tree node.
func (m *model) diffMark(i int, n diffNode) string {
	if !n.dir {
		return " "
	}
	if m.diffCollapsed[i] {
		return "▸"
	}
	return "▾"
}

// ccolS renders a colored string (helper for legend lines).
func ccolS(s string, c color.Color) string {
	return lipgloss.NewStyle().Foreground(c).Render(s)
}
