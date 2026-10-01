// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors
//
// Wizard & panel overlays (Session 3 surfaces). Everything here is hosted by
// the single overlay primitive (D-UI-2 / Plan 02 §4): FOMOD step-walker
// (spec: Analysis 03 §b6, Analysis 04 §3.3 IGuidedInstaller), Nexus login
// (spec: Analysis 05 §1.1 OAuth PKCE — print URL, open browser, paste
// nxm://oauth/callback, API-key fallback, 3-min window), collection install
// wizard (spec: Analysis 03 §b8 — required/optional, bulk download, manual
// download w/ MD5 verify), jobs panel (spec: Plan 02 §4 IJobMonitor surface,
// task 2.3), first-run welcome (spec: Analysis 03 §b2 WelcomeOverlay) and
// the ctrl+L message log (spec: Plan 02 §4 — event-bus fed).

package main

import (
	"fmt"
	"image/color"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// ---------- shared overlay helpers ----------

type ovBtn struct {
	label  string
	danger bool
	dim    bool
}

func (m *model) buttonBar(btns []ovBtn, sel, innerW int) string {
	parts := make([]string, 0, len(btns))
	for i, b := range btns {
		s := "[ " + b.label + " ]"
		switch {
		case i == sel:
			parts = append(parts, m.th.btnSel.Render(s))
		case b.danger:
			parts = append(parts, m.th.btnDanger.Render(s))
		case b.dim:
			parts = append(parts, m.th.sideHead.Render(s))
		default:
			parts = append(parts, m.th.btn.Render(s))
		}
	}
	return padLeft(strings.Join(parts, "  "), innerW)
}

func (m *model) overlayFrame(innerW int, lines []string) string {
	return m.th.overlay.Width(innerW + 6).Render(strings.Join(m.capOverlay(lines), "\n"))
}

func (m *model) progBar(pct float64, w int, col colorAlias) string {
	filled := int(pct*float64(w) + 0.5)
	if filled > w {
		filled = w
	}
	if filled < 0 {
		filled = 0
	}
	bar := strings.Repeat("█", filled) + strings.Repeat("░", w-filled)
	return lipgloss.NewStyle().Foreground(m.alias(col)).Render(bar + fmt.Sprintf(" %3d%%", int(pct*100)))
}

// colorAlias keeps fake-data color tags decoupled from lipgloss types.
type colorAlias string

const (
	colAccent colorAlias = "accent"
	colOk     colorAlias = "ok"
	colWarn   colorAlias = "warn"
	colErr    colorAlias = "err"
	colDim    colorAlias = "dim"
)

func (m *model) alias(c colorAlias) color.Color {
	switch c {
	case colOk:
		return m.th.ok
	case colWarn:
		return m.th.warn
	case colErr:
		return m.th.errCol
	case colDim:
		return m.th.dim
	default:
		return m.th.accent
	}
}

// ---------- FOMOD wizard ----------

type fomodState struct {
	modName string
	target  string
	steps   []fomodStep
	step    int
	cursor  int  // flattened option index within the step
	btns    bool // focus on the button bar
	sel     int  // 0 cancel · 1 back · 2 next/install
}

type optRef struct{ g, o int }

func (f *fomodState) flat() []optRef {
	var out []optRef
	for gi := range f.steps[f.step].groups {
		for oi := range f.steps[f.step].groups[gi].opts {
			out = append(out, optRef{gi, oi})
		}
	}
	return out
}

func (m *model) openFomod(modName string) {
	target := "—"
	if _, l := m.curLoadout(); l != nil {
		target = l.name
	}
	m.fomod = &fomodState{modName: modName, target: target, steps: fakeFomod(), sel: 2}
	m.overlay = ovFomod
}

func (m *model) fomodView() string {
	f := m.fomod
	if f == nil {
		return ""
	}
	innerW := min(64, m.w-14)
	lines := []string{m.th.screenTitle.Render("FOMOD installer — " + truncPad(f.modName, innerW-24))}
	lines = append(lines, m.th.meta.Render(fmt.Sprintf("step %d of %d · target: %s", f.step+1, len(f.steps), f.target)))
	lines = append(lines, m.progBar(float64(f.step)/float64(len(f.steps)), min(28, innerW-8), colAccent))
	lines = append(lines, "")
	flat := f.flat()
	cur := -1
	if f.cursor < len(flat) {
		cur = f.cursor
	}
	pos := 0
	for gi := range f.steps[f.step].groups {
		g := &f.steps[f.step].groups[gi]
		lines = append(lines, m.th.section.Render(strings.ToUpper(g.name)))
		for oi := range g.opts {
			o := &g.opts[oi]
			marker := "( )"
			if g.kind == "check" {
				marker = "[ ]"
			}
			if o.checked {
				marker = "(•)"
				if g.kind == "check" {
					marker = "[✓]"
				}
			}
			name := o.name
			st := lipgloss.NewStyle().Foreground(m.th.base)
			if o.required {
				name += " (Required)"
				st = lipgloss.NewStyle().Foreground(m.th.dim)
			}
			mark := "  "
			if pos == cur && !f.btns {
				mark = "▸ "
			}
			line := mark + lipgloss.NewStyle().Foreground(m.alias(colAccent)).Render(marker) + " " + st.Render(truncPad(name, innerW-8))
			lines = append(lines, padStyled(line, innerW))
			if pos == cur && o.desc != "" {
				for _, wl := range wrapPlain(o.desc, innerW-10) {
					lines = append(lines, "      "+m.th.meta.Render(wl))
				}
			}
			pos++
		}
		lines = append(lines, "")
	}
	nextLabel := "Next →"
	if f.step == len(f.steps)-1 {
		nextLabel = "Install ✓"
	}
	btns := []ovBtn{{label: "Cancel"}, {label: "Back", dim: f.step == 0}, {label: nextLabel}}
	lines = append(lines, m.buttonBar(btns, f.sel, innerW))
	lines = append(lines, m.th.meta.Render("↑↓ option · space select · tab buttons · esc cancel"))
	return m.overlayFrame(innerW, lines)
}

func (m *model) fomodKey(k string, msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	f := m.fomod
	if f == nil {
		m.overlay = ovNone
		return m, nil
	}
	flat := f.flat()
	switch k {
	case "esc":
		m.overlay = ovNone
		return m, m.notify("! FOMOD install cancelled — nothing written")
	case "tab", "shift+tab":
		f.btns = !f.btns
	case "left", "h":
		if f.btns {
			f.sel = clampi(f.sel-1, 0, 2)
		}
	case "right", "l":
		if f.btns {
			f.sel = clampi(f.sel+1, 0, 2)
		}
	case "up", "k":
		if !f.btns {
			f.cursor = clampi(f.cursor-1, 0, max(0, len(flat)-1))
		}
	case "down", "j":
		if !f.btns {
			f.cursor = clampi(f.cursor+1, 0, max(0, len(flat)-1))
		}
	case "space":
		if !f.btns {
			m.fomodToggle(flat)
		}
	case "enter":
		if f.btns {
			return m.fomodRunButton()
		}
		m.fomodToggle(flat)
	}
	return m, nil
}

func (m *model) fomodToggle(flat []optRef) {
	f := m.fomod
	if f.cursor >= len(flat) {
		return
	}
	ref := flat[f.cursor]
	g := &f.steps[f.step].groups[ref.g]
	o := &g.opts[ref.o]
	if o.required {
		return
	}
	if g.kind == "radio" {
		for i := range g.opts {
			g.opts[i].checked = i == ref.o
		}
	} else {
		o.checked = !o.checked
	}
}

func (m *model) fomodRunButton() (tea.Model, tea.Cmd) {
	f := m.fomod
	switch f.sel {
	case 0:
		m.overlay = ovNone
		return m, m.notify("! FOMOD install cancelled — nothing written")
	case 1:
		if f.step > 0 {
			f.step--
			f.cursor, f.btns, f.sel = 0, false, 2
		}
	default: // next / install
		if f.step < len(f.steps)-1 {
			f.step++
			f.cursor, f.btns, f.sel = 0, false, 2
		} else {
			name := f.modName
			target := f.target
			m.overlay = ovNone
			return m, m.notify("✓ Installed " + name + " → " + target + " (mockup)")
		}
	}
	return m, nil
}

// ---------- Nexus login overlay ----------

type loginState struct {
	step  string // start | paste | apikey | success | error
	input string
	err   string
	sel   int
}

const fakeLoginURL = "https://users.nexusmods.com/oauth/authorize?client_id=nma&response_type=code&redirect_uri=nxm%3A%2F%2Foauth%2Fcallback&scope=openid+profile+email&state=8f3ac1&code_challenge=E9Mehq…&code_challenge_method=S256"

func (m *model) openLogin() {
	m.login = &loginState{step: "start"}
	m.overlay = ovLogin
}

func (m *model) loginView() string {
	l := m.login
	if l == nil {
		return ""
	}
	innerW := min(66, m.w-14)
	lines := []string{m.th.screenTitle.Render("Nexus login — OAuth2 + PKCE")}
	lines = append(lines, "")
	switch l.step {
	case "success":
		lines = append(lines, lipgloss.NewStyle().Foreground(m.th.ok).Bold(true).Render("  ✓ Logged in as Jaeger (premium)"))
		lines = append(lines, m.th.meta.Render("  rate budget 180/200 · daily reset 03:00 UTC"))
		lines = append(lines, m.th.meta.Render("  tokens stored; refresh handled under the hood"))
		lines = append(lines, "")
		lines = append(lines, m.buttonBar([]ovBtn{{label: "Close"}}, 0, innerW))
	case "paste", "apikey":
		if l.step == "paste" {
			lines = append(lines, m.th.meta.Render("  Paste the full nxm://oauth/callback?code=…&state=… URL"))
			lines = append(lines, m.th.meta.Render("  the browser showed after authorizing:"))
		} else {
			lines = append(lines, m.th.meta.Render("  API-key mode (headless fallback — no browser needed)."))
			lines = append(lines, m.th.meta.Render("  Get a key at nexusmods.com → Settings → API keys:"))
		}
		lines = append(lines, "")
		prefill := ""
		if l.step == "paste" {
			prefill = "nxm://oauth/callback?"
		}
		lines = append(lines, "  "+m.th.inputBox.Render(truncPad("[ "+prefill+l.input+"█ ]", innerW-4)))
		lines = append(lines, "")
		if l.err != "" {
			lines = append(lines, lipgloss.NewStyle().Foreground(m.th.errCol).Render("  ✗ "+l.err))
			lines = append(lines, "")
		}
		lines = append(lines, m.buttonBar([]ovBtn{{label: "Cancel"}, {label: "Submit"}}, l.sel, innerW))
		lines = append(lines, m.th.meta.Render("type · enter submit · esc cancel"))
	default: // start | error
		lines = append(lines, m.th.section.Render("  1 · OPEN THE AUTHORIZATION PAGE"))
		lines = append(lines, "    "+m.th.meta.Render(truncPad(fakeLoginURL, innerW-6)))
		lines = append(lines, "    "+lipgloss.NewStyle().Foreground(m.th.accent).Render("o")+m.th.meta.Render(" opens it via xdg-open (full URL also lands in ctrl+L log)"))
		lines = append(lines, "")
		lines = append(lines, m.th.section.Render("  2 · AUTHORIZE, THEN PASTE THE CALLBACK"))
		lines = append(lines, m.th.meta.Render("    Nexus redirects to nxm://oauth/callback — the desktop handler"))
		lines = append(lines, m.th.meta.Render("    forwards it here automatically; paste it manually if needed."))
		lines = append(lines, "")
		lines = append(lines, "    "+lipgloss.NewStyle().Foreground(m.th.warn).Render("⏱ waiting for callback · 2:47 remaining (3-min window)"))
		if l.step == "error" {
			lines = append(lines, "")
			lines = append(lines, lipgloss.NewStyle().Foreground(m.th.errCol).Render("  ✗ "+l.err))
		}
		lines = append(lines, "")
		lines = append(lines, m.buttonBar([]ovBtn{{label: "Cancel"}, {label: "Use API key"}, {label: "Paste callback…"}}, l.sel, innerW))
		lines = append(lines, m.th.meta.Render("←→ button · enter confirm · o open browser · esc cancel"))
	}
	return m.overlayFrame(innerW, lines)
}

func (m *model) loginKey(k string, msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	l := m.login
	if l == nil {
		m.overlay = ovNone
		return m, nil
	}
	switch l.step {
	case "success":
		if k == "esc" || k == "enter" || k == "space" {
			m.overlay = ovNone
		}
		return m, nil
	case "paste", "apikey":
		switch k {
		case "esc":
			l.step, l.err, l.sel, l.input = "start", "", 2, ""
			return m, nil
		case "tab", "shift+tab", "left", "right":
			l.sel = 1 - l.sel
			return m, nil
		case "backspace":
			l.input = trimLastRune(l.input)
			return m, nil
		case "enter":
			if l.sel == 0 {
				l.step, l.err, l.sel, l.input = "start", "", 2, ""
				return m, nil
			}
			return m, m.loginSubmit()
		}
		if msg.Text != "" && !msg.Mod.Contains(tea.ModCtrl) && !msg.Mod.Contains(tea.ModAlt) {
			l.input += msg.Text
		}
		return m, nil
	default: // start | error
		switch k {
		case "esc":
			m.overlay = ovNone
			return m, m.notify("! Login cancelled — 3-min window closed")
		case "o":
			return m, m.notify("▶ xdg-open " + truncPad(fakeLoginURL, 48) + "… (mockup)")
		case "tab", "shift+tab", "left", "right":
			if k == "left" || k == "shift+tab" {
				l.sel = clampi(l.sel-1, 0, 2)
			} else {
				l.sel = clampi(l.sel+1, 0, 2)
			}
			return m, nil
		case "enter":
			switch l.sel {
			case 0:
				m.overlay = ovNone
				return m, m.notify("! Login cancelled — 3-min window closed")
			case 1:
				l.step, l.sel, l.err = "apikey", 1, ""
			default:
				l.step, l.sel, l.err = "paste", 1, ""
			}
		}
		return m, nil
	}
}

func (m *model) loginSubmit() tea.Cmd {
	l := m.login
	in := strings.TrimSpace(l.input)
	if l.step == "paste" {
		if strings.Contains(in, "code=") {
			l.step = "success"
			m.loggedIn = true
			return m.notify("✓ Logged in as Jaeger (premium)")
		}
		l.err = "callback URL has no ?code= parameter — copy the full nxm:// URL"
		return nil
	}
	if len(in) >= 8 {
		l.step = "success"
		m.loggedIn = true
		return m.notify("✓ API-key mode enabled (headless)")
	}
	l.err = "key too short — expected the full API key string"
	return nil
}

// ---------- collection install wizard ----------

type collState struct {
	title, author, desc string
	items               []collItem
	tab                 int // 0 required · 1 optional
	sel                 int
	btns                bool
	btn                 int // 0 close · 1 download all · 2 install required
	manual              *manualState
}

type manualState struct {
	idx   int
	input string
	err   string
}

func (m *model) openCollection() {
	title, author, desc, items := fakeCollection()
	m.coll = &collState{title: title, author: author, desc: desc, items: items}
	m.overlay = ovColl
}

func (c *collState) tabItems() []int {
	var out []int
	for i, it := range c.items {
		if (c.tab == 0) == it.required {
			out = append(out, i)
		}
	}
	return out
}

func (c *collState) counts() (req, opt, installed int) {
	for _, it := range c.items {
		if it.required {
			req++
		} else {
			opt++
		}
		if it.status == "installed" {
			installed++
		}
	}
	return
}

func (m *model) collView() string {
	c := m.coll
	if c == nil {
		return ""
	}
	innerW := min(76, m.w-8)
	if c.manual != nil {
		return m.manualView(c, innerW)
	}
	req, opt, installed := c.counts()
	lines := []string{m.th.screenTitle.Render("Install collection — " + truncPad(c.title, innerW-24))}
	lines = append(lines, m.th.meta.Render(fmt.Sprintf("by %s · %d required · %d optional · %d/%d installed", c.author, req, opt, installed, len(c.items))))
	lines = append(lines, m.th.meta.Render(truncPad(c.desc, innerW-4)))
	lines = append(lines, m.progBar(float64(installed)/float64(max(1, len(c.items))), min(32, innerW-10), colOk))
	lines = append(lines, "")
	tabLine := ""
	for t, name := range []string{fmt.Sprintf("Required (%d)", req), fmt.Sprintf("Optional (%d)", opt)} {
		s := "  " + name + "  "
		if t == c.tab {
			tabLine += lipgloss.NewStyle().Foreground(m.th.base).Bold(true).Underline(true).UnderlineSpaces(true).Render(s)
		} else {
			tabLine += m.th.meta.Render(s)
		}
	}
	lines = append(lines, tabLine)
	cols := []tcol{{"NAME", 0, false}, {"SIZE", 7, true}, {"SOURCE", 9, false}, {"STATUS", 16, false}}
	idx := c.tabItems()
	if c.sel >= len(idx) {
		c.sel = max(0, len(idx)-1)
	}
	for vi, ii := range idx {
		it := c.items[ii]
		st, sc := it.status, colDim
		switch it.status {
		case "downloading":
			st = fmt.Sprintf("⇣ %3d%%", int(it.pct*100))
			sc = colAccent
		case "downloaded":
			st, sc = "✓ downloaded", colOk
		case "installed":
			st, sc = "✓ installed", colOk
		case "manual":
			st, sc = "! manual needed", colWarn
		case "failed":
			st, sc = "✗ failed", colErr
		}
		cells := []cellStr{cell(it.name), ccol(it.size, m.th.dim), ccol(it.source, m.th.dim), ccol(st, m.alias(sc))}
		lines = append(lines, m.rowLine(innerW, cols, cells, vi == c.sel && !c.btns))
	}
	lines = append(lines, "")
	btns := []ovBtn{{label: "Close"}, {label: "Download all required"}, {label: "Install required"}}
	lines = append(lines, m.buttonBar(btns, c.btn, innerW))
	lines = append(lines, m.th.meta.Render("←→ tab · ↑↓ item · d download · i install · m manual · tab buttons"))
	return m.overlayFrame(innerW, lines)
}

func (m *model) manualView(c *collState, innerW int) string {
	mn := c.manual
	it := c.items[mn.idx]
	lines := []string{m.th.screenTitle.Render("Manual download — " + truncPad(it.name, innerW-22))}
	lines = append(lines, m.th.meta.Render("source: external (not distributed via Nexus)"))
	lines = append(lines, "")
	lines = append(lines, m.th.section.Render("EXPECTED"))
	lines = append(lines, m.th.meta.Render("  MD5 3f2a9c41d0b7e885a6c1f4e2d9b03a77 · 900 KB · .7z archive"))
	lines = append(lines, "")
	lines = append(lines, m.th.section.Render("STEPS"))
	lines = append(lines, m.th.meta.Render("  1. o — open the download page in your browser"))
	lines = append(lines, m.th.meta.Render("  2. save the archive anywhere"))
	lines = append(lines, m.th.meta.Render("  3. type the full path below — hash is verified before ingest"))
	lines = append(lines, "")
	lines = append(lines, "  "+m.th.inputBox.Render(truncPad("[ "+mn.input+"█ ]", innerW-6)))
	if mn.err != "" {
		lines = append(lines, "")
		lines = append(lines, lipgloss.NewStyle().Foreground(m.th.errCol).Render("  ✗ "+mn.err))
	}
	lines = append(lines, "")
	lines = append(lines, m.buttonBar([]ovBtn{{label: "Cancel"}, {label: "Open browser"}, {label: "Verify file"}}, c.btn, innerW))
	lines = append(lines, m.th.meta.Render("type path · enter verify · o open browser · esc cancel"))
	return m.overlayFrame(innerW, lines)
}

func (m *model) collKey(k string, msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	c := m.coll
	if c == nil {
		m.overlay = ovNone
		return m, nil
	}
	if c.manual != nil {
		return m.manualKey(k, msg)
	}
	idx := c.tabItems()
	switch k {
	case "esc":
		m.overlay = ovNone
		return m, nil
	case "tab", "shift+tab":
		c.btns = !c.btns
		return m, nil
	case "left", "right":
		if c.btns {
			if k == "left" {
				c.btn = clampi(c.btn-1, 0, 2)
			} else {
				c.btn = clampi(c.btn+1, 0, 2)
			}
		} else {
			c.tab = 1 - c.tab
			c.sel = 0
		}
		return m, nil
	case "up", "k":
		if !c.btns {
			c.sel = clampi(c.sel-1, 0, max(0, len(idx)-1))
		}
		return m, nil
	case "down", "j":
		if !c.btns {
			c.sel = clampi(c.sel+1, 0, max(0, len(idx)-1))
		}
		return m, nil
	case "d":
		if !c.btns && c.sel < len(idx) {
			it := &c.items[idx[c.sel]]
			if it.status == "queued" {
				it.status, it.pct = "downloading", 0.05
				return m, m.notify("⇣ Queued " + it.name)
			}
		}
		return m, nil
	case "i":
		if !c.btns && c.sel < len(idx) {
			it := &c.items[idx[c.sel]]
			switch it.status {
			case "downloaded":
				it.status = "installed"
				return m, m.notify("✓ Installed " + it.name + " (mockup)")
			case "manual":
				c.manual = &manualState{idx: idx[c.sel]}
				c.btn = 2
			case "queued", "downloading":
				return m, m.notify("! Download " + it.name + " first")
			}
		}
		return m, nil
	case "m":
		if !c.btns && c.sel < len(idx) {
			if c.items[idx[c.sel]].status == "manual" {
				c.manual = &manualState{idx: idx[c.sel]}
				c.btn = 2
			}
		}
		return m, nil
	case "enter":
		if c.btns {
			return m.collRunButton()
		}
		return m, nil
	}
	return m, nil
}

func (m *model) collRunButton() (tea.Model, tea.Cmd) {
	c := m.coll
	switch c.btn {
	case 0:
		m.overlay = ovNone
	case 1:
		n := 0
		for i := range c.items {
			if c.items[i].required && c.items[i].status == "queued" {
				c.items[i].status, c.items[i].pct = "downloading", 0.05
				n++
			}
		}
		if n == 0 {
			return m, m.notify("! Nothing queued — all required items downloaded or manual")
		}
		return m, m.notify(fmt.Sprintf("⇣ Queued %d downloads (parallel ×4 · premium)", n))
	case 2:
		ready, blocked := 0, 0
		for i := range c.items {
			switch {
			case c.items[i].required && c.items[i].status == "downloaded":
				c.items[i].status = "installed"
				ready++
			case c.items[i].required && c.items[i].status == "manual":
				blocked++
			}
		}
		if blocked > 0 {
			return m, m.notify(fmt.Sprintf("! %d item(s) need a manual download first (m)", blocked))
		}
		if ready == 0 {
			return m, m.notify("! Nothing to install — download required items first")
		}
		return m, m.notify(fmt.Sprintf("✓ Installed %d required items → new collection group (mockup)", ready))
	}
	return m, nil
}

func (m *model) manualKey(k string, msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	c := m.coll
	mn := c.manual
	switch k {
	case "esc":
		c.manual = nil
		return m, nil
	case "tab", "shift+tab":
		if c.btn == 2 {
			c.btn = 0
		} else {
			c.btn = 2
		}
		return m, nil
	case "left":
		c.btn = clampi(c.btn-1, 0, 2)
		return m, nil
	case "right":
		c.btn = clampi(c.btn+1, 0, 2)
		return m, nil
	case "o":
		return m, m.notify("▶ xdg-open https://skse.silverlock.org (mockup)")
	case "backspace":
		mn.input = trimLastRune(mn.input)
		return m, nil
	case "enter":
		switch c.btn {
		case 0:
			c.manual = nil
		case 1:
			return m, m.notify("▶ xdg-open https://skse.silverlock.org (mockup)")
		default:
			in := strings.TrimSpace(mn.input)
			if strings.HasSuffix(in, ".7z") || strings.HasSuffix(in, ".zip") || strings.HasSuffix(in, ".rar") {
				c.items[mn.idx].status = "downloaded"
				c.manual = nil
				return m, m.notify("✓ Hash verified — ingested into library (mockup)")
			}
			mn.err = "MD5 mismatch — file rejected, nothing ingested (kept on disk)"
		}
		return m, nil
	}
	if msg.Text != "" && !msg.Mod.Contains(tea.ModCtrl) && !msg.Mod.Contains(tea.ModAlt) {
		mn.input += msg.Text
	}
	return m, nil
}

// ---------- jobs panel (ctrl+J) ----------

func (m *model) openJobs() { m.overlay = ovJobs }

func (m *model) jobsView() string {
	innerW := min(72, m.w-10)
	running := 0
	for _, j := range m.jobs {
		if j.state == "running" {
			running++
		}
	}
	lines := []string{m.th.screenTitle.Render("Jobs")}
	lines = append(lines, m.th.meta.Render(fmt.Sprintf("%d running · %d total · IJobMonitor bridge (task 2.3)", running, len(m.jobs))))
	lines = append(lines, "")
	cols := []tcol{{"NAME", 0, false}, {"PROGRESS", 18, false}, {"RATE", 9, true}, {"ETA", 5, true}, {"STATE", 9, false}}
	if m.jobsSel >= len(m.jobs) {
		m.jobsSel = max(0, len(m.jobs)-1)
	}
	for i, j := range m.jobs {
		icon, ic := "⇣", colAccent
		switch j.kind {
		case "sync":
			icon, ic = "⇄", colAccent
		case "index":
			icon, ic = "▦", colDim
		case "install":
			icon, ic = "⚙", colAccent
		}
		st, sc := j.state, colAccent
		switch j.state {
		case "paused":
			st, sc = "paused", colWarn
		case "done":
			st, sc = "✓ done", colOk
		case "failed":
			icon, ic = "✗", colErr
			st, sc = "failed", colErr
		}
		bar := m.progBar(j.pct, 10, sc)
		cells := []cellStr{ccol(icon+" "+j.name, m.alias(ic)), cell(bar), ccol(j.rate, m.th.dim), ccol(j.eta, m.th.dim), ccol(st, m.alias(sc))}
		lines = append(lines, m.rowLine(innerW, cols, cells, i == m.jobsSel))
	}
	lines = append(lines, "")
	lines = append(lines, m.th.meta.Render("↑↓ select · space pause/resume · x cancel · enter open Downloads · esc close"))
	return m.overlayFrame(innerW, lines)
}

func (m *model) jobsKey(k string, msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch k {
	case "esc":
		m.overlay = ovNone
	case "up", "k":
		m.jobsSel = clampi(m.jobsSel-1, 0, max(0, len(m.jobs)-1))
	case "down", "j":
		m.jobsSel = clampi(m.jobsSel+1, 0, max(0, len(m.jobs)-1))
	case "enter":
		m.overlay = ovNone
		m.gotoRoot(stackEntry{scr: scrDownloads, gi: -1, li: -1})
	case "space":
		if m.jobsSel < len(m.jobs) {
			j := &m.jobs[m.jobsSel]
			switch j.state {
			case "running":
				j.state, j.rate, j.eta = "paused", "—", "—"
			case "paused":
				j.state, j.rate, j.eta = "running", "3.2 MB/s", "3s"
			}
		}
	case "x":
		if m.jobsSel < len(m.jobs) {
			name := m.jobs[m.jobsSel].name
			m.jobs = append(m.jobs[:m.jobsSel], m.jobs[m.jobsSel+1:]...)
			m.jobsSel = clampi(m.jobsSel, 0, max(0, len(m.jobs)-1))
			return m, m.notify("! Cancelled " + name)
		}
	}
	return m, nil
}

// ---------- first-run welcome tour ----------

type welcomeState struct {
	step     int // 0 intro · 1 storage · 2 theme · 3 done
	path     string
	typing   bool
	btns     bool
	sel      int
	themeSel int
}

func (m *model) openWelcome() {
	m.welcome = &welcomeState{step: 0, path: "/data/apocrypha", typing: false, themeSel: int(m.pal)}
	m.overlay = ovWelcome
}

func (m *model) welcomeView() string {
	wl := m.welcome
	if wl == nil {
		return ""
	}
	innerW := min(64, m.w-14)
	var lines []string
	dots := ""
	for i := 0; i < 4; i++ {
		if i == wl.step {
			dots += "● "
		} else {
			dots += "○ "
		}
	}
	lines = append(lines, m.th.screenTitle.Render("Welcome to Apocrypha")+"  "+m.th.meta.Render(dots))
	lines = append(lines, "")
	switch wl.step {
	case 0:
		lines = append(lines, m.th.meta.Render("  A pure-Go mod manager for Linux — local-first, GPL-3.0."))
		lines = append(lines, "")
		lines = append(lines, m.th.section.Render("  WHAT YOU GET"))
		lines = append(lines, m.th.meta.Render("  · journal-backed loadouts — every apply is revertable"))
		lines = append(lines, m.th.meta.Render("  · content-addressed storage — files backed up on change"))
		lines = append(lines, m.th.meta.Render("  · Nexus / Thunderstore / local archives in one library"))
		lines = append(lines, m.th.meta.Render("  · keyboard-first TUI, mouse-friendly, 80×24 and up"))
		lines = append(lines, "")
		lines = append(lines, m.buttonBar([]ovBtn{{label: "Next →"}}, 0, innerW))
	case 1:
		lines = append(lines, m.th.section.Render("  STORAGE LOCATION"))
		lines = append(lines, m.th.meta.Render("  CAS + archives live here. Changeable later in Settings."))
		lines = append(lines, "")
		field := m.th.meta.Render("[ " + wl.path + " ]")
		if wl.typing {
			field = m.th.inputBox.Render(truncPad("[ "+wl.path+"█ ]", innerW-6))
		}
		lines = append(lines, "  "+field)
		lines = append(lines, m.th.meta.Render("  412 GB free on /data"))
		lines = append(lines, "")
		lines = append(lines, m.buttonBar([]ovBtn{{label: "← Back"}, {label: "Next →"}}, wl.sel, innerW))
		lines = append(lines, m.th.meta.Render("tab switch input/buttons · enter confirm"))
	case 2:
		lines = append(lines, m.th.section.Render("  THEME  (↑↓ previews live)"))
		for i, p := range allPalettes {
			mark := "  "
			if i == wl.themeSel {
				mark = "▸ "
			}
			s := mark + p.label()
			if paletteID(i) == m.pal {
				s += "  ✓"
			}
			style := m.th.meta
			if i == wl.themeSel {
				style = lipgloss.NewStyle().Foreground(m.th.base).Bold(true)
			}
			lines = append(lines, style.Render(s))
		}
		lines = append(lines, "")
		lines = append(lines, m.buttonBar([]ovBtn{{label: "← Back"}, {label: "Next →"}}, wl.sel, innerW))
	case 3:
		lines = append(lines, lipgloss.NewStyle().Foreground(m.th.ok).Bold(true).Render("  ✓ Scanned Steam libraries — 4 games found"))
		lines = append(lines, "")
		for _, g := range m.games {
			tag := m.th.meta.Render("  (not managed — open Games to manage)")
			if g.managed {
				tag = lipgloss.NewStyle().Foreground(m.th.ok).Render("  managed · " + fmt.Sprint(len(g.loadouts)) + " loadouts")
			}
			lines = append(lines, m.th.meta.Render("  · ")+m.th.screenTitle.Render(g.name)+tag)
		}
		lines = append(lines, "")
		lines = append(lines, m.th.meta.Render("  Re-run detection anytime from the Games screen."))
		lines = append(lines, "")
		lines = append(lines, m.buttonBar([]ovBtn{{label: "← Back"}, {label: "Finish ✓"}}, wl.sel, innerW))
	}
	return m.overlayFrame(innerW, lines)
}

func (m *model) welcomeKey(k string, msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	wl := m.welcome
	if wl == nil {
		m.overlay = ovNone
		return m, nil
	}
	switch k {
	case "esc":
		m.overlay = ovNone
		return m, m.notify("Welcome tour skipped — resume via ctrl+P → \"Show welcome tour\"")
	case "tab", "shift+tab":
		if wl.step == 1 {
			wl.typing = !wl.typing
			if !wl.typing {
				wl.btns = true
			}
		} else {
			wl.btns = !wl.btns
		}
		return m, nil
	case "left", "right":
		if wl.btns || wl.step == 0 {
			n := 1
			if wl.step == 0 {
				n = 0
			}
			if k == "left" {
				wl.sel = clampi(wl.sel-1, 0, n)
			} else {
				wl.sel = clampi(wl.sel+1, 0, n)
			}
		}
		return m, nil
	case "up", "k":
		if wl.step == 2 {
			wl.themeSel = clampi(wl.themeSel-1, 0, len(allPalettes)-1)
			m.setTheme(allPalettes[wl.themeSel])
		}
		return m, nil
	case "down", "j":
		if wl.step == 2 {
			wl.themeSel = clampi(wl.themeSel+1, 0, len(allPalettes)-1)
			m.setTheme(allPalettes[wl.themeSel])
		}
		return m, nil
	case "backspace":
		if wl.step == 1 && wl.typing {
			wl.path = trimLastRune(wl.path)
		}
		return m, nil
	case "enter":
		return m.welcomeAdvance()
	}
	if wl.step == 1 && wl.typing && msg.Text != "" &&
		!msg.Mod.Contains(tea.ModCtrl) && !msg.Mod.Contains(tea.ModAlt) {
		wl.path += msg.Text
	}
	return m, nil
}

func (m *model) welcomeAdvance() (tea.Model, tea.Cmd) {
	wl := m.welcome
	back := func() {
		wl.step--
		wl.sel, wl.btns = 0, false
		if wl.step == 1 {
			wl.sel = 1
		}
	}
	switch wl.step {
	case 0:
		wl.step, wl.sel = 1, 1
	case 1:
		if wl.sel == 0 {
			back()
		} else {
			wl.step, wl.sel = 2, 1
		}
	case 2:
		if wl.sel == 0 {
			back()
		} else {
			wl.step, wl.sel = 3, 1
		}
	case 3:
		if wl.sel == 0 {
			back()
		} else {
			m.overlay = ovNone
			return m, m.notify("✓ Welcome complete — 4 games found, storage at " + wl.path)
		}
	}
	return m, nil
}

// ---------- message log (ctrl+L) ----------

func (m *model) openMessages() {
	m.msgSel = min(m.msgSel, max(0, len(m.messages)-1))
	m.overlay = ovMessages
}

func (m *model) messagesView() string {
	innerW := min(78, m.w-8)
	lines := []string{m.th.screenTitle.Render("Message log")}
	lines = append(lines, m.th.meta.Render(fmt.Sprintf("%d events · fed by the in-app event bus (CliMessages/OAuthMessages analog)", len(m.messages))))
	lines = append(lines, "")
	visible := max(1, min(len(m.messages), m.h-12))
	if m.msgOff > len(m.messages)-visible {
		m.msgOff = max(0, len(m.messages)-visible)
	}
	if m.msgSel < m.msgOff {
		m.msgOff = m.msgSel
	}
	if m.msgSel >= m.msgOff+visible {
		m.msgOff = m.msgSel - visible + 1
	}
	for i := m.msgOff; i < min(len(m.messages), m.msgOff+visible); i++ {
		r := m.messages[i]
		icon, col := "·", m.th.dim
		switch r.sev {
		case "ok":
			icon, col = "✓", m.th.ok
		case "warn":
			icon, col = "!", m.th.warn
		case "err":
			icon, col = "✗", m.th.errCol
		}
		line := lipgloss.NewStyle().Foreground(col).Render(icon) +
			m.th.meta.Render(" "+r.when+"  ") +
			lipgloss.NewStyle().Foreground(m.th.base).Render(truncPad(r.text, innerW-18))
		if i == m.msgSel {
			line = m.th.rowSel.Width(innerW).Render(line)
		}
		lines = append(lines, padStyled(line, innerW))
	}
	lines = append(lines, "")
	lines = append(lines, m.th.meta.Render("↑↓ scroll · pgup/pgdn page · esc close"))
	return m.overlayFrame(innerW, lines)
}

func (m *model) messagesKey(k string, _ tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	n := max(0, len(m.messages)-1)
	switch k {
	case "esc", "q", "enter":
		m.overlay = ovNone
	case "up", "k":
		m.msgSel = clampi(m.msgSel-1, 0, n)
	case "down", "j":
		m.msgSel = clampi(m.msgSel+1, 0, n)
	case "pgup", "pageup":
		m.msgSel = clampi(m.msgSel-10, 0, n)
	case "pgdn", "pgdown", "pagedown":
		m.msgSel = clampi(m.msgSel+10, 0, n)
	case "home":
		m.msgSel = 0
	case "end":
		m.msgSel = n
	}
	return m, nil
}
