// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package config

import (
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// setHome isolates every XDG variable to a temp root so tests never touch the
// developer's real directories.
func setHome(t *testing.T) string {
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

func TestDefaultPathsUsesEnv(t *testing.T) {
	root := setHome(t)
	p := DefaultPaths()
	want := map[string]string{
		"ConfigDir":  filepath.Join(root, "cfg", AppName),
		"DataDir":    filepath.Join(root, "data", AppName),
		"StateDir":   filepath.Join(root, "state", AppName),
		"CacheDir":   filepath.Join(root, "cache", AppName),
		"RuntimeDir": filepath.Join(root, "run", AppName),
	}
	got := map[string]string{
		"ConfigDir": p.ConfigDir, "DataDir": p.DataDir, "StateDir": p.StateDir,
		"CacheDir": p.CacheDir, "RuntimeDir": p.RuntimeDir,
	}
	for k, w := range want {
		if got[k] != w {
			t.Errorf("%s = %q, want %q", k, got[k], w)
		}
		if !filepath.IsAbs(got[k]) {
			t.Errorf("%s is not absolute: %q", k, got[k])
		}
	}
}

func TestDefaultPathsIgnoresRelativeEnv(t *testing.T) {
	root := setHome(t)
	t.Setenv("XDG_CONFIG_HOME", "relative/trap")
	t.Setenv("XDG_DATA_HOME", "")
	p := DefaultPaths()
	if !strings.HasPrefix(p.ConfigDir, root) {
		t.Errorf("relative XDG_CONFIG_HOME was honored: %q", p.ConfigDir)
	}
	if want := filepath.Join(root, ".local", "share", AppName); p.DataDir != want {
		t.Errorf("DataDir = %q, want spec default %q", p.DataDir, want)
	}
}

func TestRuntimeBaseFallback(t *testing.T) {
	setHome(t)
	t.Setenv("XDG_RUNTIME_DIR", "")
	p := DefaultPaths()
	if !filepath.IsAbs(p.RuntimeDir) {
		t.Fatalf("RuntimeDir must be absolute, got %q", p.RuntimeDir)
	}
	// Either /run/user/<uid> (exists on systemd boxes) or the /tmp fallback.
	base := strings.TrimSuffix(p.RuntimeDir, "/"+AppName)
	if !strings.HasPrefix(base, "/run/user/") && !strings.HasPrefix(base, os.TempDir()) {
		t.Errorf("unexpected runtime base fallback: %q", base)
	}
}

func TestLoadDefaultsWhenNoFile(t *testing.T) {
	setHome(t)
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Settings.MaxParallelDownloads != 4 {
		t.Errorf("MaxParallelDownloads = %d, want 4", cfg.Settings.MaxParallelDownloads)
	}
	if cfg.Settings.LogLevel != "info" {
		t.Errorf("LogLevel = %q, want info", cfg.Settings.LogLevel)
	}
	if cfg.Settings.UseSystemExtractor || cfg.Settings.RegisterProtocolHandlers {
		t.Error("bool settings must default to false")
	}
	if cfg.Settings.Palette != "mod console" || cfg.Settings.Density != "standard" ||
		cfg.Settings.BorderStyle != "heavy" || cfg.Settings.LayoutShape != "B" {
		t.Errorf("look defaults = %+v", cfg.Settings)
	}
}

func TestSaveLoadRoundTrip(t *testing.T) {
	setHome(t)
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	cfg.Settings.MaxParallelDownloads = 8
	cfg.Settings.LogLevel = "debug"
	cfg.Settings.UseSystemExtractor = true
	cfg.Settings.Palette = "dracula"
	cfg.Settings.Density = "compact"
	cfg.Settings.BorderStyle = "ascii"
	cfg.Settings.LayoutShape = "C"
	if err := cfg.Save(); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if st, err := os.Stat(cfg.File); err != nil || st.Mode().Perm()&0o077 != 0 {
		t.Errorf("config file perms too open: %v %v", st, err)
	}
	// No temp-file leftovers.
	entries, _ := os.ReadDir(cfg.Paths.ConfigDir)
	for _, e := range entries {
		if e.Name() != "config.toml" {
			t.Errorf("unexpected leftover file in ConfigDir: %s", e.Name())
		}
	}
	reloaded, err := Load()
	if err != nil {
		t.Fatalf("Load after Save: %v", err)
	}
	if reloaded.Settings.MaxParallelDownloads != 8 || reloaded.Settings.LogLevel != "debug" || !reloaded.Settings.UseSystemExtractor {
		t.Errorf("round trip lost values: %+v", reloaded.Settings)
	}
	if reloaded.Settings.Palette != "dracula" || reloaded.Settings.Density != "compact" ||
		reloaded.Settings.BorderStyle != "ascii" || reloaded.Settings.LayoutShape != "C" {
		t.Errorf("round trip lost look values: %+v", reloaded.Settings)
	}
}

func TestLookSettingsCanonicalized(t *testing.T) {
	setHome(t)
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	cfg.Settings.Palette = "Mod-Console"
	cfg.Settings.Density = "HEAVY"
	cfg.Settings.BorderStyle = "double"
	cfg.Settings.LayoutShape = "shape-b"
	if err := cfg.validate(); err != nil {
		t.Fatalf("validate: %v", err)
	}
	if cfg.Settings.Palette != "mod console" || cfg.Settings.Density != "heavy" ||
		cfg.Settings.BorderStyle != "heavy" || cfg.Settings.LayoutShape != "B" {
		t.Fatalf("look not canonicalized: %+v", cfg.Settings)
	}
}

func TestInvalidLookSettings(t *testing.T) {
	for field, apply := range map[string]func(*Settings){
		"palette":      func(s *Settings) { s.Palette = "solarized" },
		"density":      func(s *Settings) { s.Density = "cozy" },
		"border_style": func(s *Settings) { s.BorderStyle = "sparkles" },
		"layout_shape": func(s *Settings) { s.LayoutShape = "D" },
	} {
		cfg := &Config{Settings: DefaultSettings(), Paths: DefaultPaths()}
		apply(&cfg.Settings)
		err := cfg.validate()
		var ve *ValidationError
		if !errors.As(err, &ve) || ve.Field != field {
			t.Errorf("%s validation = %v, want ValidationError(%s)", field, err, field)
		}
	}
}

func TestLoadPartialFileKeepsDefaults(t *testing.T) {
	root := setHome(t)
	dir := filepath.Join(root, "cfg", AppName)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.toml"), []byte("log_level = \"warn\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Settings.LogLevel != "warn" {
		t.Errorf("LogLevel = %q, want warn", cfg.Settings.LogLevel)
	}
	if cfg.Settings.MaxParallelDownloads != 4 {
		t.Errorf("MaxParallelDownloads = %d, want default 4", cfg.Settings.MaxParallelDownloads)
	}
}

func TestLoadMalformedFile(t *testing.T) {
	root := setHome(t)
	dir := filepath.Join(root, "cfg", AppName)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "config.toml")
	if err := os.WriteFile(file, []byte("this is not ]valid[ toml"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := Load()
	var pe *ParseError
	if !errors.As(err, &pe) {
		t.Fatalf("err = %v, want *ParseError", err)
	}
	if pe.File != file {
		t.Errorf("ParseError.File = %q, want %q", pe.File, file)
	}
}

func TestValidation(t *testing.T) {
	cases := []struct {
		name  string
		toml  string
		field string
	}{
		{"bad log level", "log_level = \"trace\"", "log_level"},
		{"negative downloads", "max_parallel_downloads = -1", "max_parallel_downloads"},
		{"too many downloads", "max_parallel_downloads = 99", "max_parallel_downloads"},
		{"relative data dir", "data_dir = \"relative/path\"", "data_dir"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := setHome(t)
			dir := filepath.Join(root, "cfg", AppName)
			if err := os.MkdirAll(dir, 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "config.toml"), []byte(tc.toml), 0o600); err != nil {
				t.Fatal(err)
			}
			_, err := Load()
			var ve *ValidationError
			if !errors.As(err, &ve) {
				t.Fatalf("err = %v, want *ValidationError", err)
			}
			if ve.Field != tc.field {
				t.Errorf("Field = %q, want %q", ve.Field, tc.field)
			}
		})
	}
}

func TestDataDirOverride(t *testing.T) {
	root := setHome(t)
	override := filepath.Join(root, "elsewhere")
	dir := filepath.Join(root, "cfg", AppName)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	toml := "data_dir = " + quoteTOML(override) + "\n"
	if err := os.WriteFile(filepath.Join(dir, "config.toml"), []byte(toml), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Paths.DataDir != override {
		t.Errorf("Paths.DataDir = %q, want override %q", cfg.Paths.DataDir, override)
	}
}

func TestFullGameBackupSetting(t *testing.T) {
	root := setHome(t)
	dir := filepath.Join(root, "cfg", AppName)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.toml"), []byte("full_game_backup = true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !cfg.Settings.FullGameBackup {
		t.Error("full_game_backup = true did not load")
	}
	if DefaultSettings().FullGameBackup {
		t.Error("full_game_backup must default to false")
	}
}

func quoteTOML(s string) string { return "\"" + strings.ReplaceAll(s, "\\", "\\\\") + "\"" }

func TestSlogLevelMapping(t *testing.T) {
	for level, want := range map[string]slog.Level{
		"debug": slog.LevelDebug, "info": slog.LevelInfo,
		"warn": slog.LevelWarn, "error": slog.LevelError,
	} {
		c := &Config{Settings: Settings{LogLevel: level}}
		if got := c.SlogLevel(); got != want {
			t.Errorf("SlogLevel(%q) = %v, want %v", level, got, want)
		}
	}
}

func TestOpenLog(t *testing.T) {
	setHome(t)
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	logger, closer, err := cfg.OpenLog()
	if err != nil {
		t.Fatalf("OpenLog: %v", err)
	}
	logger.Info("hello", "phase", 0)
	if err := closer.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(cfg.Paths.StateDir, AppName+".log"))
	if err != nil {
		t.Fatalf("read log: %v", err)
	}
	if !strings.Contains(string(data), "hello") {
		t.Errorf("log file missing entry: %q", string(data))
	}
}
