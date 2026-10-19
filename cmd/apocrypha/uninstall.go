// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/config"
)

// newUninstallCmd is the `uninstall-app` analog (backlog 5.4): remove the
// application's data (datastore, CAS blobs, archives) and — unless
// --keep-config — its config, state/logs and caches. The binary itself stays;
// removing that is the package manager's job.
func newUninstallCmd() *cobra.Command {
	var yes, keepConfig bool
	cmd := &cobra.Command{
		Use:   "uninstall",
		Short: "Remove Apocrypha's data, config and state (the binary stays)",
		Long: "Remove this user's Apocrypha state:\n" +
			"  · data dir — datastore, CAS blobs, archives\n" +
			"  · config dir — config.toml\n" +
			"  · state dir — logs and temp extraction dirs\n" +
			"  · cache dir — regenerable caches\n\n" +
			"The game folders are NOT touched. --keep-config keeps the config,\n" +
			"state and cache dirs (only the data dir is removed). The command\n" +
			"prints what it will delete and refuses without --yes.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runUninstall(cmd.OutOrStdout(), yes, keepConfig)
		},
	}
	cmd.Flags().BoolVar(&yes, "yes", false, "confirm deletion of the listed directories (required)")
	cmd.Flags().BoolVar(&keepConfig, "keep-config", false, "keep config, logs and caches; remove only the data dir")
	return cmd
}

// uninstallTarget is one directory the verb may remove.
type uninstallTarget struct {
	label string
	path  string
}

// uninstallResult is the --json shape.
type uninstallResult struct {
	Removed []string `json:"removed"`
	Kept    []string `json:"kept,omitempty"`
	Missing []string `json:"missing,omitempty"`
}

func runUninstall(out io.Writer, confirmed, keepConfig bool) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	data := uninstallTarget{"data (datastore, CAS blobs, archives)", cfg.Paths.DataDir}
	configT := uninstallTarget{"config", cfg.Paths.ConfigDir}
	state := uninstallTarget{"state (logs, temp)", cfg.Paths.StateDir}
	cache := uninstallTarget{"cache", cfg.Paths.CacheDir}

	if err := safeDataDir(data.path); err != nil {
		return err
	}
	// Config/state/cache are only ours when they carry the app directory
	// name — a hand-edited XDG root must never turn this into an rm -rf.
	for _, t := range []uninstallTarget{configT, state, cache} {
		if t.path == "" || filepath.Base(t.path) != config.AppName {
			return fmt.Errorf("uninstall: refusing unexpected %s path %q", t.label, t.path)
		}
	}

	targets := []uninstallTarget{data}
	kept := []uninstallTarget{configT, state, cache}
	if !keepConfig {
		targets = append(targets, kept...)
		kept = nil
	}

	var result uninstallResult
	var todo, missing []uninstallTarget
	for _, t := range targets {
		switch _, err := os.Stat(t.path); {
		case err == nil:
			todo = append(todo, t)
		case os.IsNotExist(err):
			missing = append(missing, t)
			result.Missing = append(result.Missing, t.path)
		default:
			return fmt.Errorf("uninstall: stat %s: %w", t.path, err)
		}
	}
	for _, t := range kept {
		result.Kept = append(result.Kept, t.path)
	}
	if len(todo) == 0 {
		if jsonOutput {
			return renderJSON(out, result)
		}
		fmt.Fprintln(out, "nothing to remove — no Apocrypha data found")
		return nil
	}

	if !confirmed {
		if jsonOutput {
			return fmt.Errorf("uninstall: pass --yes to confirm")
		}
		fmt.Fprintln(out, "uninstall will remove:")
		for _, t := range todo {
			fmt.Fprintf(out, "  · %-42s %s\n", t.label, t.path)
		}
		if len(kept) > 0 {
			fmt.Fprintln(out, "keeping:")
			for _, t := range kept {
				fmt.Fprintf(out, "  · %-42s %s\n", t.label, t.path)
			}
		}
		fmt.Fprintln(out, "game folders are NOT touched.")
		return fmt.Errorf("uninstall: pass --yes to confirm")
	}

	for _, t := range todo {
		if err := os.RemoveAll(t.path); err != nil {
			return fmt.Errorf("uninstall: remove %s: %w", t.path, err)
		}
		result.Removed = append(result.Removed, t.path)
	}
	if jsonOutput {
		return renderJSON(out, result)
	}
	fmt.Fprintln(out, "✓ removed Apocrypha app data")
	for _, p := range result.Removed {
		fmt.Fprintln(out, "  · "+p)
	}
	if len(result.Kept) > 0 {
		fmt.Fprintln(out, "kept:")
		for _, p := range result.Kept {
			fmt.Fprintln(out, "  · "+p)
		}
	}
	fmt.Fprintln(out, "  the apocrypha binary itself is left in place; remove it with your package manager or `rm`")
	return nil
}

// safeDataDir guards the one user-configurable path: it must be absolute, not
// the filesystem root/home, and look like an Apocrypha data dir (datastore or
// CAS store present) before anything is deleted.
func safeDataDir(path string) error {
	if path == "" || !filepath.IsAbs(path) {
		return fmt.Errorf("uninstall: data dir %q is not an absolute path", path)
	}
	clean := filepath.Clean(path)
	home, _ := os.UserHomeDir()
	if home != "" && clean == filepath.Clean(home) {
		return fmt.Errorf("uninstall: refusing to remove the home directory %q", clean)
	}
	if clean == string(filepath.Separator) || clean == "." {
		return fmt.Errorf("uninstall: refusing to remove %q", clean)
	}
	markers := []string{"apocrypha.db", "cas"}
	for _, m := range markers {
		if _, err := os.Stat(filepath.Join(clean, m)); err == nil {
			return nil
		}
	}
	if _, err := os.Stat(clean); os.IsNotExist(err) {
		return nil // nothing to remove; the caller reports it
	}
	return fmt.Errorf("uninstall: refusing %q — it does not contain an Apocrypha datastore (apocrypha.db) or CAS store", clean)
}
