// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package shell

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	fomodengine "github.com/Jeagermeister/Apocrypha.TUI/internal/games/fomod"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/theme"
)

// ---------- fake screen ----------

type fakeScreen struct {
	title, summary string
	hints          []Hint
	lastKey        string
	theme          *theme.Theme
}

func (f *fakeScreen) Update(msg tea.Msg) (Screen, tea.Cmd) {
	if k, ok := msg.(tea.KeyPressMsg); ok {
		f.lastKey = k.String()
	}
	return f, nil
}
func (f *fakeScreen) Body(w, h int) string {
	return padFrame([]string{fmt.Sprintf("screen %s %dx%d", f.title, w, h)}, w, h)
}
func (f *fakeScreen) Title() string           { return f.title }
func (f *fakeScreen) Summary() string         { return f.summary }
func (f *fakeScreen) Hints() []Hint           { return f.hints }
func (f *fakeScreen) SetTheme(t *theme.Theme) { f.theme = t }

// ---------- key helpers ----------

func keyRune(r rune) tea.KeyPressMsg { return tea.KeyPressMsg{Text: string(r), Code: r} }
func key(code rune) tea.KeyPressMsg  { return tea.KeyPressMsg{Code: code} }
func ctrlKey(r rune) tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: r, Mod: tea.ModCtrl}
}

func isQuit(cmd tea.Cmd) bool {
	if cmd == nil {
		return false
	}
	_, ok := cmd().(tea.QuitMsg)
	return ok
}

func frameRows(t *testing.T, body string, w, h int) []string {
	t.Helper()
	lines := strings.Split(body, "\n")
	if len(lines) != h {
		t.Fatalf("frame has %d rows, want %d", len(lines), h)
	}
	for i, l := range lines {
		if got := lipgloss.Width(l); got > w {
			t.Fatalf("row %d is %d cells (max %d): %q", i, got, w, ansi.Strip(l))
		}
	}
	return lines
}

// ---------- bus ----------

func TestBusDeliversAndCancels(t *testing.T) {
	b := NewBus(4)
	ch, cancel := b.Subscribe()
	b.Publish(Event{Kind: "sync", Text: "applied"})
	select {
	case e := <-ch:
		if e.Text != "applied" || e.At.IsZero() {
			t.Fatalf("got %+v, want the published event with a timestamp", e)
		}
	default:
		t.Fatal("event not delivered")
	}
	cancel()
	b.Publish(Event{Text: "after cancel"}) // must not panic on a removed subscriber
}

func TestBusEvictsOldestWhenFull(t *testing.T) {
	b := NewBus(2)
	ch, _ := b.Subscribe()
	for i := 0; i < 5; i++ {
		b.Publish(Event{Text: fmt.Sprintf("e%d", i)})
	}
	// buffer holds the two newest; the reader sees e3 then e4
	if got := (<-ch).Text; got != "e3" {
		t.Fatalf("oldest buffered = %q, want e3", got)
	}
	if got := (<-ch).Text; got != "e4" {
		t.Fatalf("newest = %q, want e4", got)
	}
	if b.Drop == 0 {
		t.Fatal("Drop should count evictions")
	}
}

// ---------- status line ----------

func TestStatusPriorityYieldsRightFirst(t *testing.T) {
	segs := []Segment{
		{PrioToast, "! saved"},
		{PrioJobs, "⇣ 1 active"},
		{PrioLogin, "⚡ Jaeger"},
		{PrioLook, "C hybrid · standard"},
	}
	full := ansi.Strip(RenderStatus(200, segs))
	for _, want := range []string{"! saved", "⇣ 1 active", "⚡ Jaeger", "C hybrid"} {
		if !strings.Contains(full, want) {
			t.Fatalf("wide status missing %q: %q", want, full)
		}
	}
	// narrow: the look segment (highest prio) drops before login/jobs
	narrow := ansi.Strip(RenderStatus(30, segs))
	if strings.Contains(narrow, "C hybrid") {
		t.Fatalf("narrow status kept the look segment: %q", narrow)
	}
	// the toast always survives, even at the extreme
	tiny := ansi.Strip(RenderStatus(12, segs))
	if !strings.Contains(tiny, "! saved") {
		t.Fatalf("toast dropped at tiny width: %q", tiny)
	}
}

// ---------- command bar ----------

func TestCmdBarKeepsGlobalsAndShedsHints(t *testing.T) {
	hints := []Hint{{"enter", "open"}, {"F2", "new"}, {"F3", "external"}, {"F5", "diagnostics"}}
	wide := ansi.Strip(RenderCmdBar(120, hints))
	if !strings.Contains(wide, "F1 help · ctrl+P palette · q quit") {
		t.Fatalf("globals missing: %q", wide)
	}
	for _, a := range []string{"open", "new", "external", "diagnostics"} {
		if !strings.Contains(wide, a) {
			t.Fatalf("wide cmdbar missing hint %q: %q", a, wide)
		}
	}
	// narrow: contextual hints shed from the end; globals remain
	narrow := ansi.Strip(RenderCmdBar(46, hints))
	if !strings.Contains(narrow, "F1 help") {
		t.Fatalf("globals shed too early: %q", narrow)
	}
	if strings.Contains(narrow, "diagnostics") {
		t.Fatalf("last hint not shed first: %q", narrow)
	}
}

// ---------- screen stack ----------

func TestStackPushPopBreadcrumb(t *testing.T) {
	root := &fakeScreen{title: "Home"}
	child := &fakeScreen{title: "Games"}
	st := NewStack(root)
	if st.Breadcrumb() != "Home" {
		t.Fatalf("breadcrumb = %q", st.Breadcrumb())
	}
	st.Push(child)
	if st.Breadcrumb() != "Home ▸ Games" || st.Depth() != 2 {
		t.Fatalf("breadcrumb/depth = %q/%d", st.Breadcrumb(), st.Depth())
	}
	if !st.Pop() || st.Depth() != 1 {
		t.Fatal("pop failed")
	}
	if st.Pop() {
		t.Fatal("popping the root must report false")
	}
}

// ---------- dialog ----------

func TestDialogDefaultSelectionAndDanger(t *testing.T) {
	affirmative := NewDialog(Spec{Buttons: []Button{{ID: "cancel", Label: "Cancel"}, {ID: "ok", Label: "OK", Default: true}}})
	if affirmative.Selected() != 1 {
		t.Fatalf("default button = %d, want 1", affirmative.Selected())
	}
	destructive := NewDialog(Spec{Buttons: []Button{{ID: "cancel", Label: "Cancel"}, {ID: "un", Label: "Unmanage", Danger: true}}})
	if destructive.Selected() != 0 {
		t.Fatalf("destructive dialog defaulted to the danger button (%d), want Cancel", destructive.Selected())
	}
}

func TestDialogKeysAndCancel(t *testing.T) {
	d := NewDialog(Spec{
		Title:   "New loadout",
		Input:   &InputField{Label: "Name"},
		Buttons: []Button{{ID: "cancel", Label: "Cancel"}, {ID: "create", Label: "Create", Default: true}},
	})
	// field starts focused; typing edits it
	for _, r := range "Vanilla+" {
		d.Update(keyRune(r))
	}
	if d.Input() != "Vanilla+" {
		t.Fatalf("input = %q, want Vanilla+", d.Input())
	}
	// arrows move the button selection even while the field is focused
	before := d.Selected()
	d.Update(key(tea.KeyRight))
	if d.Selected() == before {
		t.Fatal("arrow did not move button selection while typing")
	}
	// first enter blurs the field
	d.Update(key(tea.KeyEnter))
	if d.FieldFocused() || d.Done() {
		t.Fatalf("first enter should blur, not confirm (focused=%v done=%v)", d.FieldFocused(), d.Done())
	}
	// second enter confirms the selected button with the (trimmed) text
	d.Update(key(tea.KeyEnter))
	if !d.Done() {
		t.Fatal("second enter did not confirm")
	}
	r := d.Result()
	if r.ButtonID != d.Spec().Buttons[d.Selected()].ID || r.Input != "Vanilla+" || r.Cancelled {
		t.Fatalf("result = %+v", r)
	}
}

func TestDialogEscWritesNothing(t *testing.T) {
	d := NewDialog(Spec{Buttons: []Button{{ID: "cancel", Label: "Cancel"}, {ID: "go", Label: "Go", Default: true}}, Input: &InputField{Label: "X"}})
	d.Update(keyRune('h'))
	d.Update(key(tea.KeyEscape))
	r := d.Result()
	if !r.Cancelled || r.ButtonID != "cancel" {
		t.Fatalf("esc result = %+v, want cancelled/no action", r)
	}
}

func TestDialogBoxFits(t *testing.T) {
	d := NewDialog(Spec{
		Title: "Unmanage Skyrim Special Edition?",
		Body:  []string{strings.Repeat("wrapped body copy ", 12)},
		Buttons: []Button{
			{ID: "cancel", Label: "Cancel"},
			{ID: "un", Label: "Unmanage", Danger: true},
		},
	})
	for _, sz := range [][2]int{{118, 30}, {80, 24}, {40, 12}} {
		box := d.Box(sz[0], sz[1])
		lines := strings.Split(box, "\n")
		if len(lines) > sz[1] {
			t.Fatalf("%dx%d: box has %d rows", sz[0], sz[1], len(lines))
		}
		for _, l := range lines {
			if lipgloss.Width(l) > sz[0] {
				t.Fatalf("%dx%d: box row too wide (%d)", sz[0], sz[1], lipgloss.Width(l))
			}
		}
		if !strings.Contains(ansi.Strip(box), "Unmanage") {
			t.Fatalf("box missing a button: %q", ansi.Strip(box))
		}
	}
}

// ---------- palette ----------

func TestPaletteFuzzyAndChoose(t *testing.T) {
	p := NewPalette([]Command{
		{ID: "sync", Title: "Apply loadout"},
		{ID: "login", Title: "Log in to Nexus"},
		{ID: "newloadout", Title: "New loadout"},
		{ID: "quit", Title: "Quit"},
	})
	for _, r := range "load" {
		p.Update(keyRune(r))
	}
	got := p.Matches()
	if len(got) == 0 || (got[0].ID != "sync" && got[0].ID != "newloadout") {
		t.Fatalf("fuzzy 'load' matched %v, want loadout commands first", got)
	}
	p.Update(key(tea.KeyEnter))
	if id, ok := p.Chosen(); !ok || (id != "sync" && id != "newloadout") {
		t.Fatalf("chosen = %q (%v)", id, ok)
	}
	if !p.Done() {
		t.Fatal("enter should close the palette")
	}
}

// TestPaletteWindowsSelectionAndEmpty — more commands than rows must scroll
// around the selection, and zero matches must say so (P2-9).
func TestPaletteWindowsSelectionAndEmpty(t *testing.T) {
	var cmds []Command
	for i := 0; i < 30; i++ {
		cmds = append(cmds, Command{ID: fmt.Sprintf("c%d", i), Title: fmt.Sprintf("Command %02d", i)})
	}
	p := NewPalette(cmds)
	for i := 0; i < 15; i++ {
		p.Update(key(tea.KeyDown))
	}
	view := ansi.Strip(p.View(40, 8))
	if !strings.Contains(view, "▸ Command 15") {
		t.Fatalf("selected row not rendered after scrolling:\n%s", view)
	}
	if strings.Contains(view, "Command 00") {
		t.Fatalf("palette did not window around the selection:\n%s", view)
	}

	empty := NewPalette(cmds)
	for _, r := range "zzzz" {
		empty.Update(keyRune(r))
	}
	if !strings.Contains(ansi.Strip(empty.View(40, 8)), "(no matches)") {
		t.Fatal("empty palette did not render the no-matches state")
	}
}

// ---------- shell ----------

func newTestShell() *Shell {
	root := &fakeScreen{title: "Home", summary: "3 games · 24 items", hints: []Hint{{"enter", "open"}}}
	s := New(root, ShellOptions{Commands: []Command{{ID: "sync", Title: "Apply loadout "}}})
	s.Update(tea.WindowSizeMsg{Width: 118, Height: 30})
	return s
}

func TestShellFrameContract(t *testing.T) {
	for _, sz := range [][2]int{{118, 30}, {80, 24}, {200, 50}, {79, 24}, {60, 10}} {
		root := &fakeScreen{title: "Home", summary: "sum", hints: []Hint{{"enter", "open"}}}
		s := New(root, ShellOptions{})
		s.Update(tea.WindowSizeMsg{Width: sz[0], Height: sz[1]})
		frameRows(t, s.Frame(), sz[0], sz[1])
	}
}

func TestShellFocusTrap(t *testing.T) {
	s := newTestShell()
	s.OpenDialog(Spec{Buttons: []Button{{ID: "cancel", Label: "Cancel"}, {ID: "ok", Label: "OK", Default: true}}})
	root := s.stack.Top().(*fakeScreen)

	if cmd := s.onKey(keyRune('q')); isQuit(cmd) {
		t.Fatal("q quit through an open dialog (focus trap broken)")
	}
	if root.lastKey == "q" {
		t.Fatal("key leaked to the screen while a dialog was open")
	}
	// esc cancels (does not quit, does not pop the stack)
	if cmd := s.onKey(key(tea.KeyEscape)); isQuit(cmd) {
		t.Fatal("esc quit through a dialog")
	}
	if _, ok := s.DialogResult(); !ok {
		t.Fatal("dialog result not captured after esc")
	}
}

func TestShellGlobalKeysAndRouting(t *testing.T) {
	s := newTestShell()
	root := s.stack.Top().(*fakeScreen)

	// a non-global key reaches the screen
	s.onKey(keyRune('j'))
	if root.lastKey != "j" {
		t.Fatalf("screen saw %q, want j", root.lastKey)
	}

	// ctrl+P opens the palette (a global) instead of reaching the screen
	root.lastKey = ""
	s.onKey(ctrlKey('p'))
	if !s.overlay.Active() {
		t.Fatal("ctrl+P did not open the palette")
	}
	if root.lastKey != "" {
		t.Fatal("global key leaked to the screen")
	}

	// typing filters, enter chooses + closes, and the shell records it
	for _, r := range "apply" {
		s.onKey(keyRune(r))
	}
	s.onKey(key(tea.KeyEnter))
	if s.overlay.Active() {
		t.Fatal("palette did not close on enter")
	}
	if s.LastCommand() != "sync" {
		t.Fatalf("last command = %q, want sync", s.LastCommand())
	}
}

func TestShellEscPopsStack(t *testing.T) {
	s := newTestShell()
	s.Push(&fakeScreen{title: "Games"})
	if s.stack.Depth() != 2 {
		t.Fatal("push failed")
	}
	s.onKey(key(tea.KeyEscape))
	if s.stack.Depth() != 1 {
		t.Fatalf("esc did not pop (depth %d)", s.stack.Depth())
	}
}

func TestShellQuitsAtRoot(t *testing.T) {
	s := newTestShell()
	if !isQuit(s.onKey(keyRune('q'))) {
		t.Fatal("q at the root should quit")
	}
}

// TestShellFullBleedFrame — a truecolor theme paints every row to the exact
// width (the D-UI-7 full-bleed pass), keeping the frame contract.
func TestShellFullBleedFrame(t *testing.T) {
	root := &fakeScreen{title: "Home", summary: "sum", hints: []Hint{{"enter", "open"}}}
	s := New(root, ShellOptions{Theme: theme.New(theme.Dracula, theme.Standard)})
	s.Update(tea.WindowSizeMsg{Width: 118, Height: 30})
	lines := strings.Split(s.Frame(), "\n")
	if len(lines) != 30 {
		t.Fatalf("rows = %d, want 30", len(lines))
	}
	for i, l := range lines {
		if !strings.HasPrefix(l, "\x1b[48;2;") {
			t.Fatalf("row %d is not fully painted: %q", i, l)
		}
		if got := lipgloss.Width(ansi.Strip(l)); got != 118 {
			t.Fatalf("row %d stripped width = %d, want 118", i, got)
		}
	}
}

// TestShellContentPanel — the Direction B content panel insets the screen and
// draws exactly the outer frame width while keeping the frame contract.
func TestShellContentPanel(t *testing.T) {
	root := &fakeScreen{title: "Home", summary: "sum", hints: []Hint{{"enter", "open"}}}
	s := New(root, ShellOptions{Theme: theme.NewLook(theme.ModConsole, theme.Standard, theme.BorderHeavy, theme.ShapeB)})
	s.Update(tea.WindowSizeMsg{Width: 118, Height: 30})
	out := s.Frame()
	lines := frameRows(t, out, 118, 30)
	plain := ansi.Strip(out)
	if !strings.Contains(plain, "╔") || !strings.Contains(plain, "╚") {
		t.Fatalf("content panel missing heavy border:\n%s", plain)
	}
	if !strings.Contains(plain, "screen Home 114x24") {
		t.Fatalf("screen did not receive the inset body size:\n%s", plain)
	}
	for i, l := range lines {
		if got := lipgloss.Width(ansi.Strip(l)); got != 118 {
			t.Fatalf("row %d width = %d, want 118", i, got)
		}
	}
}

// TestFomodOverlayWalk — the wizard renders, toggles a group, advances, and
// returns the final selection; esc returns the cancelled result.
func TestFomodOverlayWalk(t *testing.T) {
	cfg := &fomodengine.Config{
		ModuleName: "Sample",
		Steps: []fomodengine.Step{
			{Name: "Step 1", Groups: []fomodengine.Group{{
				Name: "Choice", Type: fomodengine.SelectExactlyOne,
				Options: []fomodengine.Option{
					{Name: "One", Type: fomodengine.TypeOptional},
					{Name: "Two", Type: fomodengine.TypeOptional},
				},
			}}},
			{Name: "Step 2", Groups: []fomodengine.Group{{
				Name: "Any", Type: fomodengine.SelectAny,
				Options: []fomodengine.Option{{Name: "Required", Type: fomodengine.TypeRequired}},
			}}},
		},
	}
	o := NewFomodOverlay(cfg, "Sample", "Loadout A", nil)
	o.SetTheme(theme.New(theme.ModConsole, theme.Standard))
	view := ansi.Strip(o.View(80, 24))
	for _, want := range []string{"FOMOD INSTALLER", "step 1 of 2", "CHOICE", "(•) One", "Next"} {
		if !strings.Contains(view, want) {
			t.Fatalf("wizard missing %q:\n%s", want, view)
		}
	}

	// Move to option Two, select it, then advance to the final step.
	o.Update(keyRune('j'))
	o.Update(keyRune(' '))
	if o.Selection().Steps[0].Groups[0].Options[0] || !o.Selection().Steps[0].Groups[0].Options[1] {
		t.Fatalf("toggle did not move the radio selection: %+v", o.Selection())
	}
	o.Update(tea.KeyPressMsg{Code: tea.KeyTab})
	o.Update(tea.KeyPressMsg{Code: tea.KeyEnter}) // next
	if o.step != 1 {
		t.Fatalf("wizard step = %d, want 1", o.step)
	}
	o.Update(tea.KeyPressMsg{Code: tea.KeyTab})
	_, cmd := o.Update(tea.KeyPressMsg{Code: tea.KeyEnter}) // install
	if cmd == nil || !o.Done() {
		t.Fatal("final enter did not close the wizard")
	}
	msg, ok := cmd().(FomodSelectionMsg)
	if !ok || msg.Cancelled || !msg.Selection.Steps[0].Groups[0].Options[1] {
		t.Fatalf("FOMOD result = %#v", cmd())
	}

	cancel := NewFomodOverlay(cfg, "Sample", "Loadout A", nil)
	_, cmd = cancel.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	msg, ok = cmd().(FomodSelectionMsg)
	if !ok || !msg.Cancelled {
		t.Fatalf("cancel result = %#v", cmd())
	}
}

// TestFomodOverlayPresetPrefillAndReset — 4.4: a saved preset prefills the
// wizard, the notice reports the restore, and `d` returns to defaults.
func TestFomodOverlayPresetPrefillAndReset(t *testing.T) {
	cfg := &fomodengine.Config{
		ModuleName: "Sample",
		Steps: []fomodengine.Step{{Name: "Step 1", Groups: []fomodengine.Group{{
			Name: "Choice", Type: fomodengine.SelectExactlyOne,
			Options: []fomodengine.Option{
				{Name: "One", Type: fomodengine.TypeOptional},
				{Name: "Two", Type: fomodengine.TypeOptional},
			},
		}}}},
	}
	preset := fomodengine.Preset{Type: "fomod", Options: []fomodengine.PresetStep{{
		Name: "Step 1", Groups: []fomodengine.PresetGroup{{
			Name: "Choice", Choices: []fomodengine.PresetChoice{{Name: "Two", Idx: 1}},
		}},
	}}}
	o := NewFomodOverlay(cfg, "Sample", "Loadout A", &preset)
	o.SetTheme(theme.New(theme.ModConsole, theme.Standard))
	if sel := o.Selection(); sel.Steps[0].Groups[0].Options[0] || !sel.Steps[0].Groups[0].Options[1] {
		t.Fatalf("preset did not prefill the selection: %+v", sel)
	}
	if view := ansi.Strip(o.View(80, 24)); !strings.Contains(view, "preset restored") {
		t.Fatalf("restore notice missing:\n%s", view)
	}

	o.Update(keyRune('d'))
	if sel := o.Selection(); !sel.Steps[0].Groups[0].Options[0] || sel.Steps[0].Groups[0].Options[1] {
		t.Fatalf("d did not restore defaults: %+v", sel)
	}
	if view := ansi.Strip(o.View(80, 24)); !strings.Contains(view, "defaults restored") {
		t.Fatalf("defaults notice missing:\n%s", view)
	}

	// Stale preset: the choice no longer exists → warn notice, repaired state.
	stale := fomodengine.Preset{Type: "fomod", Options: []fomodengine.PresetStep{{
		Name: "Step 1", Groups: []fomodengine.PresetGroup{{
			Name: "Choice", Choices: []fomodengine.PresetChoice{{Name: "Gone", Idx: 9}},
		}},
	}}}
	staleOverlay := NewFomodOverlay(cfg, "Sample", "Loadout A", &stale)
	staleView := ansi.Strip(staleOverlay.View(80, 24))
	if !strings.Contains(staleView, "missing") {
		t.Fatalf("stale preset warning missing:\n%s", staleView)
	}
}

// TestOverlayTheme — the overlay primitives accept the active theme and use
// CAPS headings/selection tokens without changing their key behavior.
func TestOverlayTheme(t *testing.T) {
	th := theme.NewLook(theme.ModConsole, theme.Standard, theme.BorderHeavy, theme.ShapeB)
	text := NewTextOverlay("Keys", []string{"enter open"})
	text.SetTheme(th)
	if plain := ansi.Strip(text.View(40, 8)); !strings.Contains(plain, "KEYS") {
		t.Fatalf("text overlay title not themed:\n%s", plain)
	}
	pal := NewPalette([]Command{{ID: "x", Title: "Apply loadout"}})
	pal.SetTheme(th)
	if plain := ansi.Strip(pal.View(40, 8)); !strings.Contains(plain, "COMMAND PALETTE") {
		t.Fatalf("palette title not themed:\n%s", plain)
	}
	login := NewLoginOverlay(LoginView{})
	login.SetTheme(th)
	if plain := ansi.Strip(login.View(80, 24)); !strings.Contains(plain, "NEXUS LOGIN") {
		t.Fatalf("login title not themed:\n%s", plain)
	}
}

// TestDialogTheme — dialogs follow the active border language and selection
// token while preserving the focus trap and button labels.
func TestDialogTheme(t *testing.T) {
	d := NewDialog(Spec{
		Title:   "Delete loadout?",
		Body:    []string{"This cannot be undone."},
		Buttons: []Button{{ID: "cancel", Label: "Cancel", Default: true}, {ID: "del", Label: "Delete", Danger: true}},
	})
	d.SetTheme(theme.NewLook(theme.ModConsole, theme.Standard, theme.BorderASCII, theme.ShapeB))
	box := ansi.Strip(d.Box(80, 24))
	if !strings.Contains(box, "+") || !strings.Contains(box, "DELETE LOADOUT?") {
		t.Fatalf("ascii dialog missing border/title:\n%s", box)
	}
	d.SetTheme(theme.NewLook(theme.Dracula, theme.Standard, theme.BorderHeavy, theme.ShapeB))
	box = ansi.Strip(d.Box(80, 24))
	if !strings.Contains(box, "╔") {
		t.Fatalf("heavy dialog missing double border:\n%s", box)
	}
	if !strings.Contains(box, "[ Cancel ]") || !strings.Contains(box, "[ Delete ]") {
		t.Fatalf("dialog buttons missing:\n%s", box)
	}
}

// TestShellSidebarShapeC — the shape-C rail appears at ≥110 cols, insets the
// content, and collapses below the breakpoint. Shape B stays edge-to-edge.
func TestShellSidebarShapeC(t *testing.T) {
	root := &fakeScreen{title: "Home", summary: "sum", hints: []Hint{{"enter", "open"}}}
	s := New(root, ShellOptions{Theme: theme.NewLook(theme.ModConsole, theme.Standard, theme.BorderHeavy, theme.ShapeC)})
	s.Update(tea.WindowSizeMsg{Width: 118, Height: 30})
	out := s.Frame()
	plain := ansi.Strip(out)
	if !strings.Contains(plain, "NAVIGATION") || !strings.Contains(plain, "Library") {
		t.Fatalf("shape-C rail missing:\n%s", plain)
	}
	if !strings.Contains(plain, "screen Home 88x24") {
		t.Fatalf("content not inset beside the rail:\n%s", plain)
	}
	frameRows(t, out, 118, 30)
	lines := strings.Split(out, "\n")
	for i, l := range lines {
		if got := lipgloss.Width(ansi.Strip(l)); got != 118 {
			t.Fatalf("row %d width = %d, want 118", i, got)
		}
	}
	if !strings.Contains(ansi.Strip(lines[27]), "╚") {
		t.Fatalf("rail did not reach the bottom of the body:\n%s", ansi.Strip(lines[27]))
	}

	s.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	if strings.Contains(ansi.Strip(s.Frame()), "NAVIGATION") {
		t.Fatal("shape-C rail did not collapse below 110 cols")
	}

	b := New(root, ShellOptions{Theme: theme.NewLook(theme.ModConsole, theme.Standard, theme.BorderHeavy, theme.ShapeB)})
	b.Update(tea.WindowSizeMsg{Width: 118, Height: 30})
	if strings.Contains(ansi.Strip(b.Frame()), "NAVIGATION") {
		t.Fatal("shape B should not render the rail")
	}
}

// TestShellCtrlBTogglesSidebar — shape B starts without a rail, but ctrl+B
// explicitly enables it; a second press hides it; narrow widths keep it hidden.
func TestShellCtrlBTogglesSidebar(t *testing.T) {
	root := &fakeScreen{title: "Home", summary: "sum", hints: []Hint{{"enter", "open"}}}
	s := New(root, ShellOptions{Theme: theme.NewLook(theme.ModConsole, theme.Standard, theme.BorderHeavy, theme.ShapeB)})
	s.Update(tea.WindowSizeMsg{Width: 118, Height: 30})
	if strings.Contains(ansi.Strip(s.Frame()), "NAVIGATION") {
		t.Fatal("shape B unexpectedly started with a sidebar")
	}
	s.onKey(ctrlKey('b'))
	if !strings.Contains(ansi.Strip(s.Frame()), "NAVIGATION") {
		t.Fatal("ctrl+B did not open the sidebar")
	}
	s.onKey(ctrlKey('b'))
	if strings.Contains(ansi.Strip(s.Frame()), "NAVIGATION") {
		t.Fatal("second ctrl+B did not close the sidebar")
	}
	s.onKey(ctrlKey('b'))
	s.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	if strings.Contains(ansi.Strip(s.Frame()), "NAVIGATION") {
		t.Fatal("sidebar rendered below the 110-column breakpoint")
	}
}

// TestShellSetTheme — switching palettes at runtime repaints the chrome and
// refreshes theme-aware screens without a resize/restart.
func TestShellSetTheme(t *testing.T) {
	root := &fakeScreen{title: "Home", summary: "sum", hints: []Hint{{"enter", "open"}}}
	s := New(root, ShellOptions{Theme: theme.NewLook(theme.Dark, theme.Standard, theme.BorderHeavy, theme.ShapeB)})
	s.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	if root.theme == nil || root.theme.Palette != theme.Dark {
		t.Fatalf("root did not receive the initial theme: %+v", root.theme)
	}
	next := theme.NewLook(theme.ModConsole, theme.Compact, theme.BorderASCII, theme.ShapeB)
	s.SetTheme(next)
	if root.theme != next {
		t.Fatalf("root theme not refreshed: %p != %p", root.theme, next)
	}
	out := s.Frame()
	if !strings.Contains(out, "\x1b[48;2;18;12;26") {
		t.Fatal("frame did not switch to the mod console canvas")
	}
	plain := ansi.Strip(out)
	if !strings.Contains(plain, "+") || !strings.Contains(plain, "-") {
		t.Fatalf("ascii border language not applied:\n%s", plain)
	}
	frameRows(t, out, 80, 24)
}

// TestShellCompactDensityFrame — compact omits the rule row but keeps the frame.
func TestShellCompactDensityFrame(t *testing.T) {
	root := &fakeScreen{title: "Home", summary: "sum", hints: []Hint{{"enter", "open"}}}
	s := New(root, ShellOptions{Theme: theme.New(theme.Dark, theme.Compact)})
	s.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	frameRows(t, s.Frame(), 100, 30)
}

// TestResizeBurstTriggersOneFullResync — a resize burst schedules exactly one
// deferred screen resync (ClearScreen) for the final size; stale settle
// messages from superseded resizes are dropped. This is the desync heal: the
// renderer diffs against its own buffer, so writes lost during a Wayland
// configure storm would otherwise leave stale cells from the previous frame
// on screen forever (observed 2026-11-13: Games rows bleeding into Game).
func TestResizeBurstTriggersOneFullResync(t *testing.T) {
	s := New(&fakeScreen{title: "Home"}, ShellOptions{})
	for i := 1; i <= 3; i++ {
		s.Update(tea.WindowSizeMsg{Width: 100 + i, Height: 30})
		if s.sizeGen != i {
			t.Fatalf("sizeGen = %d after resize %d, want %d", s.sizeGen, i, i)
		}
	}

	// A settle from a superseded resize does nothing.
	if _, cmd := s.Update(sizeSettleMsg{gen: 2}); cmd != nil {
		t.Fatal("stale sizeSettleMsg scheduled a resync")
	}

	// The current settle yields ClearScreen, which bubbletea intercepts into
	// the renderer's erase+pendingErase (full redraw on next flush).
	_, cmd := s.Update(sizeSettleMsg{gen: 3})
	if cmd == nil {
		t.Fatal("current sizeSettleMsg did not schedule a resync")
	}
	got, want := cmd(), tea.ClearScreen()
	if fmt.Sprintf("%T", got) != fmt.Sprintf("%T", want) {
		t.Fatalf("resync msg type = %T, want %T", got, want)
	}

	// The settle timer itself fires with the generation it was scheduled with.
	// (This blocks for resizeSettle — keep it last.)
	msg := s.sizeSettleCmd(s.sizeGen)()
	if m, ok := msg.(sizeSettleMsg); !ok || m.gen != s.sizeGen {
		t.Fatalf("settle tick fired %+v, want sizeSettleMsg{gen:%d}", msg, s.sizeGen)
	}
}
