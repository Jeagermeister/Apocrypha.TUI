// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// buildSyntheticSteamRoot creates a two-app Steam root: SkyrimSE (supported,
// Proton) and BG3 (detected-unmanaged, wave 2 per D9) — the same shape the
// detect package's synthetic test uses.
func buildSyntheticSteamRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	lib0 := filepath.Join(root, "lib0")
	sapps := filepath.Join(lib0, "steamapps")
	for _, dir := range []string{filepath.Join(root, "config"), sapps} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	vdf := "\"libraryfolders\"\n{\n\t\"0\"\n\t{\n\t\t\"path\"\t\t\"" + lib0 + "\"\n\t}\n}\n"
	if err := os.WriteFile(filepath.Join(root, "config", "libraryfolders.vdf"), []byte(vdf), 0o644); err != nil {
		t.Fatal(err)
	}
	writeACF := func(appid, body string) {
		p := filepath.Join(sapps, "appmanifest_"+appid+".acf")
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writeACF("489830", "\"AppState\"\n{\n"+
		"\t\"appid\"\t\t\"489830\"\n"+
		"\t\"name\"\t\t\"Skyrim Special Edition\"\n"+
		"\t\"StateFlags\"\t\t\"4\"\n"+
		"\t\"installdir\"\t\t\"Skyrim Special Edition\"\n"+
		"\t\"buildid\"\t\t\"12345\"\n"+
		"\t\"SizeOnDisk\"\t\t\"13000000000\"\n"+
		"\t\"InstalledDepots\"\n\t{\n"+
		"\t\t\"489831\"\n\t\t{\n\t\t\t\"manifest\"\t\t\"777\"\n\t\t\t\"size\"\t\t\"1\"\n\t\t}\n"+
		"\t}\n}\n")
	if err := os.MkdirAll(filepath.Join(sapps, "compatdata", "489830"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeACF("1086940", "\"AppState\"\n{\n"+
		"\t\"appid\"\t\t\"1086940\"\n"+
		"\t\"name\"\t\t\"Baldur's Gate 3\"\n"+
		"\t\"StateFlags\"\t\t\"4\"\n"+
		"\t\"installdir\"\t\t\"Baldurs Gate 3\"\n}\n")
	return root
}

// runCmd executes the root command with args, returning combined stdout.
func runCmd(t *testing.T, args ...string) (string, error) {
	t.Helper()
	jsonOutput = false // reset the global flag between tests
	cmd := newRootCmd()
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetErr(&buf)
	cmd.SetArgs(args)
	err := cmd.Execute()
	return buf.String(), err
}

func TestGameListJSONContract(t *testing.T) {
	root := buildSyntheticSteamRoot(t)
	out, err := runCmd(t, "game", "list", "--steam-root", root, "--json")
	if err != nil {
		t.Fatalf("game list --json: %v\noutput: %s", err, out)
	}
	var rows []gameListRow
	if err := json.Unmarshal([]byte(out), &rows); err != nil {
		t.Fatalf("output is not valid JSON: %v\n%s", err, out)
	}
	if len(rows) != 2 {
		t.Fatalf("rows = %d, want 2:\n%s", len(rows), out)
	}
	// numeric appid sort: 489830 before 1086940
	sky := rows[0]
	if sky.StoreID != "489830" {
		t.Fatalf("rows[0] = %s, want 489830 (numeric sort)", sky.StoreID)
	}
	if !sky.Supported || sky.GameID != "CreationEngine.SkyrimSE" || sky.Module != "bethesda" {
		t.Errorf("supported annotation wrong: %+v", sky)
	}
	if sky.PrimaryFile != "SkyrimSE.exe" {
		t.Errorf("primary file = %q, want SkyrimSE.exe (G1 pre-flight verifies it on disk)", sky.PrimaryFile)
	}
	if sky.Store != "steam" || sky.TargetOS != "windows" {
		t.Errorf("store/os wrong: %+v", sky)
	}
	if !strings.HasSuffix(sky.ProtonPrefix, filepath.Join("compatdata", "489830", "pfx")) {
		t.Errorf("proton prefix wrong: %q", sky.ProtonPrefix)
	}
	if len(sky.LocatorIDs) != 1 || sky.LocatorIDs[0] != "777" {
		t.Errorf("locator ids = %v, want [777]", sky.LocatorIDs)
	}
	if sky.SizeOnDisk != 13000000000 || sky.BuildID != "12345" {
		t.Errorf("manifest fields wrong: %+v", sky)
	}
	bg3 := rows[1]
	if bg3.Supported || bg3.GameID != "" || bg3.Module != "" {
		t.Errorf("BG3 must be detected-unmanaged (wave 2, D9): %+v", bg3)
	}
	if bg3.Name != "Baldur's Gate 3" || bg3.TargetOS != "linux" {
		t.Errorf("BG3 row wrong: %+v", bg3)
	}
}

func TestGameListTextRendering(t *testing.T) {
	root := buildSyntheticSteamRoot(t)
	out, err := runCmd(t, "game", "list", "--steam-root", root)
	if err != nil {
		t.Fatalf("game list: %v\noutput: %s", err, out)
	}
	for _, want := range []string{"SUPPORTED", "Skyrim Special Edition", "bethesda", "Baldur's Gate 3"} {
		if !strings.Contains(out, want) {
			t.Errorf("text output missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "{") {
		t.Errorf("text mode leaked JSON:\n%s", out)
	}
}

func TestRootFlagsRegistered(t *testing.T) {
	// D16: --json is a persistent root flag; the noun-verb tree exists
	cmd := newRootCmd()
	if cmd.PersistentFlags().Lookup("json") == nil {
		t.Error("--json persistent flag missing")
	}
	for _, noun := range []string{"game", "status"} {
		found := false
		for _, sub := range cmd.Commands() {
			if sub.Name() == noun {
				found = true
			}
		}
		if !found {
			t.Errorf("root command missing %q noun/verb", noun)
		}
	}
	gameCmd, _, err := cmd.Find([]string{"game", "list"})
	if err != nil || gameCmd.Use != "list" {
		t.Errorf("game list not wired: %v", err)
	}
}
