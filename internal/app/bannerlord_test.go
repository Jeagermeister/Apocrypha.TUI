// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package app

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/diagnosis"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/domain/game"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/domain/loadout"
)

// addBannerlordMod installs one module (manifest + one file) into the loadout.
func addBannerlordMod(t *testing.T, svc *Services, loadoutID int64, dir, manifest, extraPath string) {
	t.Helper()
	ctx := context.Background()
	g, err := svc.Loadouts.AddModGroup(ctx, loadoutID, dir)
	if err != nil {
		t.Fatal(err)
	}
	files := []loadout.NewFile{{
		TargetPath: "Modules/" + dir + "/SubModule.xml",
		SHA256:     archiveMod(t, svc, manifest),
		Size:       int64(len(manifest)),
	}}
	if extraPath != "" {
		files = append(files, loadout.NewFile{
			TargetPath: "Modules/" + dir + "/" + extraPath,
			SHA256:     archiveMod(t, svc, "content of "+dir),
			Size:       int64(len("content of " + dir)),
		})
	}
	if _, err := svc.Loadouts.CreateItemWithFiles(ctx, g.ID, dir, files); err != nil {
		t.Fatal(err)
	}
}

// TestBannerlordModulesAndAutoSort — the loadout's module manifests parse
// through the enabled set, and the first order is the dependency auto-sort,
// persisted as the default.
func TestBannerlordModulesAndAutoSort(t *testing.T) {
	ctx := context.Background()
	svc, _, instID := launchFixtureGame(t, 261550)
	l, err := svc.Loadouts.Create(ctx, instID, "Bannerlord")
	if err != nil {
		t.Fatal(err)
	}
	addBannerlordMod(t, svc, l.ID, "ArenaOverhaul", `<Module><Id value="ArenaOverhaul"/>
		<DependedModules><DependedModule Id="Native"/></DependedModules></Module>`, "bin/a.dll")
	addBannerlordMod(t, svc, l.ID, "Bannerlord.ButterLib", butterLibManifestStub, "")
	addBannerlordMod(t, svc, l.ID, "Bannerlord.Harmony", `<Module><Id value="Bannerlord.Harmony"/></Module>`, "")
	addBannerlordMod(t, svc, l.ID, "Native", `<Module><Id value="Native"/></Module>`, "")

	mods, err := svc.bannerlordModules(ctx, l.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(mods) != 4 {
		t.Fatalf("modules = %+v, want 4", mods)
	}
	order, err := svc.bannerlordLoadOrder(ctx, l.ID)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"Bannerlord.Harmony", "Bannerlord.ButterLib", "Native", "ArenaOverhaul"}
	if len(order) != len(want) {
		t.Fatalf("order = %v, want %v", order, want)
	}
	for i := range want {
		if order[i] != want[i] {
			t.Fatalf("order = %v, want %v", order, want)
		}
	}
	so, ok, err := svc.Loadouts.GetSortOrder(ctx, l.ID, sortOrderVarietyBannerlord)
	if err != nil || !ok {
		t.Fatalf("sort order not persisted: %v, %v", ok, err)
	}
	if len(so.Positions) != 4 {
		t.Fatalf("saved positions = %v", so.Positions)
	}
}

// butterLibManifestStub gives the ButterLib constraint shape: Harmony before
// it, and Native after it.
const butterLibManifestStub = `<Module><Id value="Bannerlord.ButterLib"/>
	<DependedModules><DependedModule Id="Bannerlord.Harmony"/></DependedModules>
	<DependedModuleMetadatas>
		<DependedModuleMetadata id="Native" order="LoadAfterThis" version="v1.0.0.*" />
	</DependedModuleMetadatas></Module>`

// TestBannerlordLoadOrderUsesSaved — a saved order that covers the installed
// set wins over the auto-sort (the user edit surface).
func TestBannerlordLoadOrderUsesSaved(t *testing.T) {
	ctx := context.Background()
	svc, _, instID := launchFixtureGame(t, 261550)
	l, err := svc.Loadouts.Create(ctx, instID, "")
	if err != nil {
		t.Fatal(err)
	}
	addBannerlordMod(t, svc, l.ID, "Bannerlord.Harmony", `<Module><Id value="Bannerlord.Harmony"/></Module>`, "")
	addBannerlordMod(t, svc, l.ID, "GameMod", `<Module><Id value="GameMod"/>
		<DependedModules><DependedModule Id="Bannerlord.Harmony"/></DependedModules></Module>`, "")

	manual := []string{"GameMod", "Bannerlord.Harmony"}
	if err := svc.Loadouts.SetSortOrder(ctx, l.ID, sortOrderVarietyBannerlord, manual); err != nil {
		t.Fatal(err)
	}
	got, err := svc.bannerlordLoadOrder(ctx, l.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0] != "GameMod" || got[1] != "Bannerlord.Harmony" {
		t.Fatalf("order = %v, want the saved order", got)
	}
}

// TestBannerlordLoadOrderRecomputesOnSetChange — a saved order for a
// different installed set falls back to the auto-sort.
func TestBannerlordLoadOrderRecomputesOnSetChange(t *testing.T) {
	ctx := context.Background()
	svc, _, instID := launchFixtureGame(t, 261550)
	l, err := svc.Loadouts.Create(ctx, instID, "")
	if err != nil {
		t.Fatal(err)
	}
	addBannerlordMod(t, svc, l.ID, "Bannerlord.Harmony", `<Module><Id value="Bannerlord.Harmony"/></Module>`, "")
	if err := svc.Loadouts.SetSortOrder(ctx, l.ID, sortOrderVarietyBannerlord,
		[]string{"Bannerlord.Harmony", "RemovedMod"}); err != nil {
		t.Fatal(err)
	}

	got, err := svc.bannerlordLoadOrder(ctx, l.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0] != "Bannerlord.Harmony" {
		t.Fatalf("order = %v, want the recomputed order for the current set", got)
	}
}

// TestBannerlordLaunchCarriesModules — a Bannerlord run carries the sorted
// module pin after the caller's arguments (spec: BannerlordRunGameTool.cs).
func TestBannerlordLaunchCarriesModules(t *testing.T) {
	ctx := context.Background()
	svc, _, instID := launchFixtureGame(t, 261550)
	l, err := svc.Loadouts.Create(ctx, instID, "")
	if err != nil {
		t.Fatal(err)
	}
	addBannerlordMod(t, svc, l.ID, "GameMod", `<Module><Id value="GameMod"/>
		<DependedModules><DependedModule Id="Bannerlord.Harmony"/></DependedModules></Module>`, "")
	addBannerlordMod(t, svc, l.ID, "Bannerlord.Harmony", `<Module><Id value="Bannerlord.Harmony"/></Module>`, "")

	var got []string
	svc.Launch = func(_ context.Context, _ int, args []string) error {
		got = append([]string(nil), args...)
		return nil
	}
	if _, err := svc.LaunchInstallation(ctx, instID, l.ID, []string{"--user-arg"}); err != nil {
		t.Fatalf("launch: %v", err)
	}
	want := []string{"--user-arg", "/singleplayer", "_MODULES_*Bannerlord.Harmony*GameMod*_MODULES_"}
	if len(got) != len(want) {
		t.Fatalf("launch args = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("launch args = %v, want %v", got, want)
		}
	}
}

// TestLaunchArgsStayOffOtherGames — only Bannerlord runs gain the module pin.
func TestLaunchArgsStayOffOtherGames(t *testing.T) {
	ctx := context.Background()
	svc, _, instID := launchFixture(t) // Skyrim SE
	l, err := svc.Loadouts.Create(ctx, instID, "")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	svc.Launch = func(_ context.Context, _ int, args []string) error {
		got = append([]string(nil), args...)
		return nil
	}
	if _, err := svc.LaunchInstallation(ctx, instID, l.ID, []string{"--user-arg"}); err != nil {
		t.Fatalf("launch: %v", err)
	}
	if len(got) != 1 || got[0] != "--user-arg" {
		t.Fatalf("launch args = %v, want the caller's args unchanged", got)
	}
}

// TestBannerlordWorkshopDir pins the Workshop content derivation from the
// game path shape.
func TestBannerlordWorkshopDir(t *testing.T) {
	got := bannerlordWorkshopDir("/lib/steamapps/common/Mount & Blade II Bannerlord", "261550")
	want := "/lib/steamapps/workshop/content/261550"
	if got != want {
		t.Fatalf("workshop dir = %q, want %q", got, want)
	}
	if bannerlordWorkshopDir("/opt/games/Bannerlord", "261550") != "" {
		t.Fatal("a non-Steam path must derive no workshop directory")
	}
	if bannerlordWorkshopDir("/lib/steamapps/common/Game", "") != "" {
		t.Fatal("an unknown appid must derive no workshop directory")
	}
}

// TestBannerlordDiagnosticsSeeFolderAndWorkshop — diagnostics see base
// modules in the game folder and flag a Workshop copy that duplicates a
// loadout module id.
func TestBannerlordDiagnosticsSeeFolderAndWorkshop(t *testing.T) {
	ctx := context.Background()
	svc, _, _ := launchFixtureGame(t, 261550)
	root := t.TempDir()
	gameDir := filepath.Join(root, "steamapps", "common", "Mount & Blade II Bannerlord")
	writeGameFile(t, gameDir, "Modules/Native/SubModule.xml", `<Module><Id value="Native"/></Module>`)
	writeGameFile(t, filepath.Join(root, "steamapps", "workshop", "content", "261550", "12345"),
		"SubModule.xml", `<Module><Id value="Bannerlord.Harmony"/></Module>`)

	g := game.BySteamAppID(261550)
	instID, err := svc.Games.Manage(ctx, game.Installation{
		Game: g, Store: game.StoreSteam, StoreID: "261550", Name: g.DisplayName,
		Path: gameDir, TargetOS: game.OSLinux,
	}, g)
	if err != nil {
		t.Fatal(err)
	}
	l, err := svc.Loadouts.Create(ctx, instID, "")
	if err != nil {
		t.Fatal(err)
	}
	addBannerlordMod(t, svc, l.ID, "Bannerlord.Harmony", `<Module><Id value="Bannerlord.Harmony"/></Module>`, "")
	addBannerlordMod(t, svc, l.ID, "GameMod", `<Module><Id value="GameMod"/>
		<DependedModules><DependedModule Id="Native"/></DependedModules></Module>`, "")

	rep := svc.Diagnose(ctx, instID, l.ID)
	var ids []string
	for _, d := range rep.Entries {
		ids = append(ids, d.ID)
	}
	var dup, missing, order bool
	for _, id := range ids {
		switch id {
		case "Apocrypha.Games.MountAndBlade2Bannerlord: 6":
			dup = true
		case "Apocrypha.Games.MountAndBlade2Bannerlord: 1":
			missing = true
		case "Apocrypha.Games.MountAndBlade2Bannerlord: 5":
			order = true
		}
	}
	if !dup {
		t.Fatalf("the Workshop/Nexus duplicate id was not flagged: %v", ids)
	}
	if missing {
		t.Fatalf("Native from the game folder must satisfy GameMod: %v", ids)
	}
	if order {
		t.Fatalf("the auto-sort order must satisfy the rules: %v", ids)
	}
}

// TestBannerlordGameTargetDiagnostic — a mod whose DLL names target another
// game version is flagged (the 2026-11 team tournament crash: a 1.4.5 build
// on game 1.5.7). The game version comes from the game's Version.xml.
func TestBannerlordGameTargetDiagnostic(t *testing.T) {
	ctx := context.Background()
	svc, _, _ := launchFixtureGame(t, 261550)
	root := t.TempDir()
	gameDir := filepath.Join(root, "steamapps", "common", "Mount & Blade II Bannerlord")
	writeGameFile(t, gameDir, "bin/Win64_Shipping_Client/Version.xml",
		"<Version><Singleplayer Value=\"v1.5.7\"/></Version>")
	writeGameFile(t, gameDir, "Modules/OldMod/SubModule.xml",
		`<Module><Id value="OldMod"/><Name value="Old Mod"/></Module>`)
	writeGameFile(t, gameDir, "Modules/OldMod/bin/OldMod.1.4.5.dll", "dll")
	writeGameFile(t, gameDir, "Modules/NewMod/SubModule.xml",
		`<Module><Id value="NewMod"/><Name value="New Mod"/></Module>`)
	writeGameFile(t, gameDir, "Modules/NewMod/bin/NewMod.v1.5.7.dll", "dll")

	g := game.BySteamAppID(261550)
	instID, err := svc.Games.Manage(ctx, game.Installation{
		Game: g, Store: game.StoreSteam, StoreID: "261550", Name: g.DisplayName,
		Path: gameDir, TargetOS: game.OSLinux,
	}, g)
	if err != nil {
		t.Fatal(err)
	}
	l, err := svc.Loadouts.Create(ctx, instID, "")
	if err != nil {
		t.Fatal(err)
	}
	rep := svc.Diagnose(ctx, instID, l.ID)
	var target *diagnosis.Diagnostic
	for i := range rep.Entries {
		if rep.Entries[i].ID == "Apocrypha.Games.MountAndBlade2Bannerlord: 7" {
			target = &rep.Entries[i]
		}
	}
	if target == nil {
		t.Fatalf("the game-target check did not fire: %+v", rep.Entries)
	}
	if !strings.Contains(target.Title, "Old Mod") || !strings.Contains(target.Detail, "1.4.5") {
		t.Fatalf("entry must name the mod and its target: %q / %q", target.Title, target.Detail)
	}
	if strings.Contains(target.Title, "New Mod") {
		t.Fatalf("the 1.5.7 build must stay quiet: %q", target.Title)
	}
}
