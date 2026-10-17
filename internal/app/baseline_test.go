// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/domain/loadout"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/store/cas"
)

// writeGameFile fabricates a game-folder file (the "shipped" content).
func writeGameFile(t *testing.T, gameDir, rel, content string) {
	t.Helper()
	p := filepath.Join(gameDir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func shaHex(content string) string {
	h := sha256.Sum256([]byte(content))
	return hex.EncodeToString(h[:])
}

// TestBaselineAdoptionFirstSync — the wave-1 hashdb substitute: the first
// sync adopts the pristine game folder as layer 0 (game files are NOT
// ingested as external changes, no CAS duplication), mods deploy over it,
// and the modded-over game file's original is archived for reset.
func TestBaselineAdoptionFirstSync(t *testing.T) {
	ctx := context.Background()
	svc, gameDir, instID := launchFixture(t)

	writeGameFile(t, gameDir, "Data/game.dat", "game content v1")
	writeGameFile(t, gameDir, "engine.bin", "engine bytes")

	hexMod := archiveMod(t, svc, "modded content")
	hexNew := archiveMod(t, svc, "new mod file")
	l, err := svc.Loadouts.Create(ctx, instID, "Main")
	if err != nil {
		t.Fatal(err)
	}
	g, err := svc.Loadouts.AddModGroup(ctx, l.ID, "TestMod")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Loadouts.CreateItemWithFiles(ctx, g.ID, "mod", []loadout.NewFile{
		{TargetPath: "Data/game.dat", SHA256: hexMod, Size: 14},
		{TargetPath: "Data/newmod.dat", SHA256: hexNew, Size: 12},
	}); err != nil {
		t.Fatal(err)
	}

	rep, err := svc.SyncLoadout(ctx, l.ID)
	if err != nil {
		t.Fatalf("first sync: %v", err)
	}

	// the game folder was adopted, NOT ingested
	if rep.Ingested != 0 {
		t.Errorf("first sync ingested %d file(s) — the baseline must adopt game files, not override them", rep.Ingested)
	}
	ovs, err := loadout.NewOverrideStore(svc.Loadouts).List(ctx, l.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(ovs) != 0 {
		t.Errorf("overrides after first sync = %+v, want none (no whole-game ingest)", ovs)
	}
	if has, err := svc.SyncState.HasBaseline(ctx, instID); err != nil || !has {
		t.Errorf("baseline adopted = %v, %v; want true", has, err)
	}

	// the mod deployed over the baseline
	if rep.Extracted != 2 {
		t.Errorf("extracted = %d, want 2 (modded game.dat + new file)", rep.Extracted)
	}
	got, err := os.ReadFile(filepath.Join(gameDir, "Data", "game.dat"))
	if err != nil || string(got) != "modded content" {
		t.Errorf("Data/game.dat = %q, %v; want the mod content", got, err)
	}
	if _, err := os.Stat(filepath.Join(gameDir, "Data", "newmod.dat")); err != nil {
		t.Errorf("new mod file not deployed: %v", err)
	}
	// untouched game file is quiet
	got, err = os.ReadFile(filepath.Join(gameDir, "engine.bin"))
	if err != nil || string(got) != "engine bytes" {
		t.Errorf("engine.bin = %q, %v; want untouched", got, err)
	}
	// the ORIGINAL game.dat content was archived before the mod overwrote
	// it — the reset/restore cycle depends on it
	if !svc.app.CAS.Exists(cas.Hash(shaHex("game content v1"))) {
		t.Error("the original game.dat content must be archived (BackupFile) before the mod extract")
	}

	// steady state: quiet
	rep2, err := svc.SyncLoadout(ctx, l.ID)
	if err != nil {
		t.Fatalf("second sync: %v", err)
	}
	if rep2.Extracted != 0 || rep2.Ingested != 0 || rep2.Deleted != 0 || rep2.BackedUp != 0 {
		t.Errorf("steady state = %+v, want quiet", rep2)
	}
}

// TestResetRestoresBaseline — reset-to-vanilla with a baseline: deployed
// mods removed, modded-over game files RESTORED from their archived
// originals, untouched game files stay quiet.
func TestResetRestoresBaseline(t *testing.T) {
	ctx := context.Background()
	svc, gameDir, instID := launchFixture(t)

	writeGameFile(t, gameDir, "Data/game.dat", "game content v1")
	writeGameFile(t, gameDir, "engine.bin", "engine bytes")
	hexMod := archiveMod(t, svc, "modded content")
	l, _ := svc.Loadouts.Create(ctx, instID, "")
	g, _ := svc.Loadouts.AddModGroup(ctx, l.ID, "Mod")
	if _, err := svc.Loadouts.CreateItemWithFiles(ctx, g.ID, "mod", []loadout.NewFile{
		{TargetPath: "Data/game.dat", SHA256: hexMod, Size: 14},
		{TargetPath: "Data/newmod.dat", SHA256: shaHex("new mod file"), Size: 12},
	}); err != nil {
		// archive the second file's content too
		t.Fatal(err)
	}
	archiveMod(t, svc, "new mod file")
	if _, err := svc.SyncLoadout(ctx, l.ID); err != nil {
		t.Fatal(err)
	}

	rep, err := svc.ResetInstallation(ctx, instID)
	if err != nil {
		t.Fatalf("reset: %v", err)
	}
	// the modded game file is restored to baseline content
	got, err := os.ReadFile(filepath.Join(gameDir, "Data", "game.dat"))
	if err != nil || string(got) != "game content v1" {
		t.Errorf("after reset Data/game.dat = %q, %v; want the baseline content restored", got, err)
	}
	// the pure mod file is deleted (backed up first)
	if _, err := os.Stat(filepath.Join(gameDir, "Data", "newmod.dat")); err == nil {
		t.Error("pure mod file survived the reset")
	}
	if rep.Deleted < 1 {
		t.Errorf("reset report = %+v, want the mod file deleted", rep)
	}
	// untouched game file stays
	got, err = os.ReadFile(filepath.Join(gameDir, "engine.bin"))
	if err != nil || string(got) != "engine bytes" {
		t.Errorf("engine.bin after reset = %q, %v; baseline game files must survive", got, err)
	}
}

// TestGameUpdateIngestsThenRebaseline — a game update diverges from the
// baseline: without the hashdb an update is indistinguishable from a user
// edit, so the ABB_iG table row INGESTS it (preserved as an override,
// never restored-over). Rebaseline adopts the new version AND prunes the
// now-redundant overrides (the ReprocessOverrides micro-slice), returning
// to quiet steady state.
func TestGameUpdateIngestsThenRebaseline(t *testing.T) {
	ctx := context.Background()
	svc, gameDir, instID := launchFixture(t)

	writeGameFile(t, gameDir, "engine.bin", "engine v1")
	l, _ := svc.Loadouts.Create(ctx, instID, "")
	if _, err := svc.SyncLoadout(ctx, l.ID); err != nil { // adopts baseline
		t.Fatal(err)
	}

	// the game updates itself on disk
	writeGameFile(t, gameDir, "engine.bin", "engine v2 UPDATED")
	rep, err := svc.SyncLoadout(ctx, l.ID)
	if err != nil {
		t.Fatalf("sync after update: %v", err)
	}
	if rep.Ingested != 1 {
		t.Errorf("report = %+v, want the updated file ingested (ABB_iG — an update is a user edit without the hashdb)", rep)
	}
	got, _ := os.ReadFile(filepath.Join(gameDir, "engine.bin"))
	if string(got) != "engine v2 UPDATED" {
		t.Errorf("engine.bin = %q — syncs must NEVER restore stale baseline content over an update", got)
	}
	ovs, _ := loadout.NewOverrideStore(svc.Loadouts).List(ctx, l.ID)
	if len(ovs) != 1 || ovs[0].Path != "engine.bin" {
		t.Fatalf("overrides = %+v, want the ingested update", ovs)
	}

	// rebaseline adopts the update and prunes the redundant override
	n, err := svc.Rebaseline(ctx, instID)
	if err != nil {
		t.Fatalf("rebaseline: %v", err)
	}
	if n != 1 {
		t.Errorf("rebaseline adopted %d files, want 1", n)
	}
	ovs2, _ := loadout.NewOverrideStore(svc.Loadouts).List(ctx, l.ID)
	if len(ovs2) != 0 {
		t.Errorf("overrides after rebaseline = %+v, want the redundant one pruned", ovs2)
	}

	// quiet steady state — and the guard is happy (the file resolves from
	// the game layer again, no override shadow)
	rep2, err := svc.SyncLoadout(ctx, l.ID)
	if err != nil {
		t.Fatalf("post-rebaseline sync: %v", err)
	}
	if len(rep2.Warnings) != 0 || rep2.Extracted != 0 || rep2.Ingested != 0 || rep2.Deleted != 0 {
		t.Errorf("post-rebaseline sync = %+v, want quiet", rep2)
	}
}

// TestFirstSyncReportReflectsAdoptionScan — the first sync's report must
// describe the work it actually did. Baseline adoption performs the real
// cold index (hashes every file) and then warms disk_state, so the
// executor's own scan (whose stats used to be the only ones reported)
// reuses everything and the report showed hashed:0/all-reused on the single
// most expensive sync a user ever runs. Services.mergeAdoption folds the
// adoption scan in; this pins it.
func TestFirstSyncReportReflectsAdoptionScan(t *testing.T) {
	ctx := context.Background()
	svc, gameDir, instID := launchFixture(t)

	writeGameFile(t, gameDir, "Data/game.dat", "game content v1")
	writeGameFile(t, gameDir, "engine.bin", "engine bytes")

	l, err := svc.Loadouts.Create(ctx, instID, "")
	if err != nil {
		t.Fatal(err)
	}

	rep, err := svc.SyncLoadout(ctx, l.ID) // adopts the baseline
	if err != nil {
		t.Fatalf("first sync: %v", err)
	}
	// adoption IS the cold index: both files hashed, none reused
	if rep.Index.Files != 2 || rep.Index.Hashed != 2 || rep.Index.Reused != 0 {
		t.Errorf("first-sync index = %+v, want the adoption scan (2 files, 2 hashed, 0 reused)", rep.Index)
	}
	if rep.Index.BytesHashed == 0 {
		t.Errorf("first-sync bytes_hashed = 0, want the adopted bytes counted (real cold index)")
	}
	if rep.Index.Elapsed <= 0 {
		t.Errorf("first-sync index elapsed = %v, want the adoption scan's duration", rep.Index.Elapsed)
	}

	// second sync: no adoption — the executor scan reuses the warm state
	rep2, err := svc.SyncLoadout(ctx, l.ID)
	if err != nil {
		t.Fatalf("second sync: %v", err)
	}
	if rep2.Index.Hashed != 0 || rep2.Index.Reused != 2 {
		t.Errorf("second-sync index = %+v, want warm reuse (0 hashed, 2 reused)", rep2.Index)
	}
}

// TestNoAdoptionAfterFirstApply — adoption is first-sync-only: once
// anything was applied, new external files are ingested as overrides
// (never silently adopted as "game files"). The cmd lifecycle test pins
// the CLI side; this pins the Services condition.
func TestNoAdoptionAfterFirstApply(t *testing.T) {
	ctx := context.Background()
	svc, gameDir, instID := launchFixture(t)
	l, _ := svc.Loadouts.Create(ctx, instID, "")
	if _, err := svc.SyncLoadout(ctx, l.ID); err != nil { // empty dir: nothing adopted
		t.Fatal(err)
	}
	if has, _ := svc.SyncState.HasBaseline(ctx, instID); has {
		t.Error("an empty folder must not create a baseline")
	}
	// NOW a file appears (post-first-apply) → ingest, not adoption
	writeGameFile(t, gameDir, "external.dat", "user data")
	rep, err := svc.SyncLoadout(ctx, l.ID)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Ingested != 1 {
		t.Errorf("report = %+v, want the external file ingested (adoption window closed)", rep)
	}
	if has, _ := svc.SyncState.HasBaseline(ctx, instID); has {
		t.Error("late adoption must not happen — rebaseline is the explicit path")
	}
}
