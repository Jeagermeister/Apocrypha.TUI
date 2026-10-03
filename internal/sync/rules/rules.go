// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

// Package rules is the synchronizer's decision core: the 3-way merge
// classification that turns per-file state (disk / previously-applied /
// desired-loadout) into the action set the executor must perform.
//
// It is a pure-function port of the C# reference (D8 — "port the rule
// table, test-first"; the app's safety core and best-tested component):
//
//   - Signature — 12-bit state bitmask (spec: Rules/Signature.cs:6-73)
//   - Actions — 10-bit action set; flag ORDER IS EXECUTION ORDER (spec:
//     Rules/Actions.cs:3-8 "the order of these actions is (unfortunately)
//     conflated with the order of the flags... backing up a file before
//     deleting it")
//   - BuildSignature — the SignatureBuilder.Build port (Signature.cs:85-125)
//   - Classify — the ActionMapping.MapActions port (ActionMapping.cs:14-25)
//     over the full 206-row table (table.go, mechanically transcribed)
//
// No I/O, no state, no dependencies beyond the hash type: the executor
// (task 1.5) feeds it signatures and obeys the returned actions; the
// scenario suite (task 1.4) exercises it end-to-end. Undefined signature
// combinations (unconstructable via BuildSignature) classify as !ok — the
// C# Debug.Assert(Enum.IsDefined) + SwitchExpressionException analog
// (ActionMapping.cs:25).
package rules

import (
	"fmt"
	"strings"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/store/cas"
)

// Signature is the 12-bit per-file state bitmask (spec: Signature.cs:6-73 —
// values must stay identical to the C# enum: table.go carries raw hex).
type Signature uint16

const (
	// Empty is the zero signature — "uninitialized", matches no rule row
	// (spec: Signature.cs:12).
	Empty Signature = 0

	DiskExists        Signature = 1 << 0  // file exists on disk (Signature.cs:17)
	PrevExists        Signature = 1 << 1  // file exists in the previous applied state (:22)
	LoadoutExists     Signature = 1 << 2  // file exists in the desired loadout (:27)
	DiskEqualsPrev    Signature = 1 << 3  // hash(disk) == hash(prev) (:32)
	PrevEqualsLoadout Signature = 1 << 4  // hash(prev) == hash(loadout) (:37)
	DiskEqualsLoadout Signature = 1 << 5  // hash(disk) == hash(loadout) (:42)
	DiskArchived      Signature = 1 << 6  // disk file is already in the archive store (:47)
	PrevArchived      Signature = 1 << 7  // prev-state file is archived (:52)
	LoadoutArchived   Signature = 1 << 8  // loadout file is archived (:57)
	PathIsIgnored     Signature = 1 << 9  // game-specific ignore list (IsIgnoredBackupPath) (:62)
	IsGameFile        Signature = 1 << 10 // item comes from the game files (hashdb) (:67)
	IsIntrinsicFile   Signature = 1 << 11 // intrinsic file — not mod, not game file (:72)
)

// AllSignatureBits is the union of every defined bit — signatures with bits
// outside this mask can never be valid.
const AllSignatureBits Signature = (1 << 12) - 1

// Has reports whether all bits in f are set (C# HasFlag analog).
func (s Signature) Has(f Signature) bool { return s&f == f && f != 0 }

// String renders the C# shorthand name when the signature is a valid table
// row (ActionMapping.cs:27-35 documents the format), else raw hex — logs and
// test failures stay readable in both worlds.
func (s Signature) String() string {
	if name, ok := Shorthand(s); ok {
		return name
	}
	return fmt.Sprintf("Signature(%#04x)", uint16(s))
}

// Actions is the executor's per-file work order (spec: Actions.cs:9-61).
// Bit order IS canonical execution order (Actions.cs:3-8): BackupFile before
// DeleteFromDisk before ExtractToDisk etc. — the executor must iterate flags
// low-to-high, never reorder.
type Actions uint16

const (
	DoNothing             Actions = 1 << 0 // no-op; must not combine with others (Actions.cs:15)
	BackupFile            Actions = 1 << 1 // back the disk file up into the CAS (:20)
	IngestFromDisk        Actions = 1 << 2 // point the loadout at the disk file's hash (:25)
	AdaptLoadout          Actions = 1 << 3 // adapt loadout to intrinsic file contents (:30)
	AddReifiedDelete      Actions = 1 << 4 // record a reified delete in the loadout (:35)
	DeleteFromDisk        Actions = 1 << 5 // delete the file from disk (:40)
	ExtractToDisk         Actions = 1 << 6 // extract the loadout file to disk (:45)
	WriteIntrinsic        Actions = 1 << 7 // write the intrinsic file to disk (:50)
	WarnOfUnableToExtract Actions = 1 << 8 // extraction wanted but file not archived (:55)
	WarnOfConflict        Actions = 1 << 9 // merge undecidable — warn the user (:60)
)

// Has reports whether all bits in f are set (C# HasFlag analog).
func (a Actions) Has(f Actions) bool { return a&f == f && f != 0 }

// actionFlags lists the flags in canonical (execution) order.
var actionFlags = []struct {
	bit  Actions
	name string
}{
	{DoNothing, "DoNothing"},
	{BackupFile, "BackupFile"},
	{IngestFromDisk, "IngestFromDisk"},
	{AdaptLoadout, "AdaptLoadout"},
	{AddReifiedDelete, "AddReifiedDelete"},
	{DeleteFromDisk, "DeleteFromDisk"},
	{ExtractToDisk, "ExtractToDisk"},
	{WriteIntrinsic, "WriteIntrinsic"},
	{WarnOfUnableToExtract, "WarnOfUnableToExtract"},
	{WarnOfConflict, "WarnOfConflict"},
}

// String joins the set flag names with "|" in canonical order.
func (a Actions) String() string {
	if a == 0 {
		return "Actions(0)"
	}
	var sb strings.Builder
	for _, f := range actionFlags {
		if a&f.bit != 0 {
			if sb.Len() > 0 {
				sb.WriteString("|")
			}
			sb.WriteString(f.name)
		}
	}
	if unknown := a &^ AllActions; unknown != 0 {
		if sb.Len() > 0 {
			sb.WriteString("|")
		}
		fmt.Fprintf(&sb, "%#04x", uint16(unknown))
	}
	return sb.String()
}

// AllActions is the union of every defined action bit.
const AllActions Actions = (1 << 10) - 1

// SourceItemType classifies where a loadout-side file comes from (spec:
// LoadoutSourceItem.cs:12-27 — same order, C# byte enum).
type SourceItemType uint8

const (
	// SourceLoadout — attached to a regular loadout item (mod file).
	SourceLoadout SourceItemType = iota
	// SourceGame — a game file (hashdb-recognized vanilla content).
	SourceGame
	// SourceDeleted — a reified delete.
	SourceDeleted
	// SourceIntrinsic — game-provided special file (plugins.txt etc.);
	// cannot be deleted, never a manipulable loadout file.
	SourceIntrinsic
)

// BuildSignature assembles the bitmask from the three hash states plus the
// flags — the faithful SignatureBuilder.Build port (Signature.cs:85-125).
// The empty cas.Hash ("") is Optional.None: the source does not have the
// file. Equality bits are set only when BOTH sides exist and match
// (Signature.cs:98-105); SourceDeleted behaves like SourceLoadout for
// signature purposes (Build checks only Game and Intrinsic — :119-122).
//
// The archived flags describe whether the respective content hash is present
// in the archive store (CAS) — i.e. whether ExtractToDisk could source it.
func BuildSignature(disk, prev, loadout cas.Hash, diskArchived, prevArchived, loadoutArchived, pathIsIgnored bool, sourceType SourceItemType) Signature {
	sig := Empty

	if disk != "" {
		sig |= DiskExists
	}
	if prev != "" {
		sig |= PrevExists
	}
	if loadout != "" {
		sig |= LoadoutExists
	}

	if disk != "" && prev != "" && disk == prev {
		sig |= DiskEqualsPrev
	}
	if prev != "" && loadout != "" && prev == loadout {
		sig |= PrevEqualsLoadout
	}
	if disk != "" && loadout != "" && disk == loadout {
		sig |= DiskEqualsLoadout
	}

	if diskArchived {
		sig |= DiskArchived
	}
	if prevArchived {
		sig |= PrevArchived
	}
	if loadoutArchived {
		sig |= LoadoutArchived
	}

	if pathIsIgnored {
		sig |= PathIsIgnored
	}

	switch sourceType {
	case SourceGame:
		sig |= IsGameFile
	case SourceIntrinsic:
		sig |= IsIntrinsicFile
	}

	return sig
}

// Classify maps a signature to its action set — the ActionMapping.MapActions
// port (ActionMapping.cs:14-25). ok is false for signatures outside the 206
// valid combinations (the C# Debug.Assert(Enum.IsDefined) guard): callers
// must treat !ok as a hard error, never as DoNothing — an unclassifiable
// file means the merge inputs were inconsistent.
func Classify(sig Signature) (a Actions, ok bool) {
	a, ok = actionsBySig[sig]
	return a, ok
}

// Shorthand returns the C# display name of a valid signature
// (SignatureShorthand.cs), ok=false when undefined.
func Shorthand(sig Signature) (name string, ok bool) {
	name, ok = shorthandBySig[sig]
	return name, ok
}
