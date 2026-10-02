// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors
//
// Overlay layer: command palette (ctrl+P), help/keymap sheet (F1), the dialog
// primitive (buttons + optional text input) and toasts. Per Plan 02 §4 every
// interactive flow routes through exactly these two modal primitives.

package main

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

type overlayKind int

const (
	ovNone overlayKind = iota
	ovPalette
	ovHelp
	ovFomod
	ovLogin
	ovColl
	ovJobs
	ovWelcome
	ovMessages
)

// ---------- toasts ----------

type clearToastMsg struct{ seq int }

func (m *model) notify(s string) tea.Cmd {
	m.toastSeq++
	seq := m.toastSeq
	m.toast = s
	return func() tea.Msg {
		time.Sleep(2600 * time.Millisecond)
		return clearToastMsg{seq: seq}
	}
}

// ---------- palette ----------

type actFunc func(m *model, input string) tea.Cmd

type paletteItem struct {
	label string
	act   actFunc
}

type paletteState struct {
	query string
	sel   int
}

func (m *model) openPalette() {
	m.palette = paletteState{}
	m.overlay = ovPalette
}

func (m *model) gotoRoot(entries ...stackEntry) {
	m.stack = append([]stackEntry(nil), entries...)
	m.overlay = ovNone
}

func (m *model) topContext() (gi, li int, ok bool) {
	for i := len(m.stack) - 1; i >= 0; i-- {
		e := m.stack[i]
		if e.li >= 0 && e.gi >= 0 {
			return e.gi, e.li, true
		}
	}
	return -1, -1, false
}

func (m *model) allPaletteItems() []paletteItem {
	nav := func(entries ...stackEntry) actFunc {
		return func(m *model, _ string) tea.Cmd {
			m.gotoRoot(entries...)
			return nil
		}
	}
	items := []paletteItem{
		{"Go to Home", nav(stackEntry{scr: scrHome, gi: -1, li: -1})},
		{"Go to Games", nav(stackEntry{scr: scrGames, gi: -1, li: -1})},
		{"Go to Library", nav(stackEntry{scr: scrLibrary, gi: -1, li: -1})},
		{"Go to Downloads", nav(stackEntry{scr: scrDownloads, gi: -1, li: -1})},
		{"Go to Settings", nav(stackEntry{scr: scrSettings, gi: -1, li: -1})},
	}
	for gi, g := range m.games {
		if !g.managed {
			continue
		}
		items = append(items, paletteItem{
			"Open " + g.name + " — loadouts",
			nav(stackEntry{scr: scrGames, gi: -1, li: -1}, stackEntry{scr: scrGame, gi: gi, li: -1}),
		})
	}
	if gi, li, ok := m.topContext(); ok && gi < len(m.games) && li < len(m.games[gi].loadouts) {
		g, l := m.games[gi], m.games[gi].loadouts[li]
		items = append(items,
			paletteItem{"Apply " + l.name + " to " + g.short, func(m *model, _ string) tea.Cmd { m.applyDialog(); return nil }},
			paletteItem{"Launch " + g.name, func(m *model, _ string) tea.Cmd { return m.launchToast() }},
			paletteItem{"Revisions of " + l.name, nav(stackEntry{scr: scrGame, gi: gi, li: -1}, stackEntry{scr: scrMods, gi: gi, li: li}, stackEntry{scr: scrRevisions, gi: gi, li: li})},
		)
	}
	items = append(items,
		paletteItem{"Help — keyboard & command list (F1)", func(m *model, _ string) tea.Cmd { m.helpOff = 0; m.overlay = ovHelp; return nil }},
		paletteItem{"Open changelog in browser", func(m *model, _ string) tea.Cmd {
			return m.notify("▶ xdg-open https://github.com/apocrypha-tui/releases (mockup · D-UI-14)")
		}},
		paletteItem{"Check for mod updates", func(m *model, _ string) tea.Cmd { return m.notify("⇣ Checking for updates… (mockup)") }},
		paletteItem{"Cycle theme (F6)", func(m *model, _ string) tea.Cmd { m.cycleTheme(); return nil }},
		paletteItem{"Cycle style (compact / standard / heavy)", func(m *model, _ string) tea.Cmd { m.cycleStyle(); return nil }},
		paletteItem{"Cycle layout (A stack / B sidebar / C hybrid)", func(m *model, _ string) tea.Cmd { m.cycleShape(); return nil }},
		paletteItem{"Quit", func(m *model, _ string) tea.Cmd { return tea.Quit }},
	)
	// Session-3 surfaces
	if m.loggedIn {
		items = append(items, paletteItem{"Log out of Nexus (demo)", func(m *model, _ string) tea.Cmd {
			m.loggedIn = false
			return m.notify("! Logged out — oauth tokens deleted")
		}})
	} else {
		items = append(items, paletteItem{"Log in to Nexus…", func(m *model, _ string) tea.Cmd { m.openLogin(); return nil }})
	}
	items = append(items,
		paletteItem{"Jobs panel (ctrl+J)", func(m *model, _ string) tea.Cmd { m.openJobs(); return nil }},
		paletteItem{"Message log (ctrl+L)", func(m *model, _ string) tea.Cmd { m.openMessages(); return nil }},
		paletteItem{"Install collection from link…", func(m *model, _ string) tea.Cmd {
			input := "nxm://collections/skyrimse/curated-vanilla-plus"
			m.dialog = &dialogSpec{
				title:      "Install collection from link",
				body:       []string{"Paste an nxm:// collection link (or accept the demo link)."},
				inputLabel: "Link",
				input:      &input,
				inputFocus: true,
				buttons: []dialogButton{
					{label: "Cancel"},
					{label: "Resolve", act: func(m *model, in string) tea.Cmd {
						if !strings.Contains(in, "nxm://") {
							return m.notify("! Not an nxm:// link")
						}
						return m.notify("⇣ Resolving revision via GraphQL… (mockup)")
					}},
					{label: "Open wizard", act: func(m *model, _ string) tea.Cmd { m.openCollection(); return nil }},
				},
				sel: 1,
			}
			return nil
		}},
		paletteItem{"Show welcome tour", func(m *model, _ string) tea.Cmd { m.openWelcome(); return nil }},
	)
	if gi, li, ok := m.topContext(); ok {
		items = append(items,
			paletteItem{"Rules — load order & file conflicts", func(m *model, _ string) tea.Cmd {
				m.gotoRoot(stackEntry{scr: scrGame, gi: gi, li: -1}, stackEntry{scr: scrMods, gi: gi, li: li}, stackEntry{scr: scrRules, gi: gi, li: li, mi: -1})
				return nil
			}},
			paletteItem{"Review external changes", func(m *model, _ string) tea.Cmd {
				m.gotoRoot(stackEntry{scr: scrGame, gi: gi, li: -1}, stackEntry{scr: scrExternal, gi: gi, li: -1, mi: -1})
				return nil
			}},
			paletteItem{"Health check (diagnostics)", func(m *model, _ string) tea.Cmd {
				m.gotoRoot(stackEntry{scr: scrGame, gi: gi, li: -1}, stackEntry{scr: scrMods, gi: gi, li: li}, stackEntry{scr: scrDiagnostics, gi: gi, li: li})
				return nil
			}},
			paletteItem{"Show pending apply diff", func(m *model, _ string) tea.Cmd {
				m.gotoRoot(stackEntry{scr: scrGame, gi: gi, li: -1}, stackEntry{scr: scrMods, gi: gi, li: li}, stackEntry{scr: scrApplyDiff, gi: gi, li: li})
				return nil
			}},
		)
	}
	for _, p := range allPalettes {
		p := p
		items = append(items, paletteItem{"Use theme — " + p.label(), func(m *model, _ string) tea.Cmd {
			m.setTheme(p)
			return m.notify("✓ Theme: " + p.label())
		}})
	}
	return items
}

func (m *model) filteredPalette() []paletteItem {
	all := m.allPaletteItems()
	q := strings.ToLower(strings.TrimSpace(m.palette.query))
	if q == "" {
		return all
	}
	var out []paletteItem
	for _, it := range all {
		if strings.Contains(strings.ToLower(it.label), q) {
			out = append(out, it)
		}
	}
	return out
}

func (m *model) paletteView() string {
	items := m.filteredPalette()
	if m.palette.sel >= len(items) {
		m.palette.sel = max(0, len(items)-1)
	}
	innerW := min(58, m.w-14)
	var lines []string
	q := m.palette.query
	lines = append(lines, m.th.section.Render("COMMAND PALETTE"))
	lines = append(lines, m.th.inputBox.Render("> "+q+"█"))
	lines = append(lines, "")
	shown := min(9, len(items))
	for i := 0; i < shown; i++ {
		s := "  " + truncPad(items[i].label, innerW-2)
		if i == m.palette.sel {
			lines = append(lines, m.th.rowSel.Width(innerW).Render(s))
		} else {
			lines = append(lines, padStyled(s, innerW))
		}
	}
	if len(items) == 0 {
		lines = append(lines, m.th.meta.Render("  (no matches)"))
	}
	lines = append(lines, "")
	lines = append(lines, m.th.meta.Render("type to filter · ↑↓ select · enter run · esc close"))
	// overlay style carries border+padding: +6 keeps the text area at innerW
	return m.th.overlay.Width(innerW + 6).Render(strings.Join(m.capOverlay(lines), "\n"))
}

func (m *model) runPaletteSel() tea.Cmd {
	items := m.filteredPalette()
	m.overlay = ovNone
	if m.palette.sel < len(items) {
		return items[m.palette.sel].act(m, "")
	}
	return nil
}

// ---------- help / keymap sheet ----------

var helpSections = []struct {
	sec  string
	rows [][2]string
}{
	{"NAVIGATION", [][2]string{
		{"↑ ↓", "move selection"},
		{"enter", "open / activate"},
		{"esc", "back · close · clear filter"},
		{"tab", "sidebar ↔ content (layouts B/C)"},
		{"← →", "switch sub-tab (Library · Rules)"},
	}},
	{"LISTS & TABLES", [][2]string{
		{"pgup pgdn", "page up / down"},
		{"home end", "first / last row"},
		{"space", "toggle mod / pause download"},
		{"/", "filter (Library)"},
		{"g", "Library: cycle game filter"},
		{"i", "Library: installed filter · External: ingest all"},
		{"o", "Library: cycle sort order"},
		{"s", "Diagnostics: cycle severity filter"},
		{"[ ]", "Rules: move plugin in load order"},
		{"w", "Rules: cycle conflict winner"},
	}},
	{"CONTEXT ACTIONS", [][2]string{
		{"F2", "new loadout (game screen)"},
		{"F3", "rules (mods) / external changes (game)"},
		{"F4", "revisions (mods screen)"},
		{"F5", "diagnostics / health check (game context)"},
		{"F9", "apply loadout (mods / diff screens)"},
		{"F10", "launch game (mods screen)"},
		{"v", "files of selected mod (mods screen)"},
		{"x", "unmanage game / cancel download / keep external"},
	}},
	{"DIALOGS", [][2]string{
		{"tab", "cycle buttons / input field"},
		{"← →", "choose button"},
		{"enter", "confirm"},
		{"esc", "cancel"},
	}},
	{"MOUSE", [][2]string{
		{"click", "select row / sidebar item"},
		{"click again", "open / activate"},
		{"wheel", "scroll list under pointer"},
	}},
	{"LOOK — REVIEW TOGGLES", [][2]string{
		{"F6", "cycle theme: dark · dracula · nord · tokyo night · monokai · light"},
		{"F7", "compact / standard / heavy style"},
		{"F8", "layout A stack / B sidebar / C hybrid"},
		{"ctrl+B", "collapse sidebar (B/C)"},
	}},
	{"GLOBAL", [][2]string{
		{"ctrl+P", "command palette — every action, searchable"},
		{"ctrl+J", "jobs panel (progress, pause/cancel)"},
		{"ctrl+L", "message log (event bus)"},
		{"F1  ?", "this help sheet (from any screen)"},
		{"q", "quit"},
	}},
}

func (m *model) helpView() string {
	innerW := min(66, m.w-14)
	keyW := 13
	var lines []string
	lines = append(lines, m.th.section.Render("KEYBOARD — APOCRYPHA.TUI DESIGN MOCKUP"))
	lines = append(lines, "")
	for _, s := range helpSections {
		lines = append(lines, m.th.section.Render(s.sec))
		for _, r := range s.rows {
			k := lipgloss.NewStyle().Foreground(m.th.accent).Bold(true).Render(padStyled(r[0], keyW))
			d := m.th.meta.Render(truncPad(r[1], innerW-keyW-4))
			lines = append(lines, padStyled("  "+k+"  "+d, innerW))
		}
		lines = append(lines, "")
	}
	// window the sheet so it fits short terminals; scroll with ↑↓
	maxL := max(4, m.h-8)
	if len(lines) > maxL {
		m.helpOff = clampi(m.helpOff, 0, len(lines)-maxL)
		shown := append([]string(nil), lines[m.helpOff:m.helpOff+maxL]...)
		more := len(lines) - (m.helpOff + maxL)
		hint := fmt.Sprintf("esc close · ↑↓ scroll (%d above, %d below)", m.helpOff, more)
		shown = append(shown, m.th.meta.Render(hint))
		lines = shown
	} else {
		lines = append(lines, m.th.meta.Render("esc close · ctrl+P searches every command"))
	}
	return m.th.overlay.Width(innerW + 6).Render(strings.Join(m.capOverlay(lines), "\n"))
}

// ---------- dialog primitive ----------

type dialogButton struct {
	label  string
	danger bool
	act    actFunc
}

type dialogSpec struct {
	title      string
	body       []string
	inputLabel string
	input      *string // non-nil → dialog has a text field
	inputFocus bool
	buttons    []dialogButton
	sel        int
}

func wrapPlain(s string, w int) []string {
	return strings.Split(lipgloss.Wrap(s, w, " "), "\n")
}

// capOverlay keeps overlay content within the frame so borders never clip.
func (m *model) capOverlay(lines []string) []string {
	if maxH := m.h - 4; len(lines) > maxH {
		lines = lines[:max(0, maxH)]
	}
	return lines
}

func (m *model) dialogView() string {
	d := m.dialog
	innerW := min(58, m.w-14)
	var lines []string
	lines = append(lines, m.th.screenTitle.Render(d.title))
	lines = append(lines, "")
	for _, b := range d.body {
		if b == "" {
			lines = append(lines, "")
			continue
		}
		for _, wl := range wrapPlain(b, innerW-2) {
			lines = append(lines, "  "+m.th.meta.Render(wl))
		}
	}
	if d.input != nil {
		lines = append(lines, "")
		cur := ""
		if d.inputFocus {
			cur = "█"
		}
		field := m.th.inputBox.Render("[ " + *d.input + cur + " ]")
		if !d.inputFocus {
			field = m.th.meta.Render("[ " + *d.input + " ]")
		}
		lines = append(lines, "  "+m.th.section.Render(d.inputLabel+": ")+field)
	}
	lines = append(lines, "")
	// buttons, right-aligned
	var btns []string
	for i, b := range d.buttons {
		s := "[ " + b.label + " ]"
		switch {
		case i == d.sel:
			btns = append(btns, m.th.btnSel.Render(s))
		case b.danger:
			btns = append(btns, m.th.btnDanger.Render(s))
		default:
			btns = append(btns, m.th.btn.Render(s))
		}
	}
	row := strings.Join(btns, "  ")
	lines = append(lines, padLeft(row, innerW))
	lines = append(lines, "")
	lines = append(lines, m.th.meta.Render("tab move · enter confirm · esc cancel"))
	return m.th.overlay.Width(innerW + 6).Render(strings.Join(m.capOverlay(lines), "\n"))
}

func (m *model) runDialogSel() tea.Cmd {
	d := m.dialog
	if d == nil {
		return nil
	}
	input := ""
	if d.input != nil {
		input = strings.TrimSpace(*d.input)
	}
	var act actFunc
	if d.sel < len(d.buttons) {
		act = d.buttons[d.sel].act
	}
	m.dialog = nil
	if act != nil {
		return act(m, input)
	}
	return nil
}

// ---------- dialog builders ----------

func closeBtn() dialogButton {
	return dialogButton{label: "Close"}
}

func (m *model) applyDialog() {
	g, l := m.curLoadout()
	_, li, ok := m.topContext()
	if l == nil || !ok {
		return
	}
	n := l.pendingCount()
	if n == 0 {
		m.dialog = &dialogSpec{
			title:   "Apply",
			body:    []string{"No pending changes — " + g.name + " is in sync at rev " + strconv.Itoa(l.rev) + "."},
			buttons: []dialogButton{closeBtn()},
		}
		return
	}
	noun := "changes will be applied"
	if n == 1 {
		noun = "change will be applied"
	}
	body := []string{fmt.Sprintf("%d %s to %s (%s):", n, noun, l.name, g.short), ""}
	shown := 0
	for _, md := range l.mods {
		if !md.isPending() || shown >= 6 {
			continue
		}
		if md.enabled {
			body = append(body, "  + enable  "+md.name)
		} else {
			body = append(body, "  − disable "+md.name)
		}
		shown++
	}
	if n > shown {
		body = append(body, fmt.Sprintf("  … and %d more", n-shown))
	}
	body = append(body, "", "Game files are backed up to the CAS before any change.")
	m.dialog = &dialogSpec{
		title: "Apply loadout",
		body:  body,
		buttons: []dialogButton{
			{label: "Cancel"},
			{label: "Show diff", act: func(m *model, _ string) tea.Cmd {
				if gi, li, ok := m.topContext(); ok {
					m.push(stackEntry{scr: scrApplyDiff, gi: gi, li: li})
				}
				return nil
			}},
			{label: "Apply", act: func(m *model, _ string) tea.Cmd {
				for i := range l.mods {
					l.mods[i].base = l.mods[i].enabled
				}
				l.rev++
				l.lastApplied = "just now"
				g.applied = li
				m.rebuildSidebar()
				return m.notify(fmt.Sprintf("✓ Applied %s — rev %d", l.name, l.rev))
			}},
		},
		sel: 2,
	}
}

func (m *model) launchToast() tea.Cmd {
	g := m.curGame()
	if g == nil {
		return m.notify("! No game context — open a game first")
	}
	return m.notify("▶ Launching " + g.name + " via steam://run/" + g.appid + " (mockup)")
}

func (m *model) unmanageDialog(gi int) {
	g := m.games[gi]
	m.dialog = &dialogSpec{
		title: "Unmanage " + g.name + "?",
		body: []string{
			fmt.Sprintf("This removes %d loadouts from management.", len(g.loadouts)),
			"Game files on disk are NOT touched; library archives are kept.",
		},
		buttons: []dialogButton{
			{label: "Cancel"},
			{label: "Unmanage", danger: true, act: func(m *model, _ string) tea.Cmd {
				g.managed = false
				g.loadouts = nil
				g.applied = -1
				for k := range m.expanded {
					if k == gi {
						delete(m.expanded, gi)
					}
				}
				m.rebuildSidebar()
				m.gotoRoot(stackEntry{scr: scrGames, gi: -1, li: -1})
				return m.notify("! Unmanaged " + g.name)
			}},
		},
	}
}

func (m *model) manageDialog(gi int) {
	g := m.games[gi]
	m.dialog = &dialogSpec{
		title: "Manage " + g.name + "?",
		body: []string{
			"Creates an initial loadout and indexes the game folder.",
			"Path: " + g.path,
		},
		buttons: []dialogButton{
			{label: "Cancel"},
			{label: "Manage", act: func(m *model, _ string) tea.Cmd {
				g.managed = true
				g.loadouts = []*loadout{{name: "Vanilla", lastApplied: "never", rev: 1}}
				g.applied = -1
				m.expanded[gi] = true
				m.rebuildSidebar()
				return m.notify("✓ Managed " + g.name + " — indexing game files (mockup)")
			}},
		},
		sel: 1,
	}
}

func (m *model) newLoadoutDialog(gi int) {
	g := m.games[gi]
	input := ""
	m.dialog = &dialogSpec{
		title:      "New loadout — " + g.name,
		body:       []string{"A fresh loadout starts empty; install mods from the Library afterwards."},
		inputLabel: "Name",
		input:      &input,
		inputFocus: true,
		buttons: []dialogButton{
			{label: "Cancel"},
			{label: "Create", act: func(m *model, in string) tea.Cmd {
				if strings.TrimSpace(in) == "" {
					return m.notify("! Loadout name empty — nothing created")
				}
				lib := fakeLibrary()
				mods := mkMods([]int{0, 1, 2}, []bool{true, true, true}, lib)
				g.loadouts = append(g.loadouts, &loadout{name: in, lastApplied: "never", rev: 1, mods: mods})
				m.rebuildSidebar()
				return m.notify("✓ Created loadout " + in)
			}},
		},
		sel: 1,
	}
}

func (m *model) modDetailDialog(libIdx int) {
	md := m.library[libIdx]
	inst := "Not installed"
	if md.installed > 0 {
		inst = fmt.Sprintf("Installed in %d loadouts", md.installed)
	}
	kind := "Standard archive — installs as-is"
	if md.isFomod() {
		kind = "FOMOD installer — choices requested during install"
	}
	body := []string{
		fmt.Sprintf("%s · version %s · %s · source: %s", md.game, md.version, md.size, md.source),
		"",
		md.desc,
		"",
		inst,
		kind,
	}
	_, l := m.curLoadout()
	installLabel := "Install"
	if l != nil {
		installLabel = "Install → " + l.name
	}
	m.dialog = &dialogSpec{
		title: md.name,
		body:  body,
		buttons: []dialogButton{
			closeBtn(),
			{label: installLabel, act: func(m *model, _ string) tea.Cmd {
				if l == nil && !md.isFomod() {
					return m.notify("! No loadout context — open a loadout first")
				}
				if md.isFomod() {
					m.openFomod(md.name)
					return nil
				}
				return m.notify("⇣ Queued install: " + md.name + " → " + l.name + " (mockup)")
			}},
		},
		sel: 1,
	}
}

// diagDetailDialog renders a diagnostic entry as plaintext (spec: Analysis 03 —
// markdown details degrade to plain text in the TUI).
func (m *model) diagDetailDialog(i int) {
	d := m.diagnostics[i]
	body := append([]string{fmt.Sprintf("severity: %s · source: %s", d.sev, d.source), ""}, strings.Split(d.detail, "\n")...)
	m.dialog = &dialogSpec{
		title:   d.title,
		body:    body,
		buttons: []dialogButton{closeBtn()},
	}
}

func (m *model) diffDialog(r revisionRow) {
	plus, minus := 2, 1
	body := []string{fmt.Sprintf("Revision %d — %s", r.rev, r.label), ""}
	plusStyle := lipgloss.NewStyle().Foreground(m.th.ok)
	minusStyle := lipgloss.NewStyle().Foreground(m.th.errCol)
	paths := []string{"Data/SkyUI/skyui_inventory.swf", "Data/meshes/clutter/steelhelmet.nif", "Data/Textures/hud/compass.dds", "Data/Scripts/frostfall.pex"}
	for i := 0; i < plus && i < len(paths); i++ {
		body = append(body, plusStyle.Render("+  "+paths[i]))
	}
	for i := 0; i < minus; i++ {
		body = append(body, minusStyle.Render("−  "+paths[len(paths)-1-i]))
	}
	body = append(body, "", "(mock diff — real diffs render the sync file tree)")
	m.dialog = &dialogSpec{title: "Revision diff", body: body, buttons: []dialogButton{closeBtn()}}
}

// ---------- session-4 dialogs ----------

// conflictDialog renders the winner/loser priority list for one path
// (spec: Analysis 03 §b13 — ResolveFileConflicts; report is markdown→plain per §e).
func (m *model) conflictDialog(i int) {
	c := m.conflicts[i]
	body := []string{c.path, ""}
	for j, mod := range c.mods {
		tag := ""
		if j == 0 {
			tag = "  ← WINS"
		}
		body = append(body, fmt.Sprintf("%d. %s%s", j+1, mod, tag))
	}
	body = append(body, "",
		fmt.Sprintf("%d file(s) affected · w cycles the winner", c.files),
		"Loser copies stay in the CAS — nothing is deleted.")
	m.dialog = &dialogSpec{title: "File conflict", body: body, buttons: []dialogButton{closeBtn()}}
}

// isTextFile gates the $EDITOR handoff (D-UI-10: no editor for binaries).
func isTextFile(name string) bool {
	for _, ext := range []string{".ini", ".txt", ".cfg", ".json", ".xml", ".toml"} {
		if strings.HasSuffix(strings.ToLower(name), ext) {
			return true
		}
	}
	return false
}

// previewDialog is the read-only file preview with the D-UI-10 $EDITOR handoff.
func (m *model) previewDialog(name string) {
	body := fakeFilePreview(name)
	btns := []dialogButton{closeBtn()}
	if isTextFile(name) {
		btns = append(btns, dialogButton{label: "Edit in $EDITOR", act: func(m *model, _ string) tea.Cmd {
			return m.notify("▶ $EDITOR /tmp/apocrypha-edit/" + name + " — re-hash + CAS backup on save (mockup)")
		}})
	}
	btns = append(btns, dialogButton{label: "Delete file", danger: true, act: func(m *model, _ string) tea.Cmd {
		return m.notify("! Deleted " + name + " — previous copy kept in CAS, revision +1 (mockup)")
	}})
	m.dialog = &dialogSpec{title: "File — " + name, body: body, buttons: btns}
}

func (m *model) extIngestDialog() {
	n := len(m.extChanges)
	m.dialog = &dialogSpec{
		title: "Ingest external changes",
		body: []string{
			fmt.Sprintf("%d file(s) changed outside Apocrypha.", n),
			"",
			"Each file is backed up to the CAS and recorded as an",
			"external-change revision — fully revertable.",
		},
		buttons: []dialogButton{
			{label: "Cancel"},
			{label: "Ingest all", act: func(m *model, _ string) tea.Cmd {
				return m.notify(fmt.Sprintf("✓ Ingested %d external changes → CAS backup + revision (mockup)", n))
			}},
		},
		sel: 1,
	}
}

func (m *model) extKeepDialog() {
	n := len(m.extChanges)
	m.dialog = &dialogSpec{
		title: "Keep external changes",
		body: []string{
			fmt.Sprintf("Mark %d file(s) as kept — Apocrypha will not", n),
			"re-prompt about them; disk state stays untouched.",
		},
		buttons: []dialogButton{
			{label: "Cancel"},
			{label: "Keep all", act: func(m *model, _ string) tea.Cmd {
				return m.notify(fmt.Sprintf("✓ Marked %d changes as kept (mockup)", n))
			}},
		},
		sel: 1,
	}
}

// runCollAction executes a row of the collection detail screen
// (spec: Analysis 03 page 41 — CollectionLoadoutPage actions).
func (m *model) runCollAction(i int) tea.Cmd {
	c := m.curCollection()
	if c == nil {
		return nil
	}
	switch i {
	case 0:
		if c.status == "disabled" {
			c.status = "installed"
			return m.notify("✓ Collection enabled — all mods toggled on (mockup)")
		}
		c.status = "disabled"
		return m.notify("! Collection disabled — all mods toggled off (mockup)")
	case 1:
		if c.status != "update available" {
			return m.notify("! Already on the latest revision (r" + fmt.Sprint(c.rev) + ")")
		}
		m.collUpdateDialog(c)
	case 2:
		return m.notify("⧉ Local editable copy created — '" + c.name + " (copy)' (mockup)")
	case 3:
		return m.notify("▶ xdg-open https://nexusmods.com/collections/" + c.name + " (mockup)")
	case 4:
		m.collUninstallDialog(c)
	}
	return nil
}

func (m *model) collUpdateDialog(c *collEntry) {
	m.dialog = &dialogSpec{
		title: "Update collection",
		body: []string{
			fmt.Sprintf("%s: revision %d → %d.", c.name, c.rev, c.rev+1),
			"",
			"New downloads are fetched first; local tweaks in optional",
			"mods are preserved (3-way merge where possible).",
		},
		buttons: []dialogButton{
			{label: "Cancel"},
			{label: fmt.Sprintf("Update to r%d", c.rev+1), act: func(m *model, _ string) tea.Cmd {
				cc := m.curCollection()
				if cc != nil {
					cc.rev++
					cc.status = "installed"
				}
				return m.notify("⇣ Updating collection — 1 new download queued (mockup)")
			}},
		},
		sel: 1,
	}
}

func (m *model) collUninstallDialog(c *collEntry) {
	m.dialog = &dialogSpec{
		title: "Uninstall collection",
		body: []string{
			fmt.Sprintf("Remove all %d mods of '%s' from the loadout?", c.mods, c.name),
			"",
			"Game files are restored from the CAS; downloaded archives",
			"stay in your library.",
		},
		buttons: []dialogButton{
			{label: "Cancel"},
			{label: "Uninstall", danger: true, act: func(m *model, _ string) tea.Cmd {
				cc := m.curCollection()
				if cc != nil {
					cc.status = "not installed"
				}
				m.pop()
				return m.notify("! Collection uninstalled — game files restored from CAS (mockup)")
			}},
		},
	}
}
