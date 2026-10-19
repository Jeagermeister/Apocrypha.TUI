// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

// Package settings is the Settings screen (wireframe 10): a data-driven
// editor over the config inventory with exactly three row kinds — toggle,
// combo, path (C# Boolean / SingleValueMultipleChoice / ConfigurablePaths).
// Enter changes the value in place; look rows live-apply through the root.
package settings

import (
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/config"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/screens"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/shell"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/theme"
)

// Setting keys (stable ids; the root maps them onto config fields).
const (
	KeyDataDir          = "data_dir"
	KeyMaxParallel      = "max_parallel_downloads"
	KeyLogLevel         = "log_level"
	KeyPalette          = "palette"
	KeyDensity          = "density"
	KeyBorderStyle      = "border_style"
	KeyLayoutShape      = "layout_shape"
	KeySystemExtractor  = "use_system_extractor"
	KeyProtocolHandlers = "register_protocol_handlers"
)

type rowKind int

const (
	kindToggle rowKind = iota
	kindCombo
	kindPath
)

// row is one data-driven setting (C# settings-container parity).
type row struct {
	key     string
	label   string
	kind    rowKind
	options []string // combos, in cycle order
	hint    string
	restart bool // takes effect next launch
}

// section groups rows under a header.
type section struct {
	title string
	rows  []row
}

// sections enumerates the editable config inventory (Settings inventory,
// Analysis 03) — rows are declared here, never hand-placed per screen.
func sections() []section {
	return []section{
		{title: "General", rows: []row{
			{key: KeyDataDir, label: "Storage location", kind: kindPath,
				hint: "CAS + archives", restart: true},
			{key: KeyMaxParallel, label: "Max parallel downloads", kind: kindCombo,
				options: []string{"1", "2", "4", "8", "16"}},
			{key: KeyLogLevel, label: "Log level", kind: kindCombo,
				options: []string{"debug", "info", "warn", "error"}, restart: true},
		}},
		{title: "Interface", rows: []row{
			{key: KeyPalette, label: "Theme", kind: kindCombo,
				options: theme.PalettesByName(), hint: "applies immediately"},
			{key: KeyDensity, label: "Density", kind: kindCombo,
				options: []string{"compact", "standard", "heavy"}, hint: "applies immediately"},
			{key: KeyBorderStyle, label: "Border style", kind: kindCombo,
				options: []string{"rounded", "heavy", "ascii", "none"}, hint: "applies immediately"},
			{key: KeyLayoutShape, label: "Layout shape", kind: kindCombo,
				options: []string{"A", "B", "C"}, hint: "applies immediately"},
			{key: KeySystemExtractor, label: "Use system 7z extractor", kind: kindToggle,
				hint: "falls back to bundled readers"},
			{key: KeyProtocolHandlers, label: "Register protocol handlers", kind: kindToggle,
				hint: "nxm:// + ror2mm:// via xdg", restart: true},
		}},
	}
}

// Screen renders the settings inventory from the live config.
type Screen struct {
	cfg   *config.Config
	theme *theme.Theme

	cursor int // index into flatten()
}

// New builds the Settings screen. cfg is the app's live config (nil in
// headless contexts without one — the screen then shows an empty notice).
func New(_ *screens.Snapshot, cfg *config.Config) *Screen {
	return &Screen{cfg: cfg}
}

// SetTheme opts Settings into the design system.
func (s *Screen) SetTheme(th *theme.Theme) { s.theme = th }

// Update moves the cursor and emits change intents.
func (s *Screen) Update(msg tea.Msg) (shell.Screen, tea.Cmd) {
	key, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return s, nil
	}
	rows := flatten()
	switch key.String() {
	case "up", "k":
		if s.cursor > 0 {
			s.cursor--
		}
	case "down", "j":
		if s.cursor < len(rows)-1 {
			s.cursor++
		}
	case "home", "g":
		s.cursor = 0
	case "end", "G":
		s.cursor = len(rows) - 1
	case "pgup", "pageup":
		s.cursor -= 5
		if s.cursor < 0 {
			s.cursor = 0
		}
	case "pgdn", "pgdown", "pagedown":
		s.cursor += 5
		if s.cursor > len(rows)-1 {
			s.cursor = len(rows) - 1
		}
	case "enter":
		if s.cursor < 0 || s.cursor >= len(rows) || s.cfg == nil {
			return s, nil
		}
		r := rows[s.cursor]
		switch r.kind {
		case kindPath:
			label := r.label
			// The prompt gets the RAW setting (empty = XDG default), never
			// the decorated display value.
			current := s.cfg.Settings.DataDir
			return s, func() tea.Msg {
				return screens.OpenPathSettingMsg{Key: r.key, Label: label, Current: current}
			}
		default:
			return s, func() tea.Msg {
				return screens.SetSettingMsg{Key: r.key, Value: r.next(s.value(r))}
			}
		}
	}
	return s, nil
}

// Title implements shell.Screen.
func (s *Screen) Title() string { return "Settings" }

// Summary implements shell.Screen.
func (s *Screen) Summary() string { return "data-driven · mirrors config inventory" }

// Hints implements shell.Screen.
func (s *Screen) Hints() []shell.Hint {
	return []shell.Hint{
		{Key: "enter", Action: "change value"},
		{Key: "esc", Action: "back"},
	}
}

// Body implements shell.Screen.
func (s *Screen) Body(width, height int) string {
	if s.cfg == nil {
		return shell.PadFrame([]string{"", "  Settings", "", "  (config unavailable in this context)"}, width, height)
	}
	return s.render(width, height)
}

// render lays out name (32) + control (20) + hint (absorbs the rest) per
// wireframe 10; the row inventory fits the minimum frame without scrolling.
func (s *Screen) render(width, height int) string {
	th := s.theme
	contentW := width - 2
	if contentW < 40 {
		contentW = 40
	}
	nameW, ctlW := 32, 20
	hintW := contentW - nameW - ctlW - 4
	if hintW < 0 {
		hintW = 0
	}

	heading := "  SETTINGS"
	meta := "  data-driven · mirrors config inventory"
	if th != nil {
		heading = "  " + th.Section("Settings", contentW)
		meta = "  " + th.MetaText("data-driven · mirrors config inventory")
	}
	lines := []string{"", heading, meta, ""}

	idx := -1
	emit := func(text string) { lines = append(lines, text) }
	for _, sec := range sections() {
		title := "  " + strings.ToUpper(sec.title)
		if th != nil {
			title = "  " + th.LabelText(strings.ToUpper(sec.title))
		}
		emit(title)
		for _, r := range sec.rows {
			idx++
			rowText, hint := s.rowText(r, hintW)
			line := "  " + rowText
			if hint != "" {
				line += hint
			}
			if idx == s.cursor {
				// The selection block covers name+control, not the hint
				// (wireframe 10 narrow state).
				sel := "▸ " + rowText
				if th != nil {
					line = th.SelectedStyle.Render(padKeep(sel, nameW+ctlW+3))
					if hint != "" {
						line += th.FaintStyle.Render(hint)
					}
				} else {
					line = lipgloss.NewStyle().Reverse(true).Render(padKeep(sel, nameW+ctlW+3)) + hint
				}
			}
			emit(line)
		}
		emit("")
	}
	footer := "  enter change value · esc back"
	if th != nil {
		footer = "  " + th.HintText("enter change value · esc back")
	}
	lines = append(lines, footer)
	return shell.PadFrame(lines, width, height)
}

// rowText renders one row's name+control (fixed budget) and its hint cell.
func (s *Screen) rowText(r row, hintW int) (body, hint string) {
	name := padKeep(r.label, 32)
	ctl := padKeep(s.control(r), 20)
	hint = r.hint
	if r.restart {
		if hint != "" {
			hint += " · "
		}
		hint += "restart"
	}
	hint = "  " + truncate(hint, maxInt(hintW-2, 0))
	return name + ctl, hint
}

// control renders the row's control cell content.
func (s *Screen) control(r row) string {
	switch r.kind {
	case kindToggle:
		if s.value(r) == "true" {
			return "[✓] on"
		}
		return "[ ] off"
	case kindPath:
		return truncate(s.value(r), 20)
	default: // combo
		return "< " + s.value(r) + " >"
	}
}

// value reads the current config value for a row.
func (s *Screen) value(r row) string {
	c := &s.cfg.Settings
	switch r.key {
	case KeyDataDir:
		if c.DataDir != "" {
			return c.DataDir
		}
		return s.cfg.Paths.DataDir + " (default)"
	case KeyMaxParallel:
		return strconv.Itoa(c.MaxParallelDownloads)
	case KeyLogLevel:
		return c.LogLevel
	case KeyPalette:
		return c.Palette
	case KeyDensity:
		return c.Density
	case KeyBorderStyle:
		return c.BorderStyle
	case KeyLayoutShape:
		return c.LayoutShape
	case KeySystemExtractor:
		return strconv.FormatBool(c.UseSystemExtractor)
	case KeyProtocolHandlers:
		return strconv.FormatBool(c.RegisterProtocolHandlers)
	}
	return ""
}

// next computes the value one enter produces (toggle flip / combo wrap).
func (r row) next(cur string) string {
	if r.kind == kindToggle {
		if cur == "true" {
			return "false"
		}
		return "true"
	}
	for i, opt := range r.options {
		if opt == cur {
			return r.options[(i+1)%len(r.options)]
		}
	}
	if len(r.options) > 0 {
		return r.options[0]
	}
	return cur
}

// flatten enumerates the rows in render order (the cursor indexes into it).
func flatten() []row {
	var out []row
	for _, sec := range sections() {
		out = append(out, sec.rows...)
	}
	return out
}

// padKeep pads/truncates s to exactly width cells (ANSI-aware truncation so
// themed text cannot overflow its column budget).
func padKeep(s string, width int) string {
	if width <= 0 {
		return ""
	}
	t := truncate(s, width)
	gap := width - lipgloss.Width(t)
	if gap <= 0 {
		return t
	}
	return t + strings.Repeat(" ", gap)
}

func truncate(s string, width int) string {
	if width <= 0 {
		return ""
	}
	if lipgloss.Width(s) <= width {
		return s
	}
	if width < 2 {
		return ansi.Truncate(s, width, "")
	}
	return ansi.Truncate(s, width-1, "") + "…"
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
