// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

// Package tui wires the Bubble Tea root: the shell chrome, the screen router,
// the dialog flows, and the action intents. This is the only place that composes
// ui/shell with concrete screens and the domain services.
package tui

import (
	"context"
	"fmt"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/config"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/diagnosis"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/download"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/jobs"
	nexusauth "github.com/Jeagermeister/Apocrypha.TUI/internal/sources/nexus/auth"
	nexusprotocol "github.com/Jeagermeister/Apocrypha.TUI/internal/sources/protocol"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/screens"
	diagnosticsui "github.com/Jeagermeister/Apocrypha.TUI/internal/ui/screens/diagnostics"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/screens/downloads"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/screens/game"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/screens/games"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/screens/home"
	libraryui "github.com/Jeagermeister/Apocrypha.TUI/internal/ui/screens/library"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/screens/mods"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/screens/revisions"
	settingsui "github.com/Jeagermeister/Apocrypha.TUI/internal/ui/screens/settings"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/shell"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/theme"
)

// Options carries the build/update wiring the About overlay needs and the domain
// actions the screens request.
type Options struct {
	Build       shell.BuildInfo
	CheckUpdate func() (string, error)
	Actions     Actions
	Context     context.Context
	// Protocol carries links handed to the running instance (nxm://,
	// ror2mm://) through the single-instance socket. nil in headless dumps.
	Protocol <-chan []string
	// InitialProtocol are args this process was started with (became the
	// instance itself); delivered once after Init.
	InitialProtocol []string
	// AuthExpired fires when the Nexus refresh token is rejected; the root
	// re-prompts the login overlay.
	AuthExpired <-chan struct{}
	// Downloads is the live transfer manager (3.5); nil in headless tests.
	Downloads *download.Manager
	// Theme is the resolved look from config (2.8.1). nil uses the shell's
	// terminal-safe fallback, which keeps headless unit tests color-free.
	Theme *theme.Theme
	// Config is the live app configuration the Settings screen edits. nil in
	// headless contexts without one.
	Config *config.Config
}

// actionResultMsg is the async completion of an Actions call.
type actionResultMsg struct {
	text   string
	level  shell.Level
	reload bool
	nav    string // optional navigation reset on success ("games", …)
}

// updateBatchMsg is the completion of a bulk library update (3.7). It carries
// the per-item failures so the root can offer the retry dialog.
type updateBatchMsg struct {
	report  UpdateReport
	err     error
	keepOld bool
}

// diffResultMsg carries the pending-change preview into a TextOverlay.
type diffResultMsg struct {
	title string
	lines []string
	err   error
}

// revisionsScopeMsg carries a loadout's revision-id filter — either the
// initial fetch before the Revisions screen is pushed, or a refresh after a
// mutating action while the screen is open.
type revisionsScopeMsg struct {
	loadoutID int64
	scope     map[int64]bool
	err       error
}

// diagnosticsResultMsg delivers a completed health report.
type diagnosticsResultMsg struct {
	report  diagnosis.Report
	context string
	err     error
}

// snapshotMsg is a freshly read world state, produced off the event loop.
type snapshotMsg struct{ snap screens.Snapshot }

// jobEventMsg is one background-job event delivered to the event loop.
type jobEventMsg jobs.Event

// protocolMsg is a protocol link handed over by the single-instance socket.
type protocolMsg struct{ args []string }

// downloadChangedMsg is a coalesced download-manager update.
type downloadChangedMsg struct{}

// authExpiredMsg is the session-expired signal (the auth manager callback
// pushes into a channel; the TUI never calls into the manager from a job
// goroutine).
type authExpiredMsg struct{}

// loginResultMsg completes one login/API-key request.
type loginResultMsg struct {
	text string
	err  error
}

// nexusDownloadMsg reports whether an NXM mod download was queued.
type nexusDownloadMsg struct {
	text string
	err  error
}

// loginInfoMsg is a non-auth-completing overlay action (open URL / copy).
type loginInfoMsg struct {
	text string
	err  error
}

// jobMeta is the UI-side metadata that does not belong in the job package.
type jobMeta struct {
	kind     string
	pausable bool
}

// jobSpec describes one mutating action as a background job.
type jobSpec struct {
	kind     string
	label    string
	pausable bool
}

type pendingKind int

const (
	pendingNone pendingKind = iota
	pendingCreateLoadout
	pendingCloneLoadout
	pendingDeleteLoadout
	pendingUnmanage
	pendingApply
	pendingManage
	pendingAddLibrary
	pendingInstallLibrary
	pendingDeleteLibrary
	pendingUpdateLibrary
	pendingUpdateLibraryBatch
	pendingRetryUpdates
	pendingRevertJournal
	pendingSettingPath
)

// Root is the top-level tea.Model: it owns the shell, the shared snapshot, and
// the action surface. Screens emit intent messages; the root executes them.
type Root struct {
	shell   *shell.Shell
	snap    *screens.Snapshot
	actions Actions
	ctx     context.Context

	// cfg/look back the Settings screen: edits mutate cfg.Settings, persist
	// through cfg.Save, and live-apply look rows through shell.SetTheme.
	cfg  *config.Config
	look *theme.Theme

	pending          pendingKind
	pendingID        int64
	pendingLoadoutID int64
	pendingStoreID   string
	pendingName      string
	// pendingIDs/pendingKeepOld carry a bulk update through its confirm and
	// retry dialogs (3.7).
	pendingIDs     []int64
	pendingKeepOld bool

	// FOMOD wizard handoff: the confirmed install waits for the overlay's
	// selection instead of running the installer immediately.
	fomodItemID    int64
	fomodLoadoutID int64
	fomodName      string

	// lastLoadoutID is the user's most recently opened loadout — the
	// library screen's install context (wireframe 06's "loadout context").
	lastLoadoutID int64

	// busy serializes mutating actions: a second `a`/`l` while one is in
	// flight is ignored with a toast instead of starting a second sync over
	// the same game folder (P0-1, TUI half).
	busy bool
	wg   sync.WaitGroup

	jobs      *jobs.Monitor
	jobEvents chan jobs.Event
	jobLast   map[string]jobs.Event
	jobMeta   map[string]jobMeta

	protocol         <-chan []string
	initialProtocol  []string
	authExpired      <-chan struct{}
	loginFlow        nexusauth.Flow
	downloads        *download.Manager
	pendingNXMMod    *nexusprotocol.URL
	downloadDone     int
	downloadNotified map[string]bool
}

// New builds the root with Home as the initial screen.
func New(snap screens.Snapshot, opts Options) *Root {
	ctx := opts.Context
	if ctx == nil {
		ctx = context.Background()
	}
	r := &Root{
		snap: &snap, actions: opts.Actions, ctx: ctx,
		cfg:              opts.Config,
		look:             opts.Theme,
		jobs:             jobs.New(),
		jobEvents:        make(chan jobs.Event, 64),
		jobLast:          make(map[string]jobs.Event),
		jobMeta:          make(map[string]jobMeta),
		protocol:         opts.Protocol,
		initialProtocol:  opts.InitialProtocol,
		authExpired:      opts.AuthExpired,
		downloads:        opts.Downloads,
		downloadNotified: map[string]bool{},
	}
	r.shell = shell.New(home.New(r.snap), shell.ShellOptions{
		Theme:       opts.Theme,
		Build:       opts.Build,
		CheckUpdate: opts.CheckUpdate,
		OpenJobs: func() shell.Overlay {
			return shell.NewJobsOverlay(r.jobViews(), r.jobAction)
		},
		JobCount: func() int { return len(r.jobs.Jobs()) },
		Status:   r.statusSegments(),
	})
	return r
}

// Init implements tea.Model.
func (r *Root) Init() tea.Cmd {
	// First run with an empty world: show the welcome note (wireframe 17's
	// tour is the long-term shape; 5.4 ships the compact note). Dismissing
	// persists the flag — see WelcomeClosedMsg.
	if r.cfg != nil && !r.cfg.Settings.WelcomeShown && len(r.snap.Managed) == 0 {
		r.shell.OpenOverlay(shell.NewWelcome())
	}
	return tea.Batch(r.shell.Init(), r.waitForJobEvent(), r.waitForProtocol(), r.initialProtocolCmd(), r.waitForAuthExpired(), r.waitForDownloads())
}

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
		if !m.Supported {
			r.shell.Bus().Publish(shell.Event{
				Kind: "ui", Level: shell.LevelWarn, Text: m.Name + " is not supported yet",
			})
			return r, nil
		}
		r.pending, r.pendingStoreID = pendingManage, m.StoreID
		r.shell.OpenDialog(shell.Spec{
			Title: "Manage " + m.Name + "?",
			Body: []string{
				"Creates an initial loadout and indexes the game folder.",
				m.Path,
			},
			Buttons: []shell.Button{
				{ID: "cancel", Label: "Cancel"},
				{ID: "manage", Label: "Manage", Default: true},
			},
		})
		return r, nil
	case screens.WarnMsg:
		r.shell.Bus().Publish(shell.Event{Kind: "ui", Level: shell.LevelWarn, Text: m.Text})
		return r, nil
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
		r.lastLoadoutID = m.LoadoutID
		r.shell.Push(mods.New(r.snap, m.LoadoutID))
		return r, nil
	case screens.AddLibraryItemMsg:
		r.pending = pendingAddLibrary
		r.shell.OpenDialog(shell.Spec{
			Title: "Add library item",
			Body: []string{
				"Paste the path to a mod archive or loose file.",
				"Archives are detected by content; nested archives are expanded.",
			},
			Input: &shell.InputField{Label: "Path"},
			Buttons: []shell.Button{
				{ID: "cancel", Label: "Cancel"},
				{ID: "add", Label: "Add", Default: true},
			},
		})
		return r, nil
	case screens.InstallLibraryItemMsg:
		l, ok := r.installTarget()
		if !ok {
			r.shell.Bus().Publish(shell.Event{
				Kind: "ui", Level: shell.LevelWarn,
				Text: "No loadout context — open a loadout first",
			})
			return r, nil
		}
		r.pending, r.pendingID = pendingInstallLibrary, m.ItemID
		r.pendingLoadoutID, r.pendingName = l.ID, m.Name
		body := []string{
			fmt.Sprintf("Install into %q?", l.Name),
			"The mod is added to the loadout; apply it from the Mods screen when ready.",
		}
		// Pre-install triage (3.9): advisory context — warn, never block.
		if r.actions != nil {
			if lines, err := r.actions.TriageLines(r.ctx, l.ID, m.ItemID); err != nil {
				body = append(body, "! triage unavailable: "+err.Error())
			} else {
				body = append(body, lines...)
			}
		}
		r.shell.OpenDialog(shell.Spec{
			Title: "Install " + m.Name + "?",
			Body:  body,
			Buttons: []shell.Button{
				{ID: "cancel", Label: "Cancel", Default: true},
				{ID: "install", Label: "Install"},
			},
		})
		return r, nil
	case shell.LoginIntentMsg:
		return r, r.onLoginIntent(m)
	case downloadChangedMsg:
		if r.downloads != nil {
			r.snap.Downloads = downloadSummaries(r.downloads.List())
			r.shell.SetStatus(r.statusSegments())
			done := 0
			for _, d := range r.snap.Downloads {
				if d.Status == "completed" {
					done++
					if !r.downloadNotified[d.ID] {
						r.downloadNotified[d.ID] = true
						r.shell.Bus().Publish(shell.Event{Kind: "nexus", Level: shell.LevelSuccess,
							Text: "✓ Downloaded " + d.Name + " — install it from the Library"})
					}
				} else if d.Status == "failed" && !r.downloadNotified[d.ID] {
					r.downloadNotified[d.ID] = true
					msg := "! download failed: " + d.Name
					if d.Error != "" {
						msg += " — " + d.Error
					}
					r.shell.Bus().Publish(shell.Event{Kind: "nexus", Level: shell.LevelError, Text: msg})
				}
			}
			if done > r.downloadDone {
				r.downloadDone = done
				return r, tea.Batch(r.waitForDownloads(), r.reloadCmd())
			}
		}
		return r, r.waitForDownloads()
	case shell.LibraryUpdatesMsg:
		return r, r.runAction(jobSpec{kind: "index", label: "Check library updates"}, func(ctx context.Context) (string, error) {
			return r.actions.RefreshLibraryUpdates(ctx)
		})
	case screens.DownloadActionMsg:
		if r.downloads == nil {
			return r, nil
		}
		switch m.Action {
		case screens.DownloadPause:
			r.downloads.Pause(m.ID)
		case screens.DownloadResume:
			r.downloads.Resume(m.ID)
		case screens.DownloadCancel:
			r.downloads.Cancel(m.ID)
		}
		r.snap.Downloads = downloadSummaries(r.downloads.List())
		r.shell.SetStatus(r.statusSegments())
		return r, nil
	case authExpiredMsg:
		r.shell.Bus().Publish(shell.Event{
			Kind: "nexus", Level: shell.LevelWarn,
			Text: "! Nexus session expired — log in again",
		})
		return r, tea.Batch(r.openLogin("session expired — log in again"), r.waitForAuthExpired())
	case loginInfoMsg:
		if m.err != nil {
			r.shell.Bus().Publish(shell.Event{Kind: "nexus", Level: shell.LevelWarn, Text: "! " + m.err.Error()})
		} else {
			r.shell.Bus().Publish(shell.Event{Kind: "nexus", Level: shell.LevelInfo, Text: m.text})
		}
		return r, nil
	case nexusDownloadMsg:
		if m.err != nil {
			r.shell.Bus().Publish(shell.Event{Kind: "nexus", Level: shell.LevelError, Text: "! " + m.err.Error()})
		} else {
			r.shell.Bus().Publish(shell.Event{Kind: "nexus", Level: shell.LevelSuccess, Text: m.text})
		}
		return r, nil
	case loginResultMsg:
		if o, ok := r.shell.CurrentOverlay().(*shell.LoginOverlay); ok {
			if m.err != nil {
				o.SetError("✗ " + m.err.Error())
			} else {
				o.SetSuccess()
				r.shell.Bus().Publish(shell.Event{Kind: "nexus", Level: shell.LevelSuccess, Text: m.text})
			}
		} else if m.err != nil {
			r.shell.Bus().Publish(shell.Event{Kind: "nexus", Level: shell.LevelError, Text: "! " + m.err.Error()})
		} else {
			r.shell.Bus().Publish(shell.Event{Kind: "nexus", Level: shell.LevelSuccess, Text: m.text})
		}
		if m.err == nil && r.pendingNXMMod != nil {
			u := *r.pendingNXMMod
			r.pendingNXMMod = nil
			return r, tea.Batch(r.reloadCmd(), r.startNexusDownload(u))
		}
		return r, r.reloadCmd()
	case screens.UpdateLibraryItemMsg:
		r.pending, r.pendingID, r.pendingName = pendingUpdateLibrary, m.ItemID, m.Name
		r.shell.OpenDialog(shell.Spec{
			Title: "Update " + m.Name + "?",
			Body: []string{
				"Downloads the newest file and replaces it in every linked loadout.",
				"The old library item is removed unless you keep it.",
			},
			Buttons: []shell.Button{
				{ID: "cancel", Label: "Cancel", Default: true},
				{ID: "update", Label: "Update"},
				{ID: "update-keep", Label: "Update & keep old"},
			},
		})
		return r, nil
	case screens.UpdateLibraryBatchMsg:
		r.openUpdateBatchDialog(m.Items, m.Marked)
		return r, nil
	case screens.ToggleLibraryUpdateHiddenMsg:
		return r, r.runAction(jobSpec{kind: "index", label: "Update visibility"}, func(ctx context.Context) (string, error) {
			return r.actions.SetLibraryUpdateHidden(ctx, m.ItemID, m.Hidden)
		})
	case shell.LibraryUpdateAllMsg:
		var items []screens.LibraryUpdateTarget
		for _, it := range r.snap.Library {
			if it.UpdateVisible() {
				items = append(items, screens.LibraryUpdateTarget{ID: it.ID, Name: it.Name})
			}
		}
		if len(items) == 0 {
			r.shell.Bus().Publish(shell.Event{Kind: "nexus", Level: shell.LevelInfo, Text: "· no library items with available updates"})
			return r, nil
		}
		r.openUpdateBatchDialog(items, false)
		return r, nil
	case updateBatchMsg:
		r.busy = false
		if m.err != nil {
			r.shell.Bus().Publish(shell.Event{Kind: "ui", Level: shell.LevelError, Text: "! " + m.err.Error()})
			return r, r.reloadCmd()
		}
		level := shell.LevelSuccess
		if len(m.report.Failures) > 0 {
			level = shell.LevelWarn
		}
		r.shell.Bus().Publish(shell.Event{Kind: "nexus", Level: level, Text: m.report.Summary()})
		if len(m.report.Failures) > 0 {
			r.pendingIDs = nil
			for _, f := range m.report.Failures {
				r.pendingIDs = append(r.pendingIDs, f.ItemID)
			}
			r.pendingKeepOld = m.keepOld
			r.pending = pendingRetryUpdates
			body := []string{fmt.Sprintf("%d update(s) failed. Retry only the failed items?", len(m.report.Failures))}
			for i, f := range m.report.Failures {
				if i == 6 {
					body = append(body, fmt.Sprintf("… and %d more", len(m.report.Failures)-i))
					break
				}
				body = append(body, "  · "+f.Name+" — "+f.Error)
			}
			r.shell.OpenDialog(shell.Spec{
				Title: "Some updates failed",
				Body:  body,
				Buttons: []shell.Button{
					{ID: "cancel", Label: "Close", Default: true},
					{ID: "retry", Label: "Retry failed"},
				},
			})
		}
		return r, r.reloadCmd()
	case screens.DeleteLibraryItemMsg:
		body := []string{fmt.Sprintf("Delete %q?", m.Name)}
		if m.InstalledIn > 0 {
			body = append(body, fmt.Sprintf("It is used by %d loadout(s); those linked items are removed first.", m.InstalledIn))
			for _, u := range m.Usages {
				body = append(body, "  · "+u)
			}
		} else {
			body = append(body, "It is not installed in any loadout.")
		}
		body = append(body, "CAS blobs are reclaimed by garbage collection.")
		r.pending, r.pendingID, r.pendingName = pendingDeleteLibrary, m.ItemID, m.Name
		r.shell.OpenDialog(shell.Spec{
			Title:   "Delete library item?",
			Body:    body,
			Buttons: []shell.Button{{ID: "cancel", Label: "Cancel", Default: true}, {ID: "delete", Label: "Delete", Danger: true}},
		})
		return r, nil
	case shell.FomodSelectionMsg:
		id, loadoutID, name := r.fomodItemID, r.fomodLoadoutID, r.fomodName
		r.fomodItemID, r.fomodLoadoutID, r.fomodName = 0, 0, ""
		if m.Cancelled {
			r.shell.Bus().Publish(shell.Event{Kind: "ui", Level: shell.LevelWarn, Text: "FOMOD install cancelled — nothing written"})
			return r, nil
		}
		if id == 0 || r.actions == nil {
			return r, nil
		}
		sel := m.Selection
		return r, r.runAction(jobSpec{kind: "install", label: "Install " + name}, func(ctx context.Context) (string, error) {
			return r.actions.InstallLibraryItemWithFomod(ctx, loadoutID, id, &sel)
		})
	case screens.ToggleItemMsg:
		verb := "Enabled"
		if !m.Enabled {
			verb = "Disabled"
		}
		return r, r.runAction(jobSpec{kind: "install", label: "Toggle " + m.Name}, func(ctx context.Context) (string, error) {
			text, err := r.actions.ToggleItem(ctx, m.LoadoutID, m.ItemID, m.Enabled)
			if err != nil {
				return "", err
			}
			if strings.HasPrefix(text, "·") {
				return text, nil
			}
			return fmt.Sprintf("✓ %s %s", verb, m.Name), nil
		})
	case screens.ApplyLoadoutMsg:
		// The apply is the one operation that mutates the game folder; the
		// design's confirm gate (doc 18: Cancel · Show diff · Apply) also
		// gives the in-flight guard a natural seam (P0-1, P2-19).
		r.pending, r.pendingID = pendingApply, m.LoadoutID
		r.shell.OpenDialog(shell.Spec{
			Title: "Apply loadout?",
			Body: []string{
				"Write this loadout to the game folder?",
				"Every overwritten or deleted file is backed up first.",
			},
			Buttons: []shell.Button{
				{ID: "cancel", Label: "Cancel", Default: true},
				{ID: "diff", Label: "Show diff"},
				{ID: "apply", Label: "Apply"},
			},
		})
		return r, nil
	case screens.DiffLoadoutMsg:
		return r, r.diff(m.LoadoutID)
	case shell.ApplyDiffMsg:
		if r.lastLoadoutID == 0 {
			r.shell.Bus().Publish(shell.Event{
				Kind: "ui", Level: shell.LevelWarn,
				Text: "open a loadout first — no pending-apply context",
			})
			return r, nil
		}
		return r, r.diff(r.lastLoadoutID)
	case shell.WelcomeClosedMsg:
		if r.cfg != nil && !r.cfg.Settings.WelcomeShown {
			r.cfg.Settings.WelcomeShown = true
			if err := r.cfg.Save(); err != nil {
				r.shell.Bus().Publish(shell.Event{
					Kind: "ui", Level: shell.LevelWarn,
					Text: "welcome flag not saved: " + err.Error(),
				})
				return r, nil
			}
			r.shell.Bus().Publish(shell.Event{
				Kind: "ui", Level: shell.LevelSuccess,
				Text: "✓ welcome dismissed — replay via ctrl+P → Show welcome note",
			})
		}
		return r, nil
	case screens.OpenRevisionsMsg:
		// Fetch the loadout's revision-id scope off the event loop, then push
		// the screen (it renders rows from the shared snapshot).
		if r.actions == nil {
			r.shell.Push(revisions.New(r.snap, m.LoadoutID, nil))
			return r, nil
		}
		loadoutID := m.LoadoutID
		return r, func() tea.Msg {
			scope, err := r.actions.RevisionScope(r.ctx, loadoutID)
			return revisionsScopeMsg{loadoutID: loadoutID, scope: scope, err: err}
		}
	case revisionsScopeMsg:
		// Refresh path: the screen is already open for this loadout.
		if scr, ok := r.shell.Stack().Top().(*revisions.Screen); ok && scr.LoadoutID() == m.loadoutID {
			scr.SetScope(m.scope)
			return r, nil
		}
		if m.err != nil {
			r.shell.Bus().Publish(shell.Event{
				Kind: "ui", Level: shell.LevelWarn,
				Text: "revision scope failed — showing all revisions",
			})
		}
		r.shell.Push(revisions.New(r.snap, m.loadoutID, m.scope))
		return r, nil
	case screens.RevisionDiffMsg:
		return r, r.revisionDiff(m.RevID, m.Label)
	case screens.OpenDiagnosticsMsg:
		return r, r.runDiagnostics(m.InstallationID, m.LoadoutID)
	case diagnosticsResultMsg:
		if m.err != nil {
			r.shell.Bus().Publish(shell.Event{
				Kind: "ui", Level: shell.LevelError, Text: "diagnostics failed: " + m.err.Error(),
			})
			return r, nil
		}
		r.shell.Push(diagnosticsui.New(m.report, m.context))
		return r, nil
	case shell.HealthCheckMsg:
		if r.lastLoadoutID == 0 {
			r.shell.Bus().Publish(shell.Event{
				Kind: "ui", Level: shell.LevelWarn,
				Text: "open a loadout first — no health-check context",
			})
			return r, nil
		}
		lo, ok := r.loadoutByID(r.lastLoadoutID)
		if !ok {
			r.shell.Bus().Publish(shell.Event{Kind: "ui", Level: shell.LevelWarn, Text: "loadout no longer exists"})
			return r, nil
		}
		return r, r.runDiagnostics(lo.InstallationID, lo.ID)
	case screens.OpenDiagnosticMsg:
		body := []string{
			"severity: " + m.Severity + " · source: " + m.Source,
			"",
		}
		body = append(body, strings.Split(m.Detail, "\n")...)
		r.shell.OpenDialog(shell.Spec{
			Title:   m.Title,
			Body:    body,
			Buttons: []shell.Button{{ID: "close", Label: "Close", Default: true}},
		})
		return r, nil
	case screens.RevertToRevisionMsg:
		// D23: revert is GLOBAL — the dialog must say so plainly.
		r.pending, r.pendingName = pendingRevertJournal, m.Label
		r.pendingID = m.RevID
		r.shell.OpenDialog(shell.Spec{
			Title: fmt.Sprintf("Revert to r%d?", m.RevID),
			Body: []string{
				fmt.Sprintf("Rewinds ALL state — every game and loadout — to r%d.", m.RevID),
				"Game folders on disk are NOT touched; re-apply loadouts to reconverge.",
				"The revert itself is recorded as a new revision.",
			},
			Buttons: []shell.Button{
				{ID: "cancel", Label: "Cancel", Default: true},
				{ID: "revert", Label: "Revert", Danger: true},
			},
		})
		return r, nil
	case screens.SetSettingMsg:
		r.applySetting(m.Key, m.Value)
		return r, nil
	case screens.OpenPathSettingMsg:
		r.pending, r.pendingName = pendingSettingPath, m.Key
		r.shell.OpenDialog(shell.Spec{
			Title: m.Label,
			Body: []string{
				"Absolute path for the datastore (CAS + archives + database).",
				"Leave empty to restore the XDG default. Takes effect on restart.",
			},
			Input: &shell.InputField{Label: "Path", Value: m.Current},
			Buttons: []shell.Button{
				{ID: "cancel", Label: "Cancel"},
				{ID: "save", Label: "Save", Default: true},
			},
		})
		return r, nil
	case screens.LaunchGameMsg:
		return r, r.runAction(jobSpec{kind: "launch", label: "Launch game"}, func(ctx context.Context) (string, error) {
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
		r.busy = false
		r.shell.Bus().Publish(shell.Event{Kind: "ui", Level: m.level, Text: m.text})
		if m.nav != "" {
			if scr, ok := r.screen(m.nav); ok {
				r.shell.ReplaceRoot(scr)
			}
		}
		if m.reload {
			return r, r.reloadCmd()
		}
		return r, nil
	case snapshotMsg:
		*r.snap = m.snap
		r.shell.SetStatus(r.statusSegments())
		// A Revisions screen open across a mutating action needs its loadout
		// scope refreshed (e.g. the revert revision itself touches the
		// loadout's entities).
		if scr, ok := r.shell.Stack().Top().(*revisions.Screen); ok && scr.LoadoutID() != 0 && r.actions != nil {
			loadoutID := scr.LoadoutID()
			return r, func() tea.Msg {
				scope, err := r.actions.RevisionScope(r.ctx, loadoutID)
				return revisionsScopeMsg{loadoutID: loadoutID, scope: scope, err: err}
			}
		}
		return r, nil
	case jobEventMsg:
		ev := jobs.Event(m)
		r.jobLast[ev.JobID] = ev
		if o, ok := r.shell.CurrentOverlay().(*shell.JobsOverlay); ok {
			o.SetJobs(r.jobViews())
		}
		if ev.Status.Terminal() {
			delete(r.jobLast, ev.JobID)
			delete(r.jobMeta, ev.JobID)
		}
		return r, r.waitForJobEvent()
	case protocolMsg:
		var cmds []tea.Cmd
		for _, raw := range m.args {
			if cmd := r.routeProtocol(raw); cmd != nil {
				cmds = append(cmds, cmd)
			}
		}
		cmds = append(cmds, r.waitForProtocol())
		return r, tea.Batch(cmds...)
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

// runAction runs an Actions call as a background job and reports back. The
// job is visible in the ctrl+J panel and can be cancelled (and paused at the
// action's cooperative checkpoints).
func (r *Root) runAction(spec jobSpec, fn func(context.Context) (string, error)) tea.Cmd {
	if r.actions == nil {
		return nil
	}
	if r.busy {
		r.shell.Bus().Publish(shell.Event{
			Kind: "ui", Level: shell.LevelWarn, Text: "another operation is still running",
		})
		return nil
	}
	r.busy = true

	var (
		text string
		err  error
	)
	h := r.jobs.Submit(jobs.Def{
		Name: spec.label,
		Kind: spec.kind,
		Run: func(rc *jobs.RunContext) error {
			text, err = fn(jobs.WithReporter(rc.Ctx(), rc))
			return err
		},
	})
	r.jobMeta[h.ID()] = jobMeta{kind: spec.kind, pausable: spec.pausable}
	r.watchJob(h)

	r.wg.Add(1)
	return func() tea.Msg {
		defer r.wg.Done()
		waitErr := h.Wait(context.Background())
		if err == nil && waitErr != nil {
			err = waitErr
		}
		if err != nil {
			// Reload even on failure: an action may have committed part of
			// its work before returning the error (P2-16).
			level := shell.LevelError
			if h.Status() == jobs.StatusCancelled {
				level = shell.LevelWarn
			}
			return actionResultMsg{text: err.Error(), level: level, reload: true}
		}
		return actionResultMsg{text: text, level: shell.LevelSuccess, reload: true}
	}
}

// runActionWithNav is runAction plus a navigation reset applied on success.
func (r *Root) runActionWithNav(spec jobSpec, nav string, fn func(context.Context) (string, error)) tea.Cmd {
	cmd := r.runAction(spec, fn)
	if cmd == nil {
		return nil
	}
	return func() tea.Msg {
		msg := cmd()
		if res, ok := msg.(actionResultMsg); ok && res.level == shell.LevelSuccess {
			res.nav = nav
			return res
		}
		return msg
	}
}

// waitForJobEvent delivers the next job event to the event loop.
func (r *Root) waitForJobEvent() tea.Cmd {
	return func() tea.Msg {
		select {
		case ev := <-r.jobEvents:
			return jobEventMsg(ev)
		case <-r.ctx.Done():
			return nil
		}
	}
}

// statusSegments builds the D-UI-3 login segment (3.2). The username/premium
// display arrives with the API client (3.4); this slice only reports state.
func (r *Root) statusSegments() []shell.Segment {
	a := r.snap.NexusAuth
	text := "⚡ not logged in"
	switch {
	case a.APIKeySet:
		text = "⚡ API key"
	case a.LoggedIn && a.Expired:
		text = "⚡ session expired"
	case a.LoggedIn:
		text = "⚡ Nexus"
	}
	segs := []shell.Segment{{Prio: shell.PrioLogin, Text: text}}
	active, paused := 0, 0
	var first *screens.DownloadSummary
	for i := range r.snap.Downloads {
		d := &r.snap.Downloads[i]
		switch d.Status {
		case "running":
			active++
			if first == nil {
				first = d
			}
		case "paused":
			paused++
		}
	}
	if active+paused > 0 {
		txt := fmt.Sprintf("⇣ %d active", active)
		if paused > 0 {
			txt += fmt.Sprintf(" · %d paused", paused)
		}
		if first != nil {
			txt += fmt.Sprintf(" · %.0f%% · %s/s", first.Progress*100, rateText(first.Rate))
		}
		segs = append(segs, shell.Segment{Prio: shell.PrioLoadout, Text: txt})
	}
	if r := r.snap.NexusRate; r.Seen && r.HourlyRemaining >= 0 {
		segs = append(segs, shell.Segment{
			Prio: shell.PrioRate,
			Text: fmt.Sprintf("rl %d/%d", r.HourlyRemaining, r.HourlyLimit),
		})
	}
	return segs
}

// startNexusDownload resolves the link and queues the resumable download job.
func (r *Root) startNexusDownload(u nexusprotocol.URL) tea.Cmd {
	if r.actions == nil {
		return nil
	}
	return func() tea.Msg {
		text, err := r.actions.StartNXMModDownload(r.ctx, u)
		return nexusDownloadMsg{text: text, err: err}
	}
}

// waitForDownloads waits for a coalesced manager change. Quitting cancels
// r.ctx (the manager channel is never closed).
func (r *Root) waitForDownloads() tea.Cmd {
	if r.downloads == nil {
		return nil
	}
	return func() tea.Msg {
		select {
		case <-r.downloads.Changes():
			return downloadChangedMsg{}
		case <-r.ctx.Done():
			return nil
		}
	}
}

// waitForAuthExpired re-prompts the login overlay when the manager rejects a
// refresh token. The manager runs on a job goroutine, so the signal travels
// through a non-blocking channel.
func (r *Root) waitForAuthExpired() tea.Cmd {
	if r.authExpired == nil {
		return nil
	}
	return func() tea.Msg {
		select {
		case <-r.authExpired:
			return authExpiredMsg{}
		case <-r.ctx.Done():
			return nil
		}
	}
}

// openLogin starts a fresh PKCE flow and opens the overlay. errText is an
// inline warning (e.g. session expired).
func (r *Root) openLogin(errText string) tea.Cmd {
	if r.actions == nil {
		return nil
	}
	flow, err := r.actions.NexusLoginStart(r.ctx)
	if err != nil {
		r.shell.Bus().Publish(shell.Event{Kind: "nexus", Level: shell.LevelError, Text: "! " + err.Error()})
		return nil
	}
	r.loginFlow = flow
	a := r.snap.NexusAuth
	o := shell.NewLoginOverlay(shell.LoginView{
		URL: flow.AuthorizeURL, ExpiresAt: time.Now().Add(nexusauth.LoginWindow),
		LoggedIn: a.LoggedIn, Expired: a.Expired, APIKeySet: a.APIKeySet,
		APIKeyStored: a.APIKeyStored, APIKeyEnv: a.APIKeyEnv,
	})
	if errText != "" {
		o.SetError(errText)
	}
	r.shell.OpenOverlay(o)
	// Doc 17: the full authorize URL also lands in ctrl+L.
	r.shell.Bus().Publish(shell.Event{Kind: "log", Level: shell.LevelInfo, Text: "OAuth URL: " + flow.AuthorizeURL})
	return shell.LoginTickCmd()
}

// onLoginIntent executes one overlay request. Network calls run as tea cmds,
// never inline on the event loop.
func (r *Root) onLoginIntent(m shell.LoginIntentMsg) tea.Cmd {
	if r.actions == nil {
		return nil
	}
	switch m.Intent {
	case shell.LoginOpen:
		return r.openLogin("")
	case shell.LoginOpenURL:
		url := r.loginFlow.AuthorizeURL
		return func() tea.Msg {
			if err := r.actions.NexusOpenURL(r.ctx, url); err != nil {
				return loginInfoMsg{err: err}
			}
			return loginInfoMsg{text: "opened the authorize URL in your browser"}
		}
	case shell.LoginCopyURL:
		url := r.loginFlow.AuthorizeURL
		return func() tea.Msg {
			msg, err := r.actions.NexusCopyURL(r.ctx, url)
			return loginInfoMsg{text: msg, err: err}
		}
	case shell.LoginSubmitCallback:
		flow, value := r.loginFlow, m.Value
		return func() tea.Msg {
			text, err := r.actions.NexusLoginComplete(r.ctx, flow, value)
			return loginResultMsg{text: text, err: err}
		}
	case shell.LoginSubmitAPIKey:
		key := m.Value
		return func() tea.Msg {
			text, err := r.actions.NexusSetAPIKey(r.ctx, key)
			return loginResultMsg{text: text, err: err}
		}
	case shell.LoginCancel:
		r.pendingNXMMod = nil
		r.shell.CloseOverlay()
		r.shell.Bus().Publish(shell.Event{Kind: "nexus", Level: shell.LevelWarn, Text: "Login cancelled — 3-min window closed"})
		return nil
	case shell.LoginClose:
		r.shell.CloseOverlay()
		return r.reloadCmd()
	case shell.LoginLogout:
		r.shell.CloseOverlay()
		return r.runAction(jobSpec{kind: "ui", label: "Nexus logout"}, func(ctx context.Context) (string, error) {
			return r.actions.NexusLogout(ctx)
		})
	}
	return nil
}

// routeProtocol parses and dispatches one nxm:// link. OAuth callbacks feed
// the pending login flow's exact ValidateCallback/Login path; mod/collection
// links are acknowledged until the 3.4 download client lands.
func (r *Root) routeProtocol(raw string) tea.Cmd {
	u, err := nexusprotocol.Parse(raw)
	if err != nil {
		r.shell.Bus().Publish(shell.Event{Kind: "protocol", Level: shell.LevelWarn,
			Text: "! unsupported link: " + err.Error()})
		return nil
	}
	switch u.Kind {
	case nexusprotocol.KindOAuth:
		if r.loginFlow.State == "" || r.loginFlow.State != u.State || !r.shell.OverlayActive() {
			r.shell.Bus().Publish(shell.Event{Kind: "nexus", Level: shell.LevelWarn,
				Text: "OAuth callback received but no login is pending — start Nexus login again"})
			return nil
		}
		return r.onLoginIntent(shell.LoginIntentMsg{Intent: shell.LoginSubmitCallback, Value: raw})
	case nexusprotocol.KindProtocolTest:
		r.shell.Bus().Publish(shell.Event{Kind: "protocol", Level: shell.LevelSuccess,
			Text: "✓ nxm:// protocol registration works (" + u.TestID + ")"})
	case nexusprotocol.KindMod:
		if r.actions == nil {
			r.shell.Bus().Publish(shell.Event{Kind: "protocol", Level: shell.LevelInfo,
				Text: fmt.Sprintf("Nexus mod link: %s mod %d file %d", u.Game, u.ModID, u.FileID)})
			return nil
		}
		if !r.snap.NexusAuth.LoggedIn && !r.snap.NexusAuth.APIKeySet {
			cp := u
			r.pendingNXMMod = &cp
			return r.openLogin("log in to download " + u.Game + " mod " + fmt.Sprint(u.ModID))
		}
		return r.startNexusDownload(u)
	case nexusprotocol.KindCollection:
		r.shell.Bus().Publish(shell.Event{Kind: "protocol", Level: shell.LevelInfo,
			Text: fmt.Sprintf("Nexus collection link: %s %s r%d — collections land in Phase 4", u.Game, u.Slug, u.Revision)})
	case nexusprotocol.KindGogAuth:
		r.shell.Bus().Publish(shell.Event{Kind: "protocol", Level: shell.LevelWarn,
			Text: "GOG authentication is not supported yet"})
	}
	return nil
}

// initialProtocolCmd delivers the args this process started with, once.
func (r *Root) initialProtocolCmd() tea.Cmd {
	if len(r.initialProtocol) == 0 {
		return nil
	}
	args := append([]string(nil), r.initialProtocol...)
	return func() tea.Msg { return protocolMsg{args: args} }
}

// waitForProtocol waits for the next link handed over by the single-instance
// socket. Quitting cancels r.ctx (the instance channel is never closed).
func (r *Root) waitForProtocol() tea.Cmd {
	if r.protocol == nil {
		return nil
	}
	return func() tea.Msg {
		select {
		case args := <-r.protocol:
			return protocolMsg{args: args}
		case <-r.ctx.Done():
			return nil
		}
	}
}

// watchJob forwards one job's event stream to the root's event channel. The
// channel closes on the terminal event; quitting cancels r.ctx.
func (r *Root) watchJob(h *jobs.Handle) {
	ch := h.Events()
	go func() {
		for {
			select {
			case ev, ok := <-ch:
				if !ok {
					return
				}
				select {
				case r.jobEvents <- ev:
				case <-r.ctx.Done():
					return
				}
			case <-r.ctx.Done():
				return
			}
		}
	}()
}

// jobViews snapshots the live jobs for the panel and the status segment.
func (r *Root) jobViews() []shell.JobView {
	handles := r.jobs.Jobs()
	views := make([]shell.JobView, 0, len(handles))
	for _, h := range handles {
		meta := r.jobMeta[h.ID()]
		ev := r.jobLast[h.ID()]
		status := strings.ToLower(h.Status().String())
		views = append(views, shell.JobView{
			ID: h.ID(), Name: h.Name(), Kind: meta.kind, Status: status,
			Percent: ev.Percent, Rate: ev.Rate, Done: ev.Done, Total: ev.Total,
			Message: ev.Message, Pausable: meta.pausable,
		})
	}
	sort.SliceStable(views, func(i, j int) bool { return views[i].Name < views[j].Name })
	return views
}

// jobAction applies a jobs-panel control to the handle.
func (r *Root) jobAction(id string, action shell.JobAction) {
	for _, h := range r.jobs.Jobs() {
		if h.ID() != id {
			continue
		}
		switch action {
		case shell.JobPause:
			h.Pause()
		case shell.JobResume:
			h.Resume()
		case shell.JobCancel:
			h.Cancel()
		}
		break
	}
	if o, ok := r.shell.CurrentOverlay().(*shell.JobsOverlay); ok {
		o.SetJobs(r.jobViews())
	}
}

// Jobs exposes the job monitor (tests).
func (r *Root) Jobs() *jobs.Monitor { return r.jobs }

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
			name := strings.TrimSpace(res.Input)
			if name == "" {
				// doc 18: empty name → close, warn, create nothing.
				r.shell.Bus().Publish(shell.Event{
					Kind: "ui", Level: shell.LevelWarn, Text: "Loadout name empty — nothing created",
				})
				return nil
			}
			return r.runAction(jobSpec{kind: "install", label: "Create loadout"}, func(ctx context.Context) (string, error) {
				return r.actions.CreateLoadout(ctx, id, name)
			})
		}
	case pendingCloneLoadout:
		if res.ButtonID == "clone" {
			name := strings.TrimSpace(res.Input)
			if name == "" {
				r.shell.Bus().Publish(shell.Event{
					Kind: "ui", Level: shell.LevelWarn, Text: "Loadout name empty — nothing created",
				})
				return nil
			}
			return r.runAction(jobSpec{kind: "install", label: "Clone loadout"}, func(ctx context.Context) (string, error) {
				return r.actions.CloneLoadout(ctx, id, name)
			})
		}
	case pendingDeleteLoadout:
		if res.ButtonID == "delete" {
			return r.runAction(jobSpec{kind: "install", label: "Delete loadout"}, func(ctx context.Context) (string, error) {
				return r.actions.DeleteLoadout(ctx, id)
			})
		}
	case pendingUnmanage:
		if res.ButtonID == "unmanage" {
			return r.runActionWithNav(jobSpec{kind: "install", label: "Unmanage game"}, "games", func(ctx context.Context) (string, error) {
				return r.actions.Unmanage(ctx, id)
			})
		}
	case pendingApply:
		switch res.ButtonID {
		case "diff":
			return r.diff(id)
		case "apply":
			label := "Apply loadout"
			if lo, ok := r.loadoutByID(id); ok {
				label = "Apply " + lo.Name
			}
			return r.runAction(jobSpec{kind: "sync", label: label, pausable: true}, func(ctx context.Context) (string, error) {
				return r.actions.Apply(ctx, id)
			})
		}
	case pendingAddLibrary:
		if res.ButtonID == "add" {
			path := strings.TrimSpace(res.Input)
			if path == "" {
				r.shell.Bus().Publish(shell.Event{
					Kind: "ui", Level: shell.LevelWarn, Text: "Path empty — nothing added",
				})
				return nil
			}
			return r.runAction(jobSpec{kind: "install", label: "Add library item", pausable: true}, func(ctx context.Context) (string, error) {
				return r.actions.AddLibraryFile(ctx, path)
			})
		}
	case pendingInstallLibrary:
		if res.ButtonID == "install" {
			loadoutID := r.pendingLoadoutID
			name := r.pendingName
			if r.actions != nil {
				cfg, preset, err := r.actions.FomodConfig(r.ctx, id, loadoutID)
				if err != nil {
					r.shell.Bus().Publish(shell.Event{Kind: "ui", Level: shell.LevelError, Text: err.Error()})
					return nil
				}
				if cfg != nil {
					r.pending = pendingNone
					r.fomodItemID, r.fomodLoadoutID, r.fomodName = id, loadoutID, name
					target := "loadout"
					if lo, ok := r.loadoutByID(loadoutID); ok {
						target = lo.Name
					}
					r.shell.OpenOverlay(shell.NewFomodOverlay(cfg, name, target, preset))
					return nil
				}
			}
			return r.runAction(jobSpec{kind: "install", label: "Install " + name}, func(ctx context.Context) (string, error) {
				return r.actions.InstallLibraryItem(ctx, loadoutID, id)
			})
		}
	case pendingUpdateLibrary:
		if res.ButtonID == "update" || res.ButtonID == "update-keep" {
			keep := res.ButtonID == "update-keep"
			name := r.pendingName
			return r.runAction(jobSpec{kind: "install", label: "Update " + name}, func(ctx context.Context) (string, error) {
				return r.actions.UpdateLibraryItem(ctx, id, keep)
			})
		}
	case pendingUpdateLibraryBatch:
		if res.ButtonID == "update" || res.ButtonID == "update-keep" {
			ids := append([]int64(nil), r.pendingIDs...)
			keep := res.ButtonID == "update-keep"
			r.pendingIDs = nil
			return r.runUpdateBatch(ids, keep)
		}
	case pendingRetryUpdates:
		if res.ButtonID == "retry" {
			ids := append([]int64(nil), r.pendingIDs...)
			keep := r.pendingKeepOld
			r.pendingIDs = nil
			return r.runUpdateBatch(ids, keep)
		}
	case pendingRevertJournal:
		if res.ButtonID == "revert" {
			return r.runAction(jobSpec{kind: "sync", label: fmt.Sprintf("Revert journal to r%d", id)}, func(ctx context.Context) (string, error) {
				return r.actions.RevertJournal(ctx, id)
			})
		}
	case pendingSettingPath:
		if res.ButtonID == "save" {
			r.applySetting(r.pendingName, strings.TrimSpace(res.Input))
		}
	case pendingDeleteLibrary:
		if res.ButtonID == "delete" {
			name := r.pendingName
			return r.runAction(jobSpec{kind: "install", label: "Delete " + name}, func(ctx context.Context) (string, error) {
				return r.actions.DeleteLibraryItems(ctx, []int64{id})
			})
		}
	case pendingManage:
		if res.ButtonID == "manage" {
			storeID := r.pendingStoreID
			r.shell.Bus().Publish(shell.Event{
				Kind: "ui", Level: shell.LevelInfo,
				Text: "managing … the first sync may take a while",
			})
			return r.runAction(jobSpec{kind: "index", label: "Manage game", pausable: true}, func(ctx context.Context) (string, error) {
				_, name, err := r.actions.Manage(ctx, storeID)
				if err != nil {
					return "", err
				}
				return "✓ Managed " + name + " — initial loadout applied", nil
			})
		}
	}
	return nil
}

// openUpdateBatchDialog shows the bulk-update confirm (3.7). The keep-old
// choice is collected in the same dialog as the single-item update.
func (r *Root) openUpdateBatchDialog(items []screens.LibraryUpdateTarget, marked bool) {
	if len(items) == 0 {
		return
	}
	ids := make([]int64, 0, len(items))
	for _, it := range items {
		ids = append(ids, it.ID)
	}
	body := []string{fmt.Sprintf("%d item(s) will be updated.", len(items))}
	for i, it := range items {
		if i == 8 {
			body = append(body, fmt.Sprintf("… and %d more", len(items)-i))
			break
		}
		body = append(body, "  · "+it.Name)
	}
	body = append(body,
		"",
		"Each replacement downloads the newest file and swaps it in every linked loadout.",
		"The old library item is removed unless you keep it.",
	)
	title := "Update library items?"
	if marked {
		title = fmt.Sprintf("Update %d marked item(s)?", len(items))
	}
	r.pendingIDs, r.pendingKeepOld = ids, false
	r.pending = pendingUpdateLibraryBatch
	r.shell.OpenDialog(shell.Spec{
		Title: title,
		Body:  body,
		Buttons: []shell.Button{
			{ID: "cancel", Label: "Cancel", Default: true},
			{ID: "update", Label: "Update"},
			{ID: "update-keep", Label: "Update & keep old"},
		},
	})
}

// runUpdateBatch runs a bulk update as one background job and reports the
// per-item failures (3.7). It cannot use runAction because the report, not a
// plain string, drives the retry dialog.
func (r *Root) runUpdateBatch(ids []int64, keepOld bool) tea.Cmd {
	if r.actions == nil || len(ids) == 0 {
		return nil
	}
	if r.busy {
		r.shell.Bus().Publish(shell.Event{
			Kind: "ui", Level: shell.LevelWarn, Text: "another operation is still running",
		})
		return nil
	}
	r.busy = true

	var (
		report UpdateReport
		err    error
	)
	h := r.jobs.Submit(jobs.Def{
		Name: fmt.Sprintf("Update %d library item(s)", len(ids)),
		Kind: "install",
		Run: func(rc *jobs.RunContext) error {
			report, err = r.actions.UpdateLibraryItems(jobs.WithReporter(rc.Ctx(), rc), ids, keepOld)
			return err
		},
	})
	r.jobMeta[h.ID()] = jobMeta{kind: "install"}
	r.watchJob(h)

	r.wg.Add(1)
	return func() tea.Msg {
		defer r.wg.Done()
		waitErr := h.Wait(context.Background())
		if err == nil && waitErr != nil {
			err = waitErr
		}
		return updateBatchMsg{report: report, err: err, keepOld: keepOld}
	}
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

// revisionDiff renders one committed revision's journal window, (rev-1, rev].
func (r *Root) revisionDiff(revID int64, label string) tea.Cmd {
	if r.actions == nil {
		return nil
	}
	return func() tea.Msg {
		lines, err := r.actions.RevisionDiff(r.ctx, revID-1, revID)
		return diffResultMsg{title: fmt.Sprintf("r%d — %s", revID, label), lines: lines, err: err}
	}
}

// runDiagnostics executes the health report off the event loop (storage
// probes, xdg-mime, /proc scan) and pushes the screen with its context label.
func (r *Root) runDiagnostics(installationID, loadoutID int64) tea.Cmd {
	if r.actions == nil {
		return nil
	}
	context := r.diagnosticsContext(installationID, loadoutID)
	return func() tea.Msg {
		rep, err := r.actions.Diagnostics(r.ctx, installationID, loadoutID)
		return diagnosticsResultMsg{report: rep, context: context, err: err}
	}
}

// diagnosticsContext builds "Game · Loadout" for the screen header.
func (r *Root) diagnosticsContext(installationID, loadoutID int64) string {
	gameName := ""
	for _, g := range r.snap.Managed {
		if g.ID == installationID {
			gameName = g.Name
			break
		}
	}
	loadoutName := ""
	if lo, ok := r.loadoutByID(loadoutID); ok {
		loadoutName = lo.Name
	}
	switch {
	case gameName != "" && loadoutName != "":
		return gameName + " · " + loadoutName
	case gameName != "":
		return gameName
	default:
		return loadoutName
	}
}

// applySetting validates, persists, and live-applies one Settings-screen edit.
// Combo/toggle values are valid by construction; only free-form inputs (the
// storage path, range-checked ints) need guards here.
func (r *Root) applySetting(key, value string) {
	toast := func(level shell.Level, text string) {
		r.shell.Bus().Publish(shell.Event{Kind: "ui", Level: level, Text: text})
	}
	if r.cfg == nil {
		toast(shell.LevelWarn, "no config in this context — setting not saved")
		return
	}
	s := r.cfg.Settings // copy; assign back only after validation
	look := false
	restart := false
	switch key {
	case settingsui.KeyDataDir:
		if value != "" && !filepath.IsAbs(value) {
			toast(shell.LevelError, "storage location must be an absolute path (empty = XDG default)")
			return
		}
		s.DataDir = value
		restart = true
	case settingsui.KeyMaxParallel:
		n, err := strconv.Atoi(value)
		if err != nil || n < 1 || n > 16 {
			toast(shell.LevelError, "max parallel downloads must be within [1,16]")
			return
		}
		s.MaxParallelDownloads = n
	case settingsui.KeyLogLevel:
		switch value {
		case "debug", "info", "warn", "error":
			s.LogLevel = value
		default:
			toast(shell.LevelError, "invalid log level "+value)
			return
		}
		restart = true
	case settingsui.KeyPalette:
		p, _ := theme.ParsePalette(value)
		s.Palette = p.String()
		look = true
	case settingsui.KeyDensity:
		d, _ := theme.ParseDensity(value)
		s.Density = d.String()
		look = true
	case settingsui.KeyBorderStyle:
		b, _ := theme.ParseBorderStyle(value)
		s.BorderStyle = b.String()
		look = true
	case settingsui.KeyLayoutShape:
		sh, _ := theme.ParseLayoutShape(value)
		s.LayoutShape = sh.String()
		look = true
	case settingsui.KeySystemExtractor:
		s.UseSystemExtractor = value == "true"
	case settingsui.KeyProtocolHandlers:
		s.RegisterProtocolHandlers = value == "true"
		restart = true
	default:
		toast(shell.LevelWarn, "unknown setting "+key)
		return
	}
	r.cfg.Settings = s
	if err := r.cfg.Save(); err != nil {
		toast(shell.LevelError, "save failed: "+err.Error())
		return
	}
	if look {
		r.applyLook()
	}
	text := "✓ saved"
	if restart {
		text += " — takes effect on restart"
	}
	toast(shell.LevelSuccess, text)
}

// applyLook re-resolves the theme from the saved look settings, keeping the
// active color profile (NewLookProfile — With* would reset to truecolor).
func (r *Root) applyLook() {
	if r.cfg == nil {
		return
	}
	s := r.cfg.Settings
	p, _ := theme.ParsePalette(s.Palette)
	d, _ := theme.ParseDensity(s.Density)
	b, _ := theme.ParseBorderStyle(s.BorderStyle)
	sh, _ := theme.ParseLayoutShape(s.LayoutShape)
	profile := theme.DetectColorProfile()
	if r.look != nil {
		profile = r.look.Profile
	}
	r.look = theme.NewLookProfile(p, d, b, sh, profile)
	r.shell.SetTheme(r.look)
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

// installTarget resolves the library screen's install context: the most
// recently opened loadout, else the first active loadout, else the first
// loadout. The wireframe's "No loadout context" toast remains for an empty
// world.
func (r *Root) installTarget() (screens.LoadoutSummary, bool) {
	if r.lastLoadoutID != 0 {
		if l, ok := r.loadoutByID(r.lastLoadoutID); ok {
			return l, true
		}
	}
	for _, g := range r.snap.Managed {
		for _, l := range g.LoadoutList {
			if l.Active {
				return l, true
			}
		}
	}
	for _, g := range r.snap.Managed {
		if len(g.LoadoutList) > 0 {
			return g.LoadoutList[0], true
		}
	}
	return screens.LoadoutSummary{}, false
}

// reloadCmd re-reads the world off the event loop. LoadSnapshot runs a
// per-loadout disk diff, so doing it inline froze the UI on every toggle
// (P1-9).
func (r *Root) reloadCmd() tea.Cmd {
	if r.actions == nil {
		return nil
	}
	return func() tea.Msg { return snapshotMsg{snap: r.actions.Snapshot(r.ctx)} }
}

// Wait blocks until every in-flight action has returned. Run calls it after
// the program quits so the datastore is never closed under a running sync
// (P1-10).
func (r *Root) Wait() { r.wg.Wait() }

func (r *Root) screen(id string) (shell.Screen, bool) {
	switch id {
	case "home":
		return home.New(r.snap), true
	case "games":
		return games.New(r.snap), true
	case "library":
		return libraryui.New(r.snap), true
	case "downloads":
		return downloads.New(r.snap), true
	case "settings":
		return settingsui.New(r.snap, r.cfg), true
	}
	return nil, false
}

func nameDialog(title, actionLabel, actionID string) shell.Spec {
	return shell.Spec{
		Title: title,
		Body:  []string{"A fresh loadout starts empty; install mods from the Library afterwards."},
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

// Run boots the interactive program. Quitting cancels the action context and
// waits for in-flight actions before returning, so the caller can close the
// datastore safely (P1-10).
func Run(snap screens.Snapshot, opts Options) error {
	parent := opts.Context
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	opts.Context = ctx

	r := New(snap, opts)
	p := tea.NewProgram(r)
	_, err := p.Run()
	cancel()
	r.jobs.Close() // cancel any live job so Wait cannot hang
	r.Wait()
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
	case strings.HasPrefix(screenID, "revisions:"):
		// Headless: no actions → push directly with an unscoped (all) view and
		// a frozen clock so dumps stay deterministic for docs/goldens.
		var id int64
		if _, err := fmt.Sscanf(screenID, "revisions:%d", &id); err == nil {
			r.shell.Push(revisions.NewAt(r.snap, id, nil,
				func() time.Time { return time.Date(2026, 10, 18, 12, 0, 0, 0, time.UTC) }))
		}
	case screenID == "jobs":
		r.Update(tea.KeyPressMsg{Code: 'j', Mod: tea.ModCtrl})
	case screenID == "login":
		r.Update(shell.LoginIntentMsg{Intent: shell.LoginOpen})
	default:
		r.Update(shell.NavigateMsg{ID: screenID})
	}
	return r.View().Content
}

func rateText(rate float64) string {
	if rate <= 0 {
		return "—"
	}
	if rate < 1024 {
		return fmt.Sprintf("%.0f B", rate)
	}
	if rate < 1024*1024 {
		return fmt.Sprintf("%.1f KB", rate/1024)
	}
	return fmt.Sprintf("%.1f MB", rate/(1024*1024))
}
