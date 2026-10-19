// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/config"
)

// feedServer serves a release feed under /releases/latest.
func feedServer(t *testing.T, status int, latest string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/releases/latest" {
			t.Errorf("unexpected path %q", r.URL.Path)
		}
		if status != http.StatusOK {
			w.WriteHeader(status)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"tag_name":%q,"html_url":"https://example.test/releases/tag/%s","assets":[
			{"name":"apocrypha_9.9.9_linux_%s.tar.gz","browser_download_url":"https://example.test/tar"},
			{"name":"apocrypha_9.9.9_linux_%s.deb","browser_download_url":"https://example.test/deb"}
		]}`, latest, latest, runtime.GOARCH, runtime.GOARCH)
	}))
	t.Cleanup(srv.Close)
	t.Setenv("APOCRYPHA_RELEASE_API", srv.URL)
	t.Setenv("APOCRYPHA_RELEASE_TOKEN", "")
	return srv
}

// TestUpdateReleaseCheckNeedsToken — a private feed without a token maps to
// actionable guidance (not a raw HTTP error).
func TestUpdateReleaseCheckNeedsToken(t *testing.T) {
	oldSrc := sourceDir
	defer func() { sourceDir = oldSrc }()
	sourceDir = ""
	feedServer(t, http.StatusForbidden, "v9.9.9")

	out, err := runVerb(t, "update", "--check")
	if err == nil || !strings.Contains(err.Error(), "APOCRYPHA_RELEASE_TOKEN") {
		t.Fatalf("err = %v (output %s), want the token guidance", err, out)
	}
}

// TestUpdateReleaseCheckNewer — a newer release reports the matching arch
// asset and the release page.
func TestUpdateReleaseCheckNewer(t *testing.T) {
	oldSrc, oldVer := sourceDir, version
	defer func() { sourceDir, version = oldSrc, oldVer }()
	sourceDir = ""
	version = "v0.1.0"
	isolateXDG(t)
	feedServer(t, http.StatusOK, "v9.9.9")

	out, err := runVerb(t, "update", "--check")
	if err != nil {
		t.Fatalf("update --check: %v\n%s", err, out)
	}
	for _, want := range []string{"v9.9.9 available", "installed v0.1.0",
		"apocrypha_9.9.9_linux_" + runtime.GOARCH + ".tar.gz",
		"https://example.test/releases/tag/v9.9.9"} {
		if !strings.Contains(out, want) {
			t.Fatalf("output missing %q:\n%s", want, out)
		}
	}

	// Up-to-date feed prints the reassuring line.
	feedServer(t, http.StatusOK, "v0.1.0")
	out, err = runVerb(t, "update", "--check")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "up to date") {
		t.Fatalf("up-to-date output = %s", out)
	}
}

// TestUpdateSkipVersion — --skip persists the tag, checks honour it, and
// --unskip clears it.
func TestUpdateSkipVersion(t *testing.T) {
	oldSrc, oldVer := sourceDir, version
	defer func() { sourceDir, version = oldSrc, oldVer }()
	sourceDir = ""
	version = "v0.1.0"
	isolateXDG(t)
	feedServer(t, http.StatusOK, "v9.9.9")

	if out, err := runVerb(t, "update", "--skip", "v9.9.9"); err != nil {
		t.Fatalf("skip: %v\n%s", err, out)
	}
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Settings.SkipUpdateVersion != "v9.9.9" {
		t.Fatalf("skip setting = %q", cfg.Settings.SkipUpdateVersion)
	}
	out, err := runVerb(t, "update", "--check")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "skipped") {
		t.Fatalf("check did not honour the skip:\n%s", out)
	}

	if out, err := runVerb(t, "update", "--unskip"); err != nil {
		t.Fatalf("unskip: %v\n%s", err, out)
	}
	cfg, _ = config.Load()
	if cfg.Settings.SkipUpdateVersion != "" {
		t.Fatalf("unskip left %q", cfg.Settings.SkipUpdateVersion)
	}
	if out, _ := runVerb(t, "update", "--check"); !strings.Contains(out, "available") {
		t.Fatalf("reminders not restored:\n%s", out)
	}
}

func TestUpdatePullsAndReinstalls(t *testing.T) {
	oldSrc, oldPrefix := sourceDir, installPrefix
	defer func() { sourceDir, installPrefix = oldSrc, oldPrefix }()

	repo := t.TempDir()
	if err := os.Mkdir(filepath.Join(repo, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	calls := filepath.Join(t.TempDir(), "calls")
	fakebin := t.TempDir()
	for _, name := range []string{"git", "make"} {
		script := fmt.Sprintf(
			"#!/bin/sh\n{ printf '%%s' %q; for a in \"$@\"; do printf ' %%s' \"$a\"; done; printf '\\n'; } >> \"$CALLS_FILE\"\n",
			name)
		if err := os.WriteFile(filepath.Join(fakebin, name), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("CALLS_FILE", calls)
	t.Setenv("PATH", fakebin+string(os.PathListSeparator)+os.Getenv("PATH"))
	sourceDir = repo
	installPrefix = "/tmp/apocrypha-prefix"

	out, err := runVerb(t, "update")
	if err != nil {
		t.Fatalf("update: %v (output: %s)", err, out)
	}

	got, err := os.ReadFile(calls)
	if err != nil {
		t.Fatal(err)
	}
	log := string(got)
	if !strings.Contains(log, "git -C "+repo+" pull --ff-only") {
		t.Fatalf("git pull not invoked correctly:\n%s", log)
	}
	if !strings.Contains(log, "make -C "+repo+" install PREFIX=/tmp/apocrypha-prefix") {
		t.Fatalf("make install not invoked correctly:\n%s", log)
	}
	if !strings.Contains(out, "updated — restart apocrypha") {
		t.Fatalf("missing completion message:\n%s", out)
	}
}

// TestUpdateNonGitDirFallsBackToRelease — a checkout without .git is treated
// as a release install (checkout updates cannot work there).
func TestUpdateNonGitDirFallsBackToRelease(t *testing.T) {
	oldSrc, oldVer := sourceDir, version
	defer func() { sourceDir, version = oldSrc, oldVer }()
	sourceDir = t.TempDir() // exists, no .git
	version = "v0.1.0"
	isolateXDG(t)
	feedServer(t, http.StatusOK, "v9.9.9")

	out, err := runVerb(t, "update", "--check")
	if err != nil {
		t.Fatalf("update --check: %v\n%s", err, out)
	}
	if !strings.Contains(out, "v9.9.9 available") {
		t.Fatalf("did not fall back to the release feed:\n%s", out)
	}
}

// TestUpdateSkipJSON — --json keeps the machine contract (no prose).
func TestUpdateSkipJSON(t *testing.T) {
	isolateXDG(t)
	out, err := runVerb(t, "update", "--skip", "v9.9.9", "--json")
	if err != nil {
		t.Fatalf("skip: %v\n%s", err, out)
	}
	if !strings.Contains(out, `"skipped_version": "v9.9.9"`) {
		t.Fatalf("json output = %q", out)
	}
}
