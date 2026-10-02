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
	// wave-2 games are detected but not yet in the registry (D9)
	for _, appID := range []int{1086940 /*BG3*/, 413150 /*Stardew*/, 1091500 /*Cyberpunk*/, 0, -1} {
		if g := BySteamAppID(appID); g != nil {
			t.Errorf("BySteamAppID(%d) = %+v, want nil (wave-2/unknown)", appID, g)
		}
	}
}

func TestRegistryCopySafety(t *testing.T) {
	r := Registry()
	if len(r) != 2 {
		t.Fatalf("registry len = %d, want 2 (D9 wave 1: SkyrimSE + Fallout4)", len(r))
	}
	r[0].DisplayName = "mutated"
	r[0].SteamAppIDs[0] = 1
	if g := BySteamAppID(489830); g == nil || g.DisplayName != "Skyrim Special Edition" {
		t.Error("Registry() copy was mutated through the returned slice")
	}
}
