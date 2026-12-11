// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/config"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/release"
)

// newUpdateCmd updates an installed dev build from the checkout it was built
// from (fast-forward + rebuild + reinstall), and checks the release feed for
// packaged builds. In-place download/replace lands with 7.5.
func newUpdateCmd() *cobra.Command {
	var checkOnly bool
	var skipTag string
	var unskip bool
	cmd := &cobra.Command{
		Use:   "update",
		Short: "Update a dev build from its checkout, or check the release feed",
		Long: "For builds produced by `make` in a checkout: `git pull --ff-only`, then\n" +
			"`make install` (binary, launcher, desktop entry, icons). With --check,\n" +
			"only report whether the checkout is behind its upstream.\n\n" +
			"For packaged/archive releases: check the project's release feed and\n" +
			"report the matching asset for this install (5.4 checks; in-place\n" +
			"self-update lands in 7.5). The feed is public; APOCRYPHA_RELEASE_TOKEN\n" +
			"raises the API rate limit and opens a private feed.\n\n" +
			"--skip vX.Y.Z silences one release tag; --unskip clears it.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			out := cmd.OutOrStdout()
			switch {
			case skipTag != "" && unskip:
				return fmt.Errorf("update: --skip and --unskip are mutually exclusive")
			case skipTag != "":
				return setSkipVersion(out, skipTag)
			case unskip:
				return setSkipVersion(out, "")
			}

			if sourceDir != "" {
				if _, err := os.Stat(filepath.Join(sourceDir, ".git")); err == nil {
					return runCheckoutUpdate(out, sourceDir, checkOnly)
				}
			}
			return runReleaseUpdate(out, checkOnly)
		},
	}
	cmd.Flags().BoolVar(&checkOnly, "check", false, "check for updates without applying them")
	cmd.Flags().StringVar(&skipTag, "skip", "", "silence this release tag (e.g. v0.2.0)")
	cmd.Flags().BoolVar(&unskip, "unskip", false, "clear the skipped release tag")
	return cmd
}

// updateCheck is the machine-readable result of a checkout `update --check`.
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

// runCheckoutUpdate handles checkout-built installs (the existing dev lane).
func runCheckoutUpdate(out io.Writer, dir string, checkOnly bool) error {
	if checkOnly {
		res, err := checkUpdate(dir)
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
	return runUpdate(out, dir, installPrefix)
}

// releaseCheck is the machine-readable result of a release `update --check`.
type releaseCheck struct {
	Installed  string `json:"installed"`
	Latest     string `json:"latest,omitempty"`
	Available  bool   `json:"available"`
	Skipped    bool   `json:"skipped"`
	UpToDate   bool   `json:"up_to_date"`
	Method     string `json:"method"`
	Asset      string `json:"asset,omitempty"`
	AssetURL   string `json:"asset_url,omitempty"`
	ReleaseURL string `json:"release_url,omitempty"`
}

// Summary renders the release check for humans.
func (r releaseCheck) Summary() string {
	if !r.Available {
		return fmt.Sprintf("✓ up to date (%s is the latest release)", r.Latest)
	}
	if r.Skipped {
		return fmt.Sprintf("· %s available but skipped — `apocrypha update --unskip` to be reminded", r.Latest)
	}
	line := fmt.Sprintf("⇣ %s available (installed %s)", r.Latest, r.Installed)
	if r.Asset != "" {
		line += " — " + r.Asset
	} else {
		line += " — no matching " + release.AssetHint(release.Method(r.Method)) + " asset"
	}
	if r.ReleaseURL != "" {
		line += "\n   " + r.ReleaseURL
	}
	return line
}

// runReleaseUpdate checks the release feed; applying is 7.5's job.
func runReleaseUpdate(out io.Writer, checkOnly bool) error {
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	res, err := checkRelease(ctx, version)
	if err != nil {
		return err
	}
	if jsonOutput {
		return renderJSON(out, res)
	}
	fmt.Fprintln(out, res.Summary())
	if checkOnly || res.UpToDate {
		return nil
	}
	fmt.Fprintln(out, "   download the asset above (or use your package manager); in-place self-update lands in 7.5")
	return nil
}

// checkRelease queries the release feed, compares against current and matches
// the install's asset. Skip-version is read from the config file.
func checkRelease(ctx context.Context, current string) (releaseCheck, error) {
	rel, err := release.NewClient().Latest(ctx)
	if err != nil {
		return releaseCheck{}, err
	}
	method := release.DetectMethod(executablePath())
	res := releaseCheck{
		Installed:  current,
		Latest:     rel.Tag,
		Method:     string(method),
		ReleaseURL: rel.URL,
	}
	res.Available = release.IsNewer(current, rel.Tag)
	if asset, ok := release.PickAsset(rel.Assets, runtime.GOARCH, method); ok {
		res.Asset, res.AssetURL = asset.Name, asset.DownloadURL
	}
	if res.Available {
		if cfg, err := config.Load(); err == nil &&
			cfg.Settings.SkipUpdateVersion != "" &&
			release.SameVersion(cfg.Settings.SkipUpdateVersion, rel.Tag) {
			res.Skipped = true
		}
	}
	res.UpToDate = !res.Available || res.Skipped
	return res, nil
}

func executablePath() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	return exe
}

// setSkipVersion persists (or clears) the skipped release tag.
func setSkipVersion(out io.Writer, tag string) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	cfg.Settings.SkipUpdateVersion = strings.TrimSpace(tag)
	if err := cfg.Save(); err != nil {
		return err
	}
	if jsonOutput {
		return renderJSON(out, map[string]string{"skipped_version": cfg.Settings.SkipUpdateVersion})
	}
	if tag == "" {
		fmt.Fprintln(out, "✓ update reminders restored (no skipped version)")
		return nil
	}
	fmt.Fprintf(out, "✓ skipping %s — `apocrypha update --unskip` to undo\n", tag)
	return nil
}

// checkAppUpdate is the TUI About overlay's async check: checkout builds use
// git, packaged builds use the release feed.
func checkAppUpdate() (string, error) {
	if sourceDir != "" {
		if _, err := os.Stat(filepath.Join(sourceDir, ".git")); err == nil {
			res, err := checkUpdate(sourceDir)
			if err != nil {
				return "", err
			}
			return res.Summary(), nil
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	res, err := checkRelease(ctx, version)
	if err != nil {
		return "", err
	}
	return res.Summary(), nil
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
