// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package executor

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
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

// ProbeExecutableInUse is the diagnostics seam over probeExecutableInUse:
// reports whether the game's main executable is mapped by a running process
// (ETXTBSY or /proc/<pid>/maps — the latter covers Wine/Proton PEs).
func ProbeExecutableInUse(path string) (bool, error) { return probeExecutableInUse(path) }

// probeExecutableInUse is the Linux analog of the Windows FileShare.None
// probe (SynchronizerService.cs:303-326 — C# is Windows-only there).
//
// A running native ELF is detected two ways: the kernel's write-deny
// (ETXTBSY) and the /proc/<pid>/maps scan. The maps scan is essential for
// Proton: Wine loads a Windows PE with open+mmap(PROT_EXEC), which does not
// set the inode's deny-write flag, so O_WRONLY of a running game's .exe
// usually succeeds — the old probe therefore reported "not in use" on the
// lane every G1 game and the beta target use (P1-5).
//
// EACCES alone is NOT treated as "in use": a 0555 executable, a foreign
// owner, or a read-only mount would otherwise block every sync forever. A
// missing executable is not "in use".
func probeExecutableInUse(path string) (bool, error) {
	if inUse, err := mappedByAnyProcess(path); err == nil && inUse {
		return true, nil
	}
	// Fall back to the kernel write-deny when /proc is unavailable or the
	// mapping was not observed (e.g. a just-exec'd native binary).
	f, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err == nil {
		_ = f.Close() // read-only usage: close without writing
		return false, nil
	}
	switch {
	case errors.Is(err, syscall.ETXTBSY):
		return true, nil
	case errors.Is(err, syscall.EACCES):
		return false, nil // permissions/read-only mount — cannot probe, not "in use"
	case errors.Is(err, fs.ErrNotExist):
		return false, nil
	default:
		return false, err
	}
}

// mappedByAnyProcess reports whether path appears in any /proc/<pid>/maps.
// This catches mmap-loaded Windows PEs under Wine/Proton, which ETXTBSY
// cannot see. Unreadable processes are skipped; a missing /proc is an error
// the caller treats as "not observable".
func mappedByAnyProcess(path string) (bool, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return false, err
	}
	targets := [][]byte{[]byte(abs)}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil && resolved != abs {
		targets = append(targets, []byte(resolved))
	}
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return false, err
	}
	for _, e := range entries {
		if _, err := strconv.Atoi(e.Name()); err != nil {
			continue
		}
		b, err := os.ReadFile(filepath.Join("/proc", e.Name(), "maps"))
		if err != nil {
			continue // exited or not ours
		}
		for _, line := range bytes.Split(b, []byte{'\n'}) {
			line = bytes.TrimSpace(line)
			if len(line) == 0 {
				continue
			}
			for _, target := range targets {
				if bytes.HasSuffix(line, target) {
					return true, nil
				}
			}
		}
	}
	return false, nil
}
