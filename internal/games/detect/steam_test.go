// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package detect

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// ---------- harvested fixture assertions ----------

func TestParseLibraryFoldersFixture(t *testing.T) {
	root := fixtureRoot(t)
	libs, err := LibraryFolders(root)
	if err != nil {
		t.Fatalf("LibraryFolders: %v", err)
	}
	if len(libs) != 2 {
		t.Fatalf("libraries = %d, want 2", len(libs))
	}
	if libs[0].Path != "/home/sirjeager/.local/share/Steam" {
		t.Errorf("lib0 path = %q", libs[0].Path)
	}
	if len(libs[0].Apps) != 3 {
		t.Errorf("lib0 apps = %d, want 3", len(libs[0].Apps))
	}
	if libs[0].Apps[228980] != 177083846 {
		t.Errorf("lib0 app 228980 size = %d", libs[0].Apps[228980])
	}
	if libs[1].Path != "/var/tmp/SteamLibrary" {
		t.Errorf("lib1 path = %q", libs[1].Path)
	}
	if len(libs[1].Apps) != 16 {
		t.Errorf("lib1 apps = %d, want 16 (19 total per testdata/README)", len(libs[1].Apps))
	}
}

func TestParseAppManifestFixtures(t *testing.T) {
	root := fixtureRoot(t)
	m, err := ParseAppManifest(filepath.Join(root, "steamapps", "appmanifest_228980.acf"))
	if err != nil {
		t.Fatalf("228980: %v", err)
	}
	if m.AppID != 228980 || m.Name != "Steamworks Common Redistributables" {
		t.Errorf("228980 identity: %+v", m)
	}
	if m.StateFlags != 4 || !m.fullyInstalled() {
		t.Errorf("228980 StateFlags = %d, want 4 (FullyInstalled)", m.StateFlags)
	}
	if m.InstallDir != "Steamworks Shared" || m.BuildID != "24098430" {
		t.Errorf("228980 installdir/buildid: %+v", m)
	}
	if m.LastOwner != "0" {
		t.Errorf("228980 LastOwner = %q — fixture must stay sanitized (no account identifiers, LICENSES/HARVESTED.md)", m.LastOwner)
	}

	m2, err := ParseAppManifest(filepath.Join(root, "steamapps", "appmanifest_1070560.acf"))
	if err != nil {
		t.Fatalf("1070560: %v", err)
	}
	if m2.AppID != 1070560 {
		t.Errorf("1070560 appid = %d", m2.AppID)
	}
	if len(m2.InstalledDepots) != 1 {
		t.Fatalf("1070560 depots = %d, want 1", len(m2.InstalledDepots))
	}
	d := m2.InstalledDepots[0]
	if d.DepotID != 1070561 || d.ManifestID != 4956520704156364317 {
		t.Errorf("1070560 depot = %+v — manifest id must match depotcache fixture 1070561_4956520704156364317.manifest", d)
	}
}

func TestParseAppManifestRejects(t *testing.T) {
	dir := t.TempDir()
	cases := []struct{ name, content, want string }{
		{"empty", "", "empty appmanifest"},
		{"wrong root", "\"NotAppState\"\n{}\n", `want "AppState"`},
		{"no appid", "\"AppState\"\n{\n\"name\" \"x\"\n\"StateFlags\" \"4\"\n\"installdir\" \"y\"\n}\n", `"appid"`},
		{"no name", "\"AppState\"\n{\n\"appid\" \"1\"\n\"StateFlags\" \"4\"\n\"installdir\" \"y\"\n}\n", `"name"`},
		{"no stateflags", "\"AppState\"\n{\n\"appid\" \"1\"\n\"name\" \"x\"\n\"installdir\" \"y\"\n}\n", `"StateFlags"`},
		{"no installdir", "\"AppState\"\n{\n\"appid\" \"1\"\n\"name\" \"x\"\n\"StateFlags\" \"4\"\n}\n", `"installdir"`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p := filepath.Join(dir, "appmanifest_1.acf")
			if err := os.WriteFile(p, []byte(c.content), 0o644); err != nil {
				t.Fatal(err)
			}
			_, err := ParseAppManifest(p)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("err = %v, want containing %q", err, c.want)
			}
		})
	}
}

// ---------- synthetic-root detection ----------

func writeManifest(t *testing.T, steamapps, appid, content string) {
	t.Helper()
	if err := os.MkdirAll(steamapps, 0o755); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(steamapps, "appmanifest_"+appid+".acf")
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestDetectFromRootSynthetic(t *testing.T) {
	root := t.TempDir()
	lib0 := filepath.Join(root, "lib0")
	missing := filepath.Join(root, "gone")
	sapps := filepath.Join(lib0, "steamapps")

	// two libraries: one real, one missing (must be skipped, not fatal)
	vdf := "\"libraryfolders\"\n{\n" +
		"\t\"0\"\n\t{\n\t\t\"path\"\t\t" + quote(lib0) + "\n\t}\n" +
		"\t\"1\"\n\t{\n\t\t\"path\"\t\t" + quote(missing) + "\n\t}\n" +
		"}\n"
	if err := os.MkdirAll(filepath.Join(root, "config"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "config", "libraryfolders.vdf"), []byte(vdf), 0o644); err != nil {
		t.Fatal(err)
	}

	// supported game (Skyrim SE) WITH a Proton compatdata dir → windows target
	writeManifest(t, sapps, "489830", "\"AppState\"\n{\n"+
		"\t\"appid\"\t\t\"489830\"\n"+
		"\t\"name\"\t\t\"Skyrim Special Edition\"\n"+
		"\t\"StateFlags\"\t\t\"4\"\n"+
		"\t\"installdir\"\t\t\"Skyrim Special Edition\"\n"+
		"\t\"buildid\"\t\t\"12345\"\n"+
		"\t\"SizeOnDisk\"\t\t\"13000000000\"\n"+
		"\t\"InstalledDepots\"\n\t{\n"+
		"\t\t\"489831\"\n\t\t{\n\t\t\t\"manifest\"\t\t\"777\"\n\t\t\t\"size\"\t\t\"1\"\n\t\t}\n"+
		"\t\t\"489832\"\n\t\t{\n\t\t\t\"manifest\"\t\t\"888\"\n\t\t\t\"size\"\t\t\"2\"\n\t\t\t\"dlcappid\"\t\t\"489833\"\n\t\t}\n"+
		"\t}\n}\n")
	if err := os.MkdirAll(filepath.Join(sapps, "compatdata", "489830"), 0o755); err != nil {
		t.Fatal(err)
	}

	// detected-but-unsupported game (BG3 appid, wave 2 per D9) → Game == nil
	writeManifest(t, sapps, "1086940", "\"AppState\"\n{\n"+
		"\t\"appid\"\t\t\"1086940\"\n"+
		"\t\"name\"\t\t\"Baldur's Gate 3\"\n"+
		"\t\"StateFlags\"\t\t\"4\"\n"+
		"\t\"installdir\"\t\t\"Baldurs Gate 3\"\n}\n")

	// NOT fully installed (UpdateStarted|UpdateRequired = 1026) → skipped
	// (spec: SteamLocator.cs:52-59 ghost-manifest guard)
	writeManifest(t, sapps, "999999", "\"AppState\"\n{\n"+
		"\t\"appid\"\t\t\"999999\"\n"+
		"\t\"name\"\t\t\"Ghost Game\"\n"+
		"\t\"StateFlags\"\t\t\"1026\"\n"+
		"\t\"installdir\"\t\t\"Ghost\"\n}\n")

	// corrupt manifest → warn + continue (GameFinder robustness rule)
	writeManifest(t, sapps, "broken", "this is not VDF {{{\n")

	insts, err := DetectFromRoot(root)
	if err != nil {
		t.Fatalf("DetectFromRoot: %v", err)
	}
	if len(insts) != 2 {
		t.Fatalf("installations = %d, want 2 (ghost + broken skipped):\n%+v", len(insts), insts)
	}

	// sorted by appid: 489830 first
	sky := insts[0]
	if sky.StoreID != "489830" || sky.Name != "Skyrim Special Edition" {
		t.Errorf("inst[0] = %+v", sky)
	}
	if sky.Game == nil || sky.Game.ID != "CreationEngine.SkyrimSE" {
		t.Errorf("inst[0].Game = %+v, want SkyrimSE registry match", sky.Game)
	}
	if want := filepath.Join(sapps, "common", "Skyrim Special Edition"); sky.Path != want {
		t.Errorf("installdir resolution = %q, want %q", sky.Path, want)
	}
	if want := filepath.Join(sapps, "compatdata", "489830", "pfx"); sky.ProtonPrefix != want {
		t.Errorf("proton prefix = %q, want %q", sky.ProtonPrefix, want)
	}
	if sky.TargetOS != "windows" {
		t.Errorf("targetOS = %q, want windows under Proton (spec: SteamLocator.cs:70)", sky.TargetOS)
	}
	if want := filepath.Join(root, "depotcache"); sky.DepotCache != want {
		t.Errorf("depotcache = %q, want %q (spec: SteamLocator.cs:72-74)", sky.DepotCache, want)
	}
	if len(sky.LocatorIDs) != 2 || sky.LocatorIDs[0] != "777" || sky.LocatorIDs[1] != "888" {
		t.Errorf("locatorIDs = %v, want depot manifest ids [777 888] (spec: SteamLocator.cs:63-65)", sky.LocatorIDs)
	}
	if sky.BuildID != "12345" || sky.SizeOnDisk != 13000000000 {
		t.Errorf("buildid/size = %q/%d", sky.BuildID, sky.SizeOnDisk)
	}

	bg3 := insts[1]
	if bg3.StoreID != "1086940" || bg3.Game != nil {
		t.Errorf("inst[1] = %+v, want BG3 with Game == nil (unsupported but detected)", bg3)
	}
	if bg3.TargetOS != "linux" || bg3.ProtonPrefix != "" {
		t.Errorf("inst[1] native target: os=%q prefix=%q", bg3.TargetOS, bg3.ProtonPrefix)
	}
}

func TestDetectFromRootUnsafeInstallDir(t *testing.T) {
	root := t.TempDir()
	lib := filepath.Join(root, "lib")
	writeManifest(t, filepath.Join(lib, "steamapps"), "1", "\"AppState\"\n{\n"+
		"\t\"appid\"\t\t\"1\"\n\t\"name\"\t\t\"Evil\"\n\t\"StateFlags\"\t\t\"4\"\n"+
		"\t\"installdir\"\t\t\"../../escape\"\n}\n")
	if err := os.MkdirAll(filepath.Join(root, "config"), 0o755); err != nil {
		t.Fatal(err)
	}
	vdf := "\"libraryfolders\"\n{\n\t\"0\"\n\t{\n\t\t\"path\"\t\t" + quote(lib) + "\n\t}\n}\n"
	if err := os.WriteFile(filepath.Join(root, "config", "libraryfolders.vdf"), []byte(vdf), 0o644); err != nil {
		t.Fatal(err)
	}
	insts, err := DetectFromRoot(root)
	if err != nil {
		t.Fatalf("DetectFromRoot: %v", err)
	}
	if len(insts) != 0 {
		t.Fatalf("path-traversal installdir was accepted: %+v", insts)
	}
}

func TestDetectFromRootErrors(t *testing.T) {
	if _, err := DetectFromRoot(t.TempDir()); err == nil {
		t.Fatal("missing config/libraryfolders.vdf must error")
	}
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "config"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "config", "libraryfolders.vdf"),
		[]byte("\"wrongroot\"\n{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := DetectFromRoot(root); err == nil {
		t.Fatal("wrong root object name must error")
	}
}

func TestDetectNoSteam(t *testing.T) {
	// empty HOME + XDG_DATA_HOME → no valid roots → (nil, nil), not an error
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, "data"))
	if roots := SteamRoots(); len(roots) != 0 {
		t.Fatalf("SteamRoots = %v, want none", roots)
	}
	insts, err := Detect()
	if err != nil || insts != nil {
		t.Fatalf("Detect = %v, %v — want nil, nil", insts, err)
	}
	if _, err := MustDetect(); !errors.Is(err, ErrNoSteam) {
		t.Fatalf("MustDetect err = %v, want ErrNoSteam", err)
	}
}

func TestSteamRootsDiscoveryOrder(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	xdg := filepath.Join(home, "xdg-data")
	t.Setenv("XDG_DATA_HOME", xdg)
	// create BOTH the XDG root and the legacy ~/.steam/steam root; XDG must win
	// (spec: GameFinder SteamLocationFinder.GetDefaultSteamInstallationPaths order)
	for _, r := range []string{filepath.Join(xdg, "Steam"), filepath.Join(home, ".steam", "steam")} {
		if err := os.MkdirAll(filepath.Join(r, "config"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(r, "config", "libraryfolders.vdf"),
			[]byte("\"libraryfolders\"\n{\n\t\"0\"\n\t{\n\t\t\"path\"\t\t\"/nonexistent\"\n\t}\n}\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	roots := SteamRoots()
	if len(roots) != 2 {
		t.Fatalf("roots = %v, want both valid candidates", roots)
	}
	if roots[0] != filepath.Join(xdg, "Steam") {
		t.Errorf("roots[0] = %q, want the XDG_DATA_HOME candidate first", roots[0])
	}
}

// TestDetectLiveSteam runs against the real Steam install on the dev machine
// and is gated like the other live lanes (testdata/README.md):
//
//	APOCRYPHA_TEST_STEAM_ROOT=~/.local/share/Steam go test ./internal/games/detect/
func TestDetectLiveSteam(t *testing.T) {
	root := os.Getenv("APOCRYPHA_TEST_STEAM_ROOT")
	if root == "" {
		t.Skip("set APOCRYPHA_TEST_STEAM_ROOT to run the live-detection lane")
	}
	insts, err := DetectFromRoot(root)
	if err != nil {
		t.Fatalf("DetectFromRoot(%s): %v", root, err)
	}
	if len(insts) == 0 {
		t.Fatal("live root produced zero installations")
	}
	var supported, proton int
	for _, in := range insts {
		if in.Game != nil {
			supported++
		}
		if in.ProtonPrefix != "" {
			proton++
		}
		if in.DepotCache != filepath.Join(root, "depotcache") {
			t.Errorf("%s: depotcache = %q", in.Name, in.DepotCache)
		}
		t.Logf("live: %s (appid %s, %d depots, os %s, proton %q)",
			in.Name, in.StoreID, len(in.LocatorIDs), in.TargetOS, in.ProtonPrefix)
	}
	t.Logf("live: %d installations, %d supported, %d with proton prefixes", len(insts), supported, proton)
	// the dev machine per testdata/README.md has a Proton prefix at
	// steamapps/compatdata/526870/ — expect at least one Proton install
	if proton == 0 {
		t.Error("live root has no Proton-prefixed install (expected compatdata/526870 per testdata/README.md)")
	}
}

// ---------- helpers ----------

// fixtureRoot stages the harvested steam fixtures in the layout the parsers
// expect (<root>/config/libraryfolders.vdf, <root>/steamapps/*.acf) without
// mutating testdata/.
func fixtureRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "config"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "steamapps"), 0o755); err != nil {
		t.Fatal(err)
	}
	cp := func(src, dst string) {
		b, err := os.ReadFile(filepath.Join("../../../testdata/steam", src))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(dst, b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cp("libraryfolders.vdf", filepath.Join(root, "config", "libraryfolders.vdf"))
	cp("appmanifest_228980.acf", filepath.Join(root, "steamapps", "appmanifest_228980.acf"))
	cp("appmanifest_1070560.acf", filepath.Join(root, "steamapps", "appmanifest_1070560.acf"))
	return root
}

func quote(p string) string { return "\"" + p + "\"" }
