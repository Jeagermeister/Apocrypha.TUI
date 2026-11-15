// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package executor

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/jobs"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/store/diskstate"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/store/journal"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/sync/rules"
)

// Warning kinds reported by a sync run.
const (
	WarnKindConflict        = "conflict"          // WarnOfConflict — merge undecidable
	WarnKindUnableToExtract = "unable-to-extract" // loadout wants the file but cannot source it
	WarnKindBackupCap       = "backup-cap"        // file exceeded the backup size cap
	WarnKindCaseRemap       = "case-remap"        // extraction path remapped to on-disk dir casing
	WarnKindCaseCollision   = "case-collision"    // both spellings of a directory exist (one inert)
	WarnKindTree            = "tree"              // BuildTree anomaly (duplicate/case-masked input)
	WarnKindIntrinsic       = "intrinsic"         // post-sync intrinsic file (plugins.txt/DLCList) problem
)

// DefaultMaxBackupSize is the 5 GB per-sync backup cap (spec: MAIN:39-48
// MaximumBackupSize = Size.GB * 5).
const DefaultMaxBackupSize int64 = 5 << 30

// RefKindGameBackup pins game-file backups against GC — the GameBackedUpFile
// datom analog (MAIN:1426-1435).
const RefKindGameBackup = "game_backup"

// executableExts get chmod +x after extraction on Unix (spec: MAIN:919-930 —
// the exact C# list; "" covers extensionless Unix executables).
var executableExts = []string{"", ".sh", ".bin", ".run", ".py", ".pl", ".php", ".rb", ".out", ".elf"}

// runMode distinguishes the loadout apply path from the no-loadout reset
// path (RunActions(tree, installation) — MAIN:705-784, which forbids
// loadout-mutating actions :726-752).
type runMode int

const (
	modeLoadout runMode = iota
	modeNoLoadout
)

// runContext carries one RunActions invocation's state across phases.
type runContext struct {
	e      *Executor
	ctx    context.Context
	req    Request
	tree   *Tree
	jtx    *journal.Tx
	report *Report
	// applied is the post-apply snapshot being accumulated (lowercase path
	// → row): seeded from the scan, decremented by deletes, upserted by
	// extracts — committed atomically via CommitSync (the C# in-tx
	// DiskStateEntry datom updates, MAIN:967-977 + :888-916).
	applied map[string]diskstate.Row
	// deletedDirs feeds the post-commit empty-directory cleanup
	// (foldersWithDeletedFiles, MAIN:967-973).
	deletedDirs map[string]bool
	mode        runMode
}

// runActions executes the processed tree inside ONE journal revision and
// commits the bookkeeping atomically — the RunActions port (MAIN:465-567):
// single tx (:468), canonical action order = flag bit order (ActionsInOrder
// :1202; Actions.cs:3-8), commit markers + applied snapshot (:529-547),
// post-commit directory cleanup + coalesced GC (:549-566).
func (e *Executor) runActions(ctx context.Context, label string, req Request, tree *Tree, scanFiles []ScanFile, mode runMode) (*Report, error) {
	report := &Report{}
	for _, w := range tree.Warnings {
		report.Warnings = append(report.Warnings, Warning{Kind: WarnKindTree, Detail: w})
	}

	applied := make(map[string]diskstate.Row, len(scanFiles))
	for _, f := range scanFiles {
		// key folds case (join semantics); Path keeps the display casing so
		// the post-commit disk_state refresh still matches the indexer's
		// incremental reuse (real on-disk spelling)
		applied[strings.ToLower(f.Path)] = diskstate.Row{
			Path: f.Path, SHA256: string(f.Hash), Size: f.Size, MtimeNs: f.ModTime.UnixNano(),
		}
	}
	deletedDirs := map[string]bool{} // hoisted: post-commit cleanup needs it

	rev, err := e.journal.Revise(ctx, label, func(jtx *journal.Tx) error {
		rc := &runContext{
			e: e, ctx: ctx, req: req, tree: tree, jtx: jtx, report: report,
			applied: applied, deletedDirs: deletedDirs, mode: mode,
		}
		// canonical order — bit order IS execution order (Actions.cs:3-8):
		// backup before delete before extract. Reports are non-blocking
		// here: the revision's write transaction is held, so pausing must
		// wait for the next checkpoint outside it.
		phases := []struct {
			name string
			pct  float64
			fn   func() error
		}{
			{"backing up", 0.48, rc.phaseBackup},
			{"ingesting external changes", 0.55, rc.phaseIngest},
			{"adapting", 0.60, rc.phaseAdapt},
			{"reifying deletes", 0.63, rc.phaseReify},
			{"deleting", 0.68, rc.phaseDelete},
			{"extracting", 0.78, rc.phaseExtract},
			{"writing intrinsics", 0.86, rc.phaseWriteIntrinsic},
		}
		for _, p := range phases {
			jobs.Report(ctx, p.pct, p.name)
			if err := p.fn(); err != nil {
				return err
			}
		}
		rc.phaseWarns()
		jobs.Report(ctx, 0.90, "committing")

		// commit bookkeeping in the SAME tx (MAIN:529-547); modeNoLoadout
		// passes 0 → last_synced retracted to NULL (MAIN:767-771).
		loadoutID := req.LoadoutID
		if mode == modeNoLoadout {
			loadoutID = 0
		}
		rows := make([]diskstate.Row, 0, len(rc.applied))
		for _, r := range rc.applied {
			r.ScannedRev = jtx.ID()
			rows = append(rows, r) // CommitSync stamps applied_state.scanned_rev = the commit revision
		}
		sort.Slice(rows, func(i, j int) bool { return rows[i].Path < rows[j].Path })
		if err := e.syncState.CommitSync(ctx, jtx.SQL(), e.installationID, loadoutID, jtx.ID(), rows); err != nil {
			return err
		}
		// refresh the persisted scan state IN THE SAME TX: C# keeps the
		// post-apply DiskStateEntry datoms as the "last scanned" truth
		// (MAIN:888-916, :967-977) which DiffToDisk/ShouldSynchronize read
		// (SynchronizerService.cs:51-63) — a stale pre-apply scan would
		// make the diff preview lie about freshly extracted files.
		if err := e.diskState.SaveReplaceTx(ctx, jtx.SQL(), e.installationID, rows); err != nil {
			return err
		}
		// domain commit hooks (Loadout.LastAppliedDateTime — MAIN:546);
		// loadout-mode applies only (reset has no loadout to stamp)
		if mode == modeLoadout {
			for _, hook := range e.commitHooks {
				if err := hook(ctx, jtx, req.LoadoutID); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	report.Revision = rev
	jobs.Report(ctx, 1, "done")

	// ---- post-commit (MAIN:549-566) ----
	cleanDirectories(e.root, report, deletedDirs)
	if mode == modeLoadout {
		if err := e.gc.runCoalesced(ctx); err != nil {
			// state is committed — a failed GC must not fail the apply
			// (C# awaits it inside the job; surfacing as a warning keeps
			// the report truthful without discarding the sync)
			report.Warnings = append(report.Warnings, Warning{Kind: "gc", Detail: err.Error()})
		}
	}
	return report, nil
}

// forEach iterates nodes carrying an action flag in deterministic order.
func (rc *runContext) forEach(action rules.Actions, fn func(*Node) error) error {
	for _, n := range rc.tree.Nodes() {
		if n.Actions.Has(action) {
			if err := fn(n); err != nil {
				return err
			}
		}
	}
	return nil
}

// rejectInNoLoadoutMode is the MAIN:726-752 guard: loadout-mutating actions
// are impossible when the previous state was faked from disk (reset path) —
// their appearance means inconsistent inputs, so fail loudly instead of
// corrupting loadout state. (C# throws in Debug; Go is stricter: always.)
func (rc *runContext) rejectInNoLoadoutMode(action rules.Actions) error {
	if rc.mode != modeNoLoadout {
		return nil
	}
	for _, n := range rc.tree.Nodes() {
		if n.Actions.Has(action) {
			return fmt.Errorf("executor: action %v on %s is invalid in no-loadout mode (spec: MAIN:726-752)", action, n.Path)
		}
	}
	return nil
}

// phaseBackup — ActionBackupNewFiles (MAIN:1319-1436): back the disk side of
// every BackupFile node into the CAS (skipping blobs already archived
// :1345), under the 5 GB batch cap with smallest-first retention and the
// delete-downgrade for unrestorable files (:1361-1414), then pin each hash
// against GC (:1426-1435).
func (rc *runContext) phaseBackup() error {
	e := rc.e
	type candidate struct {
		node *Node
		abs  string
	}
	var cands []candidate
	var archived []*Node
	var total int64
	// backedUpHashes are content identities that are (or will be) safely in
	// the CAS — the C# backedUpHashes set (MAIN:1393). A skipped duplicate
	// whose content is archived via a twin can still be deleted from disk.
	backedUpHashes := make(map[string]bool)
	for _, n := range rc.tree.Nodes() {
		if !n.Actions.Has(rules.BackupFile) {
			continue
		}
		if e.cas.Exists(n.Disk.Hash) {
			archived = append(archived, n)
			backedUpHashes[string(n.Disk.Hash)] = true
			continue // already archived (:1345) — still pin below
		}
		cands = append(cands, candidate{n, e.diskAbs(n)})
		total += n.Disk.Size
	}

	if total > e.maxBackupSize {
		// cap exceeded: keep the SMALLEST files under the cap (:1368-1381)
		sort.Slice(cands, func(i, j int) bool { return cands[i].node.Disk.Size < cands[j].node.Disk.Size })
		kept := cands[:0]
		var cum int64
		for _, c := range cands {
			if cum+c.node.Disk.Size <= e.maxBackupSize {
				kept = append(kept, c)
				cum += c.node.Disk.Size
				backedUpHashes[string(c.node.Disk.Hash)] = true
				continue
			}
			// A duplicate of already-archived content is restorable: skip
			// the leave-on-disk downgrade and the warning (MAIN:1393).
			if backedUpHashes[string(c.node.Disk.Hash)] {
				continue
			}
			// skipped and unrestorable: a pure deletion would destroy the
			// only copy — downgrade to leave-on-disk (:1397-1400) + warn
			// (:1405-1413)
			if c.node.Actions.Has(rules.DeleteFromDisk) && !c.node.Actions.Has(rules.ExtractToDisk) {
				c.node.Actions &^= rules.DeleteFromDisk
			}
			rc.report.Warnings = append(rc.report.Warnings, Warning{
				Path: c.node.Path, Kind: WarnKindBackupCap,
				Detail: fmt.Sprintf("file exceeds the %d-byte sync backup cap; not archived", e.maxBackupSize),
			})
		}
		cands = kept
	}

	// Already-archived blobs still need a ref for THIS installation: without
	// one, another installation releasing its ref could collect a blob this
	// installation relies on as its only game-original backup (P2-3).
	for _, n := range archived {
		if err := e.cas.AddRefTx(rc.ctx, rc.jtx.SQL(), n.Disk.Hash, RefKindGameBackup, strconv.FormatInt(e.installationID, 10)); err != nil {
			return fmt.Errorf("executor: pin existing backup %s: %w", n.Path, err)
		}
	}

	for _, c := range cands {
		h, _, err := e.cas.IngestFile(rc.ctx, c.abs)
		if err != nil {
			return fmt.Errorf("executor: backup %s: %w", c.node.Path, err)
		}
		if h != c.node.Disk.Hash {
			return fmt.Errorf("%w: %s indexed as %s but hashed %s — retry the sync",
				ErrFileChangedDuringSync, c.node.Path, c.node.Disk.Hash, h)
		}
		if err := e.cas.AddRefTx(rc.ctx, rc.jtx.SQL(), h, RefKindGameBackup, strconv.FormatInt(e.installationID, 10)); err != nil {
			return fmt.Errorf("executor: pin backup %s: %w", c.node.Path, err)
		}
		rc.report.BackedUp++
	}
	return nil
}

// phaseIngest — ActionIngestFromDisk (MAIN:988-1068): record the disk file
// as an override of the synced loadout (update-or-create falls out of the
// upsert, :1015-1052), journaled with before/after images (D5).
func (rc *runContext) phaseIngest() error {
	if err := rc.rejectInNoLoadoutMode(rules.IngestFromDisk); err != nil {
		return err
	}
	return rc.forEach(rules.IngestFromDisk, func(n *Node) error {
		if err := rc.e.overrides.JournalPut(rc.ctx, rc.jtx, OverrideEntry{
			LoadoutID:  rc.req.LoadoutID,
			Path:       n.Path,
			Kind:       OverrideKindFile,
			SHA256:     string(n.Disk.Hash),
			Size:       n.Disk.Size,
			CreatedRev: rc.jtx.ID(),
		}); err != nil {
			return err
		}
		rc.report.Ingested++
		return nil
	})
}

// phaseAdapt — AdaptLoadout (MAIN:586-599): intrinsic-only; hand the
// on-disk content to the module's Ingest.
func (rc *runContext) phaseAdapt() error {
	if err := rc.rejectInNoLoadoutMode(rules.AdaptLoadout); err != nil {
		return err
	}
	return rc.forEach(rules.AdaptLoadout, func(n *Node) error {
		inst := rc.e.intrinsic(n.Path)
		if inst == nil {
			return fmt.Errorf("executor: intrinsic file %s has no provider (AdaptLoadout)", n.Path)
		}
		f, err := os.Open(rc.e.diskAbs(n))
		if err != nil {
			return fmt.Errorf("executor: adapt %s: %w", n.Path, err)
		}
		defer func() { _ = f.Close() }() // read-only handle
		if err := inst.Ingest(rc.ctx, f); err != nil {
			return fmt.Errorf("executor: adapt %s: %w", n.Path, err)
		}
		rc.report.Adapted++
		return nil
	})
}

// phaseReify — ActionAddReifiedDelete (MAIN:807-853): a user deletion
// becomes a loadout record. Delete-of-a-delete is a no-op (:829-830); an
// existing override at the path is retracted instead (:833); otherwise a
// reified-delete entity is created (:838-851).
func (rc *runContext) phaseReify() error {
	if err := rc.rejectInNoLoadoutMode(rules.AddReifiedDelete); err != nil {
		return err
	}
	return rc.forEach(rules.AddReifiedDelete, func(n *Node) error {
		existing, exists, err := rc.e.overrides.Get(rc.ctx, rc.jtx.SQL(), rc.req.LoadoutID, n.Path)
		if err != nil {
			return err
		}
		switch {
		case exists && existing.Kind == OverrideKindDelete:
			return nil // no-op (:829-830)
		case exists:
			err = rc.e.overrides.JournalDelete(rc.ctx, rc.jtx, rc.req.LoadoutID, n.Path)
		default:
			err = rc.e.overrides.JournalPut(rc.ctx, rc.jtx, OverrideEntry{
				LoadoutID:  rc.req.LoadoutID,
				Path:       n.Path,
				Kind:       OverrideKindDelete,
				Reason:     "Reified delete", // MAIN:845
				CreatedRev: rc.jtx.ID(),
			})
		}
		if err != nil {
			return err
		}
		rc.report.Reified++
		return nil
	})
}

// phaseDelete — ActionDeleteFromDisk (MAIN:941-979): remove the file; when
// NOT paired with an extract, retract its applied-state row and record the
// folder for post-commit cleanup (:967-977).
func (rc *runContext) phaseDelete() error {
	return rc.forEach(rules.DeleteFromDisk, func(n *Node) error {
		abs := rc.e.diskAbs(n)
		if err := os.Remove(abs); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("executor: delete %s: %w", n.Path, err)
		}
		if !n.Actions.Has(rules.ExtractToDisk) {
			delete(rc.applied, strings.ToLower(n.Path))
			rc.deletedDirs[filepath.Dir(abs)] = true
		}
		rc.report.Deleted++
		return nil
	})
}

// phaseExtract — ActionExtractToDisk (MAIN:855-939): source the loadout
// content from the CAS through case-canonicalized directories (:865-877),
// chmod +x for the Unix executable extension list (:919-930), and upsert the
// applied-state row with the mtime RE-READ from the actually-written path
// (:888-916 — "must reuse the path we actually extracted to").
func (rc *runContext) phaseExtract() error {
	canon := newCaseCanonicalizer() // one per phase (C# :865)
	err := rc.forEach(rules.ExtractToDisk, func(n *Node) error {
		before := canon.Remapped()
		rel := canon.resolve(rc.e.root, n.Path)
		if canon.Remapped() > before {
			rc.report.Warnings = append(rc.report.Warnings, Warning{
				Path: n.Path, Kind: WarnKindCaseRemap,
				Detail: "directory casing remapped to on-disk spelling: " + rel,
			})
		}
		dest := filepath.Join(rc.e.root, filepath.FromSlash(rel))
		if err := rc.e.cas.ExportTo(rc.ctx, n.Loadout.Hash, dest); err != nil {
			return fmt.Errorf("executor: extract %s: %w", n.Path, err)
		}
		// ExportTo lands 0600 (CreateTemp) — normalize: +x for the C#
		// executable-extension list, 0644 otherwise (:919-930)
		perm := os.FileMode(0o644)
		if slices.Contains(executableExts, strings.ToLower(filepath.Ext(dest))) {
			perm = 0o755
		}
		if err := os.Chmod(dest, perm); err != nil {
			return fmt.Errorf("executor: chmod %s: %w", dest, err)
		}
		info, err := os.Stat(dest)
		if err != nil {
			return fmt.Errorf("executor: stat extracted %s: %w", dest, err)
		}
		lower := strings.ToLower(n.Path)
		rc.applied[lower] = diskstate.Row{
			// The row records the ACTUALLY-WRITTEN casing (rel), not the
			// declared path: the next incremental scan keys on disk casing,
			// so storing n.Path would miss forever on case-sensitive
			// filesystems (P2-1).
			Path: rel, SHA256: string(n.Loadout.Hash), Size: n.Loadout.Size,
			MtimeNs: info.ModTime().UnixNano(),
		}
		rc.report.Extracted++
		return nil
	})
	if err != nil {
		return err
	}
	for _, w := range canon.warnings {
		rc.report.Warnings = append(rc.report.Warnings, Warning{Kind: WarnKindCaseCollision, Detail: w})
	}
	return nil
}

// phaseWriteIntrinsic — ActionWriteIntrinsics (MAIN:569-584): mkdir parent,
// truncate, Write. Deliberately NO applied-state touch: the intrinsic is
// discovered by the NEXT scan, so the faithful steady state is
// AdaptLoadout-on-every-sync (verified against MAIN:569-599 — neither Write
// nor Adapt records disk state).
func (rc *runContext) phaseWriteIntrinsic() error {
	return rc.forEach(rules.WriteIntrinsic, func(n *Node) error {
		if n.Source != rules.SourceIntrinsic {
			return fmt.Errorf("executor: WriteIntrinsic on non-intrinsic %s (spec: MAIN:575)", n.Path)
		}
		inst := rc.e.intrinsic(n.Path)
		if inst == nil {
			return fmt.Errorf("executor: intrinsic file %s has no provider (WriteIntrinsic)", n.Path)
		}
		dest := rc.e.absPath(n.Path)
		if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			return fmt.Errorf("executor: mkdir for %s: %w", n.Path, err)
		}
		f, err := os.Create(dest) // truncates (:580-581 SetLength(0))
		if err != nil {
			return fmt.Errorf("executor: create %s: %w", n.Path, err)
		}
		defer func() { _ = f.Close() }()
		if err := inst.Write(rc.ctx, f); err != nil {
			return fmt.Errorf("executor: write intrinsic %s: %w", n.Path, err)
		}
		if err := f.Close(); err != nil {
			return fmt.Errorf("executor: close intrinsic %s: %w", n.Path, err)
		}
		rc.report.IntrinsicsWritten++
		return nil
	})
}

// phaseWarns — MAIN:786-805: warnings only, never fatal.
func (rc *runContext) phaseWarns() {
	for _, n := range rc.tree.Nodes() {
		if n.Actions.Has(rules.WarnOfUnableToExtract) {
			rc.report.Warnings = append(rc.report.Warnings, Warning{
				Path: n.Path, Kind: WarnKindUnableToExtract,
				Detail: "loadout wants this file but its content is not in the archive store",
			})
		}
		if n.Actions.Has(rules.WarnOfConflict) {
			rc.report.Warnings = append(rc.report.Warnings, Warning{
				Path: n.Path, Kind: WarnKindConflict,
				Detail: fmt.Sprintf("three-way divergence (signature %s) — merge undecidable", n.Signature),
			})
		}
	}
}

// cleanDirectories removes directories left empty by deletions — the
// CleanDirectories port (MAIN:125-182): climb from each deletion folder
// while empty, never deleting a non-empty parent (SynchronizerUnitTests
// :24 EmptyFoldersAreRemovedWhenSwitchingLoadouts, :50
// EmptyChildFoldersDontDeleteNonEmptyParents) and never the game root.
// Bottom-up os.Remove (empty-only) is the safe equivalent of the C#
// "delete highest unused ancestor recursively".
func cleanDirectories(root string, report *Report, deletedDirs map[string]bool) {
	sep := string(os.PathSeparator)
	for dir := range deletedDirs {
		for dir != root && strings.HasPrefix(dir, root+sep) {
			entries, err := os.ReadDir(dir)
			if err != nil || len(entries) > 0 {
				break // gone, unreadable, or still in use — stop climbing
			}
			if err := os.Remove(dir); err != nil {
				report.Warnings = append(report.Warnings, Warning{
					Path: dir, Kind: "cleanup", Detail: err.Error(),
				})
				break
			}
			dir = filepath.Dir(dir)
		}
	}
}
