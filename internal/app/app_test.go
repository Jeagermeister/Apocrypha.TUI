// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package app

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func setXDG(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	t.Setenv("HOME", root)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, "cfg"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(root, "data"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(root, "state"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(root, "cache"))
	t.Setenv("XDG_RUNTIME_DIR", filepath.Join(root, "run"))
	return root
}

func TestOpenAndClose(t *testing.T) {
	root := setXDG(t)
	ctx := context.Background()

	a, err := Open(ctx)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if a.Config == nil || a.Logger == nil || a.DB == nil || a.Journal == nil || a.CAS == nil || a.Jobs == nil {
		t.Fatal("subsystem not wired")
	}
	// Datastore file created at the documented location.
	if _, err := os.Stat(filepath.Join(root, "data", "apocrypha-tui", DatastoreFile)); err != nil {
		t.Errorf("datastore file: %v", err)
	}
	// CAS directory structure exists.
	if _, err := os.Stat(filepath.Join(root, "data", "apocrypha-tui", CASDir, "blobs")); err != nil {
		t.Errorf("cas blobs dir: %v", err)
	}
	if err := a.Close(); err != nil {
		t.Errorf("Close: %v", err)
	}
	if err := a.Close(); err != nil { // idempotent
		t.Errorf("second Close: %v", err)
	}
}

func TestOpenIsReentrant(t *testing.T) {
	setXDG(t)
	ctx := context.Background()
	a1, err := Open(ctx)
	if err != nil {
		t.Fatalf("first Open: %v", err)
	}
	v1 := a1.DB.SchemaVersion()
	if err := a1.Close(); err != nil {
		t.Fatal(err)
	}
	a2, err := Open(ctx)
	if err != nil {
		t.Fatalf("second Open: %v", err)
	}
	defer func() { _ = a2.Close() }()
	if a2.DB.SchemaVersion() != v1 {
		t.Errorf("schema version changed: %q → %q", v1, a2.DB.SchemaVersion())
	}
}
