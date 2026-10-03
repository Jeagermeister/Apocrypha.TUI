// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package executor

import (
	"testing"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/sync/rules"
)

func TestDiffEntriesMapping(t *testing.T) {
	// hand-built processed tree → the LoadoutToDiskDiff mapping
	// (MAIN:1233-1310)
	tr := &Tree{nodes: map[string]*Node{
		"added": {
			Path: "added", Actions: rules.ExtractToDisk,
			Loadout: NodePart{Hash: hA, Size: 10},
		},
		"modified": {
			Path: "modified", Actions: rules.DeleteFromDisk | rules.ExtractToDisk,
			Disk: NodePart{Hash: hB, Size: 5}, Loadout: NodePart{Hash: hA, Size: 10},
		},
		"removed": {
			Path: "removed", Actions: rules.BackupFile | rules.DeleteFromDisk,
			Disk: NodePart{Hash: hC, Size: 7},
		},
		"unable": {
			Path: "unable", Actions: rules.WarnOfUnableToExtract,
			Loadout: NodePart{Hash: hA, Size: 10},
		},
		"ingested": {
			Path: "ingested", Actions: rules.BackupFile | rules.IngestFromDisk,
			Disk: NodePart{Hash: hB, Size: 5},
		},
		"reified": {
			Path: "reified", Actions: rules.AddReifiedDelete,
		},
		"quiet": {
			Path: "quiet", Actions: rules.DoNothing,
			Disk: NodePart{Hash: hA, Size: 3},
		},
		"conflicted": {
			Path: "conflicted", Actions: rules.WarnOfConflict,
			Disk: NodePart{Hash: hC, Size: 9},
		},
	}}

	entries := diffEntriesFromTree(tr)
	byPath := map[string]DiffEntry{}
	for _, e := range entries {
		byPath[e.Path] = e
	}
	if len(entries) != 7 {
		t.Fatalf("entries = %d, want 7 (reified deletes are skipped entirely, :1292-1296)", len(entries))
	}
	if _, ok := byPath["reified"]; ok {
		t.Error("AddReifiedDelete must not produce a diff entry")
	}
	want := map[string]struct {
		change ChangeType
		hash   string
	}{
		"added":      {ChangeAdded, string(hA)},    // extract alone → Added (:1260-1270)
		"modified":   {ChangeModified, string(hA)}, // extract+delete → Modified, loadout hash
		"removed":    {ChangeRemoved, string(hC)},  // delete alone → Removed, DISK hash (:1271-1280)
		"unable":     {ChangeAdded, string(hA)},    // warn → intended add (:1250-1259)
		"ingested":   {ChangeNone, string(hB)},     // ingest → None, "already on disk" (:1281-1291)
		"quiet":      {ChangeNone, string(hA)},
		"conflicted": {ChangeNone, string(hC)}, // fallback → None (:1297-1307)
	}
	for path, w := range want {
		got, ok := byPath[path]
		if !ok {
			t.Errorf("%s: missing entry", path)
			continue
		}
		if got.Change != w.change || string(got.Hash) != w.hash {
			t.Errorf("%s: = {%v %s}, want {%v %s}", path, got.Change, got.Hash, w.change, w.hash)
		}
	}
}

func TestChangeTypeString(t *testing.T) {
	for c, want := range map[ChangeType]string{
		ChangeNone: "None", ChangeAdded: "Added",
		ChangeModified: "Modified", ChangeRemoved: "Removed",
		ChangeType(99): "Unknown",
	} {
		if got := c.String(); got != want {
			t.Errorf("ChangeType(%d).String = %q, want %q", int(c), got, want)
		}
	}
}
