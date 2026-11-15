// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package bethesda

// The MyGamesFallbackTests.cs:15-73 semantics, ported: the result is always
// rooted and combinable, a healthy resolution is returned unchanged (the
// Proton-prefix overlay must keep its semantics), and an unrooted resolution
// falls back to <home>/Documents/My Games (the empty-MyDocuments case).

import (
	"path/filepath"
	"testing"
)

func TestMyGamesFallbackAlwaysRooted(t *testing.T) {
	for _, myGames := range []string{"", "My Games", "./junk", "/home/u/Documents/My Games"} {
		got := MyGamesOrFallback(myGames, "/home/u")
		if !filepath.IsAbs(got) {
			t.Errorf("MyGamesOrFallback(%q) = %q, want rooted", myGames, got)
		}
		// combinable (the C# PathException class must not recur)
		if !filepath.IsAbs(filepath.Join(got, "Skyrim Special Edition")) {
			t.Errorf("combine(%q) not rooted", got)
		}
	}
}

func TestMyGamesHealthyResolutionUnchanged(t *testing.T) {
	const healthy = "/proton/pfx/drive_c/users/steamuser/Documents/My Games"
	if got := MyGamesOrFallback(healthy, "/home/u"); got != healthy {
		t.Fatalf("healthy resolution rewritten: %q", got)
	}
}

func TestMyGamesUnrootedFallsBack(t *testing.T) {
	if got := MyGamesOrFallback("", "/home/u"); got != filepath.Join("/home/u", "Documents", "My Games") {
		t.Fatalf("fallback = %q", got)
	}
}

func TestAppDataLocationShapes(t *testing.T) {
	if got := AppDataLocation("C:/Users/u/AppData/Local", "", "Skyrim Special Edition"); got != filepath.Join("C:/Users/u/AppData/Local", "Skyrim Special Edition") {
		t.Errorf("native = %q", got)
	}
	got := AppDataLocation("", "/pfx", "Fallout4")
	want := filepath.Join("/pfx", "drive_c", "users", "steamuser", "AppData", "Local", "Fallout4")
	if got != want {
		t.Errorf("proton = %q, want %q", got, want)
	}
}

func TestPreferencesLocationShapes(t *testing.T) {
	if got := PreferencesLocation("", "/home/u", "", "Skyrim Special Edition", false); got != filepath.Join("/home/u", "Documents", "My Games", "Skyrim Special Edition") {
		t.Errorf("fallback shape = %q", got)
	}
	if got := PreferencesLocation("", "/home/u", "", "Skyrim Special Edition", true); got != filepath.Join("/home/u", "Documents", "My Games", "Skyrim Special Edition GOG") {
		t.Errorf("gog postfix = %q", got)
	}
	got := PreferencesLocation("", "/home/u", "/pfx", "Skyrim Special Edition", false)
	want := filepath.Join("/pfx", "drive_c", "users", "steamuser", "Documents", "My Games", "Skyrim Special Edition")
	if got != want {
		t.Errorf("proton = %q, want %q", got, want)
	}
}
