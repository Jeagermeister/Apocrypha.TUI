// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package executor

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestGuardVanishedGameFiles(t *testing.T) {
	gameTree := BuildTree(nil, nil, []DesiredFile{{Path: "g.bin", Layer: LayerGame, Hash: hA}})
	modTree := BuildTree(nil, nil, []DesiredFile{{Path: "m.esp", Layer: LayerMod, Hash: hA}})
	emptyTree := BuildTree(nil, nil, nil)

	// version known + zero game nodes ⇒ refuse (MAIN:1185-1189)
	if err := guardVanishedGameFiles(modTree, true); !errors.Is(err, ErrVanishedGameFiles) {
		t.Errorf("mod-only tree with known version: err = %v, want ErrVanishedGameFiles", err)
	}
	if err := guardVanishedGameFiles(emptyTree, true); !errors.Is(err, ErrVanishedGameFiles) {
		t.Errorf("empty tree with known version: err = %v, want ErrVanishedGameFiles", err)
	}
	// any game node ⇒ pass (:1177)
	if err := guardVanishedGameFiles(gameTree, true); err != nil {
		t.Errorf("game-file tree must pass: %v", err)
	}
	// unknown version ⇒ pass (:1179-1183 — legitimately zero game files)
	if err := guardVanishedGameFiles(modTree, false); err != nil {
		t.Errorf("unknown version must pass: %v", err)
	}
}

func TestProbeExecutableInUse(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "game.bin")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	// a plain idle file is not in use
	inUse, err := probeExecutableInUse(bin)
	if err != nil || inUse {
		t.Errorf("idle file: inUse = %v, err = %v; want false, nil", inUse, err)
	}
	// a missing executable is not "in use" (SynchronizerService.cs:295-296
	// resolves first; a game without the binary cannot be running it)
	inUse, err = probeExecutableInUse(filepath.Join(dir, "absent"))
	if err != nil || inUse {
		t.Errorf("missing file: inUse = %v, err = %v; want false, nil", inUse, err)
	}

	// a RUNNING binary refuses write-opens with EACCES — /proc/self/exe is
	// the live test process itself (the Linux analog of the Windows
	// FileShare.None probe, SynchronizerService.cs:313-325)
	if runtime.GOOS == "linux" {
		inUse, err = probeExecutableInUse("/proc/self/exe")
		if err != nil {
			t.Errorf("live-exe probe error: %v", err)
		}
		if !inUse {
			t.Error("the running test binary must probe as in-use")
		}
	}
}

func TestErrorSentinelsDistinct(t *testing.T) {
	// scenarios assert with errors.Is — sentinels must not alias
	all := []error{ErrVanishedGameFiles, ErrExecutableInUse, ErrNoSuchLoadout,
		ErrUnclassifiable, ErrFileChangedDuringSync}
	for i, a := range all {
		for j, b := range all {
			if i != j && errors.Is(a, b) {
				t.Errorf("sentinel %d Is sentinel %d", i, j)
			}
		}
	}
}
