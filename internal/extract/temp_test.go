// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package extract

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestTempManagerLifecycle(t *testing.T) {
	base := filepath.Join(t.TempDir(), "state", "temp")
	m, err := NewTempManager(base)
	if err != nil {
		t.Fatalf("NewTempManager: %v", err)
	}
	if info, err := os.Stat(base); err != nil {
		t.Fatalf("base dir not created: %v", err)
	} else if info.Mode().Perm() != 0o700 {
		t.Errorf("base perm = %04o, want 0700", info.Mode().Perm())
	}

	d1, cleanup1, err := m.New()
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	d2, _, err := m.New()
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	d3, _, err := m.New()
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	for _, d := range []string{d1, d2, d3} {
		if !strings.HasPrefix(d, base) {
			t.Errorf("scratch dir %s outside base %s", d, base)
		}
		if info, err := os.Stat(d); err != nil {
			t.Errorf("scratch dir missing: %v", err)
		} else if info.Mode().Perm() != 0o700 {
			t.Errorf("scratch perm = %04o, want 0700", info.Mode().Perm())
		}
	}

	// Individual cleanup removes only its own dir and is idempotent.
	cleanup1()
	cleanup1()
	if _, err := os.Stat(d1); !os.IsNotExist(err) {
		t.Errorf("d1 still exists after cleanup (err = %v)", err)
	}
	if _, err := os.Stat(d2); err != nil {
		t.Errorf("d2 vanished: %v", err)
	}

	// CleanupAll sweeps the rest but keeps the base.
	if err := m.CleanupAll(); err != nil {
		t.Fatalf("CleanupAll: %v", err)
	}
	for _, d := range []string{d2, d3} {
		if _, err := os.Stat(d); !os.IsNotExist(err) {
			t.Errorf("%s still exists after CleanupAll (err = %v)", d, err)
		}
	}
	if _, err := os.Stat(base); err != nil {
		t.Errorf("base removed by CleanupAll: %v", err)
	}
	// CleanupAll with nothing live is a no-op.
	if err := m.CleanupAll(); err != nil {
		t.Errorf("second CleanupAll: %v", err)
	}
}

func TestTempManagerRejectsEmptyBase(t *testing.T) {
	if _, err := NewTempManager(""); err == nil {
		t.Fatal("NewTempManager(\"\") should fail")
	}
}

// TestTempManagerConcurrent exercises the mutex-protected bookkeeping under
// the race detector.
func TestTempManagerConcurrent(t *testing.T) {
	m, err := NewTempManager(filepath.Join(t.TempDir(), "base"))
	if err != nil {
		t.Fatalf("NewTempManager: %v", err)
	}
	var wg sync.WaitGroup
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			dir, cleanup, err := m.New()
			if err != nil {
				t.Errorf("New: %v", err)
				return
			}
			if err := os.WriteFile(filepath.Join(dir, "f"), []byte("x"), 0o600); err != nil {
				t.Errorf("write: %v", err)
			}
			cleanup()
		}()
	}
	wg.Wait()
	if err := m.CleanupAll(); err != nil {
		t.Errorf("CleanupAll: %v", err)
	}
	entries, err := os.ReadDir(m.Base())
	if err != nil {
		t.Fatalf("ReadDir(base): %v", err)
	}
	if len(entries) != 0 {
		t.Errorf("base not empty after cleanup: %d entries", len(entries))
	}
}

func TestDefaultBaseDir(t *testing.T) {
	t.Run("XDG_STATE_HOME wins", func(t *testing.T) {
		home := t.TempDir()
		xdg := t.TempDir()
		t.Setenv("HOME", home)
		t.Setenv("XDG_STATE_HOME", xdg)
		want := filepath.Join(xdg, "apocrypha-tui", "temp")
		if got := DefaultBaseDir(); got != want {
			t.Errorf("DefaultBaseDir() = %q, want %q", got, want)
		}
	})
	t.Run("relative XDG_STATE_HOME is ignored", func(t *testing.T) {
		home := t.TempDir()
		t.Setenv("HOME", home)
		t.Setenv("XDG_STATE_HOME", "relative/state")
		want := filepath.Join(home, ".local", "state", "apocrypha-tui", "temp")
		if got := DefaultBaseDir(); got != want {
			t.Errorf("DefaultBaseDir() = %q, want %q", got, want)
		}
	})
	t.Run("HOME fallback follows XDG default", func(t *testing.T) {
		home := t.TempDir()
		t.Setenv("HOME", home)
		t.Setenv("XDG_STATE_HOME", "")
		want := filepath.Join(home, ".local", "state", "apocrypha-tui", "temp")
		if got := DefaultBaseDir(); got != want {
			t.Errorf("DefaultBaseDir() = %q, want %q", got, want)
		}
	})
	t.Run("no HOME falls back to namespaced temp", func(t *testing.T) {
		t.Setenv("HOME", "")
		t.Setenv("XDG_STATE_HOME", "")
		got := DefaultBaseDir()
		if !strings.Contains(got, "apocrypha-tui") {
			t.Errorf("DefaultBaseDir() = %q, want a namespaced path even without HOME", got)
		}
	})
}
