// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package sync

// The scenario catalog (task 1.4). Each test ports a named C# scenario —
// cites: T/ = tests/Apocrypha.DataModel.Synchronizer.Tests/, MAIN =
// ALoadoutSynchronizer.cs. Fixture + golden machinery: fixture_test.go.

import (
	"errors"
	"strings"
	"testing"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/store/syncstate"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/sync/executor"
)

// ---------------------------------------------------------------------------
// 1. External changes ingest
//    (T/ExternalChangesTests.cs:68 ExistingFilesEndUpInOverrides, :108
//    ChangingExternalFileUpdatesExternalFiles; signature Axx_xxx_iL →
//    BackupFile|IngestFromDisk, ActionMapping.cs:84)
// ---------------------------------------------------------------------------

func TestScenarioExternalChangesIngest(t *testing.T) {
	f := newFixture(t, nil)
	f.setLoadout(1) // empty loadout
	f.sync(1)       // baseline apply

	// an external file appears → ingested into the loadout's overrides
	f.writeDisk("external/config.json", `{"v":1}`)
	rep := f.sync(1)
	if rep.Ingested != 1 || rep.BackedUp != 1 || rep.Deleted != 0 || rep.Extracted != 0 {
		t.Errorf("ingest sync report = %+v, want exactly 1 ingest + 1 backup", rep)
	}
	if rep.Revision == 0 {
		t.Error("apply must commit a journal revision")
	}
	if f.gcCalls < 1 {
		t.Error("coalesced GC must be triggered post-commit (MAIN:563)")
	}
	ovs := f.overrides(1)
	if len(ovs) != 1 || ovs[0].Kind != syncstate.KindOverride || ovs[0].Path != "external/config.json" {
		t.Fatalf("overrides = %+v, want one override at external/config.json", ovs)
	}
	if !f.casHas(`{"v":1}`) {
		t.Error("ingested content must be backed up into the CAS (backup-before-anything, D8)")
	}
	if got := f.readDisk("external/config.json"); got != `{"v":1}` {
		t.Errorf("external file mutated: %q", got)
	}

	// the file changes externally again → the SAME entity updates
	// (issue 2908 — ChangingExternalFileUpdatesExternalFiles :108-134)
	f.writeDisk("external/config.json", `{"v":2}`)
	rep = f.sync(1)
	if rep.Ingested != 1 {
		t.Errorf("changed external file must re-ingest: %+v", rep)
	}
	ovs = f.overrides(1)
	if len(ovs) != 1 {
		t.Fatalf("re-ingest created a duplicate entity: %+v", ovs)
	}
	sumV2 := f.archived(`{"v":2}`)
	if ovs[0].SHA256 != string(sumV2) {
		t.Errorf("override hash = %s, want the v2 content hash", ovs[0].SHA256[:16])
	}

	// steady state: disk == prev == override → AAA → DoNothing
	quiet(t, f.sync(1), "steady state after ingest")
	f.snapshot("external-changes-ingest")
}

// ---------------------------------------------------------------------------
// 2. User-edit preservation
//    (T/UserEditPreservationTests.cs:26 UserEditsToDeployedModFilesSurvive-
//    Apply, :69 UserEditsSurviveTheOwningModBeingDisabled; signature
//    ABB_xxx_iL → BackupFile|IngestFromDisk, ActionMapping.cs:196)
// ---------------------------------------------------------------------------

func TestScenarioUserEditPreservation(t *testing.T) {
	f := newFixture(t, nil)
	cfg := f.mod("mods/myconfig.ini", "original", 5)
	f.setLoadout(1, cfg)

	rep := f.sync(1)
	if rep.Extracted != 1 || f.readDisk("mods/myconfig.ini") != "original" {
		t.Fatalf("deploy: %+v", rep)
	}

	// user edits the deployed file on disk
	f.writeDisk("mods/myconfig.ini", "user edited")
	rep = f.sync(1)
	if got := f.readDisk("mods/myconfig.ini"); got != "user edited" {
		t.Errorf("user edit was clobbered: %q (the mod must NOT overwrite — ABB ingests instead)", got)
	}
	if rep.Ingested != 1 || rep.Extracted != 0 {
		t.Errorf("edit sync report = %+v, want exactly 1 ingest, no extracts", rep)
	}
	if !f.casHas("user edited") || !f.casHas("original") {
		t.Error("both the original and the edit must be archived in the CAS")
	}
	ovs := f.overrides(1)
	if len(ovs) != 1 || ovs[0].Path != "mods/myconfig.ini" || ovs[0].SHA256 != string(f.archived("user edited")) {
		t.Fatalf("override must pin the edit: %+v", ovs)
	}

	// steady state: the layer-2 override now wins the desired resolution,
	// so disk == prev == loadout → DoNothing (exactly 2 items at the path
	// in C# terms: mod original + override — :59-60)
	quiet(t, f.sync(1), "steady state after ingest")

	// disabling the owning mod must not lose the edit (:69-106): desired
	// drops the mod file, the override remains and keeps winning
	f.setLoadout(1)
	quiet(t, f.sync(1), "after disabling the owning mod")
	if got := f.readDisk("mods/myconfig.ini"); got != "user edited" {
		t.Errorf("edit lost when the mod was disabled: %q", got)
	}
	f.snapshot("user-edit-preservation")
}

// ---------------------------------------------------------------------------
// 3. Interrupted-switch recovery
//    (T/InterruptedSwitchRecoveryTests.cs:30 AnInterruptedSwitchDoesNot-
//    CorruptTheOutgoingLoadout, :97 ...CompletesWhenTheTargetIsRequested-
//    Again; marker protocol MAIN:1074-1079/:1091-1119/:537-543)
// ---------------------------------------------------------------------------

func TestScenarioInterruptedSwitchRecovery(t *testing.T) {
	setup := func(f *fixture) {
		f.setLoadout(1, f.mod("onlyInA.txt", "A content", 1))
		f.setLoadout(2, f.mod("onlyInB.txt", "B content", 1))
		f.sync(1) // A cleanly applied
		// simulate the interrupted switch to B: disk half-migrated + marker
		f.writeDisk("onlyInB.txt", "B content")
		f.remove("onlyInA.txt")
		if err := f.ss.MarkSwitchInProgress(f.ctx, installationID, 2); err != nil {
			f.t.Fatal(err)
		}
	}

	t.Run("outgoing loadout is not corrupted", func(t *testing.T) {
		// Synchronize(A) with marker=B: recovery completes the B switch
		// first, then the swap fast path returns the install to A — and A
		// must NOT adopt B's file (:75-81)
		f := newFixture(t, nil)
		setup(f)
		f.sync(1)

		if got := f.readDisk("onlyInA.txt"); got != "A content" {
			t.Errorf("A's file not restored: %q", got)
		}
		if f.diskExists("onlyInB.txt") {
			t.Error("B's file must be gone after returning to A")
		}
		if ovs := f.overrides(1); len(ovs) != 0 {
			t.Errorf("A adopted foreign state as overrides: %+v (the indeterminate disk must never be ingested — MAIN:50-61 marker doc)", ovs)
		}
		if id, ok := f.marker(); ok {
			t.Errorf("switch marker still set (loadout %d) — the commit tx must retract it (MAIN:537-543)", id)
		}
		if id, ok := f.lastSynced(); !ok || id != 1 {
			t.Errorf("last synced = %d/%v, want 1", id, ok)
		}
		f.snapshot("interrupted-switch-recovery-outgoing")
	})

	t.Run("requesting the target completes the switch", func(t *testing.T) {
		// Synchronize(B) with marker=B: recovery IS the requested apply
		// (:97-142) — B lands cleanly, nothing is ingested (prev=disk)
		f := newFixture(t, nil)
		setup(f)
		f.sync(2)

		if got := f.readDisk("onlyInB.txt"); got != "B content" {
			t.Errorf("B's file wrong: %q", got)
		}
		if f.diskExists("onlyInA.txt") {
			t.Error("A's file must not reappear")
		}
		if ovs := f.overrides(2); len(ovs) != 0 {
			t.Errorf("switch must not ingest: %+v", ovs)
		}
		if id, ok := f.marker(); ok {
			t.Errorf("marker still set (loadout %d)", id)
		}
		if id, ok := f.lastSynced(); !ok || id != 2 {
			t.Errorf("last synced = %d/%v, want 2", id, ok)
		}
		f.snapshot("interrupted-switch-recovery-target")
	})

	t.Run("deleted target clears the marker", func(t *testing.T) {
		// marker points at a loadout the provider no longer knows:
		// retract + proceed ("wrong but the only option left",
		// MAIN:1097-1111)
		f := newFixture(t, nil)
		f.setLoadout(1, f.mod("onlyInA.txt", "A content", 1))
		f.sync(1)
		if err := f.ss.MarkSwitchInProgress(f.ctx, installationID, 99); err != nil {
			t.Fatal(err)
		}
		rep := f.sync(1) // loadout 99 unknown → marker cleared, normal sync
		if id, ok := f.marker(); ok {
			t.Errorf("marker for deleted loadout must be cleared, still %d", id)
		}
		if got := f.readDisk("onlyInA.txt"); got != "A content" {
			t.Errorf("normal sync broke: %q", got)
		}
		_ = rep
	})
}

// ---------------------------------------------------------------------------
// 4. Case-variant conflicts
//    (T/CaseVariantPathConflictTests.cs:38 — one winner by priority;
//    canonicalizer E2E per T/CaseCanonicalizerTests.cs:42)
// ---------------------------------------------------------------------------

func TestScenarioCaseVariantConflict(t *testing.T) {
	// part 1 — tree-level: two casings, ONE node, priority decides
	// (the Fallout 4 570-duplicate bug class, Synchronizer.sql:136-147)
	tr := executor.BuildTree(nil, nil, []executor.DesiredFile{
		{Path: "Data/Shared.dds", Layer: executor.LayerMod, Priority: 1, Seq: 1, Hash: "h1", Size: 2},
		{Path: "data/shared.dds", Layer: executor.LayerMod, Priority: 2, Seq: 2, Hash: "h2", Size: 2},
	})
	if tr.Len() != 1 {
		t.Fatalf("case variants produced %d nodes, want 1", tr.Len())
	}
	if got := tr.Get("data/shared.dds").Loadout.Hash; got != "h2" {
		t.Errorf("winner = %s, want h2 (priority 2)", got)
	}

	// part 2 — E2E: extraction folds into the on-disk directory casing
	f := newFixture(t, nil)
	f.writeDisk("Plugins/readme.txt", "existing dir pins the casing")
	f.setLoadout(1, f.mod("plugins/helper.dat", "dll-bytes", 1))
	rep := f.sync(1)
	if rep.Extracted != 1 {
		t.Fatalf("report = %+v", rep)
	}
	if !f.diskExists("Plugins/helper.dat") {
		t.Error("file must land in the EXISTING Plugins/ casing")
	}
	sawRemap := false
	for _, w := range rep.Warnings {
		if w.Kind == executor.WarnKindCaseRemap {
			sawRemap = true
		}
	}
	if !sawRemap {
		t.Errorf("case remap must be reported: %+v", rep.Warnings)
	}
	// and the rewrite cannot desync the state (CaseCanonicalizer.cs:20-24):
	// the next scan sees Plugins/helper.dat, joins fold case → steady
	quiet(t, f.sync(1), "steady state across case remap")
	f.snapshot("case-variant-conflict")
}

// ---------------------------------------------------------------------------
// 5. Loadout swap A→B (no vanilla round-trip)
//    (T/GeneralLoadoutManagementTests.cs:291 SwappingLoadoutsDoesNotLeak-
//    Files, :353 SwitchingLoadoutsDoesNotRewriteSharedFiles, :399
//    SwitchingLoadoutsOverwritesFilesThatDiffer; fast path MAIN:1134-1152)
// ---------------------------------------------------------------------------

func TestScenarioLoadoutSwap(t *testing.T) {
	f := newFixture(t, nil)
	sharedHash := f.archived("S") // same content in both loadouts → same hash
	f.setLoadout(1,
		f.modWithHash("shared.txt", sharedHash, "S", 1),
		f.mod("onlyA.txt", "A", 1),
		f.mod("diff.txt", "from A", 1),
	)
	f.setLoadout(2,
		f.modWithHash("shared.txt", sharedHash, "S", 1),
		f.mod("onlyB.txt", "B2", 1),
		f.mod("diff.txt", "from B", 1),
	)

	f.sync(1)
	sharedMtime := f.mtime("shared.txt")

	// an external file ingested into A must not leak into B's session
	f.writeDisk("leak.txt", "leak")
	if rep := f.sync(1); rep.Ingested != 1 {
		t.Fatalf("leak ingest: %+v", rep)
	}

	// swap to B through Synchronize — exercises the fast path: outgoing
	// ingested first, then a pure A→B switch (no vanilla round-trip)
	f.sync(2)
	if !f.mtime("shared.txt").Equal(sharedMtime) {
		t.Error("shared identical file was rewritten during the swap — the A→B diff must leave it alone (:384-390)")
	}
	if got := f.readDisk("diff.txt"); got != "from B" {
		t.Errorf("differing file not overwritten: %q (:430-431)", got)
	}
	if f.diskExists("onlyA.txt") || !f.diskExists("onlyB.txt") {
		t.Error("swap did not exchange the exclusive files")
	}
	if f.diskExists("leak.txt") {
		t.Error("A's ingested external file leaked into B's session (:291-)")
	}
	if id, ok := f.lastSynced(); !ok || id != 2 {
		t.Errorf("last synced = %d/%v, want 2", id, ok)
	}
	if id, ok := f.marker(); ok {
		t.Errorf("marker left set: %d", id)
	}

	// swap back: A's override restores leak.txt; shared.txt was NEVER
	// rewritten in either direction
	f.sync(1)
	if got := f.readDisk("leak.txt"); got != "leak" {
		t.Errorf("leak.txt not restored when returning to A: %q", got)
	}
	if !f.mtime("shared.txt").Equal(sharedMtime) {
		t.Error("shared file rewritten on the way back")
	}
	if got := f.readDisk("diff.txt"); got != "from A" {
		t.Errorf("diff.txt = %q, want from A", got)
	}
	if !f.diskExists("onlyA.txt") || f.diskExists("onlyB.txt") {
		t.Error("exclusive files not exchanged on the way back")
	}
	f.snapshot("loadout-swap")
}

// ---------------------------------------------------------------------------
// 6. Reset to vanilla
//    (MAIN:1580-1628 ResetToOriginalGameState — faked prev :1618-1621,
//    no-loadout mode :726-752, last-synced retraction :767-771)
// ---------------------------------------------------------------------------

func TestScenarioResetToVanilla(t *testing.T) {
	f := newFixture(t, nil)
	f.versionKnown = true
	core := f.game("GameData/core.dat", "core-v1")
	f.setLoadout(1, core, f.mod("mods/m.esp", "mod content", 1))
	f.sync(1)
	if !f.diskExists("GameData/core.dat") || !f.diskExists("mods/m.esp") {
		t.Fatal("deploy failed")
	}

	// user noise: an edited mod file + junk (neither may be ingested —
	// reset fakes prev=disk so nothing signatures as a user edit)
	f.writeDisk("mods/m.esp", "edited")
	f.writeDisk("junk.tmp", "junk")
	gcBefore := f.gcCalls

	rep := f.reset(core) // desired = game files only
	if rep.Deleted != 2 {
		t.Errorf("reset report = %+v, want exactly 2 deletes (mod file + junk)", rep)
	}
	if rep.Ingested != 0 || rep.Reified != 0 || rep.Adapted != 0 {
		t.Errorf("reset must not mutate loadout state: %+v (MAIN:726-752)", rep)
	}
	if got := f.readDisk("GameData/core.dat"); got != "core-v1" {
		t.Errorf("game file damaged: %q", got)
	}
	if f.diskExists("mods/m.esp") || f.diskExists("junk.tmp") {
		t.Error("non-vanilla files must be gone")
	}
	if !f.casHas("edited") || !f.casHas("junk") {
		t.Error("backup-before-delete violated: deleted content missing from the CAS (D8 non-negotiable)")
	}
	if f.dirExists("mods") {
		t.Error("empty mods/ directory must be cleaned post-commit (MAIN:125-182)")
	}
	if id, ok := f.lastSynced(); ok {
		t.Errorf("last-synced must be retracted, got %d", id)
	}
	if f.gcCalls != gcBefore {
		t.Error("reset must NOT trigger GC (MAIN:780-783 — no GC call on the installation path)")
	}
	if ovs := f.overrides(1); len(ovs) != 0 {
		t.Errorf("reset created overrides: %+v", ovs)
	}
	f.snapshot("reset-to-vanilla")
}

// ---------------------------------------------------------------------------
// 7. Vanished-files guard (mass-delete refusal)
//    (MAIN:1174-1190 GuardAgainstVanishedGameFiles)
// ---------------------------------------------------------------------------

func TestScenarioVanishedFilesGuard(t *testing.T) {
	f := newFixture(t, nil)
	f.versionKnown = true // hashdb knows this install's version...
	f.setLoadout(1, f.mod("m.esp", "x", 1))
	f.writeDisk("existing.txt", "keep")

	// ...but the desired state resolved ZERO game files ⇒ refuse before
	// anything is deleted ("Proceeding would delete every vanilla game
	// file on disk", :1185-1189)
	err := f.syncErr(1)
	if !errors.Is(err, executor.ErrVanishedGameFiles) {
		t.Fatalf("err = %v, want ErrVanishedGameFiles", err)
	}
	if got := f.readDisk("existing.txt"); got != "keep" {
		t.Errorf("disk touched despite the guard: %q", got)
	}
	if n := f.revisions(); n != 0 {
		t.Errorf("guard must fire before any journal revision, got %d", n)
	}
	if id, ok := f.marker(); ok {
		t.Errorf("marker set despite the guard: %d", id)
	}

	// unknown version ⇒ zero game files are legitimate (:1179-1183)
	f.versionKnown = false
	if rep := f.sync(1); rep.Extracted != 1 {
		t.Errorf("unknown-version sync should proceed: %+v", rep)
	}
}

// ---------------------------------------------------------------------------
// 8. Executable-in-use typed error
//    (SynchronizerService.cs:100 + :287-327 — thrown BEFORE any sync work)
// ---------------------------------------------------------------------------

func TestScenarioExecutableInUse(t *testing.T) {
	probeCalls := 0
	f := newFixture(t, func(d *executor.Deps) {
		d.MainExecutable = "bin/game"
		d.ProbeInUse = func(string) (bool, error) { probeCalls++; return true, nil }
	})
	f.setLoadout(1, f.mod("m.esp", "x", 1))

	err := f.syncErr(1)
	if !errors.Is(err, executor.ErrExecutableInUse) {
		t.Fatalf("err = %v, want ErrExecutableInUse", err)
	}
	if probeCalls != 1 {
		t.Errorf("probe calls = %d, want exactly 1 (gate before everything)", probeCalls)
	}
	if f.revisions() != 0 || f.diskExists("m.esp") {
		t.Error("no work may happen while the executable is in use")
	}
	rows, err := f.ds.Load(f.ctx, installationID)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 0 {
		t.Error("the disk must not even be scanned while the executable is in use")
	}

	// probe clears → the sync proceeds
	f2 := newFixture(t, func(d *executor.Deps) {
		d.MainExecutable = "bin/game"
		d.ProbeInUse = func(string) (bool, error) { return false, nil }
	})
	f2.setLoadout(1, f2.mod("m.esp", "x", 1))
	if rep := f2.sync(1); rep.Extracted != 1 {
		t.Errorf("idle-game sync should proceed: %+v", rep)
	}
}

// ---------------------------------------------------------------------------
// 9. Deleted-file reification
//    (T/GeneralLoadoutManagementTests.cs:435 DeletedFilesStayDeletedWhen-
//    ModIsReenabled; signature xAA_xXX_iG → AddReifiedDelete,
//    ActionMapping.cs:63; entity MAIN:807-853)
// ---------------------------------------------------------------------------

func TestScenarioDeletedFileReification(t *testing.T) {
	f := newFixture(t, nil)
	f.versionKnown = true
	// TWO game files (the C# suite runs against a whole stubbed game tree):
	// reifying every game file would legitimately trip the vanished-files
	// guard — one surviving Game node keeps the read path proven consistent
	core := f.game("GameData/core.dat", "core")
	extra := f.game("GameData/extra.dat", "extra")
	f.setLoadout(1, core, extra)
	f.sync(1)
	if !f.diskExists("GameData/core.dat") || !f.diskExists("GameData/extra.dat") {
		t.Fatal("game files not deployed")
	}

	// user deletes a file the loadout still wants → the deletion is
	// promoted into the loadout instead of being fought
	f.remove("GameData/core.dat")
	rep := f.sync(1)
	if rep.Reified != 1 {
		t.Errorf("report = %+v, want exactly 1 reified delete", rep)
	}
	if rep.Extracted != 0 {
		t.Error("the user's deletion must NOT be re-extracted away")
	}
	if f.diskExists("GameData/core.dat") {
		t.Error("file resurrected despite reification")
	}
	ovs := f.overrides(1)
	if len(ovs) != 1 || ovs[0].Kind != syncstate.KindReifiedDelete ||
		ovs[0].Path != "GameData/core.dat" || ovs[0].Reason != "Reified delete" {
		t.Fatalf("reified-delete entity wrong: %+v (MAIN:838-851)", ovs)
	}

	// steady state: the layer-2 delete wins resolution → no node → quiet,
	// and the file STAYS deleted (:517 DeletedFilesStayDeleted)
	quiet(t, f.sync(1), "steady state after reification")
	if f.diskExists("GameData/core.dat") {
		t.Error("deleted file resurrected on a later sync")
	}
	// deleting twice is a no-op (MAIN:829-830)
	if rep := f.sync(1); rep.Reified != 0 {
		t.Errorf("delete-of-a-delete must be a no-op: %+v", rep)
	}
	f.snapshot("deleted-file-reification")
}

// ---------------------------------------------------------------------------
// 10. Empty-directory cleanup
//     (T/SynchronizerUnitTests.cs:24 EmptyFoldersAreRemovedWhenSwitching-
//     Loadouts [issue 2077], :50 EmptyChildFoldersDontDeleteNonEmptyParents
//     [issue 1925]; CleanDirectories MAIN:125-182)
// ---------------------------------------------------------------------------

func TestScenarioEmptyDirCleanup(t *testing.T) {
	t.Run("fully emptied trees are removed", func(t *testing.T) {
		f := newFixture(t, nil)
		f.setLoadout(1, f.mod("a/b/nested.txt", "n", 1))
		f.sync(1)
		if !f.dirExists("a/b") {
			t.Fatal("deploy did not create the tree")
		}
		f.setLoadout(2) // empty loadout
		f.sync(2)
		if f.diskExists("a/b/nested.txt") {
			t.Error("file survived the switch to an empty loadout")
		}
		if f.dirExists("a/b") || f.dirExists("a") {
			t.Error("directories left empty by deletions must be cleaned (:24-45)")
		}
	})

	t.Run("non-empty parents survive", func(t *testing.T) {
		f := newFixture(t, nil)
		f.setLoadout(1,
			f.mod("a/b/c/grandchild.txt", "g", 1),
			f.mod("a/parent.txt", "p", 1),
		)
		f.sync(1)
		f.setLoadout(2, f.mod("a/parent.txt", "p", 1))
		f.sync(2)
		if f.dirExists("a/b/c") || f.dirExists("a/b") {
			t.Error("emptied child directories must be removed (:82-89)")
		}
		if !f.dirExists("a") || f.readDisk("a/parent.txt") != "p" {
			t.Error("a non-empty parent must never be deleted (issue 1925)")
		}
	})
}

// ---------------------------------------------------------------------------
// 11. Intrinsic files (plugins.txt hook)
//     (MAIN:569-599 Write/Adapt — verified to touch NO disk state, so the
//     faithful steady state cycles Write/Adapt via the table: xxx→Write
//     :38, Axx→Adapt :85, AAx→Write :124, ABx→Adapt :157)
// ---------------------------------------------------------------------------

func TestScenarioIntrinsicPlugins(t *testing.T) {
	f := newFixture(t, nil)
	plugins := &fakeIntrinsic{content: "*ModA.esp\n"}
	f.intrinsics["plugins.txt"] = plugins
	f.rebuild(nil)
	f.setLoadout(1,
		executor.DesiredFile{Path: "plugins.txt", Layer: executor.LayerIntrinsic},
		f.mod("ModA.esp", "plugin-bytes", 1),
	)

	// sync 1: missing on disk → xxx_xxx_iI → WriteIntrinsic
	rep := f.sync(1)
	if rep.IntrinsicsWritten != 1 || rep.Extracted != 1 {
		t.Fatalf("first sync report = %+v", rep)
	}
	if got := f.readDisk("plugins.txt"); got != "*ModA.esp\n" {
		t.Errorf("written intrinsic = %q", got)
	}
	for _, p := range f.appliedPaths() {
		if p == "plugins.txt" {
			t.Error("WriteIntrinsic must NOT record applied state (MAIN:569-584 verified — the next scan discovers it)")
		}
	}

	// sync 2: the scan discovered it (disk=X, prev absent) → Axx_xxx_iI →
	// AdaptLoadout
	rep = f.sync(1)
	if rep.Adapted != 1 || rep.IntrinsicsWritten != 0 {
		t.Errorf("second sync report = %+v, want exactly 1 adapt", rep)
	}
	if len(plugins.ingested) != 1 || plugins.ingested[0] != "*ModA.esp\n" {
		t.Errorf("adapt ingested %q, want the written content", plugins.ingested)
	}

	// sync 3: disk == prev now → AAx_xxx_iI → WriteIntrinsic (deterministic
	// regeneration is the table-mandated steady state)
	rep = f.sync(1)
	if rep.IntrinsicsWritten != 1 || rep.Adapted != 0 {
		t.Errorf("third sync report = %+v, want exactly 1 intrinsic write", rep)
	}

	// user edit → ABx_xxx_iI → AdaptLoadout with the edited content
	f.writeDisk("plugins.txt", "*ModA.esp\n*UserAdded.esp\n")
	rep = f.sync(1)
	if rep.Adapted != 1 {
		t.Errorf("edit sync report = %+v, want 1 adapt", rep)
	}
	last := plugins.ingested[len(plugins.ingested)-1]
	if !strings.Contains(last, "UserAdded") {
		t.Errorf("adapt must see the user's content: %q", last)
	}
	if rep.Extracted != 0 || rep.Deleted != 0 {
		t.Error("intrinsic handling must never extract or delete (ActionSanityChecks :45-50)")
	}
	f.snapshot("intrinsic-plugins")
}

// ---------------------------------------------------------------------------
// 12. Backup cap with delete-downgrade
//     (MAIN:39-48 MaximumBackupSize=5GB, :1361-1414 smallest-first
//     retention + the pure-deletion downgrade :1397-1400)
// ---------------------------------------------------------------------------

func TestScenarioBackupCapDowngrade(t *testing.T) {
	f := newFixture(t, func(d *executor.Deps) { d.MaxBackupSize = 10 }) // bytes — force the cap
	// doom.txt was deployed by a prior apply whose CAS blob is GONE
	// (archive-store loss — the only way a BackupFile candidate is
	// unarchived for a file the loadout already knew): fabricated prior
	// state, disk + disk_state + applied_state + last-synced marker
	f.fakePriorApply(1, map[string]string{"doomed.txt": "doomed content long"})

	// the loadout drops doomed (→ Backup|Delete, 19B unarchived) while a
	// small external file arrives (→ Backup|Ingest, 4B): batch 23 > cap 10
	f.setLoadout(1)
	f.writeDisk("small.txt", "tiny")
	rep := f.sync(1)

	// smallest first: small.txt (4B) fits, doomed.txt (19B) does not →
	// its pure deletion DOWNGRADES to leave-on-disk (the only copy would
	// otherwise be destroyed unrestorable — MAIN:1383-1388 rationale)
	if !f.diskExists("doomed.txt") {
		t.Error("unrestorable file was deleted despite the cap — the downgrade must strip DeleteFromDisk (:1397-1400)")
	}
	if got := f.readDisk("small.txt"); got != "tiny" {
		t.Errorf("small external file mishandled: %q", got)
	}
	if rep.Ingested != 1 || rep.BackedUp != 1 || rep.Deleted != 0 {
		t.Errorf("report = %+v, want 1 ingest + 1 backup + 0 deletes", rep)
	}
	sawCap := false
	for _, w := range rep.Warnings {
		if w.Kind == executor.WarnKindBackupCap && w.Path == "doomed.txt" {
			sawCap = true
		}
	}
	if !sawCap {
		t.Errorf("cap skip must warn (:1405-1413): %+v", rep.Warnings)
	}
	ovs := f.overrides(1)
	if len(ovs) != 1 || ovs[0].Path != "small.txt" {
		t.Errorf("overrides = %+v, want only small.txt", ovs)
	}
	f.snapshot("backup-cap-downgrade")
}

// ---------------------------------------------------------------------------
// Cross-cutting: diff preview + should-sync (MAIN:1215-1313)
// ---------------------------------------------------------------------------

func TestScenarioDiffPreview(t *testing.T) {
	f := newFixture(t, nil)
	f.setLoadout(1, f.mod("keep.txt", "k", 1), f.mod("mod.txt", "m", 1))
	f.sync(1)

	// pending changes: remove mod.txt from the loadout, add an external
	// file, and edit keep.txt? — no: keep it to removal + addition so the
	// projection is unambiguous
	f.setLoadout(1, f.mod("keep.txt", "k", 1))
	f.writeDisk("new.txt", "n")

	entries, err := f.exec.DiffToDisk(f.ctx, f.request(1))
	if err != nil {
		t.Fatalf("DiffToDisk: %v", err)
	}
	byPath := map[string]string{}
	for _, e := range entries {
		byPath[e.Path] = e.Change.String()
	}
	if byPath["mod.txt"] != "Removed" {
		t.Errorf("mod.txt = %q, want Removed", byPath["mod.txt"])
	}
	if byPath["keep.txt"] != "None" {
		t.Errorf("keep.txt = %q, want None", byPath["keep.txt"])
	}
	// new.txt was written AFTER the last scan: the diff reads the persisted
	// last-scanned state (SynchronizerService.cs:51-63 — no re-hash in the
	// preview path), so unscanned files legitimately do not appear until
	// the next re-index
	if _, ok := byPath["new.txt"]; ok {
		t.Error("unscanned external file must not appear in the diff — the preview reads the last scan")
	}

	// the preview must not execute anything
	if !f.diskExists("mod.txt") {
		t.Error("DiffToDisk deleted a file — it must be read-only")
	}
	if ovs := f.overrides(1); len(ovs) != 0 {
		t.Errorf("DiffToDisk mutated loadout state: %+v", ovs)
	}

	// ShouldSynchronize agrees with the diff
	need, err := f.exec.ShouldSynchronize(f.ctx, f.request(1))
	if err != nil {
		t.Fatal(err)
	}
	if !need {
		t.Error("pending removal must report ShouldSynchronize = true")
	}
	f.sync(1)
	need, err = f.exec.ShouldSynchronize(f.ctx, f.request(1))
	if err != nil {
		t.Fatal(err)
	}
	if need {
		// the ingested external file keeps the tree non-quiet? no — after
		// the apply, disk == prev == desired everywhere → false
		t.Error("applied state must report ShouldSynchronize = false")
	}
}

// ---------------------------------------------------------------------------
// Cross-cutting: warning paths end-to-end
//    (xxA_xxx_iL → WarnOfUnableToExtract ActionMapping.cs:40;
//    ABC_xxx_iL → WarnOfConflict :212 — user edit collides with mod update)
// ---------------------------------------------------------------------------

func TestScenarioWarnPaths(t *testing.T) {
	t.Run("unable to extract", func(t *testing.T) {
		f := newFixture(t, nil)
		// a desired mod file whose content never reached the archive store
		// (failed download, pruned CAS): the sync must warn, not fail
		f.seq++
		ghost := executor.DesiredFile{
			Path: "mods/ghost.esp", Layer: executor.LayerMod, Priority: 1, Seq: f.seq,
			Hash: "0000000000000000000000000000000000000000000000000000000000000000",
			Size: 7,
		}
		f.setLoadout(1, ghost)
		rep := f.sync(1)
		if rep.Extracted != 0 {
			t.Errorf("unarchived file must not extract: %+v", rep)
		}
		found := false
		for _, w := range rep.Warnings {
			if w.Kind == executor.WarnKindUnableToExtract && w.Path == "mods/ghost.esp" {
				found = true
			}
		}
		if !found {
			t.Errorf("missing unable-to-extract warning: %+v", rep.Warnings)
		}
		if f.diskExists("mods/ghost.esp") {
			t.Error("nothing may be written for an unarchived file")
		}
	})

	t.Run("three-way conflict", func(t *testing.T) {
		f := newFixture(t, nil)
		// WarnOfConflict requires ABC_xxx — all three hashes UNARCHIVED
		// (ActionMapping.cs:212-243): when prev or loadout content is
		// restorable from the CAS, the table resolves the state (user edit
		// wins via ingest, or extract replaces) instead of warning. So:
		// fabricated prior applied state (blob lost) + a desired file whose
		// content never reached the archive store + a user edit on disk.
		f.fakePriorApply(1, map[string]string{"mods/both.ini": "prev state"})
		f.writeDisk("mods/both.ini", "user edit")
		f.seq++
		f.setLoadout(1, executor.DesiredFile{
			Path: "mods/both.ini", Layer: executor.LayerMod, Priority: 1, Seq: f.seq,
			Hash: f.hashOf("v2"), Size: 2,
		})
		rep := f.sync(1)

		found := false
		for _, w := range rep.Warnings {
			if w.Kind == executor.WarnKindConflict && w.Path == "mods/both.ini" {
				found = true
			}
		}
		if !found {
			t.Errorf("missing conflict warning: %+v", rep.Warnings)
		}
		// the sync must not touch the contested file
		if got := f.readDisk("mods/both.ini"); got != "user edit" {
			t.Errorf("conflicted file was modified: %q (WarnOfConflict changes nothing)", got)
		}
		if rep.Deleted != 0 || rep.Extracted != 0 || rep.Ingested != 0 || rep.BackedUp != 0 {
			t.Errorf("conflicted file must produce no actions: %+v", rep)
		}
	})
}

// ---------------------------------------------------------------------------
// Cross-cutting: deleting an ingested external file retracts its override
//    (T/ExternalChangesTests.cs:92-100 — "after deleting it from disk and
//    syncing, the loadout entry is gone"; reify retracts the conflicting
//    override instead of double-recording, MAIN:833)
// ---------------------------------------------------------------------------

func TestScenarioDeletedOverrideRetracted(t *testing.T) {
	f := newFixture(t, nil)
	f.setLoadout(1)
	f.sync(1)

	f.writeDisk("external/note.txt", "note")
	if rep := f.sync(1); rep.Ingested != 1 {
		t.Fatalf("ingest: %+v", rep)
	}
	if ovs := f.overrides(1); len(ovs) != 1 {
		t.Fatalf("override missing: %+v", ovs)
	}

	// user deletes the ingested file: xAA_xxx_iL → AddReifiedDelete, and
	// since an override exists at the path, reification RETRACTS it — the
	// loadout forgets the file entirely instead of recording a delete
	f.remove("external/note.txt")
	rep := f.sync(1)
	if rep.Reified != 1 {
		t.Errorf("report = %+v, want 1 reify action", rep)
	}
	ovs := f.overrides(1)
	if len(ovs) != 0 {
		t.Errorf("override must be retracted, got %+v (MAIN:833)", ovs)
	}

	// steady: nothing on disk, nothing in prev, nothing desired → quiet
	quiet(t, f.sync(1), "steady state after retraction")
	if f.diskExists("external/note.txt") {
		t.Error("file resurrected")
	}
	f.snapshot("deleted-override-retracted")
}

// ---------------------------------------------------------------------------
// Cross-cutting: case-mismatched replace (the Fallout-4 class on the
// backup/delete side): desired declares "plugins/x.dat", disk carries
// "Plugins/x.dat" → AAB_xxX_iL = Backup|Delete|Extract, where backup and
// delete must use the SCAN's casing (node.DiskPath) and extract folds
// through the canonicalizer. C# uses literal ToAbsolutePath for backup/
// delete — a latent bug on case-sensitive filesystems; the Go port fixes
// it (caught in the 1.4 review pass).
// ---------------------------------------------------------------------------

func TestScenarioCaseMismatchedReplace(t *testing.T) {
	f := newFixture(t, nil)
	// fabricated prior apply: files on disk with their real casing, blobs
	// absent from the CAS (backup candidates)
	f.fakePriorApply(1, map[string]string{
		"Plugins/keep.txt": "keep",
		"Plugins/x.dat":    "v1",
	})
	f.seq++
	f.setLoadout(1,
		// keep.txt anchors the Plugins/ directory (AAA → DoNothing)
		executor.DesiredFile{
			Path: "Plugins/keep.txt", Layer: executor.LayerMod, Priority: 1,
			Seq: f.seq, Hash: f.hashOf("keep"), Size: 4,
		},
		// x.dat declared in LOWERCASE, updated content, archived —
		// disk v1 vs prev v1 vs loadout v2 → AAB_xxX_iL
		f.mod("plugins/x.dat", "v2", 1),
	)

	rep := f.sync(1)
	if rep.BackedUp != 1 || rep.Deleted != 1 || rep.Extracted != 1 {
		t.Fatalf("report = %+v, want 1 backup + 1 delete + 1 extract", rep)
	}
	if !f.casHas("v1") {
		t.Error("the old content must be backed up BEFORE deletion (backup read the wrong casing?)")
	}
	if got := f.readDisk("Plugins/x.dat"); got != "v2" {
		t.Errorf("Plugins/x.dat = %q, want v2 (extract folded into the existing dir casing)", got)
	}
	if f.dirExists("plugins") {
		t.Error("a lowercase plugins/ directory must not be created next to the existing Plugins/")
	}
	if got := f.readDisk("Plugins/keep.txt"); got != "keep" {
		t.Errorf("anchor file damaged: %q", got)
	}
	// steady state: the join folds case — no flip-flop, no re-extract
	quiet(t, f.sync(1), "steady state after case-mismatched replace")
	f.snapshot("case-mismatched-replace")
}

// ---------------------------------------------------------------------------
// Cross-cutting: executable permissions on extract (MAIN:919-930)
// ---------------------------------------------------------------------------

func TestScenarioExtractPermissions(t *testing.T) {
	f := newFixture(t, nil)
	f.setLoadout(1,
		f.mod("bin/launcher.sh", "#!/bin/sh\n", 1),
		f.mod("bin/tool", "ELF-ish", 1), // extensionless → executable
		f.mod("data/readme.txt", "doc", 1),
	)
	f.sync(1)
	if perm := f.perms("bin/launcher.sh"); perm != 0o755 {
		t.Errorf("launcher.sh perms = %o, want 0755 (.sh is in the C# exec list)", perm)
	}
	if perm := f.perms("bin/tool"); perm != 0o755 {
		t.Errorf("extensionless tool perms = %o, want 0755 (\"\" is in the C# exec list)", perm)
	}
	if perm := f.perms("data/readme.txt"); perm != 0o644 {
		t.Errorf("readme.txt perms = %o, want 0644", perm)
	}
}
