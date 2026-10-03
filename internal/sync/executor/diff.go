// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package executor

import (
	"github.com/Jeagermeister/Apocrypha.TUI/internal/store/cas"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/sync/rules"
)

// ChangeType is one file's projected change kind (FileChangeType analog —
// FileChangeType.cs:6-30).
type ChangeType int

const (
	ChangeNone     ChangeType = iota // already in the desired state
	ChangeAdded                      // will appear on disk
	ChangeModified                   // will be replaced on disk
	ChangeRemoved                    // will disappear from disk
)

func (c ChangeType) String() string {
	switch c {
	case ChangeNone:
		return "None"
	case ChangeAdded:
		return "Added"
	case ChangeModified:
		return "Modified"
	case ChangeRemoved:
		return "Removed"
	}
	return "Unknown"
}

// DiffEntry is one projected file change (DiskDiffEntry analog —
// DiskDiffEntry.cs:10-31). The flat sorted slice is the FileDiffTree analog
// for the Go side; the TUI (task 2.x Apply/Diff screen) folds it into a
// tree view.
type DiffEntry struct {
	Path   string
	Hash   cas.Hash
	Size   int64
	Change ChangeType
}

// diffEntriesFromTree maps a processed tree onto diff entries — the
// LoadoutToDiskDiff action mapping (MAIN:1233-1310):
//   - ExtractToDisk → Modified when paired with DeleteFromDisk, else Added
//     (:1260-1270, comment :1266)
//   - DeleteFromDisk (alone) → Removed, hash/size from the DISK part
//     (:1271-1280)
//   - WarnOfUnableToExtract → Added (:1250-1259 — the loadout wants it but
//     cannot source it; surfaced as an intended add)
//   - IngestFromDisk → None — "file is already on disk and will not be
//     changed" (:1281-1291)
//   - AddReifiedDelete → skipped entirely (:1292-1296 — a loadout-side
//     record, no disk change)
//   - everything else (DoNothing, warns, intrinsic writes/adapts) → None
//     (:1239-1249 + fallback :1297-1307)
func diffEntriesFromTree(t *Tree) []DiffEntry {
	var out []DiffEntry
	for _, n := range t.Nodes() {
		a := n.Actions
		switch {
		case a.Has(rules.AddReifiedDelete):
			continue
		case a.Has(rules.ExtractToDisk):
			change := ChangeAdded
			if a.Has(rules.DeleteFromDisk) {
				change = ChangeModified
			}
			out = append(out, DiffEntry{Path: n.Path, Hash: n.Loadout.Hash, Size: n.Loadout.Size, Change: change})
		case a.Has(rules.DeleteFromDisk):
			out = append(out, DiffEntry{Path: n.Path, Hash: n.Disk.Hash, Size: n.Disk.Size, Change: ChangeRemoved})
		case a.Has(rules.WarnOfUnableToExtract):
			out = append(out, DiffEntry{Path: n.Path, Hash: n.Loadout.Hash, Size: n.Loadout.Size, Change: ChangeAdded})
		default: // DoNothing, IngestFromDisk, BackupFile-only, intrinsic ops, warns
			out = append(out, DiffEntry{Path: n.Path, Hash: n.Disk.Hash, Size: n.Disk.Size, Change: ChangeNone})
		}
	}
	return out
}
