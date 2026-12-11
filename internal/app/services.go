// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/domain/game"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/domain/library"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/domain/loadout"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/download"
	fomodengine "github.com/Jeagermeister/Apocrypha.TUI/internal/games/fomod"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/installer"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/jobs"
	nexusauth "github.com/Jeagermeister/Apocrypha.TUI/internal/sources/nexus/auth"
	nexusclient "github.com/Jeagermeister/Apocrypha.TUI/internal/sources/nexus/client"
	nexusprotocol "github.com/Jeagermeister/Apocrypha.TUI/internal/sources/protocol"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/store/cas"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/store/diskstate"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/store/fomodchoices"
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
	app          *App
	Games        *game.Repo
	Loadouts     *loadout.Store
	Library      *library.Store
	NexusAuth    *nexusauth.Manager
	NexusAPI     *nexusclient.Client
	NexusCache   *nexusclient.Store
	Downloads    *download.Manager
	Manager      *loadout.Manager
	DiskState    *diskstate.Store
	SyncState    *syncstate.Store
	FomodChoices *fomodchoices.Store
	// Launch runs a game and blocks until exit (1.7 seam — defaults to
	// steam://run + reaper wait; tests inject fakes, APOCRYPHA_LAUNCH_DRY_RUN
	// no-ops it).
	Launch LaunchFunc
	// LaunchSettleGrace bounds the post-run exe watch (backlog 7.7): how
	// long to keep watching for a game whose exe the reaper "lost". Zero
	// means DefaultLaunchSettleGrace; tests set it tiny.
	LaunchSettleGrace time.Duration

	// installationLocks serializes every operation that reads or mutates one
	// installation's disk/model state (the C# per-synchronizer ScopedAsyncLock,
	// ALoadoutSynchronizer.cs:50). A fresh Executor per call used to make a
	// per-Executor lock useless; the lock lives here, above ExecutorFor.
	installationLocks sync.Map // int64 -> *sync.Mutex
	// revertMu serializes journal reverts: the undo set spans every loadout,
	// not just the one named on the command line.
	revertMu sync.Mutex
	// syncGate admits concurrent syncs (readers) but excludes explicit GC
	// (writer), closing the window where a user-triggered collection could
	// delete a backup ingested by an in-flight apply (P1-1).
	syncGate sync.RWMutex
	// gcMu serializes global CAS collections.
	gcMu sync.Mutex
	// executors caches one Executor per installation so the coalescing GC
	// runner (executor/gc.go) actually coalesces across calls.
	execMu    sync.Mutex
	executors map[int64]*executor.Executor

	// updateCheckMu serializes Nexus update checks and enforces the 30 s
	// cooldown (3.7; the C# ModUpdateService throttle). The cooldown is
	// per-process: a CLI invocation is already an explicit user action.
	updateCheckMu   sync.Mutex
	lastUpdateCheck time.Time
}

// gcMinAge is the fresh-blob grace passed to CAS.GC. Backups are ingested
// before the apply's journal transaction commits, so they are briefly
// unreferenced; a second installation's GC must never collect them in that
// window (P1-1 in Work/06-Review-Triage-2026-10-17.md). One hour is comfortably
// longer than any apply on a real game.
const gcMinAge = time.Hour

// updateCheckCooldown is the minimum gap between Nexus update checks (3.7).
const updateCheckCooldown = 30 * time.Second

// ErrUpdateCheckCooldown is returned by RefreshLibraryUpdates when a check ran
// less than updateCheckCooldown ago.
var ErrUpdateCheckCooldown = errors.New("app: update check is on cooldown")

// UpdateCheckCooldownError carries the time left on the cooldown so callers
// can tell the user when a check is allowed again.
type UpdateCheckCooldownError struct{ Remaining time.Duration }

func (e *UpdateCheckCooldownError) Error() string {
	secs := int(e.Remaining.Seconds() + 0.5)
	if secs < 1 {
		secs = 1
	}
	return fmt.Sprintf("app: update check ran recently — try again in %ds", secs)
}

// Is makes errors.Is(err, ErrUpdateCheckCooldown) work.
func (e *UpdateCheckCooldownError) Is(target error) bool { return target == ErrUpdateCheckCooldown }

// ErrNoBaseline is returned by ResetInstallation when the installation has
// never recorded a vanilla baseline: resetting would classify every on-disk
// file as a mod and delete it (P2-6).
var ErrNoBaseline = errors.New("app: installation has no recorded vanilla state — nothing to reset to")

// NewServices wires the domain services over an open App.
func NewServices(a *App) (*Services, error) {
	lib, err := library.New(a.DB.SQL(), a.CAS, filepath.Join(a.Config.Paths.StateDir, "temp"))
	if err != nil {
		return nil, fmt.Errorf("app: library store: %w", err)
	}
	nexusAuth := nexusauth.NewManager(nexusauth.NewStore(a.DB.SQL()), nexusauth.DefaultConfig())
	s := &Services{
		app:          a,
		Games:        game.NewRepo(a.DB.SQL()),
		Loadouts:     loadout.NewStore(a.DB.SQL(), a.Journal),
		Library:      lib,
		NexusAuth:    nexusAuth,
		NexusAPI:     nexusclient.New(nil, nexusAuth, nexusclient.DefaultConfig(nexusAuth.Config, Version)),
		NexusCache:   nexusclient.NewStore(a.DB.SQL()),
		Downloads:    download.NewManager(nil),
		DiskState:    diskstate.New(a.DB.SQL()),
		SyncState:    syncstate.New(a.DB.SQL()),
		FomodChoices: fomodchoices.New(a.DB.SQL()),
		Launch:       launchFunc(),
	}
	s.executors = make(map[int64]*executor.Executor)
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
				// Explicit delete/unmanage --gc is user-initiated and expects
				// immediate reclamation (the gate asserts cas_blobs == 0), so
				// it runs without the post-apply age grace.
				return s.runGCNow(ctx)
			},
		},
	}
	return s, nil
}

// runGC is the automatic post-apply collection: it keeps the fresh-blob
// grace so a backup whose journal transaction has not committed yet is never
// collected (P1-1).
func (s *Services) runGC(ctx context.Context) error {
	return s.collect(ctx, gcMinAge)
}

// runGCNow is the explicit, user-initiated collection (delete/unmanage --gc).
// It reclaims immediately; the TUI busy guard and the single-instance work
// (2.6) keep it from racing an apply in practice.
func (s *Services) runGCNow(ctx context.Context) error {
	s.syncGate.Lock()
	defer s.syncGate.Unlock()
	return s.collect(ctx, 0)
}

func (s *Services) collect(ctx context.Context, minAge time.Duration) error {
	s.gcMu.Lock()
	defer s.gcMu.Unlock()
	roots, err := s.liveLoadoutHashes(ctx)
	if err != nil {
		return err
	}
	if _, err := s.app.CAS.GC(ctx, minAge, roots...); err != nil {
		return fmt.Errorf("app: gc: %w", err)
	}
	return nil
}

// liveLoadoutHashes is the C# GC root set "all not-deleted LoadoutFile
// hashes" (DataStoreReferenceMarker.cs:96-119): mod + override file
// content of every live loadout must never be collected — refs only pin
// backups/pending downloads, live loadout content is rooted by enumeration
// at collection time. Soft-deleted rows stay rooted too: the C# fail-safe
// roots invalid loadouts' files (:109-115), and a revert-of-delete can
// resurrect them.
func (s *Services) liveLoadoutHashes(ctx context.Context) ([]cas.Hash, error) {
	rows, err := s.app.DB.SQL().QueryContext(ctx,
		`SELECT DISTINCT f.sha256
		   FROM files f
		   JOIN items i ON i.id = f.item_id
		   JOIN loadouts l ON l.id = i.loadout_id
		  WHERE l.kind IN ('default','deleted')`)
	if err != nil {
		return nil, fmt.Errorf("app: gc roots: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var roots []cas.Hash
	for rows.Next() {
		var hex string
		if err := rows.Scan(&hex); err != nil {
			return nil, fmt.Errorf("app: gc roots: %w", err)
		}
		roots = append(roots, cas.Hash(hex))
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("app: gc roots: %w", err)
	}
	return roots, nil
}

// DesiredProvider is the executor's window into the loadout domain
// (D16): every loadout's desired files come from BuildDesired; the
// overrides layer folds in through the domain OverrideStore. Layer 0
// (game files) comes from the wave-1 BASELINE (game_files table — the
// mini-hashdb, migration 0006): the first sync of an installation adopts
// its on-disk content as the game files, which keeps real-game syncs
// quiet and reset/switch safe until the Nexus hashdb lands (Phase 5.5).
// The intrinsic hook stays empty until the game modules land.
func (s *Services) DesiredProvider() executor.DesiredProvider {
	return func(ctx context.Context, loadoutID int64) ([]executor.DesiredFile, error) {
		_, ok, err := s.Loadouts.Get(ctx, loadoutID)
		if err != nil {
			return nil, err
		}
		if !ok {
			// A soft-deleted (KindDeleted) loadout still resolves its desired
			// files: DeleteLoadout deactivates by syncing the outgoing loadout
			// AFTER the soft delete, exactly like the C# (LoadoutManager.cs:
			// 252-286 — visibility gates lists, not synchronization). Only a
			// hard-deleted/absent row is ErrNoSuchLoadout.
			return nil, fmt.Errorf("%w: %d", executor.ErrNoSuchLoadout, loadoutID)
		}
		return s.Loadouts.BuildDesired(ctx, loadoutID, loadout.DesiredHooks{
			GameFiles: s.baselineGameFiles,
		})
	}
}

// baselineGameFiles resolves layer 0 from the installation's baseline.
func (s *Services) baselineGameFiles(ctx context.Context, loadoutID int64) ([]executor.DesiredFile, error) {
	l, ok, err := s.Loadouts.Get(ctx, loadoutID)
	if err != nil || !ok {
		return nil, err
	}
	rows, err := s.SyncState.LoadBaseline(ctx, l.InstallationID)
	if err != nil {
		return nil, err
	}
	out := make([]executor.DesiredFile, 0, len(rows))
	for _, r := range rows {
		out = append(out, executor.DesiredFile{
			Path: r.Path, Layer: executor.LayerGame, Hash: cas.Hash(r.SHA256), Size: r.Size,
		})
	}
	return out, nil
}

// ensureBaseline adopts the game folder as the baseline on an
// installation's FIRST sync — the wave-1 substitute for the C# hashdb
// (which neutralizes the first-loadout game-folder ingest,
// LoadoutManager.cs:133-138). Adoption conditions (all must hold): no
// baseline yet, nothing ever applied (marker nil + applied empty) — i.e.
// a pristine managed folder whose content is, by definition, the game.
// The scan warms disk_state so the executor's own scan reuses every hash.
// Returns the number of adopted files (0 = no adoption happened) and the
// adoption scan's stats — surfaced so the first sync's report reflects the
// real cold index (see mergeAdoption).
func (s *Services) ensureBaseline(ctx context.Context, installationID int64) (int, indexer.Stats, error) {
	has, err := s.SyncState.HasBaseline(ctx, installationID)
	if err != nil || has {
		return 0, indexer.Stats{}, err
	}
	st, err := s.SyncState.Get(ctx, installationID)
	if err != nil {
		return 0, indexer.Stats{}, err
	}
	if st.LastSyncedLoadoutID != nil {
		return 0, indexer.Stats{}, nil // already applied something — too late to adopt (rebaseline is explicit)
	}
	applied, err := s.SyncState.LoadApplied(ctx, installationID)
	if err != nil {
		return 0, indexer.Stats{}, err
	}
	if len(applied) > 0 {
		return 0, indexer.Stats{}, nil
	}
	return s.adoptBaseline(ctx, installationID)
}

// adoptBaseline scans the game folder and stores it as the baseline
// (shared by ensureBaseline and the explicit Rebaseline verb). It returns
// the adopted file count and the scan stats (which carry their own Elapsed).
func (s *Services) adoptBaseline(ctx context.Context, installationID int64) (int, indexer.Stats, error) {
	inst, g, err := s.installationGame(ctx, installationID)
	if err != nil {
		return 0, indexer.Stats{}, err
	}
	// warm reuse from the persisted disk_state (incremental scan keys —
	// the executor's scanDisk pattern)
	prevRows, err := s.DiskState.Load(ctx, installationID)
	if err != nil {
		return 0, indexer.Stats{}, err
	}
	prevMap := make(map[string]indexer.Entry, len(prevRows))
	for _, r := range prevRows {
		prevMap[r.Path] = indexer.Entry{
			Path: r.Path, Hash: cas.Hash(r.SHA256), Size: r.Size, ModTime: time.Unix(0, r.MtimeNs),
		}
	}
	res, err := indexer.Index(ctx, inst.Path, indexer.Options{
		Skip:     indexer.ModuleIndexFilter(g.Module),
		Previous: prevMap,
	})
	if err != nil {
		return 0, indexer.Stats{}, fmt.Errorf("app: baseline scan: %w", err)
	}
	if len(res.Errors) > 0 {
		return 0, indexer.Stats{}, fmt.Errorf(
			"app: baseline scan incomplete: %d file(s) unreadable (first: %s: %v) — refusing to adopt a partial game folder",
			len(res.Errors), res.Errors[0].Path, res.Errors[0].Err)
	}
	if len(res.Entries) == 0 {
		return 0, res.Stats, nil // empty folder — nothing to adopt, stays unbaselined
	}
	rows := make([]diskstate.Row, 0, len(res.Entries))
	for _, en := range res.Entries {
		rows = append(rows, diskstate.Row{
			Path: en.Path, SHA256: string(en.Hash), Size: en.Size, MtimeNs: en.ModTime.UnixNano(),
		})
	}
	if err := s.SyncState.SaveBaseline(ctx, installationID, rows); err != nil {
		return 0, indexer.Stats{}, err
	}
	// seed applied == baseline: the adoption asserts disk == game files ==
	// last-applied, so a mod deployed over a game file in the very first
	// sync resolves AAB (backup + extract — the original is archived and
	// restorable) instead of AxB (external-collision ingest, which would
	// treat the game file as user data and let it WIN over the mod). C#
	// reaches the same state via its first-loadout ingest + hashdb layer 0.
	if err := s.SyncState.SaveApplied(ctx, installationID, rows); err != nil {
		return 0, indexer.Stats{}, err
	}
	// warm the executor's next scan (same rows, mtime keys)
	if err := s.DiskState.SaveReplace(ctx, installationID, rows); err != nil {
		return 0, indexer.Stats{}, err
	}
	slog.Info("app: adopted game-folder baseline", "installation", installationID, "files", len(rows))
	return len(rows), res.Stats, nil
}

// Rebaseline re-adopts the current game folder as the baseline — the
// explicit game-update path (wave 1). Between the update and the
// rebaseline, changed files are ingested as overrides (an update is
// indistinguishable from a user edit without the hashdb — the ABB_iG
// table row preserves them). Rebaseline therefore also PRUNES overrides
// whose content matches the new baseline — the redundant "edits" that are
// now just game files (a targeted slice of the deferred ReprocessOverrides,
// MAIN:657-700). Mod-owned files are NOT in the folder's untouched state
// while a loadout is applied — rebaseline after a reset (or accept that
// deployed mods become part of the new baseline).
func (s *Services) Rebaseline(ctx context.Context, installationID int64) (int, error) {
	n, _, err := s.adoptBaseline(ctx, installationID) // SaveBaseline replaces wholesale
	if err != nil {
		return 0, err
	}
	if err := s.pruneBaselineOverrides(ctx, installationID); err != nil {
		return n, err
	}
	return n, nil
}

// pruneBaselineOverrides removes file overrides whose content equals the
// fresh baseline at the same path (case-folded join) across the
// installation's visible loadouts — journaled, so revert restores them.
func (s *Services) pruneBaselineOverrides(ctx context.Context, installationID int64) error {
	baseline, err := s.SyncState.LoadBaseline(ctx, installationID)
	if err != nil {
		return err
	}
	byPath := make(map[string]string, len(baseline))
	for _, r := range baseline {
		byPath[strings.ToLower(r.Path)] = r.SHA256
	}
	loadouts, err := s.Loadouts.ListVisible(ctx, installationID)
	if err != nil {
		return err
	}
	ovs := loadout.NewOverrideStore(s.Loadouts)
	for _, l := range loadouts {
		entries, err := ovs.List(ctx, l.ID)
		if err != nil {
			return err
		}
		var redundant []string
		for _, e := range entries {
			if e.Kind == executor.OverrideKindFile && byPath[strings.ToLower(e.Path)] == e.SHA256 {
				redundant = append(redundant, e.Path)
			}
		}
		if len(redundant) == 0 {
			continue
		}
		loadoutID := l.ID
		if _, err := s.app.Journal.Revise(ctx,
			fmt.Sprintf("game: prune %d post-update override(s) (loadout %d)", len(redundant), loadoutID),
			func(jtx *journal.Tx) error {
				for _, p := range redundant {
					if err := ovs.JournalDelete(ctx, jtx, loadoutID, p); err != nil {
						return err
					}
				}
				return nil
			}); err != nil {
			return fmt.Errorf("app: prune overrides (loadout %d): %w", loadoutID, err)
		}
		slog.Info("app: rebaseline pruned redundant overrides", "loadout", loadoutID, "count", len(redundant))
	}
	return nil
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

// lockInstallation serializes operations on one installation (P0-1). The
// returned function must be deferred.
func (s *Services) lockInstallation(installationID int64) func() {
	v, _ := s.installationLocks.LoadOrStore(installationID, &sync.Mutex{})
	m := v.(*sync.Mutex)
	m.Lock()
	return m.Unlock
}

// ExecutorFor returns the synchronizer for one managed installation, building
// and caching it on first use. Caching is what makes the executor's coalescing
// GC runner work across calls (P2-5) and preserves its per-installation state.
func (s *Services) ExecutorFor(ctx context.Context, installationID int64) (*executor.Executor, error) {
	inst, g, err := s.installationGame(ctx, installationID)
	if err != nil {
		return nil, err
	}
	s.execMu.Lock()
	defer s.execMu.Unlock()
	if ex, ok := s.executors[inst.ID]; ok {
		return ex, nil
	}
	// FullGameBackup turns the ignore lists off (the C# DoFullGameBackup
	// analog — BannerlordLoadoutSynchronizer.cs:94).
	isIgnored := indexer.GameIgnoredBackup(g)
	if s.app.Config.Settings.FullGameBackup {
		isIgnored = indexer.SkipNone()
	}
	deps := executor.Deps{
		InstallationID:   inst.ID,
		Root:             inst.Path,
		CAS:              s.app.CAS,
		Journal:          s.app.Journal,
		DiskState:        s.DiskState,
		SyncState:        s.SyncState,
		Overrides:        loadout.NewOverrideStore(s.Loadouts),
		IndexSkip:        indexer.ModuleIndexFilter(g.Module),
		IsIgnored:        isIgnored,
		Loadouts:         s.DesiredProvider(),
		MainExecutable:   g.PrimaryFile,
		GameWrittenPaths: g.GameWrittenPaths,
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
	s.executors[inst.ID] = ex
	return ex, nil
}

// InstallFile is the manual-install primitive until Phase-3 installers
// land: content-addresses a local file into the CAS and adds it to the
// loadout as a fresh prioritized mod group (the C# install shape —
// AddPriorityTxFunc on every install, LoadoutManager.cs:392/:429 — so the
// new mod wins conflicts until the user says otherwise). It is also how the
// G1 gate script puts mod content into a loadout headlessly.
func (s *Services) InstallFile(ctx context.Context, loadoutID int64, targetPath, sourcePath, groupName string) (groupID, itemID int64, sha string, size int64, err error) {
	l, ok, err := s.Loadouts.Get(ctx, loadoutID)
	if err != nil {
		return 0, 0, "", 0, err
	}
	if !ok {
		return 0, 0, "", 0, fmt.Errorf("%w: %d", loadout.ErrNotFound, loadoutID)
	}
	s.syncGate.RLock()
	defer s.syncGate.RUnlock()
	unlock := s.lockInstallation(l.InstallationID)
	defer unlock()

	f, err := os.Open(sourcePath)
	if err != nil {
		return 0, 0, "", 0, fmt.Errorf("app: install file: %w", err)
	}
	defer func() { _ = f.Close() }()
	h, n, err := s.app.CAS.Ingest(ctx, f)
	if err != nil {
		return 0, 0, "", 0, fmt.Errorf("app: install file: ingest: %w", err)
	}
	if groupName == "" {
		groupName = filepath.Base(sourcePath)
	}
	g, err := s.Loadouts.AddModGroup(ctx, loadoutID, groupName)
	if err != nil {
		return 0, 0, "", 0, err
	}
	it, err := s.Loadouts.CreateItemWithFiles(ctx, g.ID, filepath.Base(targetPath), []loadout.NewFile{
		{TargetPath: targetPath, SHA256: h.String(), Size: n},
	})
	if err != nil {
		return 0, 0, "", 0, err
	}
	return g.ID, it.ID, h.String(), n, nil
}

// AddLibraryFile ingests one file (archive or loose) into the library. The
// caller runs it as a job in the TUI; the CLI calls it directly.
func (s *Services) AddLibraryFile(ctx context.Context, sourcePath string, opts library.AddOptions) (library.Item, error) {
	return s.Library.AddFromPath(ctx, sourcePath, opts)
}

// LibraryWarnings returns the delete-safety analysis for ids.
func (s *Services) LibraryWarnings(ctx context.Context, ids []int64) ([]library.Warning, error) {
	return s.Library.Warnings(ctx, ids)
}

// InstallLibraryItem runs the game's installer chain for one library item.
// The install only mutates the loadout model; the user still applies it
// (the TUI's pending-change footer / `loadout sync`).
func (s *Services) InstallLibraryItem(ctx context.Context, loadoutID, itemID int64) (installer.ChainResult, error) {
	return s.installLibraryItem(ctx, loadoutID, itemID, nil, false)
}

// ReinstallLibraryItem removes the item's linked groups in one loadout and
// installs it again. It is the repair path for an installer-routing fix (e.g.
// moving a BepInEx pack from BepInEx/plugins to the game root) without losing
// the library item.
func (s *Services) ReinstallLibraryItem(ctx context.Context, loadoutID, itemID int64) (installer.ChainResult, error) {
	usages, err := s.Library.Usages(ctx, []int64{itemID})
	if err != nil {
		return installer.ChainResult{}, err
	}
	for _, u := range usages {
		if u.LoadoutID != loadoutID {
			continue
		}
		if err := s.Loadouts.RemoveGroup(ctx, u.GroupID); err != nil {
			return installer.ChainResult{}, fmt.Errorf("app: remove old install group %d: %w", u.GroupID, err)
		}
	}
	return s.InstallLibraryItem(ctx, loadoutID, itemID)
}

// InstallLibraryItemWithFomod installs a FOMOD using the wizard's selection.
// It is the explicit opt-in path: a nil selection means the model defaults.
func (s *Services) InstallLibraryItemWithFomod(ctx context.Context, loadoutID, itemID int64, sel *fomodengine.Selection) (installer.ChainResult, error) {
	res, err := s.installLibraryItem(ctx, loadoutID, itemID, sel, true)
	if err != nil || !res.Supported || sel == nil {
		return res, err
	}
	s.saveFomodPreset(ctx, itemID, loadoutID, *sel)
	return res, nil
}

// FomodConfig reads and parses the library item's ModuleConfig.xml without
// writing anything, plus the saved preset for this loadout scope (falling back
// to the library default). The TUI uses both to open a prefilled wizard.
func (s *Services) FomodConfig(ctx context.Context, itemID, loadoutID int64) (*fomodengine.Config, *fomodengine.Preset, error) {
	root, err := s.Library.Tree(ctx, itemID)
	if err != nil {
		return nil, nil, err
	}
	cfg, err := installer.ReadFomodConfig(ctx, root, s.fomodReadFile)
	if errors.Is(err, installer.ErrNoFomod) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	preset, _ := s.fomodPreset(ctx, itemID, loadoutID)
	return cfg, preset, nil
}

// fomodPreset loads the saved choice set for a scope, falling back to the
// library default. Empty presets are treated as absent (defaults).
func (s *Services) fomodPreset(ctx context.Context, itemID, loadoutID int64) (*fomodengine.Preset, bool) {
	row, ok, err := s.FomodChoices.Get(ctx, itemID, loadoutID)
	if err != nil {
		s.app.Logger.Warn("fomod: read preset", "item", itemID, "loadout", loadoutID, "err", err)
		return nil, false
	}
	if !ok && loadoutID != 0 {
		row, ok, err = s.FomodChoices.Get(ctx, itemID, 0)
		if err != nil {
			s.app.Logger.Warn("fomod: read default preset", "item", itemID, "err", err)
			return nil, false
		}
	}
	if !ok {
		return nil, false
	}
	var preset fomodengine.Preset
	if err := json.Unmarshal([]byte(row.ChoicesJSON), &preset); err != nil {
		s.app.Logger.Warn("fomod: decode preset", "item", itemID, "err", err)
		return nil, false
	}
	if preset.Empty() {
		return nil, false
	}
	return &preset, true
}

// saveFomodPreset records a successful wizard selection (implicit preset).
// Failures are logged, never fatal: the install already happened.
func (s *Services) saveFomodPreset(ctx context.Context, itemID, loadoutID int64, sel fomodengine.Selection) {
	root, err := s.Library.Tree(ctx, itemID)
	if err != nil {
		s.app.Logger.Warn("fomod: preset tree", "item", itemID, "err", err)
		return
	}
	cfg, err := installer.ReadFomodConfig(ctx, root, s.fomodReadFile)
	if err != nil || cfg == nil {
		s.app.Logger.Warn("fomod: preset config", "item", itemID, "err", err)
		return
	}
	data, err := json.Marshal(cfg.PresetFromSelection(sel))
	if err != nil {
		s.app.Logger.Warn("fomod: encode preset", "item", itemID, "err", err)
		return
	}
	if err := s.FomodChoices.Save(ctx, itemID, loadoutID, string(data), "wizard"); err != nil {
		s.app.Logger.Warn("fomod: save preset", "item", itemID, "loadout", loadoutID, "err", err)
	}
}

func (s *Services) fomodReadFile(ctx context.Context, f library.File) ([]byte, error) {
	var buf bytes.Buffer
	if err := s.Library.CopyBlobTo(ctx, cas.Hash(f.SHA256), &buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func (s *Services) installLibraryItem(ctx context.Context, loadoutID, itemID int64, fomodSel *fomodengine.Selection, useFomod bool) (installer.ChainResult, error) {
	l, ok, err := s.Loadouts.Get(ctx, loadoutID)
	if err != nil {
		return installer.ChainResult{}, err
	}
	if !ok {
		return installer.ChainResult{}, fmt.Errorf("%w: %d", loadout.ErrNotFound, loadoutID)
	}
	_, g, err := s.installationGame(ctx, l.InstallationID)
	if err != nil {
		return installer.ChainResult{}, err
	}
	item, err := s.Library.Get(ctx, itemID)
	if err != nil {
		return installer.ChainResult{}, err
	}
	root, err := s.Library.Tree(ctx, itemID)
	if err != nil {
		return installer.ChainResult{}, err
	}
	// No explicit wizard selection (reinstall/update/CLI): replay the saved
	// preset instead of silently using FOMOD defaults (4.4). A FOMOD without a
	// recorded preset stays refused on reinstall — better than guessing.
	hasPreset := false
	if fomodSel == nil {
		if preset, ok := s.fomodPreset(ctx, itemID, loadoutID); ok {
			if cfg, err := installer.ReadFomodConfig(ctx, root, s.fomodReadFile); err == nil && cfg != nil {
				applied, report := cfg.ApplyPreset(*preset)
				fomodSel = &applied
				hasPreset = true
				s.app.Logger.Info("fomod: preset applied", "item", itemID, "loadout", loadoutID, "summary", report.Summary())
			}
		}
	}
	s.syncGate.RLock()
	defer s.syncGate.RUnlock()
	unlock := s.lockInstallation(l.InstallationID)
	defer unlock()

	opts := installer.ChainOptions{ReadFile: s.fomodReadFile}
	if g.Module == game.ModuleBepInEx {
		opts.BepInEx = &installer.BepInExLoader{}
	}
	if useFomod || hasPreset {
		prefix := ""
		switch {
		case len(g.InstallTargets) > 0:
			prefix = g.InstallTargets[0].Destination
		case g.ModuleRoots != nil:
			// Module-folder games: a FOMOD selection lands under Modules/.
			prefix = g.ModuleRoots.Destination
		}
		opts.Fomod = &installer.Fomod{
			Prefix:    prefix,
			Selection: fomodSel,
			ReadFile:  s.fomodReadFile,
		}
	}
	res, err := installer.Install(ctx, s.Loadouts, loadoutID, item, root, installer.ChainForGame(g, opts))
	if err != nil {
		// Failures are never invisible (PR #39 rule): the reason already
		// reaches the UI event feed / CLI stderr, and it persists to the log.
		s.app.Logger.Error("app: install failed", "item", itemID, "name", item.Name,
			"loadout", loadoutID, "err", err)
	}
	return res, err
}

// StartNXMModDownload implements the 3.6 NXM mod flow: login + dedupe +
// managed-game checks, resolve the free/premium link, then run one resumable
// download job whose completion ingests the file into the library with its
// Nexus source metadata. It returns as soon as the job is queued.
func (s *Services) StartNXMModDownload(ctx context.Context, u nexusprotocol.URL) (string, error) {
	if u.Kind != nexusprotocol.KindMod {
		return "", fmt.Errorf("nexus: not a mod link")
	}
	st, err := s.NexusAuth.Status(ctx)
	if err != nil {
		return "", err
	}
	if !st.LoggedIn && !st.APIKeySet {
		return "", nexusauth.ErrNotLoggedIn
	}
	modID, fileID := int64(u.ModID), int64(u.FileID)
	if existing, ok, err := s.Library.FindNexus(ctx, u.Game, modID, fileID); err != nil {
		return "", err
	} else if ok {
		return "· Already in library: " + existing.Name, nil
	}

	// Managed-game requirement (HandleModUrl.GetManagedGameFor): a mod link
	// is only actionable when its Nexus domain resolves to a managed
	// installation with at least one loadout.
	installs, err := s.Games.List(ctx)
	if err != nil {
		return "", err
	}
	found := false
	for _, rec := range installs {
		g := game.ByGameID(rec.GameID)
		if g == nil || !strings.EqualFold(g.NexusDomain, u.Game) {
			continue
		}
		los, err := s.Loadouts.ListVisible(ctx, rec.ID)
		if err == nil && len(los) > 0 {
			found = true
			break
		}
	}
	if !found {
		g := game.ByNexusDomain(u.Game)
		name := u.Game
		if g != nil {
			name = g.DisplayName
		}
		return "", fmt.Errorf("%s is not managed — add it in Games first", name)
	}

	links, _, err := s.NexusAPI.ResolveDownloadLinks(ctx, u.Game, u.ModID, u.FileID, u.Key, u.ExpiresAt)
	if err != nil {
		if errors.Is(err, nexusclient.ErrPremiumRequired) {
			return "", fmt.Errorf("this account has no direct download entitlement — use “Mod Manager Download” on the Nexus file page (free NXM lane)")
		}
		return "", err
	}
	rawURL, err := nexusclient.FirstDownloadURL(links)
	if err != nil {
		return "", err
	}

	// Metadata is a cache nicety; a failed lookup must not block the transfer.
	mod, _ := s.NexusCache.GetOrAddMod(ctx, s.NexusAPI, u.Game, u.ModID, 24*time.Hour)
	file, _ := s.NexusCache.GetOrAddFile(ctx, s.NexusAPI, u.Game, u.ModID, u.FileID, 24*time.Hour)
	name := mod.Name
	if name == "" {
		name = fmt.Sprintf("%s mod %d", u.Game, u.ModID)
	}
	version := file.Version
	if version == "" {
		version = file.ModVersion
	}
	if version == "" {
		version = mod.Version
	}
	pageURL := fmt.Sprintf("https://www.nexusmods.com/%s/mods/%d", u.Game, u.ModID)
	expected := file.SizeInBytes
	if expected == 0 && file.SizeKB > 0 {
		expected = file.SizeKB * 1024
	}
	dest := filepath.Join(s.app.Config.Paths.StateDir, "downloads", u.Game,
		fmt.Sprintf("%d-%d.part", u.ModID, u.FileID))
	if err := os.MkdirAll(filepath.Dir(dest), 0o700); err != nil {
		return "", fmt.Errorf("nexus: download dir: %w", err)
	}

	h := s.Downloads.Start(download.Request{
		URL: rawURL, Destination: dest, Name: name, Game: u.Game,
		PageURL: pageURL, ExpectedSize: expected, CleanupOnFailure: true,
		After: func(ctx context.Context, path string) error {
			defer func() { _ = os.Remove(path) }()
			// A second link may have completed while this one downloaded.
			if existing, ok, err := s.Library.FindNexus(ctx, u.Game, modID, fileID); err != nil {
				return err
			} else if ok {
				_ = existing
				return nil
			}
			_, err := s.Library.AddFromPath(ctx, path, library.AddOptions{
				Name: name, Version: version, Source: library.SourceNexus,
				SourceGame: u.Game, SourceModID: modID, SourceFileID: fileID,
				SourcePageURL: pageURL, SourceUpdatedAt: mod.UpdatedTimestamp,
				OriginalPath: pageURL,
			})
			return err
		},
	})
	return fmt.Sprintf("⇣ Downloading %s (job %s)", name, h.ID()), nil
}

// RefreshLibraryUpdates compares Nexus library items against updated.json
// once per game domain and refreshes the update badges (the PerFeedCacheUpdater
// semantic, kept deliberately simple: a month feed covers the common cases).
//
// Checks are serialized and throttled to one per 30 s (3.7); a second call
// returns *UpdateCheckCooldownError. A failed check does not start the
// cooldown, so the user can retry at once.
func (s *Services) RefreshLibraryUpdates(ctx context.Context) (int, error) {
	s.updateCheckMu.Lock()
	defer s.updateCheckMu.Unlock()
	if !s.lastUpdateCheck.IsZero() {
		if remaining := updateCheckCooldown - time.Since(s.lastUpdateCheck); remaining > 0 {
			return 0, &UpdateCheckCooldownError{Remaining: remaining}
		}
	}
	n, err := s.refreshLibraryUpdates(ctx)
	if err != nil {
		return n, err
	}
	s.lastUpdateCheck = time.Now()
	return n, nil
}

// refreshLibraryUpdates does the network work for RefreshLibraryUpdates.
func (s *Services) refreshLibraryUpdates(ctx context.Context) (int, error) {
	st, err := s.NexusAuth.Status(ctx)
	if err != nil {
		return 0, err
	}
	if !st.LoggedIn && !st.APIKeySet {
		return 0, nexusauth.ErrNotLoggedIn
	}
	items, err := s.Library.List(ctx)
	if err != nil {
		return 0, err
	}
	byDomain := map[string][]library.Item{}
	for _, it := range items {
		if it.Source == library.SourceNexus && it.SourceGame != "" {
			byDomain[it.SourceGame] = append(byDomain[it.SourceGame], it)
		}
	}
	available := 0
	for domain, list := range byDomain {
		resp, err := s.NexusAPI.ModUpdates(ctx, domain, nexusclient.PastMonth)
		if err != nil {
			return available, fmt.Errorf("nexus: update feed %s: %w", domain, err)
		}
		latest := make(map[int64]int64, len(resp.Data))
		for _, u := range resp.Data {
			latest[int64(u.ModID)] = u.LatestModActivity
		}
		for _, it := range list {
			ts := latest[it.SourceModID]
			if err := s.Library.SetUpdateAvailable(ctx, it.ID, ts); err != nil {
				return available, err
			}
			if ts > 0 && it.SourceUpdatedAt > 0 && it.SourceUpdatedAt < ts && !it.UpdateHidden {
				available++
			}
		}
	}
	return available, nil
}

// ctxReporter adapts a job-carrying context to the download reporter surface.
type ctxReporter struct{ ctx context.Context }

func (r ctxReporter) Report(p float64, msg string)           { jobs.Report(r.ctx, p, msg) }
func (r ctxReporter) ReportBytes(done, total int64)          { jobs.ReportBytes(r.ctx, done, total) }
func (r ctxReporter) WaitIfPaused(ctx context.Context) error { return jobs.WaitIfPaused(ctx) }

// UpdateLibraryItem downloads the newest file for a Nexus library item and
// replaces the item in every linked loadout. keepOld retains the previous
// library item (and its blobs) after the swap.
//
// Free accounts cannot mint an API download link without a browser handoff;
// those updates return guidance instead of silently failing. Premium/API-key
// sessions use the same downloader and installer chain as fresh installs.
func (s *Services) UpdateLibraryItem(ctx context.Context, itemID int64, keepOld bool) (string, error) {
	old, err := s.Library.Get(ctx, itemID)
	if err != nil {
		return "", err
	}
	if old.Source != library.SourceNexus || old.SourceGame == "" || old.SourceModID == 0 {
		return "", fmt.Errorf("library: item %d has no Nexus update metadata", itemID)
	}
	resp, err := s.NexusAPI.ModFiles(ctx, old.SourceGame, uint64(old.SourceModID))
	if err != nil {
		return "", err
	}
	var newest *nexusclient.ModFile
	for i := range resp.Data {
		f := &resp.Data[i]
		if newest == nil || f.UploadedTimestamp > newest.UploadedTimestamp {
			newest = f
		}
	}
	if newest == nil {
		return "", fmt.Errorf("nexus: no files for %s mod %d", old.SourceGame, old.SourceModID)
	}
	if int64(newest.FileID) == old.SourceFileID {
		return "· Already up to date", nil
	}

	newItemID := int64(0)
	if existing, ok, err := s.Library.FindNexus(ctx, old.SourceGame, old.SourceModID, int64(newest.FileID)); err != nil {
		return "", err
	} else if ok {
		newItemID = existing.ID
	}
	mod, _ := s.NexusCache.GetOrAddMod(ctx, s.NexusAPI, old.SourceGame, uint64(old.SourceModID), 24*time.Hour)
	name := mod.Name
	if name == "" {
		name = old.Name
	}
	version := newest.Version
	if version == "" {
		version = newest.ModVersion
	}
	if version == "" {
		version = mod.Version
	}
	pageURL := fmt.Sprintf("https://www.nexusmods.com/%s/mods/%d", old.SourceGame, old.SourceModID)

	if newItemID == 0 {
		links, _, err := s.NexusAPI.ResolveDownloadLinks(ctx, old.SourceGame, uint64(old.SourceModID), newest.FileID, "", time.Time{})
		if err != nil {
			if errors.Is(err, nexusclient.ErrPremiumRequired) {
				return "", fmt.Errorf("free accounts need a browser NXM handoff to update %s — open its Nexus file page and use “Mod Manager Download”", name)
			}
			return "", err
		}
		rawURL, err := nexusclient.FirstDownloadURL(links)
		if err != nil {
			return "", err
		}
		dest := filepath.Join(s.app.Config.Paths.StateDir, "downloads", old.SourceGame,
			fmt.Sprintf("%d-%d.part", old.SourceModID, newest.FileID))
		if err := os.MkdirAll(filepath.Dir(dest), 0o700); err != nil {
			return "", fmt.Errorf("nexus: update dir: %w", err)
		}
		expected := newest.SizeInBytes
		if expected == 0 && newest.SizeKB > 0 {
			expected = newest.SizeKB * 1024
		}
		if _, err := s.Downloads.DL.Download(ctx, download.Request{
			URL: rawURL, Destination: dest, Name: name, Game: old.SourceGame,
			PageURL: pageURL, ExpectedSize: expected,
		}, ctxReporter{ctx: ctx}); err != nil {
			_ = os.Remove(dest)
			return "", err
		}
		item, err := s.Library.AddFromPath(ctx, dest, library.AddOptions{
			Name: name, Version: version, Source: library.SourceNexus,
			SourceGame: old.SourceGame, SourceModID: old.SourceModID, SourceFileID: int64(newest.FileID),
			SourcePageURL: pageURL, SourceUpdatedAt: mod.UpdatedTimestamp, OriginalPath: pageURL,
		})
		_ = os.Remove(dest)
		if err != nil {
			return "", err
		}
		newItemID = item.ID
	}

	// Carry the recorded FOMOD choices to the replacement item so the install
	// below replays the same variant (4.4).
	if newItemID != itemID {
		if err := s.FomodChoices.Copy(ctx, itemID, newItemID); err != nil {
			s.app.Logger.Warn("library: copy fomod choices", "from", itemID, "to", newItemID, "err", err)
		}
	}

	// Install the replacement first (data-safe: a failed install leaves the
	// old groups in place), then remove the old linked groups per loadout.
	usages, err := s.Library.Usages(ctx, []int64{itemID})
	if err != nil {
		return "", err
	}
	groupsByLoadout := map[int64][]int64{}
	for _, u := range usages {
		groupsByLoadout[u.LoadoutID] = append(groupsByLoadout[u.LoadoutID], u.GroupID)
	}
	loadouts := make([]int64, 0, len(groupsByLoadout))
	for id := range groupsByLoadout {
		loadouts = append(loadouts, id)
	}
	sort.Slice(loadouts, func(i, j int) bool { return loadouts[i] < loadouts[j] })
	for _, loadoutID := range loadouts {
		if _, err := s.InstallLibraryItem(ctx, loadoutID, newItemID); err != nil {
			return "", fmt.Errorf("library: replace install (loadout %d): %w", loadoutID, err)
		}
		for _, groupID := range groupsByLoadout[loadoutID] {
			if err := s.Loadouts.RemoveGroup(ctx, groupID); err != nil {
				return "", fmt.Errorf("library: remove old group %d: %w", groupID, err)
			}
		}
	}
	if !keepOld {
		if _, err := s.DeleteLibraryItems(ctx, []int64{itemID}); err != nil {
			return "", err
		}
	}
	return fmt.Sprintf("✓ Updated %s → %s in %d loadout(s)", old.Name, version, len(loadouts)), nil
}

// UpdateFailure is one item that a bulk update could not replace.
type UpdateFailure struct {
	ItemID int64  `json:"item_id"`
	Name   string `json:"name"`
	Error  string `json:"error"`
}

// UpdateBatchReport summarizes a bulk update (3.7).
type UpdateBatchReport struct {
	Requested int             `json:"requested"`
	Updated   int             `json:"updated"`
	Skipped   int             `json:"skipped"` // already up to date
	Failures  []UpdateFailure `json:"failures,omitempty"`
}

// Err is the aggregate error for a batch with failures; nil when every item
// updated or was already current.
func (r UpdateBatchReport) Err() error {
	if len(r.Failures) == 0 {
		return nil
	}
	names := make([]string, 0, len(r.Failures))
	for _, f := range r.Failures {
		names = append(names, f.Name)
	}
	return fmt.Errorf("app: %d update(s) failed: %s", len(r.Failures), strings.Join(names, ", "))
}

// Summary is the one-line, user-visible result of a bulk update.
func (r UpdateBatchReport) Summary() string {
	switch {
	case r.Requested == 0:
		return "· no items with available updates"
	case len(r.Failures) > 0:
		return fmt.Sprintf("! Updated %d of %d — %d failed", r.Updated, r.Requested, len(r.Failures))
	case r.Updated == 0:
		return "· All selected items are already up to date"
	default:
		return fmt.Sprintf("✓ Updated %d item(s)", r.Updated)
	}
}

// UpdateLibraryItems updates each item in turn, collecting failures instead of
// aborting the run (the C# Update Selected/All flow's retry-failed prompt,
// Analysis 03 §b11). Downloads run sequentially: every update is also a
// loadout replacement, and the install half is serialized by the per-
// installation lock anyway.
func (s *Services) UpdateLibraryItems(ctx context.Context, ids []int64, keepOld bool) (UpdateBatchReport, error) {
	rep := UpdateBatchReport{Requested: len(ids)}
	for _, id := range ids {
		if err := ctx.Err(); err != nil {
			return rep, err
		}
		it, err := s.Library.Get(ctx, id)
		name := it.Name
		if err != nil {
			name = fmt.Sprintf("item %d", id)
			rep.Failures = append(rep.Failures, UpdateFailure{ItemID: id, Name: name, Error: err.Error()})
			continue
		}
		text, err := s.UpdateLibraryItem(ctx, id, keepOld)
		if err != nil {
			rep.Failures = append(rep.Failures, UpdateFailure{ItemID: id, Name: name, Error: err.Error()})
			continue
		}
		if strings.HasPrefix(text, "·") {
			rep.Skipped++
			continue
		}
		rep.Updated++
	}
	return rep, nil
}

// UpdateVisibleLibraryItems runs the update-all flow: every Nexus item whose
// badge is visible (newer site file, not hidden). Items the user hid are left
// alone until shown again.
func (s *Services) UpdateVisibleLibraryItems(ctx context.Context, keepOld bool) (UpdateBatchReport, error) {
	items, err := s.Library.List(ctx)
	if err != nil {
		return UpdateBatchReport{}, err
	}
	ids := make([]int64, 0, len(items))
	for _, it := range items {
		if it.Source == library.SourceNexus && it.UpdateVisible() {
			ids = append(ids, it.ID)
		}
	}
	return s.UpdateLibraryItems(ctx, ids, keepOld)
}

// SetLibraryUpdateHidden hides or shows one item's update badge (the C#
// per-mod hide/show updates action, Analysis 03 §b11).
func (s *Services) SetLibraryUpdateHidden(ctx context.Context, itemID int64, hidden bool) (string, error) {
	it, err := s.Library.Get(ctx, itemID)
	if err != nil {
		return "", err
	}
	if err := s.Library.SetUpdateHidden(ctx, itemID, hidden); err != nil {
		return "", err
	}
	if hidden {
		return fmt.Sprintf("· Hid updates for %s", it.Name), nil
	}
	return fmt.Sprintf("✓ Showing updates for %s", it.Name), nil
}

// LibraryDeleteReport summarizes DeleteLibraryItems.
type LibraryDeleteReport struct {
	Items    int
	Groups   int
	Loadouts []string
}

// DeleteLibraryItems removes the linked loadout groups first (the C#
// LibraryService.RemoveLibraryItems → LoadoutManager.RemoveItems order),
// then the library rows, then runs an immediate CAS collection. Library rows
// are not journaled, but the group removals are — so the loadout model stays
// revertable.
func (s *Services) DeleteLibraryItems(ctx context.Context, ids []int64) (LibraryDeleteReport, error) {
	var rep LibraryDeleteReport
	warns, err := s.Library.Warnings(ctx, ids)
	if err != nil {
		return rep, err
	}
	instSet := map[int64]bool{}
	loadoutSet := map[string]bool{}
	for _, w := range warns {
		for _, u := range w.Usages {
			instSet[u.InstallationID] = true
			loadoutSet[fmt.Sprintf("%s (%s)", u.LoadoutName, u.GameName)] = true
		}
	}
	insts := make([]int64, 0, len(instSet))
	for id := range instSet {
		insts = append(insts, id)
	}
	sort.Slice(insts, func(i, j int) bool { return insts[i] < insts[j] })
	var unlocks []func()
	defer func() {
		for i := len(unlocks) - 1; i >= 0; i-- {
			unlocks[i]()
		}
	}()
	for _, id := range insts {
		unlocks = append(unlocks, s.lockInstallation(id))
	}

	for _, w := range warns {
		for _, u := range w.Usages {
			if err := s.Loadouts.RemoveGroup(ctx, u.GroupID); err != nil {
				return rep, fmt.Errorf("app: remove linked loadout group %d: %w", u.GroupID, err)
			}
			rep.Groups++
		}
	}
	// Re-read usages are gone; remove the library rows and pins.
	if err := s.Library.Remove(ctx, ids); err != nil {
		return rep, err
	}
	rep.Items = len(ids)
	for name := range loadoutSet {
		rep.Loadouts = append(rep.Loadouts, name)
	}
	sort.Strings(rep.Loadouts)

	if err := s.runGCNow(ctx); err != nil {
		return rep, fmt.Errorf("app: library gc after delete: %w", err)
	}
	return rep, nil
}

// requestFor builds the executor Request for a loadout: the desired set
// comes from the domain (Request.Desired is the executor's primary input;
// Deps.Loadouts/DesiredProvider serves the OTHER loadouts that swap and
// crash-recovery resolve internally). VersionKnown = a baseline exists
// (the wave-1 hashdb substitute — the vanished-files guard input).
func (s *Services) requestFor(ctx context.Context, loadoutID int64) (executor.Request, error) {
	desired, err := s.DesiredProvider()(ctx, loadoutID)
	if err != nil {
		return executor.Request{}, err
	}
	l, ok, err := s.Loadouts.Get(ctx, loadoutID)
	if err != nil {
		return executor.Request{}, err
	}
	if !ok {
		return executor.Request{}, fmt.Errorf("%w: %d", loadout.ErrNotFound, loadoutID)
	}
	versionKnown, err := s.SyncState.HasBaseline(ctx, l.InstallationID)
	if err != nil {
		return executor.Request{}, err
	}
	return executor.Request{LoadoutID: loadoutID, Desired: desired, VersionKnown: versionKnown}, nil
}

// SyncLoadout applies a loadout (the `loadout sync` verb + the Manager's
// Sync hook). The first sync of a pristine installation adopts the
// game-folder baseline first (ensureBaseline).
func (s *Services) SyncLoadout(ctx context.Context, loadoutID int64) (*executor.Report, error) {
	l, ok, err := s.Loadouts.Get(ctx, loadoutID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("%w: %d", loadout.ErrNotFound, loadoutID)
	}
	s.syncGate.RLock()
	defer s.syncGate.RUnlock()
	unlock := s.lockInstallation(l.InstallationID)
	defer unlock()
	return s.syncLoadout(ctx, l)
}

// syncLoadout is SyncLoadout with the installation lock already held.
func (s *Services) syncLoadout(ctx context.Context, l loadout.Loadout) (*executor.Report, error) {
	adopted, adoptionStats, err := s.ensureBaseline(ctx, l.InstallationID)
	if err != nil {
		return nil, err
	}
	req, err := s.requestFor(ctx, l.ID)
	if err != nil {
		return nil, err
	}
	ex, err := s.ExecutorFor(ctx, l.InstallationID)
	if err != nil {
		return nil, err
	}
	rep, err := ex.Synchronize(ctx, req)
	if err != nil {
		return nil, err
	}
	mergeAdoption(rep, adopted, adoptionStats)
	// Post-sync intrinsic files (4.4, D47): plugins.txt / DLCList.txt live in
	// AppData — outside the engine's single game root — so the app layer
	// writes them after a successful sync. Non-fatal by design: problems land
	// in rep.Warnings (screen + JSON) and the log.
	s.writeGameIntrinsics(ctx, l, req.Desired, rep)
	return rep, nil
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
	s.syncGate.RLock()
	defer s.syncGate.RUnlock()
	unlock := s.lockInstallation(l.InstallationID)
	defer unlock()
	adopted, adoptionStats, err := s.ensureBaseline(ctx, l.InstallationID)
	if err != nil {
		return nil, err
	}
	req, err := s.requestFor(ctx, l.ID)
	if err != nil {
		return nil, err
	}
	ex, err := s.ExecutorFor(ctx, l.InstallationID)
	if err != nil {
		return nil, err
	}
	rep, err := ex.SwitchTo(ctx, req)
	if err != nil {
		return nil, err
	}
	mergeAdoption(rep, adopted, adoptionStats)
	s.writeGameIntrinsics(ctx, l, req.Desired, rep) // see syncLoadout
	return rep, nil
}

// mergeAdoption folds the baseline-adoption scan into the sync report so the
// FIRST sync of a real game reports the work it actually did. Adoption is the
// real cold index; the executor's own scanDisk then runs on the freshly warmed
// disk_state and reuses every hash (reporting 0 hashed / all reused), so
// without this the report understates both hashing and elapsed time on the
// single most expensive sync a user ever runs. Adoption walks the same tree
// with the same skip rule, so its stats describe the index faithfully.
func mergeAdoption(rep *executor.Report, adopted int, stats indexer.Stats) {
	if rep == nil || adopted == 0 {
		return
	}
	rep.Index = stats
	rep.Elapsed += stats.Elapsed
}

// ResetInstallation returns an installation to vanilla (`loadout reset`).
// The desired state is the game-files baseline (layer 0): deployed mods
// and ingested overrides are removed (backed up first), baseline game
// files stay untouched — and modded-over game files are restored from
// their archived originals. Without a baseline there is no known vanilla
// state: resetting would classify every on-disk file as a mod and delete it
// (P2-6), so it refuses instead.
func (s *Services) ResetInstallation(ctx context.Context, installationID int64) (*executor.Report, error) {
	s.syncGate.RLock()
	defer s.syncGate.RUnlock()
	unlock := s.lockInstallation(installationID)
	defer unlock()

	baseline, err := s.SyncState.LoadBaseline(ctx, installationID)
	if err != nil {
		return nil, err
	}
	if len(baseline) == 0 {
		return nil, fmt.Errorf("%w (installation %d)", ErrNoBaseline, installationID)
	}
	ex, err := s.ExecutorFor(ctx, installationID)
	if err != nil {
		return nil, err
	}
	desired := make([]executor.DesiredFile, 0, len(baseline))
	for _, r := range baseline {
		desired = append(desired, executor.DesiredFile{
			Path: r.Path, Layer: executor.LayerGame, Hash: cas.Hash(r.SHA256), Size: r.Size,
		})
	}
	return ex.ResetToVanilla(ctx, executor.Request{Desired: desired, VersionKnown: true})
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
	unlock := s.lockInstallation(l.InstallationID)
	defer unlock()
	req, err := s.requestFor(ctx, l.ID)
	if err != nil {
		return nil, err
	}
	ex, err := s.ExecutorFor(ctx, l.InstallationID)
	if err != nil {
		return nil, err
	}
	return ex.DiffToDisk(ctx, req)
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
	unlock := s.lockInstallation(l.InstallationID)
	defer unlock()
	req, err := s.requestFor(ctx, l.ID)
	if err != nil {
		return false, err
	}
	ex, err := s.ExecutorFor(ctx, l.InstallationID)
	if err != nil {
		return false, err
	}
	return ex.ShouldSynchronize(ctx, req)
}

// Revisions lists the global journal (newest…oldest decided by the caller;
// the journal returns ascending order). The TUI Revisions screen renders the
// result directly.
func (s *Services) Revisions(ctx context.Context) ([]journal.Revision, error) {
	return s.app.Journal.ListRevisions(ctx)
}

// JournalDiff returns the entity-level journal entries in the half-open
// window (fromRev, toRev] — the raw material for a revision diff view.
func (s *Services) JournalDiff(ctx context.Context, fromRev, toRev int64) ([]journal.Entry, error) {
	return s.app.Journal.Diff(ctx, fromRev, toRev)
}

// RevisionScope returns the revisions that journaled ANY entity of the
// loadout's tree (loadout, groups, items, files, deleted_files, sort_orders)
// — the Go analog of the C# TrackedEntitiesForLoadout change-tracking set
// (LoadoutQueries.sql:5-14). Sync revisions appear because the
// LastAppliedDateTime stamp journals the loadout entity (MAIN:546). Known
// gap (Work/05 §3): revisions whose entities were later hard-deleted are
// missed.
func (s *Services) RevisionScope(ctx context.Context, loadoutID int64) (map[int64]bool, error) {
	type pair struct{ entity, id string }
	pairs := []pair{{loadout.EntityLoadout, strconv.FormatInt(loadoutID, 10)}}
	collect := func(entity, query string, args ...any) error {
		rows, err := s.app.DB.SQL().QueryContext(ctx, query, args...)
		if err != nil {
			return err
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			var id int64
			if err := rows.Scan(&id); err != nil {
				return err
			}
			pairs = append(pairs, pair{entity, strconv.FormatInt(id, 10)})
		}
		return rows.Err()
	}
	if err := collect(loadout.EntityGroup, `SELECT id FROM groups WHERE loadout_id = ?`, loadoutID); err != nil {
		return nil, err
	}
	if err := collect(loadout.EntityItem, `SELECT id FROM items WHERE loadout_id = ?`, loadoutID); err != nil {
		return nil, err
	}
	if err := collect(loadout.EntityFile,
		`SELECT f.id FROM files f JOIN items i ON i.id = f.item_id WHERE i.loadout_id = ?`, loadoutID); err != nil {
		return nil, err
	}
	if err := collect(loadout.EntityDeletedFile, `SELECT id FROM deleted_files WHERE loadout_id = ?`, loadoutID); err != nil {
		return nil, err
	}
	if err := collect(loadout.EntitySortOrder, `SELECT id FROM sort_orders WHERE loadout_id = ?`, loadoutID); err != nil {
		return nil, err
	}
	query := `SELECT DISTINCT revision_id FROM journal WHERE (entity, entity_id) IN (VALUES `
	qargs := make([]any, 0, len(pairs)*2)
	for i, p := range pairs {
		if i > 0 {
			query += ", "
		}
		query += "(?, ?)"
		qargs = append(qargs, p.entity, p.id)
	}
	query += ")"
	rows, err := s.app.DB.SQL().QueryContext(ctx, query, qargs...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	keep := map[int64]bool{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		keep[id] = true
	}
	return keep, rows.Err()
}

// RevertJournal inverse-applies the GLOBAL journal back to toRev (all
// loadouts, all installations); it never re-syncs the disk itself.
// The per-loadout surface was a lie: the journal is one linear history.
//
// Applied-state snapshots written by reverted revisions are dropped
// (RollbackAppliedAfter); markers are not rewound (no history), so the
// caller re-syncs each loadout/reset each installation to converge. The CLI
// exposes this as `journal revert <rev> --yes`, making the global scope
// explicit; it takes the sync gate as a writer so no apply is in flight.
func (s *Services) RevertJournal(ctx context.Context, toRev int64) (int64, []int64, error) {
	s.revertMu.Lock()
	defer s.revertMu.Unlock()
	s.syncGate.Lock()
	defer s.syncGate.Unlock()

	newRev, err := s.app.Journal.Revert(ctx, toRev)
	if err != nil {
		return 0, nil, err
	}
	insts, err := s.Games.List(ctx)
	if err != nil {
		return newRev, nil, err
	}
	ids := make([]int64, 0, len(insts))
	for _, inst := range insts {
		if _, err := s.SyncState.RollbackAppliedAfter(ctx, inst.ID, toRev); err != nil {
			return newRev, ids, err
		}
		ids = append(ids, inst.ID)
	}
	return newRev, ids, nil
}
