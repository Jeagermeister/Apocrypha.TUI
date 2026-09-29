// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package config

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

// Settings is the user-editable TOML configuration. The field set mirrors the
// terminal-relevant subset of the C# settings inventory (spec: Analysis 03
// §Settings; GUI-only entries like window behavior and language were dropped,
// backlog 0.1). Fields are added as later phases need them.
type Settings struct {
	// DataDir overrides the XDG data home for the datastore, CAS blobs and
	// archives. Must be absolute when set. (C# analog: storage-path setting.)
	DataDir string `toml:"data_dir,omitempty"`

	// MaxParallelDownloads caps concurrent download jobs
	// (spec: Analysis 02 §3 downloads service). Default: 4.
	MaxParallelDownloads int `toml:"max_parallel_downloads"`

	// LogLevel is one of debug, info, warn, error. Default: info.
	LogLevel string `toml:"log_level"`

	// UseSystemExtractor prefers a system-installed 7z binary over the
	// bundled/pure-Go readers
	// (spec: NEXUSMODS_APP_USE_SYSTEM_EXTRACTOR, Analysis 02 §2).
	UseSystemExtractor bool `toml:"use_system_extractor"`

	// RegisterProtocolHandlers allows the app to (re)register nxm:// and
	// ror2mm:// xdg handlers. Registration only ever happens on explicit user
	// action in the TUI or via the associate verb (Plan D11). Default: false.
	RegisterProtocolHandlers bool `toml:"register_protocol_handlers"`
}

// DefaultSettings returns the settings used when no config file exists and as
// the base for partial files.
func DefaultSettings() Settings {
	return Settings{
		MaxParallelDownloads: 4,
		LogLevel:             "info",
	}
}

// Config is the loaded configuration: resolved paths plus settings.
type Config struct {
	// Paths is the resolved directory layout. DataDir already reflects
	// Settings.DataDir when set.
	Paths Paths
	// Settings as loaded (defaults applied).
	Settings Settings
	// File is the absolute path of the TOML file loaded/saved.
	File string
}

// ValidationError reports a settings value that cannot be used.
type ValidationError struct{ Field, Reason string }

func (e *ValidationError) Error() string {
	return fmt.Sprintf("invalid config value %s: %s", e.Field, e.Reason)
}

// ParseError reports a config file that could not be read or parsed.
type ParseError struct {
	File string
	Err  error
}

func (e *ParseError) Error() string {
	return fmt.Sprintf("config file %s: %v", e.File, e.Err)
}

func (e *ParseError) Unwrap() error { return e.Err }

// Load resolves paths and reads the config file if present. A missing file is
// not an error — defaults are returned. An unreadable or malformed file is a
// *ParseError; invalid values are a *ValidationError (fail fast, mirroring the
// reference app's "bad settings must not limp along silently" posture).
func Load() (*Config, error) {
	paths := DefaultPaths()
	cfg := &Config{
		Paths:    paths,
		Settings: DefaultSettings(),
		File:     filepath.Join(paths.ConfigDir, "config.toml"),
	}

	data, err := os.ReadFile(cfg.File)
	switch {
	case errors.Is(err, os.ErrNotExist):
		// First run: defaults stand.
	case err != nil:
		return nil, &ParseError{File: cfg.File, Err: err}
	default:
		if err := toml.Unmarshal(data, &cfg.Settings); err != nil {
			return nil, &ParseError{File: cfg.File, Err: err}
		}
		// Unmarshal only overwrites fields present in the file, so absent
		// keys keep their defaults. An explicitly-empty max_parallel_downloads
		// (0) is treated as unset.
		if cfg.Settings.MaxParallelDownloads == 0 {
			cfg.Settings.MaxParallelDownloads = DefaultSettings().MaxParallelDownloads
		}
	}

	if err := cfg.validate(); err != nil {
		return nil, err
	}
	if cfg.Settings.DataDir != "" {
		cfg.Paths.DataDir = cfg.Settings.DataDir
	}
	return cfg, nil
}

func (c *Config) validate() error {
	s := c.Settings
	if s.MaxParallelDownloads < 1 || s.MaxParallelDownloads > 16 {
		return &ValidationError{"max_parallel_downloads", fmt.Sprintf("must be within [1,16], got %d", s.MaxParallelDownloads)}
	}
	switch strings.ToLower(s.LogLevel) {
	case "debug", "info", "warn", "error":
		s.LogLevel = strings.ToLower(s.LogLevel)
		c.Settings = s
	default:
		return &ValidationError{"log_level", fmt.Sprintf("must be one of debug|info|warn|error, got %q", s.LogLevel)}
	}
	if s.DataDir != "" && !filepath.IsAbs(s.DataDir) {
		return &ValidationError{"data_dir", "must be an absolute path"}
	}
	return nil
}

// Save writes the config file atomically (temp file in the same directory +
// rename), creating ConfigDir (0700) if needed.
func (c *Config) Save() error {
	if err := os.MkdirAll(c.Paths.ConfigDir, 0o700); err != nil {
		return fmt.Errorf("create config dir: %w", err)
	}
	data, err := toml.Marshal(c.Settings)
	if err != nil {
		return fmt.Errorf("encode settings: %w", err)
	}
	tmp, err := os.CreateTemp(c.Paths.ConfigDir, "config.toml.*")
	if err != nil {
		return fmt.Errorf("create temp file: %w", err)
	}
	defer func() {
		_ = tmp.Close()
		_ = os.Remove(tmp.Name()) // no-op once renamed
	}()
	if _, err := tmp.Write(data); err != nil {
		return fmt.Errorf("write temp file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp file: %w", err)
	}
	if err := os.Chmod(tmp.Name(), 0o600); err != nil {
		return fmt.Errorf("chmod temp file: %w", err)
	}
	if err := os.Rename(tmp.Name(), c.File); err != nil {
		return fmt.Errorf("rename into place: %w", err)
	}
	return nil
}

// SlogLevel maps Settings.LogLevel to a slog.Level.
func (c *Config) SlogLevel() slog.Level {
	switch strings.ToLower(c.Settings.LogLevel) {
	case "debug":
		return slog.LevelDebug
	case "warn":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

// OpenLog opens the application log file (StateDir/apocrypha-tui.log, append,
// 0600) and returns a logger plus a closer. The log file is the TUI-safe sink —
// stdout/stderr belong to the terminal UI once it is running (the Bubble Tea
// tea.LogToFile pattern, backlog 0.1).
func (c *Config) OpenLog() (*slog.Logger, io.Closer, error) {
	if err := os.MkdirAll(c.Paths.StateDir, 0o700); err != nil {
		return nil, nil, fmt.Errorf("create state dir: %w", err)
	}
	f, err := os.OpenFile(filepath.Join(c.Paths.StateDir, AppName+".log"),
		os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return nil, nil, fmt.Errorf("open log file: %w", err)
	}
	logger := slog.New(slog.NewTextHandler(f, &slog.HandlerOptions{Level: c.SlogLevel()}))
	return logger, f, nil
}
