// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package executor

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"syscall"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/sync/rules"
)

// Typed sentinel errors — scenarios and the UI assert with errors.Is.
var (
	// ErrVanishedGameFiles is the mass-delete refusal: the game version is
	// known to the hashdb but the sync tree resolved ZERO game files —
	// proceeding would delete every vanilla file on disk (spec:
	// GuardAgainstVanishedGameFiles, MAIN:1174-1190, throw :1185-1189).
	// Not a percentage threshold — an inconsistency check between the
	// hashdb read path and the tree (doc comment :1165-1173).
	ErrVanishedGameFiles = errors.New("executor: refusing to synchronize: game version is known but zero game files resolved — proceeding would delete every vanilla game file on disk")

	// ErrExecutableInUse — the game's main executable is locked by a
	// running process (spec: ExecutableInUseException.cs:7-14, thrown
	// BEFORE any sync work, SynchronizerService.cs:100,:287-327).
	ErrExecutableInUse = errors.New("executor: game's main executable is in use — unable to perform a Synchronize (Apply) operation")

	// ErrNoSuchLoadout is the DesiredProvider contract: the loadout does
	// not (or no longer) exist — the interrupted-switch recovery treats it
	// as "target deleted" (MAIN:1097-1111).
	ErrNoSuchLoadout = errors.New("executor: no such loadout")

	// ErrUnclassifiable — a signature outside the 206 valid combinations
	// reached classification: inconsistent merge inputs, never silently
	// DoNothing (the C# Debug.Assert(Enum.IsDefined) + throw,
	// ActionMapping.cs:25).
	ErrUnclassifiable = errors.New("executor: unclassifiable signature")

	// ErrFileChangedDuringSync — the on-disk content hashed differently
	// during backup than during the scan (hardening over the C# trust;
	// retrying the sync resolves it).
	ErrFileChangedDuringSync = errors.New("executor: file changed during sync")
)

// guardVanishedGameFiles is the GuardAgainstVanishedGameFiles port
// (MAIN:1174-1190). versionKnown folds the C# locator-ids check (:1176) and
// TryGetVanityVersion check (:1179-1183): callers pass true only when the
// hashdb actually recognized this installation AND its version — unknown
// versions legitimately have zero game files, so they pass.
func guardVanishedGameFiles(tree *Tree, versionKnown bool) error {
	if !versionKnown {
		return nil
	}
	for _, n := range tree.Nodes() {
		if n.Source == rules.SourceGame {
			return nil // read path produced game files — consistent (:1177)
		}
	}
	return fmt.Errorf("%w (tree has %d nodes, none from the game-files layer)", ErrVanishedGameFiles, tree.Len())
}

// probeExecutableInUse is the Linux analog of the Windows FileShare.None
// probe (SynchronizerService.cs:303-326 — C# is Windows-only there): the
// kernel refuses write-opens of a running binary's file with EACCES/ETXTBSY.
// A missing executable is not "in use".
func probeExecutableInUse(path string) (bool, error) {
	f, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err == nil {
		_ = f.Close() // read-only usage: close without writing
		return false, nil
	}
	switch {
	case errors.Is(err, syscall.EACCES), errors.Is(err, syscall.ETXTBSY):
		return true, nil
	case errors.Is(err, fs.ErrNotExist):
		return false, nil
	default:
		return false, err
	}
}
