// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
)

// newUpdateCmd updates an installed dev build from the checkout it was built
// from: fast-forward that checkout, then rebuild + reinstall (binary, launcher,
// desktop entry, icons). Release builds will use the download-based self-updater
// (plan task 7.5) instead of shelling out to git/make.
func newUpdateCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "update",
		Short: "Update this build from its source checkout",
		Long: "Update an installed build from the git checkout it was built from:\n" +
			"`git pull --ff-only`, then `make install` (binary, launcher, desktop\n" +
			"entry, icons). Works for builds produced by `make` in a checkout; a\n" +
			"downloaded release will use the release self-updater instead (task 7.5).",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if sourceDir == "" {
				return fmt.Errorf("update: this build has no embedded source checkout — " +
					"reinstall it, or use the release self-updater (plan task 7.5)")
			}
			if _, err := os.Stat(filepath.Join(sourceDir, ".git")); err != nil {
				return fmt.Errorf("update: %s is not a git checkout: %w", sourceDir, err)
			}
			return runUpdate(cmd.OutOrStdout(), sourceDir, installPrefix)
		},
	}
}

// runUpdate performs the fast-forward and reinstall, streaming both commands'
// output to out.
func runUpdate(out io.Writer, dir, prefix string) error {
	run := func(label string, argv ...string) error {
		c := exec.Command(argv[0], argv[1:]...)
		c.Stdout, c.Stderr = out, out
		fmt.Fprintf(out, "→ %s\n", strings.Join(c.Args, " "))
		if err := c.Run(); err != nil {
			return fmt.Errorf("update: %s failed: %w", label, err)
		}
		return nil
	}

	if err := run("git pull", "git", "-C", dir, "pull", "--ff-only"); err != nil {
		return err
	}

	install := []string{"make", "-C", dir, "install"}
	if prefix != "" {
		install = append(install, "PREFIX="+prefix)
	}
	if err := run("make install", install...); err != nil {
		return err
	}

	fmt.Fprintln(out, "✓ updated — restart apocrypha to use the new build")
	return nil
}
