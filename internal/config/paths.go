// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

// Package config resolves the application's XDG directory layout and loads/saves
// user settings.
//
// XDG resolution follows the freedesktop Base Directory Specification: environment
// overrides are honored only when they contain ABSOLUTE paths — a relative value is
// treated as unset. The C# reference learned this the hard way: a "known path" that
// silently resolved to a relative junk value took out game registration on headless
// boxes (spec: KnownPaths.MyGamesOrFallback, assets/bethesda/stop-patterns.md §5).
package config

import (
	"os"
	"path/filepath"
	"strconv"
)

// AppName is the per-user directory name appended to each XDG base.
const AppName = "apocrypha-tui"

// Paths is the fully-resolved XDG directory layout for the application.
// Every field is an absolute path.
type Paths struct {
	// ConfigDir holds config.toml ($XDG_CONFIG_HOME/apocrypha-tui).
	ConfigDir string
	// DataDir holds the datastore and CAS blobs ($XDG_DATA_HOME/apocrypha-tui),
	// unless overridden by Settings.DataDir.
	DataDir string
	// StateDir holds logs and temporary extraction dirs
	// ($XDG_STATE_HOME/apocrypha-tui).
	StateDir string
	// CacheDir holds regenerable caches ($XDG_CACHE_HOME/apocrypha-tui).
	CacheDir string
	// RuntimeDir holds the single-instance socket and lockfile
	// ($XDG_RUNTIME_DIR/apocrypha-tui, with fallbacks).
	RuntimeDir string
}

// DefaultPaths resolves the XDG base directories from the environment, applying
// spec defaults relative to $HOME. It does not create anything on disk.
func DefaultPaths() Paths {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		// Last-resort guard: never emit relative paths (see package doc).
		home = "/"
	}
	return Paths{
		ConfigDir:  filepath.Join(xdgDir("XDG_CONFIG_HOME", filepath.Join(home, ".config")), AppName),
		DataDir:    filepath.Join(xdgDir("XDG_DATA_HOME", filepath.Join(home, ".local", "share")), AppName),
		StateDir:   filepath.Join(xdgDir("XDG_STATE_HOME", filepath.Join(home, ".local", "state")), AppName),
		CacheDir:   filepath.Join(xdgDir("XDG_CACHE_HOME", filepath.Join(home, ".cache")), AppName),
		RuntimeDir: filepath.Join(runtimeBase(), AppName),
	}
}

// xdgDir returns the env-named base directory, or def when the variable is unset,
// empty, or relative (relative values are ignored per the XDG spec).
func xdgDir(env, def string) string {
	if v := os.Getenv(env); v != "" && filepath.IsAbs(v) {
		return v
	}
	return def
}

// runtimeBase resolves $XDG_RUNTIME_DIR. The spec deliberately defines no default;
// we fall back to /run/user/<uid> when that directory exists, else a per-uid /tmp
// directory (created 0700 by callers, e.g. the single-instance code in Phase 2.6).
func runtimeBase() string {
	if v := os.Getenv("XDG_RUNTIME_DIR"); v != "" && filepath.IsAbs(v) {
		return v
	}
	if uid := os.Getuid(); uid >= 0 {
		candidate := filepath.Join("/run", "user", strconv.Itoa(uid))
		if st, err := os.Stat(candidate); err == nil && st.IsDir() {
			return candidate
		}
	}
	return filepath.Join(os.TempDir(), AppName+"-"+strconv.Itoa(os.Getuid()))
}
