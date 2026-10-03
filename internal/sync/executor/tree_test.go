// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package executor

import (
	"strings"
	"testing"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/store/cas"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/sync/rules"
)

const (
	hA = cas.Hash("hash-aaaa")
	hB = cas.Hash("hash-bbbb")
	hC = cas.Hash("hash-cccc")
)

func scan(path string, h cas.Hash) ScanFile {
	return ScanFile{Path: path, Hash: h, Size: int64(len(h))}
}

func TestBuildTreeWinnerResolution(t *testing.T) {
	// layer beats priority beats seq beats raw-path — the collapsed
	// Synchronizer.sql ordering (:158-164 + :66-69)
	desired := []DesiredFile{
		{Path: "p.txt", Layer: LayerMod, Priority: 1, Seq: 9, Hash: hA},
		{Path: "p.txt", Layer: LayerMod, Priority: 2, Seq: 1, Hash: hB}, // winner: higher priority
		{Path: "p.txt", Layer: LayerGame, Hash: hC},                     // layer 0 loses to layer 1
	}
	tr := BuildTree(nil, nil, desired)
	if tr.Len() != 1 {
		t.Fatalf("nodes = %d, want 1", tr.Len())
	}
	n := tr.Get("p.txt")
	if n.Loadout.Hash != hB {
		t.Errorf("winner hash = %s, want %s (priority 2 beats priority 1 and the game layer)", n.Loadout.Hash, hB)
	}
	if n.Source != rules.SourceLoadout {
		t.Errorf("source = %v, want SourceLoadout", n.Source)
	}

	// overrides layer beats mods even with lower priority
	tr = BuildTree(nil, nil, []DesiredFile{
		{Path: "q.txt", Layer: LayerMod, Priority: 99, Hash: hA},
		{Path: "q.txt", Layer: LayerOverrides, Seq: 3, Hash: hB},
	})
	if got := tr.Get("q.txt").Loadout.Hash; got != hB {
		t.Errorf("overrides must win over mods: %s", got)
	}

	// seq tiebreak, then raw path desc
	tr = BuildTree(nil, nil, []DesiredFile{
		{Path: "r.txt", Layer: LayerMod, Priority: 1, Seq: 5, Hash: hA},
		{Path: "r.txt", Layer: LayerMod, Priority: 1, Seq: 7, Hash: hB}, // winner: higher seq
	})
	if got := tr.Get("r.txt").Loadout.Hash; got != hB {
		t.Errorf("seq tiebreak: %s", got)
	}
}

func TestBuildTreeCaseVariantSingleWinner(t *testing.T) {
	// the CaseVariantPathConflictTests port (:38-84): two spellings, one
	// node, priority decides
	desired := []DesiredFile{
		{Path: "Data/Shared.dds", Layer: LayerMod, Priority: 1, Seq: 1, Hash: hA},
		{Path: "data/shared.dds", Layer: LayerMod, Priority: 2, Seq: 2, Hash: hB},
	}
	tr := BuildTree(nil, nil, desired)
	if tr.Len() != 1 {
		t.Fatalf("case variants produced %d nodes, want exactly 1 (lower(path) partition, Synchronizer.sql:136-147)", tr.Len())
	}
	n := tr.Get("DATA/SHARED.DDS") // lookup folds case
	if n == nil {
		t.Fatal("node not found case-insensitively")
	}
	if n.Loadout.Hash != hB {
		t.Errorf("winner = %s, want %s (priority 2)", n.Loadout.Hash, hB)
	}
	// priority decided the winner cleanly — no tie warning (the C# test
	// expects silent single-winner resolution)
	if len(tr.Warnings) != 0 {
		t.Errorf("priority-resolved case variants must not warn: %v", tr.Warnings)
	}
}

func TestBuildTreeExactTieWarns(t *testing.T) {
	// same layer + priority + seq, two casings: the raw-path tiebreak
	// decides — a defect signal that must warn (MAIN:267-276)
	tr := BuildTree(nil, nil, []DesiredFile{
		{Path: "Data/Tie.dds", Layer: LayerMod, Priority: 1, Seq: 1, Hash: hA},
		{Path: "data/tie.dds", Layer: LayerMod, Priority: 1, Seq: 1, Hash: hB},
	})
	if tr.Len() != 1 {
		t.Fatalf("nodes = %d, want 1", tr.Len())
	}
	if got := tr.Get("DATA/TIE.DDS").Loadout.Hash; got != hB {
		t.Errorf("raw-path desc tiebreak: winner = %s, want %s (data/... > Data/... byte-wise)", got, hB)
	}
	if len(tr.Warnings) != 1 || !strings.Contains(tr.Warnings[0], "tiebreak") {
		t.Errorf("exact tie must warn (defect signal): %v", tr.Warnings)
	}
}

func TestBuildTreeReifiedDeleteRemovesLoadoutPart(t *testing.T) {
	// a Deleted winner leaves NO loadout part; disk/prev parts survive the
	// merge (MAIN:279-283) and the node source resets to the default
	desired := []DesiredFile{
		{Path: "g.bin", Layer: LayerGame, Hash: hA},
		{Path: "g.bin", Layer: LayerOverrides, Deleted: true, Seq: 4},
	}
	tr := BuildTree([]ScanFile{scan("g.bin", hA)}, []ScanFile{scan("g.bin", hA)}, desired)
	n := tr.Get("g.bin")
	if n == nil {
		t.Fatal("node must survive via disk/prev merge")
	}
	if n.Loadout.Exists() {
		t.Error("reified delete must leave the loadout part absent")
	}
	if !n.Disk.Exists() || !n.Prev.Exists() {
		t.Errorf("disk/prev parts lost: %+v", n)
	}
	if n.Source != rules.SourceLoadout {
		t.Errorf("source = %v, want default SourceLoadout after Remove+recreate (C# SyncNode default)", n.Source)
	}
}

func TestBuildTreeIntrinsicZeroHashPart(t *testing.T) {
	// intrinsics carry no loadout hash (zero-hash SyncNodePart, MAIN:294)
	tr := BuildTree(nil, nil, []DesiredFile{
		{Path: "plugins.txt", Layer: LayerIntrinsic},
	})
	n := tr.Get("plugins.txt")
	if n.Loadout.Exists() {
		t.Error("intrinsic loadout part must be absent (zero hash)")
	}
	if n.Source != rules.SourceIntrinsic {
		t.Errorf("source = %v, want SourceIntrinsic", n.Source)
	}
}

func TestBuildTreeMergeAndDisplayCasing(t *testing.T) {
	// display casing precedence: desired declared > prev > disk-actual
	desired := []DesiredFile{{Path: "Mods/DeclCase.esp", Layer: LayerMod, Priority: 1, Hash: hA}}
	disk := []ScanFile{
		scan("mods/declcase.esp", hA), // same file, disk casing differs
		scan("External.TXT", hB),      // disk-only: keeps disk casing
	}
	prev := []ScanFile{scan("OldPrev.File", hC)} // prev-only: keeps prev spelling
	tr := BuildTree(disk, prev, desired)
	if got := tr.Get("mods/declcase.esp").Path; got != "Mods/DeclCase.esp" {
		t.Errorf("display casing = %q, want the desired declared casing", got)
	}
	if got := tr.Get("external.txt").Path; got != "External.TXT" {
		t.Errorf("disk-only display casing = %q", got)
	}
	if got := tr.Get("oldprev.file").Path; got != "OldPrev.File" {
		t.Errorf("prev-only display casing = %q", got)
	}
	n := tr.Get("mods/declcase.esp")
	if !n.Disk.Exists() || !n.Loadout.Exists() || n.Prev.Exists() {
		t.Errorf("merge parts wrong: %+v", n)
	}
}

func TestBuildTreeCaseCollisionMasking(t *testing.T) {
	// both spellings on disk (case-sensitive FS): first wins, warn — the
	// seenPaths.TryAdd mask (GameLocationsService.cs:50)
	disk := []ScanFile{scan("Foo/x.txt", hA), scan("foo/x.txt", hB)}
	tr := BuildTree(disk, nil, nil)
	if tr.Len() != 1 {
		t.Fatalf("nodes = %d, want 1 (collision masked)", tr.Len())
	}
	if tr.Get("foo/x.txt").Disk.Hash != hA {
		t.Error("first spelling must win the mask")
	}
	if len(tr.Warnings) != 1 || !strings.Contains(tr.Warnings[0], "case-variant collision") {
		t.Errorf("collision must warn: %v", tr.Warnings)
	}
}

func TestBuildTreeDiskPathFromScan(t *testing.T) {
	// the node carries BOTH casings: display (desired-declared) and the
	// actual on-disk spelling from the scan — disk-reading actions
	// (backup/delete/adapt) must use the latter on case-sensitive
	// filesystems (the C# literal-ToAbsolutePath latent bug class)
	tr := BuildTree(
		[]ScanFile{scan("Plugins/Actual.dat", hA)},
		nil,
		[]DesiredFile{{Path: "plugins/actual.dat", Layer: LayerMod, Priority: 1, Hash: hB}},
	)
	n := tr.Get("plugins/actual.dat")
	if n == nil {
		t.Fatal("node missing")
	}
	if n.Path != "plugins/actual.dat" {
		t.Errorf("display path = %q, want the desired declared casing", n.Path)
	}
	if n.DiskPath != "Plugins/Actual.dat" {
		t.Errorf("DiskPath = %q, want the scan's actual casing", n.DiskPath)
	}
	// no disk part → no DiskPath
	tr2 := BuildTree(nil, nil, []DesiredFile{{Path: "x.txt", Layer: LayerMod, Hash: hA}})
	if tr2.Get("x.txt").DiskPath != "" {
		t.Error("DiskPath must be empty when the disk side is absent")
	}
}

func TestTreeNodesDeterministic(t *testing.T) {
	tr := BuildTree(nil, nil, []DesiredFile{
		{Path: "c.txt", Layer: LayerMod, Hash: hC},
		{Path: "a.txt", Layer: LayerMod, Hash: hA},
		{Path: "b.txt", Layer: LayerMod, Hash: hB},
	})
	nodes := tr.Nodes()
	want := []string{"a.txt", "b.txt", "c.txt"}
	for i, n := range nodes {
		if n.Path != want[i] {
			t.Fatalf("Nodes()[%d] = %q, want sorted %q", i, n.Path, want[i])
		}
	}
}
