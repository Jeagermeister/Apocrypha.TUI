// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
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
	if res.GroupID == 0 || res.Installer != "generic-pattern-match" {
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
