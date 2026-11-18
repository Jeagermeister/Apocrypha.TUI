// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/domain/game"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/games/bannerlord"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/platform/linux"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/sync/executor"
)

// EnvLaunchDryRun swaps the real steam:// launch for a no-op (test/CI seam
// only — unit and CLI tests must never open Steam on the developer's
// desktop; the G1 gate runs WITHOUT it, launching the real game).
const EnvLaunchDryRun = "APOCRYPHA_LAUNCH_DRY_RUN"

// DefaultLaunchSettleGrace bounds how long the post-run exe watch keeps
// looking for a game whose exe never appeared (Proton opens the PE seconds
// after the steam:// handoff — see exeWatcher).
const DefaultLaunchSettleGrace = 30 * time.Second

// exeWatcher tracks the game's REAL lifetime through the P1-5 exe-in-use
// probe (executor.ProbeExecutableInUse — ETXTBSY + /proc maps, the latter
// covering Wine/Proton PEs). The Steam reaper wait can return while the game
// keeps running: observed live on 2026-11-15 — "game exited" 3.4 s into a
// minutes-long session, which made the post-run ingest run mid-boot and
// report 0 changes (backlog 7.7). start() samples during the run (a clean
// reaper track is observed as seen-then-free and costs nothing); waitDone()
// blocks past a return that raced the boot.
type exeWatcher struct {
	inUse    func(string) (bool, error)
	path     string
	interval time.Duration
	grace    time.Duration
	stop     chan struct{}
	mu       sync.Mutex
	saw      bool // the exe was observed in use at least once
	live     bool // the last observation was in use
}

func newExeWatcher(path string, grace time.Duration) *exeWatcher {
	if grace <= 0 {
		grace = DefaultLaunchSettleGrace
	}
	return &exeWatcher{
		inUse:    executor.ProbeExecutableInUse,
		path:     path,
		interval: 2 * time.Second,
		grace:    grace,
		stop:     make(chan struct{}),
	}
}

// observe samples the probe once.
func (w *exeWatcher) observe() {
	inUse, err := w.inUse(w.path)
	if err != nil {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if inUse {
		w.saw, w.live = true, true
	} else {
		w.live = false
	}
}

// sawExe reports whether the exe was observed in use at least once. It locks,
// so callers outside the sample loop read a consistent value.
func (w *exeWatcher) sawExe() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.saw
}

// start begins background sampling until waitDone is called.
func (w *exeWatcher) start() {
	w.observe()
	go func() {
		t := time.NewTicker(w.interval)
		defer t.Stop()
		for {
			select {
			case <-w.stop:
				return
			case <-t.C:
				w.observe()
			}
		}
	}()
}

// waitDone blocks until the game has really exited (and stops sampling).
func (w *exeWatcher) waitDone(ctx context.Context) {
	defer close(w.stop)
	w.mu.Lock()
	saw, live := w.saw, w.live
	w.mu.Unlock()
	switch {
	case live:
		w.waitFree(ctx)
	case saw:
		return // the run was tracked: already exited
	default:
		// The launch returned before the exe ever appeared — the observed
		// boot race. Watch within the grace window for an appearance; a
		// game that never started costs only the window.
		deadline := time.Now().Add(w.grace)
		for time.Now().Before(deadline) {
			if ctx.Err() != nil {
				return
			}
			w.observe()
			w.mu.Lock()
			live = w.live
			w.mu.Unlock()
			if live {
				w.waitFree(ctx)
				return
			}
			if !sleepCtx(ctx, w.interval) {
				return
			}
		}
	}
}

// waitFree blocks until the exe is no longer mapped by any process.
func (w *exeWatcher) waitFree(ctx context.Context) {
	for {
		if ctx.Err() != nil {
			return
		}
		inUse, err := w.inUse(w.path)
		if err != nil || !inUse {
			return
		}
		if !sleepCtx(ctx, w.interval) {
			return
		}
	}
}

// sleepCtx waits d or until ctx fires; false when ctx fired.
func sleepCtx(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

// LaunchFunc runs a game and blocks until it exits (the reaper wait —
// platform/linux.Launcher.RunSteamGame is the production implementation).
type LaunchFunc func(ctx context.Context, appID int, args []string) error

// LaunchReport is the outcome of one full run cycle — the ToolManager.RunTool
// analog (ToolManager.cs:36-58): pre-run apply, the run itself, post-run
// ingest. Either sync report may be nil when the cycle aborted before it.
type LaunchReport struct {
	InstallationID int64
	LoadoutID      int64
	AppID          int
	PreSync        *executor.Report
	PostSync       *executor.Report
	// Notes are non-fatal launch preparation messages (e.g. enabling the
	// BepInEx winhttp override in a Proton prefix).
	Notes []string
	// LaunchWait is the wall time spent in the launch call. It is the G1
	// gate's evidence that the run actually blocked on a game session
	// instead of returning after a transient Steam helper (P1-6).
	LaunchWait time.Duration
}

// LaunchInstallation runs the full play cycle for a managed installation
// (ToolManager.RunTool, ToolManager.cs:44-57 — the game IS the tool in the
// C# model, RunGameTool.cs:64-78):
//
//  1. pre-run Synchronize(loadout) (:46) — applies the loadout; when it is
//     not the active one this rides the executor's A→B swap fast-path
//     (MAIN:1143-1152), and the exe-in-use gate refuses double-launches
//     (SynchronizerService.cs:287-327);
//  2. the run itself — steam://run/<appid> + reaper wait (blocks until the
//     game closes; RunGameTool.cs:172-204 semantics live in platform/linux);
//  3. post-run Synchronize (:53-55 "Ingesting loadout ... from ...") —
//     ingests save edits and any external changes made while playing.
//
// loadoutID 0 means "the currently applied loadout"; with no applied
// loadout the launch refuses (there is nothing to apply and no context to
// ingest into).
func (s *Services) LaunchInstallation(ctx context.Context, installationID, loadoutID int64, args []string) (*LaunchReport, error) {
	inst, g, err := s.installationGame(ctx, installationID)
	if err != nil {
		return nil, err
	}
	if inst.Store != game.StoreSteam {
		return nil, fmt.Errorf("app: launch: store %q is not supported in wave 1 (steam only)", inst.Store)
	}
	appID, err := strconv.Atoi(inst.StoreID)
	if err != nil {
		return nil, fmt.Errorf("app: launch: non-numeric steam appid %q: %w", inst.StoreID, err)
	}

	if loadoutID == 0 {
		active, ok, err := s.Manager.ActiveLoadout(ctx, installationID)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, fmt.Errorf("app: launch: installation %d has no applied loadout — pass one explicitly or `loadout sync` first", installationID)
		}
		loadoutID = active
	}
	if l, ok, err := s.Loadouts.Get(ctx, loadoutID); err != nil {
		return nil, err
	} else if !ok || !l.IsVisible() {
		return nil, fmt.Errorf("app: launch: %w: loadout %d", ErrLaunchLoadoutGone, loadoutID)
	}

	rep := &LaunchReport{InstallationID: installationID, LoadoutID: loadoutID, AppID: appID}

	rep.PreSync, err = s.SyncLoadout(ctx, loadoutID)
	if err != nil {
		return rep, fmt.Errorf("app: launch: pre-run sync: %w", err)
	}
	// BepInEx's winhttp proxy is a local DLL; Wine/Proton only prefers it with
	// an explicit override. Set it in the game's prefix before the launch.
	if g != nil && g.Module == game.ModuleBepInEx && inst.ProtonPrefix != "" {
		changed, overrideErr := linux.EnsureWinhttpOverride(inst.ProtonPrefix)
		switch {
		case overrideErr != nil:
			rep.Notes = append(rep.Notes, "BepInEx winhttp override not set: "+overrideErr.Error())
		case changed:
			rep.Notes = append(rep.Notes, "enabled winhttp DLL override for BepInEx")
		}
	}
	start := time.Now()
	// 7.7 (D46): watch the game's exe around the run — the Steam reaper can
	// report "exited" while the game keeps running (observed: 3.4 s into a
	// minutes-long boot), which made the post-run ingest run mid-boot.
	var watcher *exeWatcher
	if g != nil && g.PrimaryFile != "" {
		watcher = newExeWatcher(filepath.Join(inst.Path, filepath.FromSlash(g.PrimaryFile)), s.LaunchSettleGrace)
		watcher.start()
	}
	// Bannerlord pins its enabled modules per run (spec:
	// BannerlordRunGameTool.cs:76-89): append /singleplayer and the
	// _MODULES_ selector to the caller's arguments.
	if g != nil && g.ID == "TaleWorlds.Bannerlord" {
		order, orderErr := s.bannerlordLoadOrder(ctx, loadoutID)
		if orderErr != nil {
			rep.Notes = append(rep.Notes, "module load order not built: "+orderErr.Error())
		} else {
			args = append(append([]string(nil), args...), bannerlord.LaunchArgs(order)...)
		}
	}
	if err := s.Launch(ctx, appID, args); err != nil {
		rep.LaunchWait = time.Since(start)
		return rep, fmt.Errorf("app: launch: run: %w", err)
	}
	rep.LaunchWait = time.Since(start)
	if watcher != nil {
		watcher.waitDone(ctx)
	}
	rep.PostSync, err = s.SyncLoadout(ctx, loadoutID)
	if err != nil {
		return rep, fmt.Errorf("app: launch: post-run ingest: %w", err)
	}
	return rep, nil
}

// ErrLaunchLoadoutGone — the addressed loadout no longer exists (deleted
// between resolution and launch).
var ErrLaunchLoadoutGone = errors.New("loadout gone")

// defaultLaunch is the production LaunchFunc (steam://run + reaper wait).
func defaultLaunch(ctx context.Context, appID int, args []string) error {
	return linux.DefaultLauncher().RunSteamGame(ctx, appID, args)
}

// launchFunc resolves the Launch seam: dry-run env → no-op (logged loudly),
// otherwise the real launcher.
func launchFunc() LaunchFunc {
	if os.Getenv(EnvLaunchDryRun) == "1" {
		slog.Warn("app: APOCRYPHA_LAUNCH_DRY_RUN=1 — the game will NOT actually start")
		return func(context.Context, int, []string) error { return nil }
	}
	return defaultLaunch
}
