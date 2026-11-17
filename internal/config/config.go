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

	// FullGameBackup turns the per-game backup ignore lists off (the C#
	// BannerlordSettings.DoFullGameBackup analog): base modules and
	// runtime-generated files back up like any other file. Default: false.
	FullGameBackup bool `toml:"full_game_backup"`

	// RegisterProtocolHandlers allows the app to (re)register nxm:// and
	// ror2mm:// xdg handlers. Registration only ever happens on explicit user
	// action in the TUI or via the associate verb (Plan D11). Default: false.
	RegisterProtocolHandlers bool `toml:"register_protocol_handlers"`

	// Look settings (2.8.1/D40). The values are validated and canonicalized on
	// load; the TUI resolves them through internal/ui/theme. Palette is the
	// "mod console" direction by default, density is the row-pitch variant,
	// border_style is rounded|heavy|ascii|none, and layout_shape is A|B|C.
	Palette     string `toml:"palette"`
	Density     string `toml:"density"`
	BorderStyle string `toml:"border_style"`
	LayoutShape string `toml:"layout_shape"`

	// WelcomeShown records that the first-run welcome note was dismissed
	// (the C# WelcomeSettings.HasShownWelcomeMessage analog). Replayable from
	// the palette regardless.
	WelcomeShown bool `toml:"welcome_shown"`

	// SkipUpdateVersion is the release tag the user asked not to be reminded
	// about (`apocrypha update --skip vX.Y.Z`). Empty = no skip.
	SkipUpdateVersion string `toml:"skip_update_version,omitempty"`
}

// DefaultSettings returns the settings used when no config file exists and as
// the base for partial files.
func DefaultSettings() Settings {
	return Settings{
		MaxParallelDownloads: 4,
		LogLevel:             "info",
		Palette:              "mod console",
		Density:              "standard",
		BorderStyle:          "heavy",
		LayoutShape:          "B",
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
	default:
		return &ValidationError{"log_level", fmt.Sprintf("must be one of debug|info|warn|error, got %q", s.LogLevel)}
	}
	if p, ok := canonicalLook(s.Palette, lookPalettes); !ok {
		return &ValidationError{"palette", fmt.Sprintf("must be one of dark|mod console|dracula|nord|tokyo night|monokai|light, got %q", s.Palette)}
	} else {
		s.Palette = p
	}
	if d, ok := canonicalLook(s.Density, lookDensities); !ok {
		return &ValidationError{"density", fmt.Sprintf("must be one of compact|standard|heavy, got %q", s.Density)}
	} else {
		s.Density = d
	}
	if b, ok := canonicalLook(s.BorderStyle, lookBorders); !ok {
		return &ValidationError{"border_style", fmt.Sprintf("must be one of rounded|heavy|ascii|none, got %q", s.BorderStyle)}
	} else {
		s.BorderStyle = b
	}
	if shape, ok := canonicalLook(s.LayoutShape, lookShapes); !ok {
		return &ValidationError{"layout_shape", fmt.Sprintf("must be one of A|B|C, got %q", s.LayoutShape)}
	} else {
		s.LayoutShape = shape
	}
	c.Settings = s
	if s.DataDir != "" && !filepath.IsAbs(s.DataDir) {
		return &ValidationError{"data_dir", "must be an absolute path"}
	}
	return nil
}

// lookPalettes etc. are the canonical config spellings. They intentionally do
// not import internal/ui/theme: config is the lower layer, and keeping the
// values here lets `apocrypha status` validate a hand-edited file before the UI
// exists.
var (
	lookPalettes = map[string]string{
		"dark": "dark", "modconsole": "mod console", "dracula": "dracula",
		"nord": "nord", "tokyonight": "tokyo night", "monokai": "monokai", "light": "light",
	}
	lookDensities = map[string]string{
		"compact": "compact", "standard": "standard", "heavy": "heavy",
	}
	lookBorders = map[string]string{
		"rounded": "rounded", "round": "rounded", "heavy": "heavy", "double": "heavy",
		"ascii": "ascii", "plain": "ascii", "none": "none", "off": "none",
	}
	lookShapes = map[string]string{
		"a": "A", "shapea": "A", "controlroom": "A",
		"b": "B", "shapeb": "B", "modconsole": "B",
		"c": "C", "shapec": "C", "editorial": "C",
	}
)

func canonicalLook(s string, allowed map[string]string) (string, bool) {
	v, ok := allowed[normalizeLook(s)]
	return v, ok
}

func normalizeLook(s string) string {
	return strings.ToLower(strings.NewReplacer(" ", "", "-", "", "_", "").Replace(strings.TrimSpace(s)))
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
