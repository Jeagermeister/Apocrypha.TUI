// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package app

import (
	"context"
	"testing"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/domain/loadout"
)

// TestBannerlordIgnoredBackup pins that the Bannerlord ignore lists reach
// the sync rules (services wiring of indexer.GameIgnoredBackup): drift in
// base-module data is preserved WITHOUT backup, while a forced manifest name
// and mod files back up (spec: BannerlordLoadoutSynchronizer.cs:98-125;
// table rows Axx_xxx_IL vs Axx_xxx_iL).
func TestBannerlordIgnoredBackup(t *testing.T) {
	ctx := context.Background()
	svc, gameDir, instID := launchFixtureGame(t, 261550)
	l, err := svc.Loadouts.Create(ctx, instID, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SyncLoadout(ctx, l.ID); err != nil { // empty folder: first apply
		t.Fatal(err)
	}

	// external files appear after the first apply (the Axx rows)
	writeGameFile(t, gameDir, "Modules/Native/ModuleData/spcultures.xml", "native data")
	writeGameFile(t, gameDir, "Modules/Native/SubModule.xml", "native manifest")
	writeGameFile(t, gameDir, "Modules/ArenaOverhaul/bin/a.dll", "arena dll")

	rep, err := svc.SyncLoadout(ctx, l.ID)
	if err != nil {
		t.Fatal(err)
	}
	// every drift is preserved — ignore never drops user or game state
	if rep.Ingested != 3 {
		t.Errorf("ingested = %d, want 3 (ignored files are still preserved)", rep.Ingested)
	}
	// only the forced manifest and the mod file back up; base-module data skips
	if rep.BackedUp != 2 {
		t.Errorf("backed up = %d, want 2 (skip Modules/Native data, keep SubModule.xml + mod files)", rep.BackedUp)
	}
	ovs, err := loadout.NewOverrideStore(svc.Loadouts).List(ctx, l.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(ovs) != 3 {
		t.Errorf("overrides = %+v, want all three paths preserved", ovs)
	}
}

// TestFullGameBackupBacksUpIgnoredPaths — the config knob turns the ignore
// lists off (the C# DoFullGameBackup analog): base-module drift backs up like
// any other file.
func TestFullGameBackupBacksUpIgnoredPaths(t *testing.T) {
	ctx := context.Background()
	svc, gameDir, instID := launchFixtureGame(t, 261550)
	svc.app.Config.Settings.FullGameBackup = true
	l, err := svc.Loadouts.Create(ctx, instID, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SyncLoadout(ctx, l.ID); err != nil {
		t.Fatal(err)
	}
	writeGameFile(t, gameDir, "Modules/Native/ModuleData/spcultures.xml", "native data")

	rep, err := svc.SyncLoadout(ctx, l.ID)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Ingested != 1 || rep.BackedUp != 1 {
		t.Errorf("report = %+v, want the base-module file backed up and ingested", rep)
	}
}
