// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

// Package tui wires the Bubble Tea root: the shell chrome, the screen router,
// the dialog flows, and the action intents. This is the only place that composes
// ui/shell with concrete screens and the domain services.
package tui

import (
	"context"
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/screens"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/screens/game"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/screens/games"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/screens/home"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/screens/mods"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/shell"
)

// Options carries the build/update wiring the About overlay needs and the domain
// actions the screens request.
type Options struct {
	Build       shell.BuildInfo
	CheckUpdate func() (string, error)
	Actions     Actions
	Context     context.Context
}

// actionResultMsg is the async completion of an Actions call.
type actionResultMsg struct {
	text   string
	level  shell.Level
	reload bool
}

// diffResultMsg carries the pending-change preview into a TextOverlay.
type diffResultMsg struct {
	title string
	lines []string
	err   error
}

type pendingKind int

const (
	pendingNone pendingKind = iota
	pendingCreateLoadout
	pendingCloneLoadout
	pendingDeleteLoadout
	pendingUnmanage
)

// Root is the top-level tea.Model: it owns the shell, the shared snapshot, and
// the action surface. Screens emit intent messages; the root executes them.
type Root struct {
	shell   *shell.Shell
	snap    *screens.Snapshot
	actions Actions
	ctx     context.Context

	pending   pendingKind
	pendingID int64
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

// Update implements tea.Model: root intents and action results first, then the
// shell, then the dialog result the shell just produced.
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
		return r, r.runAction(func(ctx context.Context) (string, error) {
			_, name, err := r.actions.Manage(ctx, m.StoreID)
			if err != nil {
				return "", err
			}
			return "✓ Managed " + name, nil
		})
	case screens.CreateLoadoutMsg:
		r.pending, r.pendingID = pendingCreateLoadout, m.InstallationID
		r.shell.OpenDialog(nameDialog("New loadout", "Create", "create"))
		return r, nil
	case screens.CloneLoadoutMsg:
		r.pending, r.pendingID = pendingCloneLoadout, m.LoadoutID
		r.shell.OpenDialog(nameDialog("Clone loadout", "Clone", "clone"))
		return r, nil
	case screens.DeleteLoadoutMsg:
		r.pending, r.pendingID = pendingDeleteLoadout, m.LoadoutID
		r.shell.OpenDialog(destructiveDialog(
			"Delete loadout?",
			[]string{fmt.Sprintf("Delete %q?", m.Name), "This cannot be undone."},
			"Delete", "delete"))
		return r, nil
	case screens.UnmanageGameMsg:
		r.pending, r.pendingID = pendingUnmanage, m.InstallationID
		r.shell.OpenDialog(destructiveDialog(
			"Unmanage "+m.Name+"?",
			[]string{
				"This removes its loadouts from management.",
				"Game files on disk are NOT touched; library archives are kept.",
			},
			"Unmanage", "unmanage"))
		return r, nil
	case screens.OpenLoadoutMsg:
		r.shell.Push(mods.New(r.snap, m.LoadoutID))
		return r, nil
	case screens.ToggleItemMsg:
		return r, r.runAction(func(ctx context.Context) (string, error) {
			return r.actions.ToggleItem(ctx, m.LoadoutID, m.ItemID, m.Enabled)
		})
	case screens.ApplyLoadoutMsg:
		return r, r.runAction(func(ctx context.Context) (string, error) {
			return r.actions.Apply(ctx, m.LoadoutID)
		})
	case screens.DiffLoadoutMsg:
		return r, r.diff(m.LoadoutID)
	case screens.LaunchGameMsg:
		return r, r.runAction(func(ctx context.Context) (string, error) {
			return r.actions.Launch(ctx, m.InstallationID, m.LoadoutID)
		})
	case diffResultMsg:
		if m.err != nil {
			r.shell.Bus().Publish(shell.Event{
				Kind: "diff", Level: shell.LevelError, Text: "! diff failed: " + m.err.Error(),
			})
			return r, nil
		}
		r.shell.OpenOverlay(shell.NewTextOverlay(m.title, m.lines))
		return r, nil
	case actionResultMsg:
		if m.reload {
			r.reload()
		}
		r.shell.Bus().Publish(shell.Event{Kind: "ui", Level: m.level, Text: m.text})
		return r, nil
	}

	model, cmd := r.shell.Update(msg)
	if s, ok := model.(*shell.Shell); ok {
		r.shell = s
	}
	if res, ok := r.shell.TakeDialogResult(); ok {
		return r, r.onDialog(res)
	}
	return r, cmd
}

// View implements tea.Model.
func (r *Root) View() tea.View { return r.shell.View() }

// Shell exposes the shell (tests).
func (r *Root) Shell() *shell.Shell { return r.shell }

// runAction runs an Actions call off the UI goroutine and reports back.
func (r *Root) runAction(fn func(context.Context) (string, error)) tea.Cmd {
	if r.actions == nil {
		return nil
	}
	return func() tea.Msg {
		text, err := fn(r.ctx)
		if err != nil {
			return actionResultMsg{text: "! " + err.Error(), level: shell.LevelError}
		}
		return actionResultMsg{text: text, level: shell.LevelSuccess, reload: true}
	}
}

// onDialog dispatches a closed dialog to its pending action.
func (r *Root) onDialog(res shell.Result) tea.Cmd {
	kind := r.pending
	r.pending = pendingNone
	if res.Cancelled || r.actions == nil {
		return nil
	}
	id := r.pendingID
	switch kind {
	case pendingCreateLoadout:
		if res.ButtonID == "create" {
			return r.runAction(func(ctx context.Context) (string, error) {
				return r.actions.CreateLoadout(ctx, id, res.Input)
			})
		}
	case pendingCloneLoadout:
		if res.ButtonID == "clone" {
			return r.runAction(func(ctx context.Context) (string, error) {
				return r.actions.CloneLoadout(ctx, id, res.Input)
			})
		}
	case pendingDeleteLoadout:
		if res.ButtonID == "delete" {
			return r.runAction(func(ctx context.Context) (string, error) {
				return r.actions.DeleteLoadout(ctx, id)
			})
		}
	case pendingUnmanage:
		if res.ButtonID == "unmanage" {
			return r.runAction(func(ctx context.Context) (string, error) {
				return r.actions.Unmanage(ctx, id)
			})
		}
	}
	return nil
}

// reload re-reads the world into the shared snapshot; screens render from it on
// the next frame.
// diff runs the pending-change preview off the UI goroutine.
func (r *Root) diff(loadoutID int64) tea.Cmd {
	if r.actions == nil {
		return nil
	}
	title := "Pending changes"
	if lo, ok := r.loadoutByID(loadoutID); ok {
		title = "Pending changes — " + lo.Name
	}
	return func() tea.Msg {
		lines, err := r.actions.Diff(r.ctx, loadoutID)
		return diffResultMsg{title: title, lines: lines, err: err}
	}
}

// loadoutByID finds a loadout summary across managed games.
func (r *Root) loadoutByID(id int64) (screens.LoadoutSummary, bool) {
	for _, g := range r.snap.Managed {
		for _, lo := range g.LoadoutList {
			if lo.ID == id {
				return lo, true
			}
		}
	}
	return screens.LoadoutSummary{}, false
}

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

func nameDialog(title, actionLabel, actionID string) shell.Spec {
	return shell.Spec{
		Title: title,
		Body:  []string{"Leave the name empty to use the default."},
		Input: &shell.InputField{Label: "Name"},
		Buttons: []shell.Button{
			{ID: "cancel", Label: "Cancel"},
			{ID: actionID, Label: actionLabel, Default: true},
		},
	}
}

func destructiveDialog(title string, body []string, actionLabel, actionID string) shell.Spec {
	return shell.Spec{
		Title: title,
		Body:  body,
		Buttons: []shell.Button{
			{ID: "cancel", Label: "Cancel", Default: true},
			{ID: actionID, Label: actionLabel, Danger: true},
		},
	}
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
	switch {
	case screenID == "" || screenID == "home":
	case strings.HasPrefix(screenID, "game:"):
		var id int64
		if _, err := fmt.Sscanf(screenID, "game:%d", &id); err == nil {
			r.Update(screens.OpenGameMsg{InstallationID: id})
		}
	case strings.HasPrefix(screenID, "mods:"):
		var id int64
		if _, err := fmt.Sscanf(screenID, "mods:%d", &id); err == nil {
			r.Update(screens.OpenLoadoutMsg{LoadoutID: id})
		}
	default:
		r.Update(shell.NavigateMsg{ID: screenID})
	}
	return r.View().Content
}
