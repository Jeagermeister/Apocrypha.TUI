// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package app

import (
	"context"
	"fmt"
	"time"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/domain/game"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/domain/loadout"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/store/diskstate"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/store/journal"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/store/syncstate"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/sync/executor"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/sync/indexer"
)

// Services bundles the domain repositories and the synchronizer wiring on
// top of an open App — the composition-root layer the CLI verbs (and later
// the TUI presenters) consume. Nothing above internal/app constructs these
// ad hoc (package app doc).
type Services struct {
	app       *App
	Games     *game.Repo
	Loadouts  *loadout.Store
	Manager   *loadout.Manager
	DiskState *diskstate.Store
	SyncState *syncstate.Store
}

// NewServices wires the domain services over an open App.
func NewServices(a *App) *Services {
	s := &Services{
		app:       a,
		Games:     game.NewRepo(a.DB.SQL()),
		Loadouts:  loadout.NewStore(a.DB.SQL(), a.Journal),
		DiskState: diskstate.New(a.DB.SQL()),
		SyncState: syncstate.New(a.DB.SQL()),
	}
	s.Manager = &loadout.Manager{
		Store:     s.Loadouts,
		Games:     s.Games,
		SyncState: s.SyncState,
		DiskState: s.DiskState,
		CAS:       a.CAS,
		Hooks: loadout.SyncHooks{
			Sync: func(ctx context.Context, loadoutID int64) error {
				_, err := s.SyncLoadout(ctx, loadoutID)
				return err
			},
			Reset: func(ctx context.Context, installationID int64) error {
				_, err := s.ResetInstallation(ctx, installationID)
				return err
			},
			GC: func(ctx context.Context, mode loadout.GcMode) error {
				if mode != loadout.GcRun {
					return nil
				}
				return s.runGC(ctx)
			},
		},
	}
	return s
}

func (s *Services) runGC(ctx context.Context) error {
	_, err := s.app.CAS.GC(ctx, 0)
	if err != nil {
		return fmt.Errorf("app: gc: %w", err)
	}
	return nil
}

// DesiredProvider is the executor's window into the loadout domain
// (D16): every loadout's desired files come from BuildDesired; the
// overrides layer folds in through the domain OverrideStore. The game-files
// and intrinsic hooks stay empty until the hashdb (Phase 3/5.5) and the
// game modules land — hence VersionKnown=false everywhere in wave 1 (the
// vanished-files guard treats unknown versions correctly, MAIN:1179-1183).
func (s *Services) DesiredProvider() executor.DesiredProvider {
	return func(ctx context.Context, loadoutID int64) ([]executor.DesiredFile, error) {
		l, ok, err := s.Loadouts.Get(ctx, loadoutID)
		if err != nil {
			return nil, err
		}
		if !ok || !l.IsVisible() {
			return nil, fmt.Errorf("%w: %d", executor.ErrNoSuchLoadout, loadoutID)
		}
		return s.Loadouts.BuildDesired(ctx, loadoutID, loadout.DesiredHooks{})
	}
}

// installationGame resolves the registry definition + record for an
// installation id.
func (s *Services) installationGame(ctx context.Context, installationID int64) (game.InstallationRecord, *game.Game, error) {
	inst, ok, err := s.Games.Get(ctx, installationID)
	if err != nil {
		return game.InstallationRecord{}, nil, err
	}
	if !ok {
		return game.InstallationRecord{}, nil, fmt.Errorf("app: installation %d not managed", installationID)
	}
	g := game.ByGameID(inst.GameID)
	if g == nil {
		return game.InstallationRecord{}, nil, fmt.Errorf("app: installation %d references unknown game %q", installationID, inst.GameID)
	}
	return inst, g, nil
}

// ExecutorFor builds a synchronizer for one managed installation with the
// full production wiring: module filters (two-filter split — index-time
// GamePathFilter vs classification-time IsIgnoredBackupPath), domain
// OverrideStore + DesiredProvider, LastAppliedDateTime commit hook
// (MAIN:546), CAS GC.
func (s *Services) ExecutorFor(ctx context.Context, installationID int64) (*executor.Executor, error) {
	inst, g, err := s.installationGame(ctx, installationID)
	if err != nil {
		return nil, err
	}
	deps := executor.Deps{
		InstallationID: inst.ID,
		Root:           inst.Path,
		CAS:            s.app.CAS,
		Journal:        s.app.Journal,
		DiskState:      s.DiskState,
		SyncState:      s.SyncState,
		Overrides:      loadout.NewOverrideStore(s.Loadouts),
		IndexSkip:      indexer.ModuleIndexFilter(g.Module),
		IsIgnored:      indexer.ModuleIgnoredBackup(g.Module),
		Loadouts:       s.DesiredProvider(),
		MainExecutable: g.PrimaryFile,
		CommitHooks: []func(ctx context.Context, jtx *journal.Tx, loadoutID int64) error{
			func(ctx context.Context, jtx *journal.Tx, loadoutID int64) error {
				return s.Loadouts.StampLastApplied(ctx, jtx, loadoutID, time.Now())
			},
		},
		GC: func(ctx context.Context) error { return s.runGC(ctx) },
	}
	ex, err := executor.New(deps)
	if err != nil {
		return nil, fmt.Errorf("app: executor for installation %d: %w", installationID, err)
	}
	return ex, nil
}

// SyncLoadout applies a loadout (the `loadout sync` verb + the Manager's
// Sync hook).
func (s *Services) SyncLoadout(ctx context.Context, loadoutID int64) (*executor.Report, error) {
	l, ok, err := s.Loadouts.Get(ctx, loadoutID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("%w: %d", loadout.ErrNotFound, loadoutID)
	}
	ex, err := s.ExecutorFor(ctx, l.InstallationID)
	if err != nil {
		return nil, err
	}
	return ex.Synchronize(ctx, executor.Request{LoadoutID: loadoutID})
}

// SwitchLoadout runs the pure A→B switch (`loadout switch`).
func (s *Services) SwitchLoadout(ctx context.Context, loadoutID int64) (*executor.Report, error) {
	l, ok, err := s.Loadouts.Get(ctx, loadoutID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("%w: %d", loadout.ErrNotFound, loadoutID)
	}
	ex, err := s.ExecutorFor(ctx, l.InstallationID)
	if err != nil {
		return nil, err
	}
	return ex.SwitchTo(ctx, executor.Request{LoadoutID: loadoutID})
}

// ResetInstallation returns an installation to vanilla (`loadout reset`).
// The desired state is the hashdb game-files layer — EMPTY in wave 1
// (VersionKnown=false keeps the guard silent), so reset removes everything
// sync ever deployed or ingested, under the backup cap's protection.
func (s *Services) ResetInstallation(ctx context.Context, installationID int64) (*executor.Report, error) {
	ex, err := s.ExecutorFor(ctx, installationID)
	if err != nil {
		return nil, err
	}
	return ex.ResetToVanilla(ctx, executor.Request{})
}

// DiffLoadout projects a loadout's apply diff (`loadout diff` / the TUI
// Apply screen).
func (s *Services) DiffLoadout(ctx context.Context, loadoutID int64) ([]executor.DiffEntry, error) {
	l, ok, err := s.Loadouts.Get(ctx, loadoutID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("%w: %d", loadout.ErrNotFound, loadoutID)
	}
	ex, err := s.ExecutorFor(ctx, l.InstallationID)
	if err != nil {
		return nil, err
	}
	return ex.DiffToDisk(ctx, executor.Request{LoadoutID: loadoutID})
}

// ShouldSync reports whether the loadout's next apply would change anything
// (`status` verb, the TUI status line).
func (s *Services) ShouldSync(ctx context.Context, loadoutID int64) (bool, error) {
	l, ok, err := s.Loadouts.Get(ctx, loadoutID)
	if err != nil {
		return false, err
	}
	if !ok {
		return false, fmt.Errorf("%w: %d", loadout.ErrNotFound, loadoutID)
	}
	ex, err := s.ExecutorFor(ctx, l.InstallationID)
	if err != nil {
		return false, err
	}
	return ex.ShouldSynchronize(ctx, executor.Request{LoadoutID: loadoutID})
}

// RevertLoadout inverse-applies the journal back to toRev and (unless
// skipSync) re-syncs the loadout so the disk follows the reverted model
// (Plan 02 §2: "revert = inverse-apply journal range + sync").
//
// Beyond the journal, the applied-state snapshot rows written by reverted
// revisions are dropped (RollbackAppliedAfter): without that, the sync
// after reverting an ingest would see the file as applied-but-unwanted and
// DELETE it, while C# (whose LastSynced marker is itself a reverted datom)
// re-ingests it. Markers are not rewound (no history) — documented
// approximation; the post-revert sync converges the state.
func (s *Services) RevertLoadout(ctx context.Context, loadoutID, toRev int64, skipSync bool) (int64, *executor.Report, error) {
	newRev, err := s.app.Journal.Revert(ctx, toRev)
	if err != nil {
		return 0, nil, err
	}
	l, ok, err := s.Loadouts.Get(ctx, loadoutID)
	if err != nil {
		return newRev, nil, err
	}
	if ok {
		if _, err := s.SyncState.RollbackAppliedAfter(ctx, l.InstallationID, toRev); err != nil {
			return newRev, nil, err
		}
	}
	if skipSync {
		return newRev, nil, nil
	}
	rep, err := s.SyncLoadout(ctx, loadoutID)
	return newRev, rep, err
}
