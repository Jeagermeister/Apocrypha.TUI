// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package shell

import (
	"strings"

	tea "charm.land/bubbletea/v2"
)

// Screen is one entry in the shell's screen stack (Plan 02 §4: "screens are a
// stack, not a router: exactly one is active"). A screen renders only its body
// — the shell owns all chrome — and contributes its breadcrumb title, context
// summary, and command-bar hints. Screens are deliberately NOT tea.Models: the
// shell drives Update and composes Body into the content box, which keeps the
// Bubble Tea surface thin (D4).
type Screen interface {
	// Update handles a message while this screen is on top.
	Update(msg tea.Msg) (Screen, tea.Cmd)
	// Body renders the content region: exactly height rows, each ≤ width cells.
	Body(width, height int) string
	// Title is the breadcrumb leaf ("Mods"); Summary is the top-right context.
	Title() string
	Summary() string
	// Hints are the contextual command-bar entries (D-UI-8).
	Hints() []Hint
}

// NavigateMsg asks the host root to push the screen with the given id. Screens
// return it from Update via a tea.Cmd, so they can request navigation without
// knowing the router (which lives in the TUI root and owns the services).
type NavigateMsg struct{ ID string }

// Stack is the screen stack. The bottom entry is the root and is never popped.
type Stack struct {
	screens []Screen
}

// NewStack builds a stack with root at the bottom.
func NewStack(root Screen) *Stack { return &Stack{screens: []Screen{root}} }

// Top returns the active screen.
func (s *Stack) Top() Screen { return s.screens[len(s.screens)-1] }

// Depth is the number of entries (1 = root only).
func (s *Stack) Depth() int { return len(s.screens) }

// Push activates a new screen on top.
func (s *Stack) Push(scr Screen) { s.screens = append(s.screens, scr) }

// Pop removes the top screen; it reports false and does nothing at the root.
func (s *Stack) Pop() bool {
	if len(s.screens) <= 1 {
		return false
	}
	s.screens = s.screens[:len(s.screens)-1]
	return true
}

// Replace swaps the root screen (used when navigation resets, e.g. after
// unmanage — 18-Dialogs "navigation resets to the Games root").
func (s *Stack) Replace(root Screen) { s.screens = []Screen{root} }

// Update routes a message to the top screen and stores the returned model.
func (s *Stack) Update(msg tea.Msg) tea.Cmd {
	top, cmd := s.Top().Update(msg)
	s.screens[len(s.screens)-1] = top
	return cmd
}

// Breadcrumb renders the stack titles joined with the ` ▸ ` separator
// (00-Shell-Chrome §Anatomy).
func (s *Stack) Breadcrumb() string {
	titles := make([]string, len(s.screens))
	for i, scr := range s.screens {
		titles[i] = scr.Title()
	}
	return strings.Join(titles, " ▸ ")
}
