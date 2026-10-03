// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/app"
)

// TestAddFileAndDeploy covers the manual-install → apply chain the G1 gate
// script uses to put mod content into a loadout headlessly (until Phase-3
// installers land): add-file → sync → file deployed → steady state.
func TestAddFileAndDeploy(t *testing.T) {
	isolateXDG(t)
	t.Setenv(app.EnvLaunchDryRun, "1")
	steamRoot, gameDir := managedSkyrimRoot(t)
	if _, err := runVerb(t, "game", "manage", "489830", "--steam-root", steamRoot, "--no-sync"); err != nil {
		t.Fatalf("manage: %v", err)
	}

	content := "plugin data"
	src := filepath.Join(t.TempDir(), "test_mod.esp")
	if err := os.WriteFile(src, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	// ---- add-file ----
	out, err := runVerb(t, "loadout", "add-file", "1", "Data/test_mod.esp", src, "--json")
	if err != nil {
		t.Fatalf("add-file: %v\n%s", err, out)
	}
	var added struct {
		LoadoutID  int64  `json:"loadout_id"`
		GroupID    int64  `json:"group_id"`
		ItemID     int64  `json:"item_id"`
		TargetPath string `json:"target_path"`
		SHA256     string `json:"sha256"`
		Size       int64  `json:"size"`
	}
	if err := json.Unmarshal([]byte(out), &added); err != nil {
		t.Fatalf("add-file JSON: %v\n%s", err, out)
	}
	h := sha256.Sum256([]byte(content))
	if added.SHA256 != hex.EncodeToString(h[:]) || added.Size != int64(len(content)) {
		t.Errorf("add-file result = %+v, want the content hash/size", added)
	}
	if added.TargetPath != "Data/test_mod.esp" || added.GroupID == 0 || added.ItemID == 0 {
		t.Errorf("add-file result = %+v", added)
	}

	// ---- sync deploys it ----
	out, err = runVerb(t, "loadout", "sync", "1", "--json")
	if err != nil {
		t.Fatalf("sync: %v\n%s", err, out)
	}
	var rep reportJSON
	if err := json.Unmarshal([]byte(out), &rep); err != nil {
		t.Fatalf("sync JSON: %v\n%s", err, out)
	}
	if rep.Extracted != 1 {
		t.Errorf("sync report = %+v, want the installed file extracted", rep)
	}
	got, err := os.ReadFile(filepath.Join(gameDir, "Data", "test_mod.esp"))
	if err != nil || string(got) != content {
		t.Errorf("deployed file = %q, %v; want %q", got, err, content)
	}

	// ---- steady state: re-sync is quiet ----
	out, err = runVerb(t, "loadout", "sync", "1", "--json")
	if err != nil {
		t.Fatalf("re-sync: %v\n%s", err, out)
	}
	var rep2 reportJSON
	if err := json.Unmarshal([]byte(out), &rep2); err != nil {
		t.Fatalf("re-sync JSON: %v\n%s", err, out)
	}
	if rep2.Extracted != 0 || rep2.Deleted != 0 || rep2.Ingested != 0 {
		t.Errorf("steady-state re-sync = %+v, want quiet", rep2)
	}

	// ---- diff agrees with the steady state ----
	out, err = runVerb(t, "loadout", "diff", "1", "--json")
	if err != nil {
		t.Fatalf("diff: %v\n%s", err, out)
	}
	var diff []struct {
		Path   string `json:"path"`
		Change string `json:"change"`
	}
	if err := json.Unmarshal([]byte(out), &diff); err != nil {
		t.Fatalf("diff JSON: %v\n%s", err, out)
	}
	for _, d := range diff {
		if d.Change != "None" {
			t.Errorf("diff entry %+v, want None (deployed steady state)", d)
		}
	}
}
