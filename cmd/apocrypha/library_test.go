// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/domain/library"
)

func cliModZip(t *testing.T) string {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range map[string][]byte{
		"Data/Textures/rock.dds": []byte("dds"),
		"Data/Test.esp":          []byte("esp"),
	} {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(body); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), "CliMod.zip")
	if err := os.WriteFile(p, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

// nmsSteamRoot builds a minimal single-app Steam root for the NMS install
// rules (backlog 3.8 acceptance: a .pak-only legacy mod must refuse actionably).
func nmsSteamRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	lib0 := filepath.Join(root, "lib0")
	sapps := filepath.Join(lib0, "steamapps")
	gameDir := filepath.Join(sapps, "common", "No Man's Sky")
	for _, dir := range []string{filepath.Join(root, "config"), sapps, filepath.Join(gameDir, "Binaries")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	vdf := "\"libraryfolders\"\n{\n\t\"0\"\n\t{\n\t\t\"path\"\t\t\"" + lib0 + "\"\n\t}\n}\n"
	if err := os.WriteFile(filepath.Join(root, "config", "libraryfolders.vdf"), []byte(vdf), 0o644); err != nil {
		t.Fatal(err)
	}
	acf := "\"AppState\"\n{\n" +
		"\t\"appid\"\t\t\"275850\"\n" +
		"\t\"name\"\t\t\"No Man's Sky\"\n" +
		"\t\"StateFlags\"\t\t\"4\"\n" +
		"\t\"installdir\"\t\t\"No Man's Sky\"\n" +
		"\t\"buildid\"\t\t\"26540391\"\n" +
		"}\n"
	if err := os.WriteFile(filepath.Join(sapps, "appmanifest_275850.acf"), []byte(acf), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(gameDir, "Binaries", "NMS.exe"), []byte("stub"), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestCLILibraryInstallPrintsTriage(t *testing.T) {
	isolateXDG(t)
	steamRoot, _ := managedSkyrimRoot(t)
	if out, err := runVerb(t, "game", "manage", "489830", "--steam-root", steamRoot, "--no-sync", "--json"); err != nil {
		t.Fatalf("manage: %v\n%s", err, out)
	}

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range map[string][]byte{
		"Data/Test.esp": []byte("esp"),
		"Data/A.EXML":   []byte("<!--MBINCompiler version (7.14.0.1)-->\n<Data/>"),
	} {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(body); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(t.TempDir(), "TriageMod.zip")
	if err := os.WriteFile(src, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, err := runVerb(t, "library", "add", src, "--name", "Triage Mod", "--json"); err != nil {
		t.Fatalf("library add: %v\n%s", err, out)
	}

	out, err := runVerb(t, "library", "install", "1", "--loadout", "1")
	if err != nil {
		t.Fatalf("install: %v\n%s", err, out)
	}
	for _, want := range []string{"triage:", "compiler headers: 7.14.0.1", "installed library item"} {
		if !strings.Contains(out, want) {
			t.Fatalf("install output missing %q:\n%s", want, out)
		}
	}

	// The JSON contract gains the same report as a "triage" object (a second
	// item — installing one item twice may create a duplicate group).
	src2 := filepath.Join(t.TempDir(), "TriageMod2.zip")
	if err := os.WriteFile(src2, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, err := runVerb(t, "library", "add", src2, "--name", "Triage Mod Two", "--json"); err != nil {
		t.Fatalf("library add 2: %v\n%s", err, out)
	}
	out, err = runVerb(t, "library", "install", "2", "--loadout", "1", "--json")
	if err != nil {
		t.Fatalf("install --json: %v\n%s", err, out)
	}
	var res map[string]any
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		t.Fatalf("install JSON: %v\n%s", err, out)
	}
	triage, ok := res["triage"].(map[string]any)
	if !ok {
		t.Fatalf("JSON missing triage object:\n%s", out)
	}
	if triage["compiler_min"] != "7.14.0.1" {
		t.Fatalf("triage.compiler_min = %v", triage["compiler_min"])
	}
}

func TestCLILegacyPakModRefusesActionably(t *testing.T) {
	isolateXDG(t)
	steamRoot := nmsSteamRoot(t)
	if out, err := runVerb(t, "game", "manage", "275850", "--steam-root", steamRoot, "--no-sync", "--json"); err != nil {
		t.Fatalf("manage: %v\n%s", err, out)
	}

	// gShip-shaped legacy archive: one .pak payload + one AMUMSS .lua source.
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range map[string][]byte{
		"gShip/GSHIP.PAK": []byte(strings.Repeat("x", 4096)),
		"gShip/GSHIP.LUA": []byte("script"),
	} {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(body); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(t.TempDir(), "LegacyPakMod.zip")
	if err := os.WriteFile(src, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, err := runVerb(t, "library", "add", src, "--name", "Legacy Pak Mod", "--json"); err != nil {
		t.Fatalf("library add: %v\n%s", err, out)
	}

	out, err := runVerb(t, "library", "install", "1", "--loadout", "1")
	if err == nil {
		t.Fatalf("legacy .pak mod installed:\n%s", out)
	}
	msg := err.Error()
	for _, want := range []string{"found no installable files", ".pak", "obsolete pre-5.50 format"} {
		if !strings.Contains(msg, want) {
			t.Fatalf("refusal %q missing %q", msg, want)
		}
	}
}

func TestCLILibraryLifecycle(t *testing.T) {
	isolateXDG(t)
	steamRoot := buildSyntheticSteamRoot(t)
	gameDir := filepath.Join(steamRoot, "lib0", "steamapps", "common", "Skyrim Special Edition")
	if err := os.MkdirAll(gameDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if out, err := runVerb(t, "game", "manage", "489830", "--steam-root", steamRoot, "--no-sync", "--json"); err != nil {
		t.Fatalf("manage: %v\n%s", err, out)
	}

	src := cliModZip(t)
	out, err := runVerb(t, "library", "add", src, "--name", "CLI Mod", "--version", "2.0", "--json")
	if err != nil {
		t.Fatalf("library add: %v\n%s", err, out)
	}
	var item library.Item
	if err := json.Unmarshal([]byte(out), &item); err != nil {
		t.Fatalf("add JSON: %v\n%s", err, out)
	}
	if item.ID == 0 || item.Name != "CLI Mod" || !item.IsArchive {
		t.Fatalf("item = %+v", item)
	}

	out, err = runVerb(t, "library", "list", "--json")
	if err != nil {
		t.Fatalf("list: %v\n%s", err, out)
	}
	var rows []map[string]any
	if err := json.Unmarshal([]byte(out), &rows); err != nil {
		t.Fatalf("list JSON: %v\n%s", err, out)
	}
	if len(rows) != 1 {
		t.Fatalf("rows = %+v", rows)
	}

	out, err = runVerb(t, "library", "install", "1", "--loadout", "1", "--json")
	if err != nil {
		t.Fatalf("install: %v\n%s", err, out)
	}
	var res struct {
		GroupID   int64  `json:"group_id"`
		Installer string `json:"installer"`
	}
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		t.Fatalf("install JSON: %v\n%s", err, out)
	}
	if res.GroupID == 0 || res.Installer != "bethesda-stop-pattern" {
		// 489830 is SkyrimSE: the chain routes Creation Engine archives
		// through the stop-pattern installer (4.4) before the generic one.
		t.Fatalf("install result = %+v", res)
	}

	// Delete must refuse without --yes, then remove the linked group.
	if out, err := runVerb(t, "library", "delete", "1"); err == nil {
		t.Fatalf("delete without --yes succeeded:\n%s", out)
	}
	if out, err := runVerb(t, "library", "delete", "1", "--yes", "--json"); err != nil {
		t.Fatalf("delete: %v\n%s", err, out)
	}
	out, err = runVerb(t, "library", "list", "--json")
	if err != nil {
		t.Fatalf("list after delete: %v\n%s", err, out)
	}
	var after []map[string]any
	if err := json.Unmarshal([]byte(out), &after); err != nil {
		t.Fatalf("list JSON: %v\n%s", err, out)
	}
	if len(after) != 0 {
		t.Fatalf("items after delete = %+v", after)
	}
}

func TestCLILibraryUpdateVisibility(t *testing.T) {
	isolateXDG(t)
	src := cliModZip(t)
	out, err := runVerb(t, "library", "add", src, "--name", "Visibility Mod", "--json")
	if err != nil {
		t.Fatalf("library add: %v\n%s", err, out)
	}
	var item library.Item
	if err := json.Unmarshal([]byte(out), &item); err != nil {
		t.Fatalf("add JSON: %v\n%s", err, out)
	}
	id := fmt.Sprintf("%d", item.ID)
	if out, err := runVerb(t, "library", "hide-update", id, "--json"); err != nil {
		t.Fatalf("hide-update: %v\n%s", err, out)
	}
	if hidden := listHidden(t); !hidden[item.ID] {
		t.Fatalf("item not hidden after hide-update")
	}
	if out, err := runVerb(t, "library", "show-update", id, "--json"); err != nil {
		t.Fatalf("show-update: %v\n%s", err, out)
	}
	if hidden := listHidden(t); hidden[item.ID] {
		t.Fatalf("item still hidden after show-update")
	}

	// update needs ids or --all, never both.
	if _, err := runVerb(t, "library", "update"); err == nil {
		t.Fatal("bare update was accepted")
	}
	if _, err := runVerb(t, "library", "update", id, "--all"); err == nil {
		t.Fatal("update with both ids and --all was accepted")
	}
	// --all with no Nexus items is a no-op, not an error.
	out, err = runVerb(t, "library", "update", "--all", "--json")
	if err != nil {
		t.Fatalf("update --all: %v\n%s", err, out)
	}
}

// listHidden maps item id to its update-hidden state via `library list`.
func listHidden(t *testing.T) map[int64]bool {
	t.Helper()
	out, err := runVerb(t, "library", "list", "--json")
	if err != nil {
		t.Fatalf("library list: %v\n%s", err, out)
	}
	var rows []struct {
		ID     int64 `json:"id"`
		Update bool  `json:"update_available"`
		Hidden bool  `json:"update_hidden"`
	}
	if err := json.Unmarshal([]byte(out), &rows); err != nil {
		t.Fatalf("list JSON: %v\n%s", err, out)
	}
	state := map[int64]bool{}
	for _, r := range rows {
		state[r.ID] = r.Hidden
	}
	return state
}
