// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestUpdateRequiresSourceCheckout(t *testing.T) {
	oldSrc, oldPrefix := sourceDir, installPrefix
	defer func() { sourceDir, installPrefix = oldSrc, oldPrefix }()
	sourceDir = ""

	root := newRootCmd()
	root.SetArgs([]string{"update"})
	var buf strings.Builder
	root.SetOut(&buf)
	root.SetErr(&buf)

	err := root.Execute()
	if err == nil || !strings.Contains(err.Error(), "no embedded source checkout") {
		t.Fatalf("err = %v, want the no-source guidance", err)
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

	root := newRootCmd()
	root.SetArgs([]string{"update"})
	var buf strings.Builder
	root.SetOut(&buf)
	root.SetErr(&buf)
	if err := root.Execute(); err != nil {
		t.Fatalf("update: %v (output: %s)", err, buf.String())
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
	if !strings.Contains(buf.String(), "updated — restart apocrypha") {
		t.Fatalf("missing completion message:\n%s", buf.String())
	}
}

func TestUpdateRejectsNonGitDir(t *testing.T) {
	oldSrc := sourceDir
	defer func() { sourceDir = oldSrc }()
	sourceDir = t.TempDir() // exists, no .git

	root := newRootCmd()
	root.SetArgs([]string{"update"})
	var buf strings.Builder
	root.SetOut(&buf)
	root.SetErr(&buf)

	err := root.Execute()
	if err == nil || !strings.Contains(err.Error(), "not a git checkout") {
		t.Fatalf("err = %v, want the not-a-git-checkout error", err)
	}
}
