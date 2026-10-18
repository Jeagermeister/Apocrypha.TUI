// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

// Package tui wires the Bubble Tea root: the shell chrome, the screen router,
// and the snapshot loader. This is the only place that composes ui/shell with
// concrete screens and the domain services.
package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/screens"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/screens/games"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/screens/home"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/shell"
)

// Options carries the build/update wiring the shell's About overlay needs.
type Options struct {
	Build       shell.BuildInfo
	CheckUpdate func() (string, error)
}

// Root is the top-level tea.Model: it owns the shell and routes navigation
// requests from screens to concrete screens.
type Root struct {
	shell *shell.Shell
	snap  screens.Snapshot
}

// New builds the root with Home as the initial screen.
func New(snap screens.Snapshot, opts Options) *Root {
	return &Root{
		snap: snap,
		shell: shell.New(home.New(snap), shell.ShellOptions{
			Build:       opts.Build,
			CheckUpdate: opts.CheckUpdate,
		}),
	}
}

// Init implements tea.Model.
func (r *Root) Init() tea.Cmd { return r.shell.Init() }

// Update implements tea.Model: navigation requests first, then the shell.
func (r *Root) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if nav, ok := msg.(shell.NavigateMsg); ok {
		if scr, ok := r.screen(nav.ID); ok {
			r.shell.Push(scr)
		}
		return r, nil
	}
	model, cmd := r.shell.Update(msg)
	if s, ok := model.(*shell.Shell); ok {
		r.shell = s
	}
	return r, cmd
}

// View implements tea.Model.
func (r *Root) View() tea.View { return r.shell.View() }

// Shell exposes the shell (tests).
func (r *Root) Shell() *shell.Shell { return r.shell }

func (r *Root) screen(id string) (shell.Screen, bool) {
	switch id {
	case "home":
		return home.New(r.snap), true
	case "games":
		return games.New(r.snap), true
	}
	return nil, false
}

// Run boots the interactive program.
func Run(snap screens.Snapshot, opts Options) error {
	p := tea.NewProgram(New(snap, opts))
	_, err := p.Run()
	return err
}

// Dump renders one frame headlessly at the given size (the APOCRYPHA_TUI_DUMP
// dev/CI aid, and the source of wireframe screenshots). No TTY required.
// screenID selects the screen to show ("home" by default).
func Dump(snap screens.Snapshot, opts Options, width, height int, screenID string) string {
	r := New(snap, opts)
	r.Update(tea.WindowSizeMsg{Width: width, Height: height})
	if screenID != "" && screenID != "home" {
		r.Update(shell.NavigateMsg{ID: screenID})
	}
	return r.View().Content
}
