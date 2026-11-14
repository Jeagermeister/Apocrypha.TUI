// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package shell

import (
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/theme"
)

// ShellOptions configures a Shell.
type ShellOptions struct {
	Bus         *Bus
	Status      []Segment
	Commands    []Command
	Theme       *theme.Theme
	Build       BuildInfo
	CheckUpdate func() (string, error)
	// OpenJobs builds the live jobs panel (ctrl+J). nil falls back to the
	// empty placeholder.
	OpenJobs func() Overlay
	// JobCount feeds the D-UI-3 jobs status segment.
	JobCount func() int
}

// Shell is the root Bubble Tea model: screen stack + persistent chrome
// (top bar, status line, command bar) + the two modal primitives. It is the
// only place that owns global key routing and the focus trap.
type Shell struct {
	stack *Stack
	bus   *Bus
	event chan Event
	km    *Keymap

	overlay OverlayHost
	dialog  *Dialog

	status     []Segment
	toast      string
	toastLevel Level
	log        []Event
	commands   []Command

	dialogResult *Result
	lastCommand  string

	theme *theme.Theme

	// sidebar is the ctrl+B override; it starts enabled for shapes A/C and
	// off for shape B, then toggles independently of the configured shape.
	// sidebarTouched records the manual toggle so a live layout_shape change
	// (Settings) re-follows the shape default until the user intervenes.
	sidebar        bool
	sidebarTouched bool

	build       BuildInfo
	checkUpdate func() (string, error)
	openJobs    func() Overlay
	jobCount    func() int

	width, height int

	// sizeGen increments on every WindowSizeMsg so the deferred screen
	// resync (sizeSettleMsg) fires exactly once, after the last resize of
	// a burst.
	sizeGen int
}

type eventMsg Event

// resizeSettle is how long a size burst must be quiet before the screen
// resync runs. GNOME's maximize/fullscreen animation delivers a run of
// configure events; debouncing keeps the resync to a single erase+redraw.
const resizeSettle = 250 * time.Millisecond

// sizeSettleMsg fires resizeSettle after the WindowSizeMsg that scheduled it.
type sizeSettleMsg struct{ gen int }

func (s *Shell) sizeSettleCmd(gen int) tea.Cmd {
	return tea.Tick(resizeSettle, func(time.Time) tea.Msg { return sizeSettleMsg{gen} })
}

// LibraryUpdatesMsg asks the root to refresh Nexus update badges.
type LibraryUpdatesMsg struct{}

// LibraryUpdateAllMsg asks the root to confirm and run Update All (3.7).
type LibraryUpdateAllMsg struct{}

// New builds the shell around a root screen.
func New(root Screen, opts ShellOptions) *Shell {
	bus := opts.Bus
	if bus == nil {
		bus = NewBus(0)
	}
	ch, cancel := bus.Subscribe()
	_ = cancel // lifetime = process; the bus is never closed
	th := opts.Theme
	if th == nil {
		th = theme.New(theme.Dark, theme.Standard)
	}
	s := &Shell{
		stack:       NewStack(root),
		bus:         bus,
		event:       ch,
		km:          globalKeymap(),
		status:      opts.Status,
		commands:    opts.Commands,
		theme:       th,
		build:       opts.Build,
		checkUpdate: opts.CheckUpdate,
		openJobs:    opts.OpenJobs,
		jobCount:    opts.JobCount,
		width:       80,
		height:      24,
		sidebar:     th.Shape != theme.ShapeB,
	}
	applyScreenTheme(root, th)
	// The global command surface is always reachable from the palette
	// (D-UI-11); screens add their own entries as they land.
	for _, c := range []Command{
		{ID: ActionHelp, Title: "Help / keys"},
		{ID: ActionMessages, Title: "Messages"},
		{ID: ActionJobs, Title: "Jobs"},
		{ID: ActionLibrary, Title: "Go to Library"},
		{ID: ActionDownloads, Title: "Go to Downloads"},
		{ID: ActionSettings, Title: "Go to Settings"},
		{ID: ActionApplyDiff, Title: "Show pending apply diff"},
		{ID: ActionHealthCheck, Title: "Health check (diagnostics)"},
		{ID: ActionWelcome, Title: "Show welcome note"},
		{ID: ActionLibraryUpdates, Title: "Library: Check for updates"},
		{ID: ActionLibraryUpdateAll, Title: "Library: Update all…"},
		{ID: ActionNexusLogin, Title: "Nexus: Log in…"},
		{ID: ActionNexusLogout, Title: "Nexus: Log out"},
		{ID: ActionAbout, Title: "About Apocrypha…"},
	} {
		if !hasCommand(s.commands, c.ID) {
			s.commands = append(s.commands, c)
		}
	}
	return s
}

// Bus returns the shell's event bus (screens publish through it).
func (s *Shell) Bus() *Bus { return s.bus }

// SetTheme swaps the resolved look at runtime (settings/theme cycling). Screens
// that opt into the theme-aware hook are refreshed in place; the next frame
// uses the new palette/border language immediately.
func (s *Shell) SetTheme(th *theme.Theme) {
	if th == nil {
		return
	}
	s.theme = th
	if !s.sidebarTouched {
		s.sidebar = th.Shape != theme.ShapeB
	}
	for _, scr := range s.stack.screens {
		applyScreenTheme(scr, th)
	}
	if s.dialog != nil {
		s.dialog.SetTheme(th)
	}
	if s.overlay.Current() != nil {
		applyOverlayTheme(s.overlay.Current(), th)
	}
}

// Push activates a screen on top of the stack.
func (s *Shell) Push(scr Screen) {
	applyScreenTheme(scr, s.theme)
	s.stack.Push(scr)
}

// ReplaceRoot resets navigation to a single root screen (e.g. Games after an
// unmanage — doc 18: "navigation resets to the Games root").
func (s *Shell) ReplaceRoot(scr Screen) {
	applyScreenTheme(scr, s.theme)
	s.stack.Replace(scr)
}

// themeAware is the optional screen hook for design-system rendering. Keeping
// it optional means existing screens and tests continue to work unchanged while
// migrated screens receive the active theme (including live palette switches).
type themeAware interface {
	SetTheme(*theme.Theme)
}

func applyScreenTheme(scr Screen, th *theme.Theme) {
	if t, ok := scr.(themeAware); ok {
		t.SetTheme(th)
	}
}

// Stack exposes the screen stack (read-only use).
func (s *Shell) Stack() *Stack { return s.stack }

// OverlayActive reports whether a modal overlay is open (tests/status).
func (s *Shell) OverlayActive() bool { return s.overlay.Active() }

// CloseOverlay dismisses the current modal overlay.
func (s *Shell) CloseOverlay() { s.overlay.Close() }

// SetStatus replaces the status-line segments (the root updates the Nexus
// login segment after snapshot/auth changes).
func (s *Shell) SetStatus(segs []Segment) { s.status = segs }

// CurrentOverlay returns the open overlay, or nil (tests).
func (s *Shell) CurrentOverlay() Overlay { return s.overlay.Current() }

// OpenDialog shows a dialog (replacing any current one).
func (s *Shell) OpenDialog(spec Spec) {
	s.dialog = NewDialog(spec)
	s.dialog.SetTheme(s.theme)
}

// OpenOverlay opens a modal overlay (the root uses it for the diff preview).
func (s *Shell) OpenOverlay(o Overlay) {
	applyOverlayTheme(o, s.theme)
	s.overlay.Open(o)
}

type overlayThemeAware interface {
	SetTheme(*theme.Theme)
}

func applyOverlayTheme(o Overlay, th *theme.Theme) {
	if t, ok := o.(overlayThemeAware); ok {
		t.SetTheme(th)
	}
}

// DialogResult returns the last closed dialog's result.
func (s *Shell) DialogResult() (Result, bool) {
	if s.dialogResult == nil {
		return Result{}, false
	}
	return *s.dialogResult, true
}

// TakeDialogResult returns and clears the last closed dialog's result. The root
// consumes it after the shell handled the key that closed the dialog.
func (s *Shell) TakeDialogResult() (Result, bool) {
	if s.dialogResult == nil {
		return Result{}, false
	}
	r := *s.dialogResult
	s.dialogResult = nil
	return r, true
}

// DialogActive reports whether a dialog is open (tests/status).
func (s *Shell) DialogActive() bool { return s.dialog != nil }

// CurrentDialog returns the open dialog, or nil (tests).
func (s *Shell) CurrentDialog() *Dialog { return s.dialog }

// LastCommand returns the last palette command id that ran.
func (s *Shell) LastCommand() string { return s.lastCommand }

// Init implements tea.Model.
func (s *Shell) Init() tea.Cmd { return waitForEvent(s.event) }

// Update implements tea.Model.
func (s *Shell) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case eventMsg:
		s.onEvent(Event(msg))
		return s, waitForEvent(s.event)
	case aboutCheckMsg:
		if o, ok := s.overlay.Current().(*AboutOverlay); ok {
			o.setStatus(msg.status)
		}
		return s, nil
	case tea.WindowSizeMsg:
		s.width, s.height = msg.Width, msg.Height
		s.sizeGen++
		return s, tea.Batch(s.stack.Update(msg), s.sizeSettleCmd(s.sizeGen))
	case sizeSettleMsg:
		if msg.gen != s.sizeGen {
			return s, nil // superseded by a newer resize
		}
		// Resync the terminal with the renderer's idea of it. A resize burst
		// (Wayland configure storm) can land writes while the terminal is
		// still reallocating; afterwards the renderer diffs against content
		// the screen never received, so stale cells from the previous frame
		// survive indefinitely — observed 2026-11-13 as Games-screen rows
		// bleeding through the Game screen with the chrome rows missing.
		// ClearScreen flags a full erase+redraw (bubbletea intercepts it
		// before Update ever sees it), which heals any such desync.
		return s, func() tea.Msg { return tea.ClearScreen() }
	case tea.KeyPressMsg:
		return s, s.onKey(msg)
	}
	if s.dialog != nil {
		s.dialog.Update(msg)
		s.finishDialog()
		return s, nil
	}
	if s.overlay.Active() {
		return s, s.overlay.Update(msg)
	}
	return s, s.stack.Update(msg)
}

// View implements tea.Model (frame contract: exactly h rows ≤ w cells).
func (s *Shell) View() tea.View {
	v := tea.NewView(s.Frame())
	v.AltScreen = true
	return v
}

func (s *Shell) onKey(msg tea.KeyPressMsg) tea.Cmd {
	// ctrl+C always quits, before any focus trap (doc 16:7). In raw mode
	// SIGINT is not raised, so this key check is the only emergency exit.
	if msg.String() == "ctrl+c" {
		return tea.Quit
	}
	// Focus trap: a dialog swallows every key — `q` can never quit through it.
	if s.dialog != nil {
		s.dialog.Update(msg)
		s.finishDialog()
		return nil
	}
	if s.overlay.Current() != nil {
		cur := s.overlay.Current()
		cmd := s.overlay.Update(msg)
		if d := s.onOverlayClosed(cur); d != nil {
			return d
		}
		return cmd
	}
	if action, ok := s.km.Lookup(msg.String()); ok {
		return s.do(action)
	}
	return s.stack.Update(msg)
}

func (s *Shell) do(action string) tea.Cmd {
	switch action {
	case ActionQuit:
		return tea.Quit
	case ActionBack:
		s.stack.Pop() // no-op at the root
	case ActionHelp:
		s.overlay.Open(NewTextOverlay("Keys", s.keymapSheet()))
	case ActionMessages:
		s.overlay.Open(NewTextOverlay("Messages", s.logLines()))
	case ActionJobs:
		if s.openJobs != nil {
			s.overlay.Open(s.openJobs())
			return nil
		}
		s.overlay.Open(NewTextOverlay("Jobs", []string{"(no active jobs)", "", "esc closes"}))
	case ActionPalette:
		s.overlay.Open(NewPalette(s.commands))
	case ActionSidebar:
		s.sidebar = !s.sidebar
		s.sidebarTouched = true
		if s.sidebar && s.width < 110 {
			s.bus.Publish(Event{Kind: "ui", Level: LevelWarn, Text: "sidebar needs at least 110 columns"})
		}
	case ActionAbout:
		s.overlay.Open(NewAbout(s.build, s.checkUpdate))
	case ActionLibrary:
		return func() tea.Msg { return NavigateMsg{ID: "library"} }
	case ActionDownloads:
		return func() tea.Msg { return NavigateMsg{ID: "downloads"} }
	case ActionSettings:
		return func() tea.Msg { return NavigateMsg{ID: "settings"} }
	case ActionApplyDiff:
		return func() tea.Msg { return ApplyDiffMsg{} }
	case ActionHealthCheck:
		return func() tea.Msg { return HealthCheckMsg{} }
	case ActionWelcome:
		s.overlay.Open(NewWelcome())
	case ActionLibraryUpdates:
		return func() tea.Msg { return LibraryUpdatesMsg{} }
	case ActionLibraryUpdateAll:
		return func() tea.Msg { return LibraryUpdateAllMsg{} }
	case ActionNexusLogin:
		return func() tea.Msg { return LoginIntentMsg{Intent: LoginOpen} }
	case ActionNexusLogout:
		return func() tea.Msg { return LoginIntentMsg{Intent: LoginLogout} }
	}
	return nil
}

func (s *Shell) onOverlayClosed(o Overlay) tea.Cmd {
	pl, ok := o.(*Palette)
	if !ok || !pl.Done() {
		return nil
	}
	id, chosen := pl.Chosen()
	if !chosen {
		return nil
	}
	s.lastCommand = id
	s.bus.Publish(Event{Kind: "ui", Level: LevelInfo, Text: "command " + id})
	// Palette entries carry action ids, so choosing one dispatches it.
	return s.do(id)
}

// hasCommand reports whether id is already present in the palette commands.
func hasCommand(cmds []Command, id string) bool {
	for _, c := range cmds {
		if c.ID == id {
			return true
		}
	}
	return false
}

func (s *Shell) finishDialog() {
	if !s.dialog.Done() {
		return
	}
	r := s.dialog.Result()
	s.dialogResult = &r
	// Dialog results are consumed by the root; they are bookkeeping, not
	// user-facing bus events (publishing them toasted "! dialog cancel").
	s.dialog = nil
}

func (s *Shell) onEvent(e Event) {
	s.log = append(s.log, e)
	if len(s.log) > 500 {
		s.log = s.log[len(s.log)-500:]
	}
	if e.Kind == "dialog" || e.Kind == "log" {
		return // log-only events never replace the toast
	}
	s.toast = toastText(e.Level, e.Text)
	s.toastLevel = e.Level
}

// toastText gives every toast exactly one severity icon (doc 16:163) and
// strips icons the producer already added, avoiding "!! diff failed".
func toastText(level Level, text string) string {
	text = strings.TrimSpace(text)
	for _, prefix := range []string{"✓ ", "! ", "· "} {
		text = strings.TrimPrefix(text, prefix)
	}
	switch level {
	case LevelSuccess:
		return "✓ " + text
	case LevelWarn, LevelError:
		return "! " + text
	default:
		return text
	}
}

func waitForEvent(ch chan Event) tea.Cmd {
	return func() tea.Msg { return eventMsg(<-ch) }
}

// Frame renders the whole UI (exactly height rows, each ≤ width cells). The
// full-bleed paint pass runs last (no-op for the terminal-background palette).
func (s *Shell) Frame() string {
	w, h := s.width, s.height
	if w < 80 || h < 24 {
		return tooSmall(w, h)
	}
	t := s.theme
	bodyH := h - t.HeaderLines - t.RuleLines - 2
	body := s.layoutBody(w, bodyH)

	lines := []string{s.topBar(w)}
	if t.RuleLines > 0 {
		lines = append(lines, t.RuleLine(w))
	}
	lines = append(lines, strings.Split(body, "\n")...)
	statusRow := len(lines)
	lines = append(lines, s.statusLine(w), s.cmdLine(w))

	out := make([]string, 0, h)
	for _, l := range lines {
		if len(out) == h {
			break
		}
		out = append(out, clip(l, w))
	}
	for len(out) < h {
		out = append(out, "")
	}
	return t.Paint(strings.Join(out, "\n"), w, statusRow)
}

// layoutBody applies the D-UI-5 shape-C rail. Shape B stays edge-to-edge;
// shapes A/C gain a 24-column navigation panel at ≥110 cols and collapse below
// that width. The rail is visual navigation; the keymap remains authoritative.
func (s *Shell) layoutBody(w, h int) string {
	if !s.sidebar || w < 110 || w-26 < 60 {
		return s.bodyRegion(w, h)
	}
	railW := 24
	contentW := w - railW - 2
	rail := s.sidebarView(railW, h)
	content := s.bodyRegion(contentW, h)
	return joinColumns(rail, content, railW, 2)
}

func (s *Shell) sidebarView(width, height int) string {
	th := s.theme
	inner := width - 4
	if inner < 8 {
		inner = 8
	}
	active := s.stack.Top().Title()
	lines := []string{""}
	for _, item := range []struct{ title, key string }{
		{"Home", ""},
		{"Games", "g"},
		{"Library", "l"},
		{"Downloads", "d"},
	} {
		line := "  " + item.title
		if item.key != "" {
			line = padRight(line, inner-3) + item.key
		}
		if item.title == active {
			lines = append(lines, th.SelectedStyle.Render(padRight("▸ "+item.title, inner)))
		} else {
			lines = append(lines, th.BodyText(line))
		}
	}
	lines = append(lines, "", th.LabelText("System"), "", th.MetaText("Apocrypha"))
	if limit := height - 2; limit >= 0 {
		for len(lines) < limit {
			lines = append(lines, "")
		}
		if len(lines) > limit {
			lines = lines[:limit]
		}
	}
	return th.PanelBox("Navigation", lines, width)
}

func joinColumns(left, right string, leftW, gap int) string {
	l, r := strings.Split(left, "\n"), strings.Split(right, "\n")
	n := len(l)
	if len(r) > n {
		n = len(r)
	}
	out := make([]string, n)
	for i := 0; i < n; i++ {
		var a, b string
		if i < len(l) {
			a = l[i]
		}
		if i < len(r) {
			b = r[i]
		}
		pad := leftW - lipgloss.Width(a)
		if pad < 0 {
			pad = 0
		}
		out[i] = a + strings.Repeat(" ", pad+gap) + b
	}
	return strings.Join(out, "\n")
}

func (s *Shell) bodyRegion(w, h int) string {
	if h <= 0 {
		return ""
	}
	if s.dialog != nil {
		box := s.dialog.Box(w, h)
		return lipgloss.Place(w, h, lipgloss.Center, lipgloss.Center, box)
	}
	if o := s.overlay.Current(); o != nil {
		return padFrame(strings.Split(o.View(w, h), "\n"), w, h)
	}
	// Direction B content panel (2.8.2): screens render into the inset region,
	// while dialogs/overlays stay full-surface modal primitives. BorderNone
	// keeps the old full-bleed body so a no-border terminal still gets every
	// cell for content.
	if s.theme.BorderStyle == theme.BorderNone || w < 8 || h < 4 {
		return padFrame(strings.Split(s.stack.Top().Body(w, h), "\n"), w, h)
	}
	innerW, innerH := w-4, h-2
	body := padFrame(strings.Split(s.stack.Top().Body(innerW, innerH), "\n"), innerW, innerH)
	return s.theme.PanelBox("", strings.Split(body, "\n"), w)
}

func (s *Shell) topBar(w int) string {
	left := s.theme.AppTitle.Render("Apocrypha") + " " +
		s.theme.DimStyle.Render("//") + " " + s.breadcrumbStyled()
	right := s.theme.HeaderMeta.Render(s.stack.Top().Summary())
	return padBetween(left, right, w)
}

// breadcrumbStyled renders the stack titles, the active one emphasized.
func (s *Shell) breadcrumbStyled() string {
	scr := s.stack.screens
	parts := make([]string, len(scr))
	for i, x := range scr {
		if i == len(scr)-1 {
			parts[i] = s.theme.CrumbCur.Render(x.Title())
		} else {
			parts[i] = s.theme.CrumbDim.Render(x.Title())
		}
	}
	return strings.Join(parts, s.theme.CrumbDim.Render(" ▸ "))
}

// statusLine renders the status row with the toast/jobs/… segments plus the
// look indicator (D-UI-3 rightmost).
func (s *Shell) statusLine(w int) string {
	segs := append(s.statusSegments(), Segment{Prio: PrioLook, Text: s.theme.LookLabel()})
	return padRight(s.theme.StatusBar.Render(RenderStatus(w, segs)), w)
}

func (s *Shell) cmdLine(w int) string {
	return s.theme.CmdBar.Render(RenderCmdBar(w, s.stack.Top().Hints()))
}

func (s *Shell) statusSegments() []Segment {
	var segs []Segment
	if s.toast != "" {
		text := s.toast
		switch s.toastLevel {
		case LevelSuccess:
			text = s.theme.OKStyle.Render(text)
		case LevelWarn:
			text = s.theme.WarnStyle.Render(text)
		case LevelError:
			text = s.theme.ErrStyle.Render(text)
		}
		segs = append(segs, Segment{Prio: PrioToast, Text: text})
	}
	if s.jobCount != nil {
		if n := s.jobCount(); n > 0 {
			segs = append(segs, Segment{Prio: PrioJobs, Text: fmt.Sprintf("⚙ %d active", n)})
		}
	}
	return append(segs, s.status...)
}

func (s *Shell) logLines() []string {
	if len(s.log) == 0 {
		return []string{"(no messages yet)"}
	}
	lines := make([]string, len(s.log))
	for i, e := range s.log {
		lines[i] = fmt.Sprintf("%s  %s", e.At.Format("15:04:05"), e.Text)
	}
	return lines
}

func (s *Shell) keymapSheet() []string {
	lines := []string{"GLOBAL", ""}
	for _, h := range GlobalHints {
		lines = append(lines, fmt.Sprintf("  %-8s %s", h.Key, h.Action))
	}
	lines = append(lines, "  ctrl+J   jobs", "  ctrl+L   messages", "  ctrl+B   sidebar", "  esc      back")
	lines = append(lines, "", "SCREEN: "+s.stack.Top().Title(), "")
	for _, h := range s.stack.Top().Hints() {
		lines = append(lines, fmt.Sprintf("  %-8s %s", h.Key, h.Action))
	}
	return lines
}

// padBetween lays left and right on one line, right-aligned, clipped to w.
func padBetween(left, right string, w int) string {
	if w <= 0 {
		return ""
	}
	if right == "" {
		return padRight(left, w)
	}
	gap := w - lipgloss.Width(left) - lipgloss.Width(right)
	if gap < 1 {
		return clip(left+" "+right, w)
	}
	return clip(left+strings.Repeat(" ", gap)+right, w)
}

func tooSmall(w, h int) string {
	if w <= 0 || h <= 0 {
		return ""
	}
	msg := fmt.Sprintf("Apocrypha needs at least 80×24 (current %d×%d). Resize to continue.", w, h)
	out := make([]string, h)
	out[h/2] = clip(msg, w)
	return strings.Join(out, "\n")
}
