// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package linux

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSetDllOverrideExistingSection(t *testing.T) {
	in := "WINE REGISTRY Version 2\n\n[Software\\\\Wine\\\\DllOverrides] 123\n#time=1\n\"api-ms-win-crt-heap-l1-1-0\"=\"native,builtin\"\n\n[Other] 1\n"
	out, changed := setDllOverride(in, "winhttp", WinhttpOverride)
	if !changed {
		t.Fatal("existing section was not changed")
	}
	if !strings.Contains(out, `"winhttp"="native,builtin"`) {
		t.Fatalf("winhttp override missing:\n%s", out)
	}
	if !strings.Contains(out, "[Other] 1") {
		t.Fatalf("following section lost:\n%s", out)
	}
	if again, changed := setDllOverride(out, "winhttp", WinhttpOverride); changed || again != out {
		t.Fatal("override transform is not idempotent")
	}
}

func TestSetDllOverrideReplacesExistingValue(t *testing.T) {
	in := "[Software\\\\Wine\\\\DllOverrides] 1\n\"winhttp\"=\"builtin\"\n"
	out, changed := setDllOverride(in, "winhttp", WinhttpOverride)
	if !changed || !strings.Contains(out, `"winhttp"="native,builtin"`) || strings.Contains(out, `"winhttp"="builtin"`) {
		t.Fatalf("value not replaced:\n%s", out)
	}
}

func TestEnsureWinhttpOverride(t *testing.T) {
	prefix := t.TempDir()
	path := filepath.Join(prefix, "user.reg")
	original := "WINE REGISTRY Version 2\n\n[Software\\\\Wine\\\\DllOverrides] 1\n#time=1\n"
	if err := os.WriteFile(path, []byte(original), 0o644); err != nil {
		t.Fatal(err)
	}
	changed, err := EnsureWinhttpOverride(prefix)
	if err != nil || !changed {
		t.Fatalf("EnsureWinhttpOverride = %v,%v", changed, err)
	}
	data, _ := os.ReadFile(path)
	if !strings.Contains(string(data), `"winhttp"="native,builtin"`) {
		t.Fatalf("override missing:\n%s", data)
	}
	if _, err := os.Stat(path + ".apocrypha.bak"); err != nil {
		t.Fatalf("backup missing: %v", err)
	}
	if changed, err := EnsureWinhttpOverride(prefix); err != nil || changed {
		t.Fatalf("second call = %v,%v (want no change)", changed, err)
	}
}

// TestHasWinhttpOverride — diagnostics detects the override without writing.
func TestHasWinhttpOverride(t *testing.T) {
	prefix := t.TempDir()
	path := filepath.Join(prefix, "user.reg")
	if err := os.WriteFile(path, []byte("WINE REGISTRY Version 2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	set, err := HasWinhttpOverride(prefix)
	if err != nil || set {
		t.Fatalf("HasWinhttpOverride (unset) = %v,%v", set, err)
	}
	if _, err := EnsureWinhttpOverride(prefix); err != nil {
		t.Fatal(err)
	}
	set, err = HasWinhttpOverride(prefix)
	if err != nil || !set {
		t.Fatalf("HasWinhttpOverride (set) = %v,%v", set, err)
	}
	if _, err := HasWinhttpOverride(""); err == nil {
		t.Fatal("empty prefix must error")
	}
}
