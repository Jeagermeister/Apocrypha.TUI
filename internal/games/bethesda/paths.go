// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package bethesda

// Location resolvers for the Creation Engine games (backlog 4.4) — the port
// of KnownPaths.cs:15-44 (MyGamesOrFallback) and the GetLocations path shapes
// (SkyrimSE.cs:89-98, Fallout4.cs:97-105). The C# fallback exists because on
// Linux the My Games known-path resolution returned unrooted junk and the
// path combine threw, silently unregistering both games (review finding B-4).
// The Proton shapes use the prefix's Windows profile — the layout observed
// live at <prefix>/drive_c/users/steamuser (2026-11-14 forensics).

import "path/filepath"

// MyGamesOrFallback ports KnownPaths.cs:15-44: a rooted My Games resolution
// is used as-is; anything unrooted (the documented Linux failure) falls back
// to <home>/Documents/My Games.
func MyGamesOrFallback(myGames, home string) string {
	if filepath.IsAbs(myGames) {
		return myGames
	}
	return filepath.Join(home, "Documents", "My Games")
}

// AppDataLocation resolves the per-user AppData directory for one game:
// native = <localAppData>/<dirName>, Proton = the prefix's Windows profile.
func AppDataLocation(localAppData, protonPrefix, dirName string) string {
	if protonPrefix != "" {
		return filepath.Join(protonPrefix, "drive_c", "users", "steamuser",
			"AppData", "Local", dirName)
	}
	return filepath.Join(localAppData, dirName)
}

// PreferencesLocation resolves the My Games folder for one game, applying
// the GOG postfix (spec: SkyrimSE.cs:91-92). Proton installs resolve inside
// the prefix's Documents, mirroring AppDataLocation.
func PreferencesLocation(myGames, home, protonPrefix, dirName string, gog bool) string {
	if gog {
		dirName += " GOG"
	}
	if protonPrefix != "" {
		return filepath.Join(protonPrefix, "drive_c", "users", "steamuser",
			"Documents", "My Games", dirName)
	}
	return filepath.Join(MyGamesOrFallback(myGames, home), dirName)
}
