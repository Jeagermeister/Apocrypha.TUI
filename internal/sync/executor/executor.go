// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

// Package executor is the loadout synchronizer: it merges the three states
// (disk / previously-applied / desired-loadout) per file into a signature,
// classifies it through the rules table, and executes the resulting actions
// with journal-atomic bookkeeping (Plan 02 §3 merge(classify)→execute lines;
// D8 steps 2-3).
//
// Port of ALoadoutSynchronizer.cs (= MAIN) — see
// Work/02-Plan/06-Sync-Executor-Port-Notes.md for the full cite map. Shape:
//
//	Synchronize     = MAIN:1122-1163 (recovery → swap fast path → normal)
//	SwitchTo        = BuildProcessRun MAIN:1538-1556 (marker + prev=disk A→B)
//	ResetToVanilla  = MAIN:1580-1628 (no-loadout mode, :726-752 guards)
//	DiffToDisk      = LoadoutToDiskDiff MAIN:1225-1313 (preview, no execution)
//	ShouldSynchronize = MAIN:1215-1222
//
// Safety invariants carried over (D8 non-negotiables): backup-before-delete
// via the CAS under a 5 GB cap with delete-downgrade, the vanished-game-
// files refusal, executable-in-use detection before any work, and the
// switch_in_progress crash marker set before disk changes and cleared only
// inside the commit transaction.
//
// Task 1.6 (domain/loadout) supplies DesiredProvider and consumes
// sync_overrides rows; this package stays game- and loadout-agnostic —
// game specifics enter only via Deps (IsIgnored, IndexSkip, Intrinsics).
package executor

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/jobs"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/store/cas"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/store/diskstate"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/store/journal"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/store/syncstate"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/sync/indexer"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/sync/rules"
)

// IntrinsicFile is a game-provided special file (plugins.txt and friends) —
// the IIntrinsicFile port (IIntrinsicFile.cs:7-23). Write produces the
// content for disk; Ingest adapts the loadout model to on-disk content
// (AdaptLoadout). Implementations must make Ingest idempotent: the faithful
// steady state re-adapts every sync (see phaseWriteIntrinsic). The C#
// signature carries (loadout, syncTree, tx); the Go interface stays minimal
// until task 1.6 gives implementations something to mutate — extend then.
type IntrinsicFile interface {
	Write(ctx context.Context, w io.Writer) error
	Ingest(ctx context.Context, r io.Reader) error
}

// DesiredProvider resolves any loadout's desired files — needed because the
// swap fast path syncs the OUTGOING loadout and interrupted-switch recovery
// completes the MARKER's target (C# reads both from the loadout DB via
// LoadoutManager; pre-1.6 the caller provides). Implementations must return
// ErrNoSuchLoadout (wrapped) for unknown ids — recovery depends on it
// (MAIN:1097-1111).
type DesiredProvider func(ctx context.Context, loadoutID int64) ([]DesiredFile, error)

// Warning is one non-fatal anomaly surfaced by a sync.
type Warning struct {
	Path   string // affected path when applicable
	Kind   string // WarnKind* constants
	Detail string
}

// Report summarizes one executed sync.
type Report struct {
	BackedUp          int
	Ingested          int
	Adapted           int
	Reified           int
	Deleted           int
	Extracted         int
	IntrinsicsWritten int
	Warnings          []Warning
	Revision          int64 // journal revision of the commit
	Elapsed           time.Duration
	Index             indexer.Stats
}

// Deps wires an Executor to its world. Zero-valued optional fields get
// documented defaults in New.
type Deps struct {
	// InstallationID keys disk_state/applied_state/sync_state rows.
	InstallationID int64
	// Root is the game directory (the Game location — the only location
	// wave-1 indexes).
	Root string
	// CAS is the content store (backup target + extract source).
	CAS *cas.Store
	// Journal records the apply revision; it MUST be composed with
	// syncstate.OverrideCodec() registered (executor mutations journal
	// through it).
	Journal   *journal.Journal
	DiskState *diskstate.Store
	SyncState *syncstate.Store
	// Overrides persists the overrides layer (ingested external changes +
	// reified deletes) — required; production wiring is
	// loadout.NewOverrideStore (D16 absorption).
	Overrides OverrideStore
	// IndexSkip is the index-time filter (GamePathFilter analog — see
	// indexer/skip.go's two-filter note). Nil = index everything.
	IndexSkip indexer.SkipRule
	// IsIgnored is the classification-time IsIgnoredBackupPath analog
	// (PathIsIgnored bit — MAIN:456). Nil = nothing ignored.
	IsIgnored func(rel string) bool
	// Intrinsics maps slash-relative paths (case-folded internally) to
	// providers — the IntrinsicFiles(loadout) hook (MAIN:1575-1578).
	Intrinsics map[string]IntrinsicFile
	// Loadouts resolves other loadouts' desired files (swap + recovery).
	Loadouts DesiredProvider
	// MainExecutable is the slash-relative path of the game's primary
	// binary; "" disables the in-use probe.
	MainExecutable string
	// GameWrittenPaths are slash-relative prefixes the game itself writes
	// during runs (settings, logs). D46 (backlog 7.7): their drift is
	// authoritative external state — switches adopt it ("game wins") and
	// never delete or overwrite these files.
	GameWrittenPaths []string
	// ProbeInUse overrides the executable-in-use detection (default:
	// Linux O_WRONLY→EACCES probe — SynchronizerService.cs:303-326 analog).
	ProbeInUse func(absPath string) (bool, error)
	// GC is invoked coalesced after apply commits (MAIN:563); nil = no-op.
	GC func(ctx context.Context) error
	// GCInterval defaults to DefaultGCInterval (2 min — MAIN:58).
	GCInterval time.Duration
	// CommitHooks run inside the apply revision after the core
	// bookkeeping — the domain wires Loadout.LastAppliedDateTime stamping
	// here (MAIN:546 stamps it in the same tx). Loadout-mode applies only.
	CommitHooks []func(ctx context.Context, jtx *journal.Tx, loadoutID int64) error
	// Concurrency bounds the indexer's hashing workers (default NumCPU).
	Concurrency int
	// MaxBackupSize caps per-sync CAS backups (default 5 GB — MAIN:48).
	// Injectable for cap-logic tests.
	MaxBackupSize int64
}

// Request is one sync invocation's loadout-side input.
type Request struct {
	LoadoutID int64
	// Desired lists ALL candidate files (every layer, losers included —
	// BuildTree resolves winners). Overrides and reified deletes persisted
	// by previous syncs are folded in automatically; do NOT pass them.
	Desired []DesiredFile
	// VersionKnown is true when the hashdb recognized this installation
	// AND its version — the vanished-files guard input (MAIN:1176-1183:
	// unknown versions legitimately resolve zero game files).
	VersionKnown bool
}

// Executor performs synchronizations for one installation.
type Executor struct {
	installationID int64
	root           string
	cas            *cas.Store
	journal        *journal.Journal
	diskState      *diskstate.Store
	syncState      *syncstate.Store
	overrides      OverrideStore
	indexSkip      indexer.SkipRule
	isIgnored      func(string) bool
	intrinsics     map[string]IntrinsicFile
	loadouts       DesiredProvider
	mainExe        string
	gameWritten    []string
	probe          func(string) (bool, error)
	gc             *gcRunner
	concurrency    int
	maxBackupSize  int64
	commitHooks    []func(ctx context.Context, jtx *journal.Tx, loadoutID int64) error
}

// New validates deps and applies defaults.
func New(deps Deps) (*Executor, error) {
	if deps.Root == "" {
		return nil, errors.New("executor: Deps.Root is required")
	}
	if info, err := os.Stat(deps.Root); err != nil || !info.IsDir() {
		return nil, fmt.Errorf("executor: root %s is not a directory: %v", deps.Root, err)
	}
	if deps.CAS == nil || deps.Journal == nil || deps.DiskState == nil || deps.SyncState == nil {
		return nil, errors.New("executor: CAS, Journal, DiskState and SyncState are required")
	}
	if deps.Loadouts == nil {
		return nil, errors.New("executor: Deps.Loadouts (DesiredProvider) is required — swap and crash recovery resolve other loadouts through it")
	}
	intrinsics := make(map[string]IntrinsicFile, len(deps.Intrinsics))
	for p, inst := range deps.Intrinsics {
		intrinsics[strings.ToLower(p)] = inst
	}
	isIgnored := deps.IsIgnored
	if isIgnored == nil {
		isIgnored = func(string) bool { return false }
	}
	probe := deps.ProbeInUse
	if probe == nil {
		probe = probeExecutableInUse
	}
	concurrency := deps.Concurrency
	if concurrency <= 0 {
		concurrency = runtime.NumCPU()
	}
	maxBackup := deps.MaxBackupSize
	if maxBackup <= 0 {
		maxBackup = DefaultMaxBackupSize
	}
	if deps.Overrides == nil {
		return nil, errors.New("executor: Deps.Overrides is required (loadout.NewOverrideStore in production wiring)")
	}
	return &Executor{
		installationID: deps.InstallationID,
		root:           deps.Root,
		cas:            deps.CAS,
		journal:        deps.Journal,
		diskState:      deps.DiskState,
		syncState:      deps.SyncState,
		overrides:      deps.Overrides,
		indexSkip:      deps.IndexSkip,
		isIgnored:      isIgnored,
		intrinsics:     intrinsics,
		loadouts:       deps.Loadouts,
		mainExe:        deps.MainExecutable,
		gameWritten:    deps.GameWrittenPaths,
		probe:          probe,
		gc:             newGCRunner(deps.GCInterval, deps.GC),
		concurrency:    concurrency,
		maxBackupSize:  maxBackup,
		commitHooks:    deps.CommitHooks,
	}, nil
}

// absPath resolves a slash-relative path under the game root.
func (e *Executor) absPath(rel string) string {
	return filepath.Join(e.root, filepath.FromSlash(rel))
}

// diskAbs resolves the ACTUAL on-disk path of a node's disk side — the scan
// casing when known (case-sensitive filesystems: the declared casing may not
// exist on disk), falling back to the display path. Every action that READS
// or REMOVES the disk file must go through this; only extract/write use the
// canonicalizer or declared path.
func (e *Executor) diskAbs(n *Node) string {
	if n.DiskPath != "" {
		return e.absPath(n.DiskPath)
	}
	return e.absPath(n.Path)
}

// intrinsic looks up a provider case-insensitively.
func (e *Executor) intrinsic(path string) IntrinsicFile {
	return e.intrinsics[strings.ToLower(path)]
}

// checkExecutable probes the main binary BEFORE any sync work — the
// ThrowIfMainBinaryInUse gate (SynchronizerService.cs:100,:287-327).
func (e *Executor) checkExecutable(ctx context.Context) error {
	if e.mainExe == "" {
		return nil
	}
	abs := e.absPath(e.mainExe)
	inUse, err := e.probe(abs)
	if err != nil {
		return fmt.Errorf("executor: probe executable %s: %w", e.mainExe, err)
	}
	if inUse {
		return fmt.Errorf("%w: %s", ErrExecutableInUse, e.mainExe)
	}
	return nil
}

// scanDisk re-indexes the game directory incrementally against the
// persisted disk state and replaces it — the ReindexState port
// (MAIN:1441-1465 → GameLocationsService.IndexGame). A partial index
// (unreadable files) HARD FAILS: the synchronizer's deletion decisions
// depend on index honesty (see the indexer package doc).
func (e *Executor) scanDisk(ctx context.Context) ([]ScanFile, indexer.Stats, error) {
	rows, err := e.diskState.Load(ctx, e.installationID)
	if err != nil {
		return nil, indexer.Stats{}, err
	}
	prevMap := make(map[string]indexer.Entry, len(rows))
	for _, r := range rows {
		prevMap[r.Path] = indexer.Entry{
			Path: r.Path, Hash: cas.Hash(r.SHA256), Size: r.Size, ModTime: time.Unix(0, r.MtimeNs),
		}
	}
	res, err := indexer.Index(ctx, e.root, indexer.Options{
		Concurrency: e.concurrency,
		Skip:        e.indexSkip,
		Previous:    prevMap,
	})
	if err != nil {
		return nil, indexer.Stats{}, err
	}
	if len(res.Errors) > 0 {
		return nil, res.Stats, fmt.Errorf(
			"executor: disk index incomplete: %d file(s) unreadable (first: %s: %v) — refusing to sync on a partial index",
			len(res.Errors), res.Errors[0].Path, res.Errors[0].Err)
	}
	diskRows := make([]diskstate.Row, 0, len(res.Entries))
	files := make([]ScanFile, 0, len(res.Entries))
	for _, en := range res.Entries {
		diskRows = append(diskRows, diskstate.Row{
			Path: en.Path, SHA256: string(en.Hash), Size: en.Size, MtimeNs: en.ModTime.UnixNano(),
		})
		files = append(files, ScanFile{Path: en.Path, Hash: en.Hash, Size: en.Size, ModTime: en.ModTime})
	}
	if err := e.diskState.SaveReplace(ctx, e.installationID, diskRows); err != nil {
		return nil, res.Stats, err
	}
	return files, res.Stats, nil
}

// effectiveDesired folds the persisted overrides and reified deletes into
// the caller's candidates at LayerOverrides — the C# equivalent is
// structural: those entities live in the Overrides group and flow through
// WinningFiles like any other layer-2 row (Synchronizer.sql:113-123).
func (e *Executor) effectiveDesired(ctx context.Context, loadoutID int64, base []DesiredFile) ([]DesiredFile, error) {
	out := make([]DesiredFile, len(base))
	copy(out, base)
	ovs, err := e.overrides.List(ctx, loadoutID)
	if err != nil {
		return nil, err
	}
	for _, o := range ovs {
		if o.Kind == OverrideKindDelete {
			out = append(out, DesiredFile{Path: o.Path, Layer: LayerOverrides, Deleted: true, Seq: o.CreatedRev})
			continue
		}
		out = append(out, DesiredFile{
			Path: o.Path, Layer: LayerOverrides, Hash: cas.Hash(o.SHA256), Size: o.Size, Seq: o.CreatedRev,
		})
	}
	return out, nil
}

// Synchronize is the Apply entry point — MAIN:1122-1163: executable probe →
// interrupted-switch recovery (:1126-1128) → swap fast path when another
// loadout is currently applied (:1143-1152) → normal 3-way sync.
func (e *Executor) Synchronize(ctx context.Context, req Request) (*Report, error) {
	start := time.Now()
	jobs.Report(ctx, 0.02, "checking installation")
	if err := e.checkExecutable(ctx); err != nil {
		return nil, err
	}
	if err := e.recoverInterruptedSwitch(ctx, req); err != nil {
		return nil, err
	}
	st, err := e.syncState.Get(ctx, e.installationID)
	if err != nil {
		return nil, err
	}
	if st.LastSyncedLoadoutID != nil && *st.LastSyncedLoadoutID != req.LoadoutID {
		outgoing := *st.LastSyncedLoadoutID
		// Swap fast path: hand the REAL current disk to the outgoing
		// loadout first (ingesting external changes there, where they
		// belong), then run a pure A→B switch — "without the unnecessary
		// vanilla round-trip" (MAIN:1134-1152).
		outDesired, provErr := e.loadouts(ctx, outgoing)
		switch {
		case provErr == nil:
			preRep, err := e.Synchronize(ctx, Request{
				LoadoutID: outgoing, Desired: outDesired, VersionKnown: req.VersionKnown,
			})
			if err != nil {
				return nil, fmt.Errorf("executor: sync outgoing loadout %d before switch: %w", outgoing, err)
			}
			rep, err := e.SwitchTo(ctx, req)
			if rep != nil {
				// 7.7: the outgoing pre-sync's work (its ingest runs in its
				// own revision) must not be invisible — fold it in.
				if preRep != nil {
					mergeOutgoingReport(rep, preRep)
				}
				rep.Elapsed = time.Since(start)
			}
			return rep, err
		case errors.Is(provErr, ErrNoSuchLoadout):
			// outgoing deleted — C# requires a VALID previous loadout for
			// the fast path; fall through to the normal sync
			slog.Warn("executor: last-synced loadout no longer exists; falling back to direct sync",
				"loadout", outgoing)
		default:
			return nil, provErr
		}
	}
	rep, err := e.syncNormal(ctx, req)
	if rep != nil {
		rep.Elapsed = time.Since(start)
	}
	return rep, err
}

// checkpoint reports a job phase and honors a cooperative pause. It must be
// called OUTSIDE a database write transaction (pausing while holding the
// SQLite writer would block every other writer).
func (e *Executor) checkpoint(ctx context.Context, percent float64, message string) error {
	jobs.Report(ctx, percent, message)
	return jobs.WaitIfPaused(ctx)
}

// syncNormal is the regular 3-way path (MAIN:1155-1158): scan → tree →
// guard → classify → run.
func (e *Executor) syncNormal(ctx context.Context, req Request) (*Report, error) {
	if err := e.checkpoint(ctx, 0.10, "indexing game folder"); err != nil {
		return nil, err
	}
	scanFiles, stats, err := e.scanDisk(ctx)
	if err != nil {
		return nil, err
	}
	if err := e.checkpoint(ctx, 0.30, "planning merge"); err != nil {
		return nil, err
	}
	appliedRows, err := e.syncState.LoadApplied(ctx, e.installationID)
	if err != nil {
		return nil, err
	}
	desired, err := e.effectiveDesired(ctx, req.LoadoutID, req.Desired)
	if err != nil {
		return nil, err
	}
	tree := BuildTree(scanFiles, rowsToScanFiles(appliedRows), desired)
	if err := guardVanishedGameFiles(tree, req.VersionKnown); err != nil {
		return nil, err
	}
	if err := e.ProcessTree(ctx, tree); err != nil {
		return nil, err
	}
	if err := e.checkpoint(ctx, 0.40, "applying loadout"); err != nil {
		return nil, err
	}
	label := fmt.Sprintf("sync: apply loadout %d (installation %d)", req.LoadoutID, e.installationID)
	rep, err := e.runActions(ctx, label, req, tree, scanFiles, modeLoadout)
	if rep != nil {
		rep.Index = stats
	}
	return rep, err
}

// SwitchTo is the pure A→B loadout switch — the BuildProcessRun port
// (MAIN:1538-1556): crash marker first, then the tree built with the
// CURRENT DISK AS BOTH latest AND previous so nothing classifies as a user
// edit (no ingest) and everything the target does not want is removed.
// On failure the marker stays set — that IS the interrupted state recovery
// exists for (MAIN:1040-1045).
func (e *Executor) SwitchTo(ctx context.Context, req Request) (*Report, error) {
	start := time.Now()
	if err := e.checkExecutable(ctx); err != nil {
		return nil, err
	}
	if err := e.syncState.MarkSwitchInProgress(ctx, e.installationID, req.LoadoutID); err != nil {
		return nil, err
	}
	if err := e.checkpoint(ctx, 0.10, "indexing game folder"); err != nil {
		return nil, err
	}
	scanFiles, stats, err := e.scanDisk(ctx)
	if err != nil {
		return nil, err
	}
	if err := e.checkpoint(ctx, 0.30, "planning switch"); err != nil {
		return nil, err
	}
	desired, err := e.effectiveDesired(ctx, req.LoadoutID, req.Desired)
	if err != nil {
		return nil, err
	}
	tree := BuildTree(scanFiles, scanFiles, desired)
	if err := guardVanishedGameFiles(tree, req.VersionKnown); err != nil {
		return nil, err
	}
	if err := e.ProcessTree(ctx, tree); err != nil {
		return nil, err
	}
	// D46 (backlog 7.7): external state wins — flip the work order for
	// game-written paths before anything runs.
	e.adoptExternalState(tree)
	if err := e.checkpoint(ctx, 0.40, "switching loadout"); err != nil {
		return nil, err
	}
	label := fmt.Sprintf("sync: switch to loadout %d (installation %d)", req.LoadoutID, e.installationID)
	rep, err := e.runActions(ctx, label, req, tree, scanFiles, modeLoadout)
	if rep != nil {
		rep.Index = stats
		rep.Elapsed = time.Since(start)
	}
	return rep, err
}

// adoptExternalState is the D46 (backlog 7.7) "game wins" rule for switches.
// Paths the GAME itself writes (settings, logs — declared per game as
// GameWrittenPaths) are external state that no loadout owns: a switch must
// never delete them or extract a stale model copy over them. The node's work
// order flips to IngestFromDisk ("point the loadout at the disk file's
// hash"), so the switch journals the adoption into the target loadout and
// leaves the bytes untouched. Arbitrary external files keep the C#
// session-isolation semantics (T/:291 SwappingLoadoutsDoesNotLeakFiles), and
// a reified delete stays the user's explicit choice.
func (e *Executor) adoptExternalState(t *Tree) {
	if len(e.gameWritten) == 0 {
		return
	}
	for _, n := range t.Nodes() {
		if n.Source == rules.SourceDeleted || n.Source == rules.SourceGame {
			continue // explicit removal or vanilla state stands
		}
		if !n.Disk.Exists() {
			continue // nothing on disk to protect
		}
		if n.Loadout.Exists() && n.Disk.Hash == n.Loadout.Hash {
			continue // model and disk already agree
		}
		if n.Actions.Has(rules.AdaptLoadout) || n.Actions.Has(rules.WriteIntrinsic) {
			continue // intrinsic machinery owns this path
		}
		if !matchesPrefix(e.gameWritten, n.DiskPath) {
			continue // not game-written state
		}
		n.Actions &^= rules.DoNothing | rules.BackupFile | rules.DeleteFromDisk |
			rules.ExtractToDisk | rules.WarnOfUnableToExtract
		n.Actions |= rules.IngestFromDisk
	}
}

// matchesPrefix reports whether a disk path sits under one of the declared
// prefixes (case-folded, slash-normalized).
func matchesPrefix(prefixes []string, p string) bool {
	p = strings.ToLower(strings.ReplaceAll(p, "\\", "/"))
	for _, pre := range prefixes {
		pre = strings.TrimSuffix(strings.ToLower(strings.ReplaceAll(pre, "\\", "/")), "/")
		if pre != "" && (p == pre || strings.HasPrefix(p, pre+"/")) {
			return true
		}
	}
	return false
}

// mergeOutgoingReport folds the outgoing pre-sync's report into the switch
// report. That sync commits its own revision (rev 12 in the live incident)
// and its work was previously discarded — making real changes invisible.
func mergeOutgoingReport(dst, src *Report) {
	dst.BackedUp += src.BackedUp
	dst.Ingested += src.Ingested
	dst.Adapted += src.Adapted
	dst.Reified += src.Reified
	dst.Deleted += src.Deleted
	dst.Extracted += src.Extracted
	dst.IntrinsicsWritten += src.IntrinsicsWritten
	dst.Warnings = append(dst.Warnings, src.Warnings...)
}

// ResetToVanilla strips every loadout from the installation — the
// ResetToOriginalGameState port (MAIN:1580-1628): desired = game files only
// (req.Desired, no override folding — no loadout is involved), previous
// faked from the current disk so nothing ingests (:1618-1621), no-loadout
// action mode (:726-752), last-synced markers retracted (:767-771), and no
// GC trigger (:780-783).
func (e *Executor) ResetToVanilla(ctx context.Context, req Request) (*Report, error) {
	start := time.Now()
	if err := e.checkExecutable(ctx); err != nil {
		return nil, err
	}
	if err := e.checkpoint(ctx, 0.10, "indexing game folder"); err != nil {
		return nil, err
	}
	scanFiles, stats, err := e.scanDisk(ctx)
	if err != nil {
		return nil, err
	}
	if err := e.checkpoint(ctx, 0.30, "planning reset"); err != nil {
		return nil, err
	}
	tree := BuildTree(scanFiles, scanFiles, req.Desired)
	if err := guardVanishedGameFiles(tree, req.VersionKnown); err != nil {
		return nil, err
	}
	if err := e.ProcessTree(ctx, tree); err != nil {
		return nil, err
	}
	if err := e.checkpoint(ctx, 0.40, "resetting to vanilla"); err != nil {
		return nil, err
	}
	label := fmt.Sprintf("sync: reset installation %d to vanilla", e.installationID)
	rep, err := e.runActions(ctx, label, req, tree, scanFiles, modeNoLoadout)
	if rep != nil {
		rep.Index = stats
		rep.Elapsed = time.Since(start)
	}
	return rep, err
}

// recoverInterruptedSwitch — MAIN:1091-1119: a set marker means the disk is
// an indeterminate mix; complete that switch (through the marker target's
// own A→B run, which never ingests) before doing anything else. A deleted
// target clears the marker and proceeds — leftovers get ingested by the
// normal path, "wrong but the only option left" (:1097-1111).
func (e *Executor) recoverInterruptedSwitch(ctx context.Context, req Request) error {
	st, err := e.syncState.Get(ctx, e.installationID)
	if err != nil {
		return err
	}
	if st.SwitchInProgressLoadoutID == nil {
		return nil
	}
	target := *st.SwitchInProgressLoadoutID
	desired, provErr := e.loadouts(ctx, target)
	if errors.Is(provErr, ErrNoSuchLoadout) {
		slog.Warn("executor: interrupted switch target no longer exists; clearing marker and proceeding",
			"loadout", target)
		return e.syncState.ClearSwitchMarker(ctx, e.installationID)
	}
	if provErr != nil {
		return provErr
	}
	slog.Info("executor: completing interrupted switch before synchronizing", "loadout", target)
	_, err = e.SwitchTo(ctx, Request{LoadoutID: target, Desired: desired, VersionKnown: req.VersionKnown})
	return err
}

// DiffToDisk projects what a sync WOULD change without executing — the
// LoadoutToDiskDiff port (MAIN:1225-1313). Inputs per
// SynchronizerService.cs:51-63: latest = the PERSISTED last scan (no
// re-hash), previous = the applied snapshot when a loadout was synced
// before, else the scan itself (:59-60).
func (e *Executor) DiffToDisk(ctx context.Context, req Request) ([]DiffEntry, error) {
	tree, err := e.diffTree(ctx, req)
	if err != nil {
		return nil, err
	}
	return diffEntriesFromTree(tree), nil
}

// ShouldSynchronize reports whether any file would change — MAIN:1215-1222.
func (e *Executor) ShouldSynchronize(ctx context.Context, req Request) (bool, error) {
	tree, err := e.diffTree(ctx, req)
	if err != nil {
		return false, err
	}
	for _, n := range tree.Nodes() {
		if n.Actions != rules.DoNothing {
			return true, nil
		}
	}
	return false, nil
}

func (e *Executor) diffTree(ctx context.Context, req Request) (*Tree, error) {
	rows, err := e.diskState.Load(ctx, e.installationID)
	if err != nil {
		return nil, err
	}
	latest := rowsToScanFiles(rows)
	st, err := e.syncState.Get(ctx, e.installationID)
	if err != nil {
		return nil, err
	}
	prev := latest // never applied → diff against the scan itself
	if st.LastSyncedLoadoutID != nil {
		appliedRows, err := e.syncState.LoadApplied(ctx, e.installationID)
		if err != nil {
			return nil, err
		}
		prev = rowsToScanFiles(appliedRows)
	}
	desired, err := e.effectiveDesired(ctx, req.LoadoutID, req.Desired)
	if err != nil {
		return nil, err
	}
	tree := BuildTree(latest, prev, desired)
	if err := e.ProcessTree(ctx, tree); err != nil {
		return nil, err
	}
	return tree, nil
}

// rowsToScanFiles adapts persisted rows (lowercase paths) to merge inputs.
func rowsToScanFiles(rows []diskstate.Row) []ScanFile {
	out := make([]ScanFile, 0, len(rows))
	for _, r := range rows {
		out = append(out, ScanFile{
			Path: r.Path, Hash: cas.Hash(r.SHA256), Size: r.Size, ModTime: time.Unix(0, r.MtimeNs),
		})
	}
	return out
}
