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
	if len(r) != 6 {
		t.Fatalf("registry len = %d, want 6 (D9 Bethesda pair kept + D17 focus games)", len(r))
	}
	r[0].DisplayName = "mutated"
	r[0].SteamAppIDs[0] = 1
	if g := BySteamAppID(489830); g == nil || g.DisplayName != "Skyrim Special Edition" {
		t.Error("Registry() copy was mutated through the returned slice")
	}
}
