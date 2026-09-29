// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package extract

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"
)

// TempManager hands out private scratch directories for extraction under a
// single managed base directory.
//
// spec: IFileExtractorSettings rationale (Analysis 02 §2) — the reference
// implementation extracts under the application state directory, never under
// the world-writable system /tmp: extraction targets must not be predictable
// or shared with other users, and they must survive next to the app's other
// state for crash-recovery sweeps. Base directories are created 0700 and
// every scratch dir is 0700.
//
// TempManager is safe for concurrent use. Cleanup functions are idempotent;
// CleanupAll removes every scratch dir still tracked as live.
type TempManager struct {
	mu   sync.Mutex
	base string
	live map[string]struct{}
}

// NewTempManager creates (0700) and returns a manager rooted at baseDir.
func NewTempManager(baseDir string) (*TempManager, error) {
	if baseDir == "" {
		return nil, errors.New("extract: TempManager: empty base directory")
	}
	if err := os.MkdirAll(baseDir, 0o700); err != nil {
		return nil, fmt.Errorf("extract: temp base dir: %w", err)
	}
	if err := os.Chmod(baseDir, 0o700); err != nil { // MkdirAll applies umask; force private
		return nil, fmt.Errorf("extract: temp base dir: %w", err)
	}
	return &TempManager{base: baseDir, live: map[string]struct{}{}}, nil
}

// Base returns the manager's root directory.
func (m *TempManager) Base() string { return m.base }

// New creates a fresh 0700 scratch directory under Base. The returned
// cleanup removes it (once; safe to call multiple times and from any
// goroutine). Directories removed via cleanup are untracked; anything still
// live is swept by CleanupAll.
func (m *TempManager) New() (string, func(), error) {
	dir, err := os.MkdirTemp(m.base, "extract-*")
	if err != nil {
		return "", nil, fmt.Errorf("extract: temp dir: %w", err)
	}
	if err := os.Chmod(dir, 0o700); err != nil { // MkdirTemp already uses 0700; belt and braces
		_ = os.RemoveAll(dir)
		return "", nil, fmt.Errorf("extract: temp dir: %w", err)
	}
	m.mu.Lock()
	m.live[dir] = struct{}{}
	m.mu.Unlock()

	var once sync.Once
	cleanup := func() {
		once.Do(func() {
			m.mu.Lock()
			delete(m.live, dir)
			m.mu.Unlock()
			_ = os.RemoveAll(dir)
		})
	}
	return dir, cleanup, nil
}

// CleanupAll removes every scratch dir this manager still tracks as live
// (i.e. whose cleanup was never called) and untracks them. The base
// directory itself is kept. Dirs from crashed *other* processes are not
// swept here — a startup sweep of Base is a composition-root concern.
func (m *TempManager) CleanupAll() error {
	m.mu.Lock()
	dirs := make([]string, 0, len(m.live))
	for d := range m.live {
		dirs = append(dirs, d)
	}
	m.live = map[string]struct{}{}
	m.mu.Unlock()

	slices.Sort(dirs)
	var errs []error
	for _, d := range dirs {
		if err := os.RemoveAll(d); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// DefaultBaseDir returns the standard extraction-scratch root:
// $XDG_STATE_HOME/apocrypha-tui/temp, falling back to
// $HOME/.local/state/apocrypha-tui/temp (the XDG default), and — only when no
// home directory is known — a namespaced dir under os.TempDir().
//
// spec: IFileExtractorSettings rationale (Analysis 02 §2) — never plain /tmp.
func DefaultBaseDir() string {
	if x := os.Getenv("XDG_STATE_HOME"); x != "" && filepath.IsAbs(x) {
		return filepath.Join(x, "apocrypha-tui", "temp")
	}
	if h, err := os.UserHomeDir(); err == nil && h != "" {
		return filepath.Join(h, ".local", "state", "apocrypha-tui", "temp")
	}
	// Last resort (no HOME, e.g. some service contexts): still namespaced
	// and created 0700 by NewTempManager, never a bare shared /tmp path.
	return filepath.Join(os.TempDir(), "apocrypha-tui", "temp")
}
