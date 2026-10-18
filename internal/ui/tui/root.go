// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

// Package tui wires the Bubble Tea root: the shell chrome, the screen router,
// and the action intents. This is the only place that composes ui/shell with
// concrete screens and the domain services.
package tui

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/screens"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/screens/game"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/screens/games"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/screens/home"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/shell"
)

// Options carries the build/update wiring the shell's About overlay needs and
// the domain actions the screens request.
type Options struct {
	Build       shell.BuildInfo
	CheckUpdate func() (string, error)
	Actions     Actions
	Context     context.Context
}

// Root is the top-level tea.Model: it owns the shell, the shared snapshot, and
// the action surface. Screens emit intent messages; the root executes them.
type Root struct {
	shell   *shell.Shell
	snap    *screens.Snapshot
	actions Actions
	ctx     context.Context
}

// New builds the root with Home as the initial screen.
func New(snap screens.Snapshot, opts Options) *Root {
	ctx := opts.Context
	if ctx == nil {
		ctx = context.Background()
	}
	r := &Root{snap: &snap, actions: opts.Actions, ctx: ctx}
	r.shell = shell.New(home.New(r.snap), shell.ShellOptions{
		Build:       opts.Build,
		CheckUpdate: opts.CheckUpdate,
	})
	return r
}

// Init implements tea.Model.
func (r *Root) Init() tea.Cmd { return r.shell.Init() }

// Update implements tea.Model: root intents first, then the shell.
func (r *Root) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch m := msg.(type) {
	case shell.NavigateMsg:
		if scr, ok := r.screen(m.ID); ok {
			r.shell.Push(scr)
		}
		return r, nil
	case screens.OpenGameMsg:
		r.shell.Push(game.New(r.snap, m.InstallationID))
		return r, nil
	case screens.ManageGameMsg:
		r.manage(m.StoreID)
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

// manage promotes a detected game and refreshes the snapshot.
func (r *Root) manage(storeID string) {
	if r.actions == nil {
		return
	}
	_, name, err := r.actions.Manage(r.ctx, storeID)
	if err != nil {
		r.shell.Bus().Publish(shell.Event{
			Kind: "game", Level: shell.LevelError, Text: "! manage failed: " + err.Error(),
		})
		return
	}
	r.reload()
	r.shell.Bus().Publish(shell.Event{
		Kind: "game", Level: shell.LevelSuccess, Text: "✓ Managed " + name,
	})
}

// reload re-reads the world into the shared snapshot; screens render from it on
// the next frame.
func (r *Root) reload() {
	if r.actions == nil {
		return
	}
	*r.snap = r.actions.Snapshot(r.ctx)
}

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
