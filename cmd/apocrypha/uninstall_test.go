// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/config"
)

// seedAppDirs creates the standard data/config/state layout under the test
// XDG root and returns the three paths.
func seedAppDirs(t *testing.T, withMarker bool) (data, cfgDir, state string) {
	t.Helper()
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(cfg.Paths.DataDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if withMarker {
		if err := os.WriteFile(filepath.Join(cfg.Paths.DataDir, "apocrypha.db"), []byte("db"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(cfg.Paths.ConfigDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := cfg.Save(); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(cfg.Paths.StateDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfg.Paths.StateDir, "apocrypha-tui.log"), []byte("log"), 0o600); err != nil {
		t.Fatal(err)
	}
	return cfg.Paths.DataDir, cfg.Paths.ConfigDir, cfg.Paths.StateDir
}

// TestUninstallConfirmsAndRemoves — no --yes lists the plan and refuses; with
// --yes the data/config/state dirs are removed.
func TestUninstallConfirmsAndRemoves(t *testing.T) {
	isolateXDG(t)
	data, cfgDir, state := seedAppDirs(t, true)

	out, err := runVerb(t, "uninstall")
	if err == nil || !strings.Contains(err.Error(), "--yes") {
		t.Fatalf("err = %v (out %s), want --yes refusal", err, out)
	}
	if !strings.Contains(out, "uninstall will remove") || !strings.Contains(out, "game folders are NOT touched") {
		t.Fatalf("refusal plan missing:\n%s", out)
	}
	for _, p := range []string{data, cfgDir, state} {
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("%s removed despite refusal: %v", p, err)
		}
	}

	out, err = runVerb(t, "uninstall", "--yes")
	if err != nil {
		t.Fatalf("uninstall --yes: %v\n%s", err, out)
	}
	for _, p := range []string{data, cfgDir, state} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Fatalf("%s still exists after uninstall", p)
		}
	}
	if !strings.Contains(out, "removed Apocrypha app data") || !strings.Contains(out, "binary itself is left in place") {
		t.Fatalf("completion output:\n%s", out)
	}
}

// TestUninstallKeepConfig — only the data dir goes.
func TestUninstallKeepConfig(t *testing.T) {
	isolateXDG(t)
	data, cfgDir, state := seedAppDirs(t, true)

	if out, err := runVerb(t, "uninstall", "--yes", "--keep-config"); err != nil {
		t.Fatalf("uninstall: %v\n%s", err, out)
	}
	if _, err := os.Stat(data); !os.IsNotExist(err) {
		t.Fatal("data dir survived --keep-config")
	}
	if _, err := os.Stat(cfgDir); err != nil {
		t.Fatal("config dir removed despite --keep-config")
	}
	if _, err := os.Stat(state); err != nil {
		t.Fatal("state dir removed despite --keep-config")
	}
}

// TestUninstallRefusesForeignDataDir — a user-set data_dir without our
// datastore/CAS markers must never be remove-all'd.
func TestUninstallRefusesForeignDataDir(t *testing.T) {
	isolateXDG(t)
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	foreign := filepath.Join(t.TempDir(), "precious")
	if err := os.MkdirAll(foreign, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(foreign, "important.txt"), []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg.Settings.DataDir = foreign
	if err := cfg.Save(); err != nil {
		t.Fatal(err)
	}

	_, err = runVerb(t, "uninstall", "--yes")
	if err == nil || !strings.Contains(err.Error(), "does not contain an Apocrypha datastore") {
		t.Fatalf("err = %v, want the foreign-dir refusal", err)
	}
	if _, err := os.Stat(filepath.Join(foreign, "important.txt")); err != nil {
		t.Fatal("foreign file was deleted")
	}
}

// TestUninstallNothingToRemove — a clean environment reports instead of
// failing.
func TestUninstallNothingToRemove(t *testing.T) {
	isolateXDG(t)
	out, err := runVerb(t, "uninstall", "--yes")
	if err != nil {
		t.Fatalf("uninstall: %v\n%s", err, out)
	}
	if !strings.Contains(out, "nothing to remove") {
		t.Fatalf("output = %s", out)
	}
}

// TestUninstallJSONRefusalIsPure — D16: under --json the refusal must not
// print prose before the error.
func TestUninstallJSONRefusalIsPure(t *testing.T) {
	isolateXDG(t)
	seedAppDirs(t, true)
	out, err := runVerb(t, "uninstall", "--json")
	if err == nil || !strings.Contains(err.Error(), "--yes") {
		t.Fatalf("err = %v", err)
	}
	if strings.TrimSpace(out) != "" {
		t.Fatalf("json refusal printed prose:\n%s", out)
	}
}
