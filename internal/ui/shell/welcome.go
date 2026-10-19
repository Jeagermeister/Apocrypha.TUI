// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package shell

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/theme"
)

// WelcomeClosedMsg is emitted when the welcome note is dismissed; the root
// persists the first-run flag (and tolerates replays — re-setting true is a
// no-op).
type WelcomeClosedMsg struct{}

// ApplyDiffMsg asks the root for the active loadout's pending-apply diff (the
// palette's "Show pending apply diff" — wireframe 12's context-gated entry).
type ApplyDiffMsg struct{}

// HealthCheckMsg asks the root to run Diagnostics for the last-opened loadout
// (wireframe 11's palette entry; F5 is handled by the screens themselves).
type HealthCheckMsg struct{}

// WelcomeOverlay is the compact first-run note (5.4). The four-step wizard in
// wireframe 17 stays the long-term shape; this note covers the value
// proposition and the three entry points, and is replayable from the palette.
type WelcomeOverlay struct {
	done  bool
	theme *theme.Theme
}

// NewWelcome builds the welcome note.
func NewWelcome() *WelcomeOverlay { return &WelcomeOverlay{} }

// Title implements Overlay.
func (w *WelcomeOverlay) Title() string { return "Welcome to Apocrypha" }

// Done implements Overlay.
func (w *WelcomeOverlay) Done() bool { return w.done }

// SetTheme opts the overlay into the design system.
func (w *WelcomeOverlay) SetTheme(th *theme.Theme) { w.theme = th }

// Update implements Overlay: enter/esc dismisses.
func (w *WelcomeOverlay) Update(msg tea.Msg) (Overlay, tea.Cmd) {
	key, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return w, nil
	}
	switch key.String() {
	case "enter", "esc", "q":
		w.done = true
		return w, func() tea.Msg { return WelcomeClosedMsg{} }
	}
	return w, nil
}

// View implements Overlay.
func (w *WelcomeOverlay) View(width, height int) string {
	th := w.theme
	heading := func(s string) string {
		if th != nil {
			return th.HeadingText(s)
		}
		return styleOverlayTitle.Render(s)
	}
	label := func(s string) string {
		if th != nil {
			return th.LabelText(s)
		}
		return s
	}
	key := func(s string) string {
		if th != nil {
			return th.CodeText(s)
		}
		return s
	}
	body := func(s string) string {
		if th != nil {
			return th.BodyText(s)
		}
		return s
	}
	meta := func(s string) string {
		if th != nil {
			return th.MetaText(s)
		}
		return s
	}
	hint := "  enter start · esc dismiss · ctrl+P replays this note"
	divider := styleOverlayDim.Render(strings.Repeat("─", width))
	if th != nil {
		hint = "  " + th.HintText("enter start · esc dismiss · ctrl+P replays this note")
		divider = th.Divider(width)
	}

	lines := []string{
		heading("Welcome to Apocrypha"),
		divider,
		"",
		"  " + body("A local-first, terminal-native mod manager for Linux."),
		"",
		"  " + label("WHAT YOU GET"),
		"  " + meta("·") + " " + body("journal-backed loadouts — every apply is revertable"),
		"  " + meta("·") + " " + body("content-addressed storage — files backed up on change"),
		"  " + meta("·") + " " + body("Nexus and local archives in one library"),
		"  " + meta("·") + " " + body("keyboard-first; 80×24 and up"),
		"",
		"  " + label("NEXT"),
		"  " + body("1.") + " press " + key("g") + " — detect and manage a game",
		"  " + body("2.") + " press " + key("l") + " — add and install mods from the Library",
		"  " + body("3.") + " open the loadout: " + key("a") + " applies · " + key("F4") + " shows revisions",
		"",
		"  " + meta("Theme, storage and more live in Settings (ctrl+P → Go to Settings)."),
		"",
		hint,
	}
	return padFrame(lines, width, height)
}
