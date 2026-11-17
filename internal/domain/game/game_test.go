// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package game

import "testing"

func TestBySteamAppID(t *testing.T) {
	cases := []struct {
		appID   int
		wantID  string
		wantNx  int
		wantMod Module
		wantPF  string
	}{
		{489830, "CreationEngine.SkyrimSE", 1704, ModuleBethesda, "SkyrimSE.exe"}, // spec: SkyrimSE.cs:30-36
		{377160, "CreationEngine.Fallout4", 1151, ModuleBethesda, "Fallout4.exe"}, // spec: Fallout4.cs:30-36,107
		// D17 focus games (nexus ids verified against nexusmods.com tiles)
		{1091500, "RedEngine.Cyberpunk2077", 3333, ModuleGeneric, "bin/x64/Cyberpunk2077.exe"},
		{275850, "HelloGames.NoMansSky", 1634, ModuleGeneric, "Binaries/NMS.exe"},
		{261550, "TaleWorlds.Bannerlord", 3174, ModuleGeneric, "bin/Win64_Shipping_Client/TaleWorlds.MountAndBlade.Launcher.exe"},
		{264710, "Unity.Subnautica", 1155, ModuleBepInEx, "Subnautica.exe"},
	}
	for _, c := range cases {
		g := BySteamAppID(c.appID)
		if g == nil {
			t.Fatalf("BySteamAppID(%d) = nil, want %s", c.appID, c.wantID)
		}
		if g.ID != c.wantID || g.NexusGameID != c.wantNx || g.Module != c.wantMod || g.PrimaryFile != c.wantPF {
			t.Errorf("BySteamAppID(%d) = %+v", c.appID, g)
		}
		if g.DisplayName == "" {
			t.Errorf("BySteamAppID(%d): empty display name", c.appID)
		}
	}
}

func TestBySteamAppIDUnknown(t *testing.T) {
	// detected-but-unmanaged apps stay nil (D9/D17: registry = supported only)
	for _, appID := range []int{1086940 /*BG3*/, 413150 /*Stardew*/, 427520 /*Factorio*/, 0, -1} {
		if g := BySteamAppID(appID); g != nil {
			t.Errorf("BySteamAppID(%d) = %+v, want nil (unregistered)", appID, g)
		}
	}
}

// TestCreationEngineDefsMatchSpec pins the 4.4 registry values to the cited
// C# sites (backlog 4.4): locations, plugin/DLC manifest names, FO4's six DLC
// in release order, the archive cap, script extenders, and the harvested
// stop-pattern config.
func TestCreationEngineDefsMatchSpec(t *testing.T) {
	se := BySteamAppID(489830)
	if se == nil {
		t.Fatal("SkyrimSE missing")
	}
	if se.AppDataDir != "Skyrim Special Edition" || se.PreferencesDir != "Skyrim Special Edition" || se.PluginsFile != "Plugins.txt" {
		t.Errorf("SkyrimSE locations = %q/%q/%q", se.AppDataDir, se.PreferencesDir, se.PluginsFile)
	}
	if se.DlcListFile != "" || len(se.KnownDlc) != 0 {
		t.Errorf("SkyrimSE must ship no DLC manifest: %q %v", se.DlcListFile, se.KnownDlc)
	}
	if se.ScriptExtender != "skse64_loader.exe" {
		t.Errorf("SkyrimSE extender = %q", se.ScriptExtender)
	}
	if se.StopPattern == nil ||
		se.StopPattern.DataFolderName != "Data" ||
		len(se.StopPattern.GameAliases) != 3 ||
		se.StopPattern.GameAliases[0] != "Skyrim Special Edition" ||
		len(se.StopPattern.StopPatterns) != 1 ||
		se.StopPattern.StopPatterns[0] != "(^|/)skse(/|$)" ||
		len(se.StopPattern.EngineFiles) != 2 {
		t.Errorf("SkyrimSE stop pattern = %+v", se.StopPattern)
	}

	fo4 := BySteamAppID(377160)
	if fo4 == nil {
		t.Fatal("Fallout4 missing")
	}
	if fo4.PluginsFile != "plugins.txt" || fo4.DlcListFile != "DLCList.txt" {
		t.Errorf("FO4 manifests = %q/%q", fo4.PluginsFile, fo4.DlcListFile)
	}
	want := []string{"DLCRobot.esm", "DLCworkshop01.esm", "DLCCoast.esm", "DLCworkshop02.esm", "DLCworkshop03.esm", "DLCNukaWorld.esm"}
	if len(fo4.KnownDlc) != len(want) {
		t.Fatalf("FO4 known DLC = %v", fo4.KnownDlc)
	}
	for i := range want {
		if fo4.KnownDlc[i] != want[i] {
			t.Fatalf("FO4 DLC order = %v, want release order %v", fo4.KnownDlc, want)
		}
	}
	if fo4.MaxGeneralArchives != 256 {
		t.Errorf("FO4 archive cap = %d, want 256", fo4.MaxGeneralArchives)
	}
	if fo4.StopPattern == nil || len(fo4.StopPattern.EngineFiles) != 5 {
		t.Errorf("FO4 stop pattern = %+v", fo4.StopPattern)
	}
}

func TestRegistryCopySafety(t *testing.T) {
	r := Registry()
	if len(r) < 6 {
		t.Fatalf("registry len = %d, want at least the 6 hand-written entries (D9/D17)", len(r))
	}
	r[0].DisplayName = "mutated"
	r[0].SteamAppIDs[0] = 1
	if len(r) > 6 {
		r[6].PluginRoutes[0].Route = "mutated"
	}
	if g := BySteamAppID(489830); g == nil || g.DisplayName != "Skyrim Special Edition" {
		t.Error("Registry() copy was mutated through the returned slice")
	}
	if g := BySteamAppID(892970); g == nil || g.PluginRoutes[0].Route == "mutated" {
		t.Error("schema PluginRoutes aliased into the package registry")
	}
}

// TestRegistryCopyInstallTargets pins the deep copy of the InstallTarget
// scalar and map fields, ModuleRoots and the backup lists (Registry() once
// dropped WholeArchive and ObsoleteFileExtensions).
func TestRegistryCopyInstallTargets(t *testing.T) {
	r := Registry()
	idx := -1
	for i := range r {
		if r[i].ID == "HelloGames.NoMansSky" {
			idx = i
		}
	}
	if idx < 0 {
		t.Fatal("NoMansSky missing")
	}
	it := &r[idx].InstallTargets[0]
	if !it.WholeArchive || it.ObsoleteFileExtensions[".pak"] == "" {
		t.Fatalf("Registry() dropped NMS install-target fields: %+v", *it)
	}
	it.WholeArchive = false
	it.ObsoleteFileExtensions[".pak"] = "mutated"
	it.SubPathsToDiscard[0] = "mutated"

	for i := range r {
		if r[i].ID == "TaleWorlds.Bannerlord" {
			r[i].ModuleRoots.Manifest = "mutated"
			r[i].IgnoredBackupPaths[0] = "mutated"
			r[i].ForceBackupFiles[0] = "mutated"
		}
	}

	nms := BySteamAppID(275850)
	if nms == nil {
		t.Fatal("NoMansSky missing")
	}
	got := nms.InstallTargets[0]
	if !got.WholeArchive || got.ObsoleteFileExtensions[".pak"] == "mutated" || got.SubPathsToDiscard[0] == "mutated" {
		t.Errorf("InstallTarget fields aliased into the package registry: %+v", got)
	}
	if bl := BySteamAppID(261550); bl == nil || bl.ModuleRoots == nil || bl.ModuleRoots.Manifest != "SubModule.xml" ||
		bl.IgnoredBackupPaths[0] == "mutated" || bl.ForceBackupFiles[0] == "mutated" {
		t.Errorf("Bannerlord fields aliased into the package registry: %+v", bl)
	}
}

// TestBannerlordModuleRoots pins the module-folder install config (spec:
// BannerlordModInstaller.cs — SubModule.xml roots under Modules).
func TestBannerlordModuleRoots(t *testing.T) {
	g := BySteamAppID(261550)
	if g == nil {
		t.Fatal("Bannerlord missing")
	}
	if g.ModuleRoots == nil || g.ModuleRoots.Manifest != "SubModule.xml" || g.ModuleRoots.Destination != "Modules" {
		t.Fatalf("Bannerlord module roots = %+v", g.ModuleRoots)
	}
	if len(g.InstallTargets) != 0 {
		t.Errorf("Bannerlord must not use generic install targets: %+v", g.InstallTargets)
	}
}

// TestSchemaRegistry — the harvested BepInEx family (5.2): namespaced IDs,
// Nexus domains, install rules, and no duplicate Steam app ids.
func TestSchemaRegistry(t *testing.T) {
	if err := SchemaRegistryError(); err != nil {
		t.Fatalf("schema decode: %v", err)
	}
	valheim := BySteamAppID(892970)
	if valheim == nil {
		t.Fatal("Valheim not in the schema registry")
	}
	if valheim.ID != "BepInEx.Valheim" || valheim.Module != ModuleBepInEx ||
		valheim.NexusGameID != 3667 || valheim.NexusDomain != "valheim" {
		t.Fatalf("Valheim = %+v", valheim)
	}
	if valheim.PrimaryFile == "" {
		t.Error("Valheim has no primary exe")
	}
	var foundDefault bool
	for _, r := range valheim.PluginRoutes {
		if r.Default && r.Route == "BepInEx/plugins" {
			foundDefault = true
		}
	}
	if !foundDefault {
		t.Fatalf("Valheim default plugin route missing: %+v", valheim.PluginRoutes)
	}
	if len(valheim.InstallTargets) == 0 || valheim.InstallTargets[0].Destination != "BepInEx/plugins" {
		t.Errorf("Valheim generic fallback targets = %+v", valheim.InstallTargets)
	}

	seenApps := map[int]string{}
	for _, g := range Registry() {
		for _, app := range g.SteamAppIDs {
			if prev, dup := seenApps[app]; dup {
				t.Fatalf("steam app %d claimed by both %s and %s", app, prev, g.ID)
			}
			seenApps[app] = g.ID
		}
	}
	if len(seenApps) < 200 {
		t.Errorf("registry covers %d steam apps, want the harvested family (>=200)", len(seenApps))
	}
}
