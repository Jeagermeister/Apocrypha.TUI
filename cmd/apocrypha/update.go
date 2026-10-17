// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package main

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
)

// newUpdateCmd updates an installed dev build from the checkout it was built
// from: fast-forward that checkout, then rebuild + reinstall (binary, launcher,
// desktop entry, icons). Release builds will use the download-based self-updater
// (plan task 7.5) instead of shelling out to git/make.
func newUpdateCmd() *cobra.Command {
	var checkOnly bool
	cmd := &cobra.Command{
		Use:   "update",
		Short: "Update this build from its source checkout (--check to preview)",
		Long: "Update an installed build from the git checkout it was built from:\n" +
			"`git pull --ff-only`, then `make install` (binary, launcher, desktop\n" +
			"entry, icons). With --check, only report whether the checkout is behind\n" +
			"its upstream.\n\n" +
			"Works for builds produced by `make` in a checkout; a downloaded release\n" +
			"will use the release self-updater instead (task 7.5).",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if sourceDir == "" {
				return fmt.Errorf("update: this build has no embedded source checkout — " +
					"reinstall it, or use the release self-updater (plan task 7.5)")
			}
			if _, err := os.Stat(filepath.Join(sourceDir, ".git")); err != nil {
				return fmt.Errorf("update: %s is not a git checkout: %w", sourceDir, err)
			}

			out := cmd.OutOrStdout()
			if checkOnly {
				res, err := checkUpdate(sourceDir)
				if err != nil {
					return err
				}
				if jsonOutput {
					return renderJSON(out, res)
				}
				fmt.Fprintln(out, res.Summary())
				return nil
			}
			if jsonOutput {
				return fmt.Errorf("update: --json is only meaningful with --check (applying streams git/make output)")
			}
			return runUpdate(out, sourceDir, installPrefix)
		},
	}
	cmd.Flags().BoolVar(&checkOnly, "check", false, "check for updates without applying them")
	return cmd
}

// updateCheck is the machine-readable result of `update --check`.
type updateCheck struct {
	Upstream string `json:"upstream"`
	Ahead    int    `json:"ahead"`
	Behind   int    `json:"behind"`
	UpToDate bool   `json:"up_to_date"`
}

// Summary renders a human line for the check result.
func (u updateCheck) Summary() string {
	if u.Behind == 0 {
		s := "✓ up to date with " + u.Upstream
		if u.Ahead > 0 {
			s += fmt.Sprintf(" (%d local commit(s) not pushed)", u.Ahead)
		}
		return s
	}
	s := fmt.Sprintf("⇣ %d commit(s) behind %s — run `apocrypha update`", u.Behind, u.Upstream)
	if u.Ahead > 0 {
		s += fmt.Sprintf("; %d local commit(s) not pushed", u.Ahead)
	}
	return s
}

// checkUpdate fetches the upstream and compares the checkout against it.
func checkUpdate(dir string) (updateCheck, error) {
	var res updateCheck
	upstream, err := gitOut(dir, "rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{u}")
	if err != nil {
		return res, fmt.Errorf("update check: no upstream branch: %w", err)
	}
	res.Upstream = upstream
	if _, err := gitOut(dir, "fetch", "--quiet"); err != nil {
		return res, fmt.Errorf("update check: git fetch failed: %w", err)
	}
	counts, err := gitOut(dir, "rev-list", "--left-right", "--count", "HEAD...@{u}")
	if err != nil {
		return res, fmt.Errorf("update check: %w", err)
	}
	fields := strings.Fields(counts)
	if len(fields) != 2 {
		return res, fmt.Errorf("update check: unexpected git output %q", counts)
	}
	res.Ahead, _ = strconv.Atoi(fields[0])
	res.Behind, _ = strconv.Atoi(fields[1])
	res.UpToDate = res.Behind == 0
	return res, nil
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

// gitOut runs git in dir and returns trimmed combined output.
func gitOut(dir string, args ...string) (string, error) {
	full := append([]string{"-C", dir}, args...)
	c := exec.Command("git", full...)
	var buf bytes.Buffer
	c.Stdout, c.Stderr = &buf, &buf
	err := c.Run()
	return strings.TrimSpace(buf.String()), err
}
