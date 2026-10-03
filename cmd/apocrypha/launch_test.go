// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package main

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/app"
)

// TestLaunchVerbDryRun drives the `launch` verb end-to-end with the
// dry-run seam (APOCRYPHA_LAUNCH_DRY_RUN) so the test never opens Steam:
// manage → launch --loadout (pre-sync, "run", post-sync) → JSON contract.
func TestLaunchVerbDryRun(t *testing.T) {
	isolateXDG(t)
	t.Setenv(app.EnvLaunchDryRun, "1")
	steamRoot, _ := managedSkyrimRoot(t)

	if _, err := runVerb(t, "game", "manage", "489830", "--steam-root", steamRoot, "--no-sync"); err != nil {
		t.Fatalf("manage: %v", err)
	}

	// no applied loadout yet → launching without --loadout must refuse
	// with guidance (nothing has ever been synced)
	out, err := runVerb(t, "launch", "--game", "489830")
	if err == nil || !strings.Contains(err.Error(), "no applied loadout") {
		t.Errorf("launch without context: err=%v out=%s, want the no-applied-loadout refusal", err, out)
	}

	// explicit loadout → full dry-run cycle + stable JSON contract
	out, err = runVerb(t, "launch", "--game", "489830", "--loadout", "1", "--json", "--", "-nointro")
	if err != nil {
		t.Fatalf("launch: %v\n%s", err, out)
	}
	var got launchJSON
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("launch JSON: %v\n%s", err, out)
	}
	if got.AppID != 489830 || got.GameID != "CreationEngine.SkyrimSE" || got.InstallationID == 0 {
		t.Errorf("launch JSON identity = %+v", got)
	}
	if got.LoadoutID != 1 || got.LoadoutName != "Loadout A" {
		t.Errorf("launch JSON loadout = %+v", got)
	}
	if len(got.GameArgs) != 1 || got.GameArgs[0] != "-nointro" {
		t.Errorf("game args passthrough = %+v, want [-nointro] (after `--`)", got.GameArgs)
	}
	if got.PreSync == nil || got.PostSync == nil {
		t.Errorf("both sync reports must be present: %+v", got)
	}
	if got.LaunchError != "" {
		t.Errorf("unexpected launch error: %s", got.LaunchError)
	}

	// the launch made loadout 1 active → a second launch without
	// --loadout now resolves the active one
	out, err = runVerb(t, "launch", "--game", "489830", "--json")
	if err != nil {
		t.Fatalf("second launch: %v\n%s", err, out)
	}
	var second launchJSON
	if err := json.Unmarshal([]byte(out), &second); err != nil {
		t.Fatalf("second launch JSON: %v\n%s", err, out)
	}
	if second.LoadoutID != 1 {
		t.Errorf("active-loadout resolution = %+v, want loadout 1", second)
	}

	// text mode sanity
	out, err = runVerb(t, "launch", "--game", "489830")
	if err != nil {
		t.Fatalf("text launch: %v\n%s", err, out)
	}
	if !strings.Contains(out, "pre-run apply") || !strings.Contains(out, "game exited") || !strings.Contains(out, "post-run ingest") {
		t.Errorf("text output missing cycle phases:\n%s", out)
	}
}
