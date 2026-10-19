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
