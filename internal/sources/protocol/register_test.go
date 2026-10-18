// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package protocol

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type fakeRunner struct {
	calls [][]string
	out   map[string]string
}

func (f *fakeRunner) Run(_ context.Context, name string, args ...string) (string, error) {
	f.calls = append(f.calls, append([]string{name}, args...))
	if f.out != nil {
		return f.out[name], nil
	}
	return "", nil
}

func writeDesktop(t *testing.T, dir, execLine string) string {
	t.Helper()
	apps := filepath.Join(dir, "applications")
	if err := os.MkdirAll(apps, 0o755); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(apps, "apocrypha.desktop")
	body := "[Desktop Entry]\nType=Application\nName=Apocrypha\nExec=" + execLine +
		"\nMimeType=x-scheme-handler/nxm;x-scheme-handler/ror2mm;\n"
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func fakeExecutable(t *testing.T, dir, name string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestRegisterCreatesEscapingWrapper(t *testing.T) {
	dataHome := t.TempDir()
	bin := fakeExecutable(t, t.TempDir(), filepath.Join("dir with space", "apocrypha-launch"))
	p := writeDesktop(t, dataHome, "\""+bin+"\" %u")
	fr := &fakeRunner{out: map[string]string{"xdg-mime": "apocrypha.desktop\n"}}
	res, err := Register(context.Background(), RegisterOptions{
		Scheme: "nxm", DataHome: dataHome, AllowTemporary: true,
	}, fr)
	if err != nil {
		t.Fatalf("register: %v", err)
	}
	if res.Wrapper == "" {
		t.Fatal("expected a wrapper for a path with spaces")
	}
	wrapper, err := os.ReadFile(res.Wrapper)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(wrapper), "exec '"+bin+"' \"$@\"") {
		t.Fatalf("wrapper = %s", wrapper)
	}
	entry, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(entry), "Exec="+res.Wrapper+" %u") {
		t.Fatalf("entry Exec not rewritten:\n%s", entry)
	}
	var sawDesktopDB, sawSettings bool
	for _, c := range fr.calls {
		if c[0] == "update-desktop-database" {
			sawDesktopDB = true
		}
		if c[0] == "xdg-settings" && strings.Join(c[1:], " ") ==
			"set default-url-scheme-handler nxm apocrypha.desktop" {
			sawSettings = true
		}
	}
	if !sawDesktopDB || !sawSettings {
		t.Fatalf("calls = %v", fr.calls)
	}
}

func TestRegisterNormalPathNoWrapper(t *testing.T) {
	dataHome := t.TempDir()
	bin := fakeExecutable(t, t.TempDir(), "apocrypha-launch")
	p := writeDesktop(t, dataHome, bin+" %u")
	fr := &fakeRunner{out: map[string]string{"xdg-mime": "apocrypha.desktop"}}
	res, err := Register(context.Background(), RegisterOptions{
		Scheme: "ror2mm", DataHome: dataHome, AllowTemporary: true,
	}, fr)
	if err != nil {
		t.Fatal(err)
	}
	if res.Wrapper != "" {
		t.Fatalf("unexpected wrapper %q", res.Wrapper)
	}
	entry, _ := os.ReadFile(p)
	if !strings.Contains(string(entry), "Exec="+bin+" %u") {
		t.Fatalf("entry changed unexpectedly:\n%s", entry)
	}
}

func TestRegisterRequiresMimeType(t *testing.T) {
	dataHome := t.TempDir()
	apps := filepath.Join(dataHome, "applications")
	if err := os.MkdirAll(apps, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(apps, "apocrypha.desktop"),
		[]byte("[Desktop Entry]\nExec=/usr/bin/true %u\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := Register(context.Background(), RegisterOptions{
		Scheme: "nxm", DataHome: dataHome, AllowTemporary: true,
	}, &fakeRunner{})
	if err == nil || !strings.Contains(err.Error(), "does not declare") {
		t.Fatalf("err = %v", err)
	}
}

func TestRegisterRejectsTemporaryBuild(t *testing.T) {
	dataHome := t.TempDir()
	bin := fakeExecutable(t, t.TempDir(), "apocrypha-launch")
	writeDesktop(t, dataHome, bin+" %u")
	_, err := Register(context.Background(), RegisterOptions{Scheme: "nxm", DataHome: dataHome}, &fakeRunner{})
	if err == nil || !strings.Contains(err.Error(), "temporary build") {
		t.Fatalf("err = %v", err)
	}
}

func TestRegisterMissingEntry(t *testing.T) {
	_, err := Register(context.Background(), RegisterOptions{
		Scheme: "nxm", DataHome: t.TempDir(), DataDirs: []string{t.TempDir()},
	}, &fakeRunner{})
	if !errors.Is(err, ErrNotInstalled) {
		t.Fatalf("err = %v", err)
	}
}
