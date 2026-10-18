// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

// runVerb executes the root command with isolated output; jsonOutput is
// reset each time (global flag hygiene across tests).
func runVerb(t *testing.T, args ...string) (string, error) {
	t.Helper()
	jsonOutput = false
	cmd := newRootCmd()
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetErr(&buf)
	cmd.SetArgs(args)
	err := cmd.Execute()
	return buf.String(), err
}

// isolateXDG points every XDG location at a temp root so app.Open never
// touches the developer's real datastore (the config package's own test
// discipline).
func isolateXDG(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for k, v := range map[string]string{
		"XDG_DATA_HOME":   filepath.Join(root, "data"),
		"XDG_CONFIG_HOME": filepath.Join(root, "cfg"),
		"XDG_STATE_HOME":  filepath.Join(root, "state"),
		"XDG_CACHE_HOME":  filepath.Join(root, "cache"),
		"XDG_RUNTIME_DIR": filepath.Join(root, "run"),
	} {
		t.Setenv(k, v)
	}
	return root
}

// managedSkyrimRoot builds the synthetic Steam root AND creates the game
// directory the executor needs (buildSyntheticSteamRoot only writes
// manifests).
func managedSkyrimRoot(t *testing.T) (steamRoot, gameDir string) {
	t.Helper()
	steamRoot = buildSyntheticSteamRoot(t)
	gameDir = filepath.Join(steamRoot, "lib0", "steamapps", "common", "Skyrim Special Edition")
	if err := os.MkdirAll(gameDir, 0o755); err != nil {
		t.Fatal(err)
	}
	return steamRoot, gameDir
}

// TestCLILifecycle is the headless walkthrough the G1 gate will formalize on
// a real Steam game (roadmap 1.6: "cobra verbs double as the G1 harness"):
// manage → list → sync → external-change ingest → revisions → revert →
// re-sync → unmanage.
func TestCLILifecycle(t *testing.T) {
	isolateXDG(t)
	steamRoot, gameDir := managedSkyrimRoot(t)

	// ---- game manage (with initial sync — LoadoutManager.cs:133-138) ----
	out, err := runVerb(t, "game", "manage", "489830", "--steam-root", steamRoot, "--json")
	if err != nil {
		t.Fatalf("game manage: %v\n%s", err, out)
	}
	var managed manageResult
	if err := json.Unmarshal([]byte(out), &managed); err != nil {
		t.Fatalf("manage JSON: %v\n%s", err, out)
	}
	if managed.InstallationID == 0 || managed.LoadoutID == 0 || managed.ShortName != "A" ||
		managed.GameID != "CreationEngine.SkyrimSE" || !managed.SyncRequested {
		t.Fatalf("manage result = %+v", managed)
	}

	// managing twice is idempotent on the installation (get-or-create) but
	// adds a second loadout — assert the get-or-create via a fresh manage
	// of the SAME appid returning the same installation id
	out, err = runVerb(t, "game", "manage", "489830", "--steam-root", steamRoot, "--no-sync", "--json")
	if err != nil {
		t.Fatalf("re-manage: %v\n%s", err, out)
	}
	var managed2 manageResult
	_ = json.Unmarshal([]byte(out), &managed2)
	if managed2.InstallationID != managed.InstallationID {
		t.Errorf("re-manage created installation %d, want %d (get-or-create)", managed2.InstallationID, managed.InstallationID)
	}

	// ---- loadout list ----
	out, err = runVerb(t, "loadout", "list", "--game", "489830", "--json")
	if err != nil {
		t.Fatalf("loadout list: %v\n%s", err, out)
	}
	var list []loadoutJSON
	if err := json.Unmarshal([]byte(out), &list); err != nil {
		t.Fatalf("list JSON: %v\n%s", err, out)
	}
	if len(list) != 2 {
		t.Fatalf("list = %+v, want 2 loadouts", list)
	}

	// ---- external change → sync ingests it into the Overrides group ----
	external := filepath.Join(gameDir, "external_note.txt")
	if err := os.WriteFile(external, []byte("user note"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err = runVerb(t, "loadout", "sync", "1", "--json")
	if err != nil {
		t.Fatalf("sync: %v\n%s", err, out)
	}
	var rep reportJSON
	if err := json.Unmarshal([]byte(out), &rep); err != nil {
		t.Fatalf("sync JSON: %v\n%s", err, out)
	}
	if rep.Ingested != 1 || rep.BackedUp != 1 {
		t.Errorf("sync report = %+v, want the external file ingested+backed up", rep)
	}
	if rep.Revision == 0 {
		t.Error("sync must commit a revision")
	}

	// ---- revisions attributed to the loadout (create + applies + ingest) ----
	out, err = runVerb(t, "loadout", "revisions", "--loadout", "1", "--json")
	if err != nil {
		t.Fatalf("revisions: %v\n%s", err, out)
	}
	var revs []struct {
		ID    int64  `json:"id"`
		Label string `json:"label"`
	}
	if err := json.Unmarshal([]byte(out), &revs); err != nil {
		t.Fatalf("revisions JSON: %v\n%s", err, out)
	}
	if len(revs) < 2 {
		t.Fatalf("revisions = %+v, want create + sync + ingest revisions attributed", revs)
	}

	// ---- diff is read-only and stable after the ingest ----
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
			t.Errorf("post-ingest diff entry %+v, want None (steady state)", d)
		}
	}

	// ---- revert: undo the ingest revision, then re-sync re-ingests ----
	// revert to the revision BEFORE the ingest apply (reverting to 0 would
	// undo the loadout creation itself — journal.Revert inverse-applies
	// everything after the target)
	ingestRev := rep.Revision
	// The global verb refuses without the explicit confirmation (D23).
	if _, err := runVerb(t, "journal", "revert", strconv.FormatInt(ingestRev-1, 10), "--json"); err == nil {
		t.Fatal("journal revert without --yes must be refused")
	}
	out, err = runVerb(t, "journal", "revert", strconv.FormatInt(ingestRev-1, 10), "--yes", "--json")
	if err != nil {
		t.Fatalf("revert: %v\n%s", err, out)
	}
	var reverted struct {
		RevertedTo    int64   `json:"reverted_to"`
		Revision      int64   `json:"revision"`
		Installations []int64 `json:"installations"`
	}
	if err := json.Unmarshal([]byte(out), &reverted); err != nil {
		t.Fatalf("revert JSON: %v\n%s", err, out)
	}
	if reverted.Revision <= ingestRev {
		t.Errorf("revert revision %d must be new (> %d)", reverted.Revision, ingestRev)
	}
	if len(reverted.Installations) != 1 {
		t.Errorf("revert installations = %v, want the one managed installation", reverted.Installations)
	}
	// the revert removed the Overrides entities → the file on disk is
	// external again → sync re-ingests it (proves revert hit the DB state)
	out, err = runVerb(t, "loadout", "sync", "1", "--json")
	if err != nil {
		t.Fatalf("re-sync: %v\n%s", err, out)
	}
	var rep2 reportJSON
	if err := json.Unmarshal([]byte(out), &rep2); err != nil {
		t.Fatalf("re-sync JSON: %v\n%s", err, out)
	}
	if rep2.Ingested != 1 {
		t.Errorf("re-sync after revert = %+v, want the external file re-ingested (revert must have removed the override)", rep2)
	}

	// ---- unmanage (keep the game folder; run GC) ----
	out, err = runVerb(t, "game", "unmanage", "489830", "--keep-files", "--gc", "--json")
	if err != nil {
		t.Fatalf("unmanage: %v\n%s", err, out)
	}
	// loadouts are gone
	out, err = runVerb(t, "loadout", "list", "--json")
	if err != nil {
		t.Fatalf("list after unmanage: %v\n%s", err, out)
	}
	var after []loadoutJSON
	if err := json.Unmarshal([]byte(out), &after); err != nil {
		t.Fatalf("list JSON: %v\n%s", err, out)
	}
	if len(after) != 0 {
		t.Errorf("loadouts survived unmanage: %+v", after)
	}
	// the external file is untouched (--keep-files)
	if _, err := os.Stat(external); err != nil {
		t.Errorf("--keep-files must leave the game folder alone: %v", err)
	}
	// and the game still detects as unmanaged
	out, err = runVerb(t, "game", "list", "--steam-root", steamRoot, "--json")
	if err != nil {
		t.Fatalf("game list: %v\n%s", err, out)
	}
	var games []gameListRow
	if err := json.Unmarshal([]byte(out), &games); err != nil {
		t.Fatalf("game list JSON: %v\n%s", err, out)
	}
	if len(games) == 0 {
		t.Error("detection must still see the game after unmanage")
	}
}

// TestLoadoutNameAddressing — D16 id-or-name resolution through the CLI.
func TestLoadoutNameAddressing(t *testing.T) {
	isolateXDG(t)
	steamRoot, _ := managedSkyrimRoot(t)
	if _, err := runVerb(t, "game", "manage", "489830", "--steam-root", steamRoot, "--no-sync"); err != nil {
		t.Fatalf("manage: %v", err)
	}
	if _, err := runVerb(t, "loadout", "create", "--game", "489830", "--name", "Modded Run"); err != nil {
		t.Fatalf("create: %v", err)
	}
	// by name (unique within the installation)
	out, err := runVerb(t, "loadout", "sync", "Modded Run", "--game", "489830", "--json")
	if err != nil {
		t.Fatalf("sync by name: %v\n%s", err, out)
	}
	// by id
	if _, err := runVerb(t, "loadout", "sync", "2", "--json"); err != nil {
		t.Fatalf("sync by id: %v", err)
	}
	// a name without --game must explain itself
	_, err = runVerb(t, "loadout", "sync", "Modded Run")
	if err == nil {
		t.Error("name ref without --game must fail with guidance")
	}
	// unknown name
	if _, err := runVerb(t, "loadout", "sync", "nope", "--game", "489830"); err == nil {
		t.Error("unknown loadout name must fail")
	}
}

// TestUnsupportedGameManageRefused — wave-1 registry boundary (D9).
func TestUnsupportedGameManageRefused(t *testing.T) {
	isolateXDG(t)
	steamRoot, _ := managedSkyrimRoot(t)
	if _, err := runVerb(t, "game", "manage", "1086940", "--steam-root", steamRoot); err == nil {
		t.Error("managing BG3 (wave 2) must fail with the D9 scope message")
	}
}
