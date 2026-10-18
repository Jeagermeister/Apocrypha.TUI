// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVersionText(t *testing.T) {
	oldSrc, oldPrefix := sourceDir, installPrefix
	defer func() { sourceDir, installPrefix = oldSrc, oldPrefix }()
	sourceDir = "/src/checkout"
	installPrefix = "/home/u/.local"

	root := newRootCmd()
	root.SetArgs([]string{"version"})
	var buf strings.Builder
	root.SetOut(&buf)
	root.SetErr(&buf)
	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	for _, want := range []string{"apocrypha " + version, "source:", "/src/checkout", "prefix:", "/home/u/.local"} {
		if !strings.Contains(out, want) {
			t.Fatalf("version output missing %q:\n%s", want, out)
		}
	}
}

func TestVersionTextReleaseBuild(t *testing.T) {
	oldSrc, oldPrefix := sourceDir, installPrefix
	defer func() { sourceDir, installPrefix = oldSrc, oldPrefix }()
	sourceDir = ""
	installPrefix = ""

	var buf strings.Builder
	printBuildInfo(&buf, buildInfo{Version: "0.1.0", Go: "go1.27.1", OS: "linux", Arch: "amd64"})
	out := buf.String()
	if !strings.Contains(out, "(release build)") || !strings.Contains(out, "packaged release") {
		t.Fatalf("release version output:\n%s", out)
	}
	if strings.Contains(out, "apocrypha update --check") {
		t.Fatalf("release output points at the dev updater:\n%s", out)
	}
}

func TestVersionJSON(t *testing.T) {
	oldSrc := sourceDir
	defer func() { sourceDir = oldSrc }()
	sourceDir = "/src/checkout"

	root := newRootCmd()
	root.SetArgs([]string{"--json", "version"})
	var buf strings.Builder
	root.SetOut(&buf)
	root.SetErr(&buf)
	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}
	var info buildInfo
	if err := json.Unmarshal([]byte(buf.String()), &info); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, buf.String())
	}
	if info.Version != version || info.Source != "/src/checkout" || info.OS == "" {
		t.Fatalf("info = %+v", info)
	}
}

// fakeGit puts a git stub on PATH that answers the three calls checkUpdate
// makes. behind/ahead are what `rev-list --left-right --count` reports.
func fakeGit(t *testing.T, behind, ahead int) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	script := fmt.Sprintf(`#!/bin/sh
case "$*" in
  *rev-parse*) printf 'origin/main\n' ;;
  *rev-list*) printf '%d\t%d\n' %d %d ;;
  *) : ;;
esac
`, ahead, behind, ahead, behind)
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	return dir
}

func TestUpdateCheckBehind(t *testing.T) {
	dir := fakeGit(t, 3, 0)
	res, err := checkUpdate(dir)
	if err != nil {
		t.Fatal(err)
	}
	if res.Behind != 3 || res.Ahead != 0 || res.UpToDate {
		t.Fatalf("res = %+v, want 3 behind", res)
	}
	if !strings.Contains(res.Summary(), "3 commit(s) behind origin/main") {
		t.Fatalf("summary = %q", res.Summary())
	}
}

func TestUpdateCheckUpToDate(t *testing.T) {
	dir := fakeGit(t, 0, 2)
	res, err := checkUpdate(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !res.UpToDate || res.Ahead != 2 {
		t.Fatalf("res = %+v, want up to date with 2 ahead", res)
	}
	if !strings.Contains(res.Summary(), "up to date") {
		t.Fatalf("summary = %q", res.Summary())
	}
}

func TestUpdateCheckCLI(t *testing.T) {
	dir := fakeGit(t, 1, 0)
	oldSrc := sourceDir
	defer func() { sourceDir = oldSrc }()
	sourceDir = dir

	root := newRootCmd()
	root.SetArgs([]string{"update", "--check"})
	var buf strings.Builder
	root.SetOut(&buf)
	root.SetErr(&buf)
	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "1 commit(s) behind") {
		t.Fatalf("output = %q", buf.String())
	}
}
