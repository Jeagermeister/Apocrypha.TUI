// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package extract

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// findSevenZip locates a system 7-Zip binary the same way the fallback does;
// tests that need it skip cleanly when absent.
func findSevenZip() string {
	for _, name := range []string{"7zz", "7z"} {
		if p, err := exec.LookPath(name); err == nil {
			return p
		}
	}
	return ""
}

// mockFallback stands in for the external binary in lifecycle tests.
type mockFallback struct {
	files map[string]string
	err   error
	calls int
}

func (m *mockFallback) Extract(_ context.Context, archivePath, destDir string) error {
	m.calls++
	if m.err != nil {
		return m.err
	}
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return err
	}
	for name, content := range m.files {
		p := filepath.Join(destDir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			return err
		}
	}
	return nil
}

func TestSevenZipFallbackRoundTrip(t *testing.T) {
	bin := findSevenZip()
	if bin == "" {
		t.Skip("no system 7z/7zz binary; skipping fallback round-trip")
	}
	dir := t.TempDir()
	src := filepath.Join(dir, "src")
	writeTestFile(t, src, "fomod/ModuleConfig.xml", "<config/>")
	writeTestFile(t, src, "plugin.esp", "esp-data")

	// Create an archive with the system binary, then extract it back through
	// the fallback (binary → archive → binary round-trip). Run inside src so
	// 7z stores relative entry names.
	archive := filepath.Join(dir, "made-by-7z.7z")
	cmd := exec.Command(bin, "a", archive, "*")
	cmd.Dir = src
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("7z a: %v\n%s", err, out)
	}

	fb := NewSevenZipFallback(bin)
	dest := filepath.Join(dir, "out")
	if err := fb.Extract(context.Background(), archive, dest); err != nil {
		t.Fatalf("fallback Extract: %v", err)
	}
	files := readTree(t, dest)
	byPath := map[string]string{}
	for _, f := range files {
		byPath[f.path] = f.content
	}
	if byPath["fomod/ModuleConfig.xml"] != "<config/>" || byPath["plugin.esp"] != "esp-data" {
		t.Errorf("round-trip content = %v", byPath)
	}
}

// TestSevenZipFallbackPureGoCanReadSystemArchive double-checks the primary
// path on a system-created 7z (the fallback should not even be needed).
func TestSevenZipFallbackPureGoCanReadSystemArchive(t *testing.T) {
	bin := findSevenZip()
	if bin == "" {
		t.Skip("no system 7z/7zz binary")
	}
	dir := t.TempDir()
	src := filepath.Join(dir, "src")
	writeTestFile(t, src, "a.txt", "alpha")
	archive := filepath.Join(dir, "sys.7z")
	cmd := exec.Command(bin, "a", archive, "*")
	cmd.Dir = src
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("7z a: %v\n%s", err, out)
	}
	fsys, format, err := Open(archive)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer CloseFS(fsys)
	if format != FormatSevenZip {
		t.Fatalf("format = %v, want 7z", format)
	}
	if got := fsTree(t, fsys); got["a.txt"] != "alpha" {
		t.Errorf("tree = %v", got)
	}
}

func TestSevenZipFallbackBinaryResolution(t *testing.T) {
	t.Run("missing explicit binary", func(t *testing.T) {
		fb := NewSevenZipFallback(filepath.Join(t.TempDir(), "definitely-not-7z"))
		err := fb.Extract(context.Background(), "whatever.7z", t.TempDir())
		if err == nil {
			t.Fatal("Extract with a bogus binary should fail")
		}
		var fe *FallbackError
		if !errors.As(err, &fe) {
			t.Fatalf("err = %v, want *FallbackError", err)
		}
		if !strings.Contains(fe.Error(), fe.Binary) {
			t.Errorf("message %q should name the binary", fe.Error())
		}
	})

	t.Run("PATH resolution failure is typed", func(t *testing.T) {
		t.Setenv("PATH", t.TempDir()) // empty dir → no 7zz/7z
		fb := NewSevenZipFallback("")
		err := fb.Extract(context.Background(), "whatever.7z", t.TempDir())
		if !errors.Is(err, ErrNoSevenZipBinary) {
			t.Fatalf("err = %v, want ErrNoSevenZipBinary", err)
		}
	})

	t.Run("empty binary resolves from PATH", func(t *testing.T) {
		if findSevenZip() == "" {
			t.Skip("no system 7z/7zz binary")
		}
		dir := t.TempDir()
		src := filepath.Join(dir, "src")
		writeTestFile(t, src, "x.txt", "x")
		archive := filepath.Join(dir, "x.7z")
		bin := findSevenZip()
		cmd := exec.Command(bin, "a", archive, "*")
		cmd.Dir = src
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("7z a: %v\n%s", err, out)
		}
		fb := NewSevenZipFallback("") // resolve 7zz → 7z at Extract time
		dest := filepath.Join(dir, "out")
		if err := fb.Extract(context.Background(), archive, dest); err != nil {
			t.Fatalf("Extract: %v", err)
		}
		if b, err := os.ReadFile(filepath.Join(dest, "x.txt")); err != nil || string(b) != "x" {
			t.Errorf("x.txt = (%q, %v)", b, err)
		}
	})

	t.Run("canceled context", func(t *testing.T) {
		if findSevenZip() == "" {
			t.Skip("no system 7z/7zz binary")
		}
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		err := NewSevenZipFallback("").Extract(ctx, "whatever.7z", t.TempDir())
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("err = %v, want context.Canceled", err)
		}
	})
}

func TestOpenWithFallbackPureGoPath(t *testing.T) {
	dir := t.TempDir()
	zipPath := filepath.Join(dir, "mod.zip")
	writeTestZip(t, zipPath, []zipTestEntry{{name: "a.txt", content: "aaa"}})

	tmp, err := NewTempManager(filepath.Join(dir, "tmpbase"))
	if err != nil {
		t.Fatalf("NewTempManager: %v", err)
	}
	mock := &mockFallback{files: map[string]string{"should-not-appear": "x"}}

	fsys, format, cleanup, err := OpenWithFallback(zipPath, mock, tmp)
	if err != nil {
		t.Fatalf("OpenWithFallback: %v", err)
	}
	if format != FormatZip {
		t.Errorf("format = %v, want zip", format)
	}
	if mock.calls != 0 {
		t.Errorf("fallback was invoked %d times, want 0", mock.calls)
	}
	got := fsTree(t, fsys)
	if got["a.txt"] != "aaa" {
		t.Errorf("tree = %v", got)
	}
	if cleanup == nil {
		t.Fatal("cleanup must never be nil on success")
	}
	cleanup()
	cleanup() // idempotent
	// Base dir must be untouched by the pure-Go path.
	entries, err := os.ReadDir(tmp.Base())
	if err != nil {
		t.Fatalf("ReadDir(base): %v", err)
	}
	if len(entries) != 0 {
		t.Errorf("temp base not empty after pure-Go open: %d entries", len(entries))
	}
}

func TestOpenWithFallbackUsesBinary(t *testing.T) {
	dir := t.TempDir()
	// A truncated zip: sniff succeeds, pure-Go decode fails → fallback.
	zipPath := filepath.Join(dir, "broken.fomod")
	writeTestZip(t, zipPath, []zipTestEntry{{name: "a.txt", content: "aaa"}})
	raw, err := os.ReadFile(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	broken := filepath.Join(dir, "broken-cut.fomod")
	if err := os.WriteFile(broken, raw[:len(raw)-20], 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Open(broken); err == nil {
		t.Fatal("precondition: Open must fail on the corrupt archive")
	}

	tmp, err := NewTempManager(filepath.Join(dir, "tmpbase"))
	if err != nil {
		t.Fatalf("NewTempManager: %v", err)
	}
	mock := &mockFallback{files: map[string]string{
		"rescued/a.txt": "aaa",
		"rescued/b.txt": "bbb",
	}}

	fsys, _, cleanup, err := OpenWithFallback(broken, mock, tmp)
	if err != nil {
		t.Fatalf("OpenWithFallback: %v", err)
	}
	if mock.calls != 1 {
		t.Fatalf("fallback calls = %d, want 1", mock.calls)
	}
	got := fsTree(t, fsys)
	if got["rescued/a.txt"] != "aaa" || got["rescued/b.txt"] != "bbb" {
		t.Errorf("tree = %v, want rescued files", got)
	}

	// The scratch dir must exist while live and vanish after cleanup.
	entries, err := os.ReadDir(tmp.Base())
	if err != nil || len(entries) != 1 {
		t.Fatalf("expected one live scratch dir, got %v (err %v)", entries, err)
	}
	scratch := filepath.Join(tmp.Base(), entries[0].Name())
	cleanup()
	if _, err := os.Stat(scratch); !os.IsNotExist(err) {
		t.Errorf("scratch dir still exists after cleanup (err = %v)", err)
	}
	// FS reads after cleanup must fail, not panic.
	if _, err := fs.ReadFile(fsys, "rescued/a.txt"); err == nil {
		t.Error("reading through the FS after cleanup should fail")
	}
}

func TestOpenWithFallbackNoFallbackConfigured(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "junk.fomod")
	if err := os.WriteFile(p, []byte("not an archive at all"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, _, cleanup, err := OpenWithFallback(p, nil, nil)
	if !errors.Is(err, ErrUnknownFormat) {
		t.Fatalf("err = %v, want ErrUnknownFormat", err)
	}
	if cleanup != nil {
		t.Error("cleanup must be nil on failure")
	}
}

func TestOpenWithFallbackBothFail(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "junk.fomod")
	if err := os.WriteFile(p, []byte("not an archive at all"), 0o644); err != nil {
		t.Fatal(err)
	}
	tmp, err := NewTempManager(filepath.Join(dir, "tmpbase"))
	if err != nil {
		t.Fatalf("NewTempManager: %v", err)
	}
	mock := &mockFallback{err: errors.New("mock tool exploded")}

	_, _, cleanup, err := OpenWithFallback(p, mock, tmp)
	if err == nil {
		t.Fatal("expected combined failure")
	}
	if !strings.Contains(err.Error(), "mock tool exploded") {
		t.Errorf("combined error should mention the fallback failure: %v", err)
	}
	if !errors.Is(err, ErrUnknownFormat) {
		t.Errorf("combined error should preserve the pure-Go failure: %v", err)
	}
	if cleanup != nil {
		t.Error("cleanup must be nil on failure")
	}
	// The failed fallback must not leave a scratch dir behind.
	entries, rerr := os.ReadDir(tmp.Base())
	if rerr != nil {
		t.Fatalf("ReadDir(base): %v", rerr)
	}
	if len(entries) != 0 {
		t.Errorf("scratch dirs left behind: %d", len(entries))
	}
}

// TestOpenWithFallbackExoticFormat exercises the real binary on a container
// the pure-Go readers do not support at all (xz), which is the raison d'être
// of the fallback (spec: UseSystemExtractor setting, Analysis 02 §2).
func TestOpenWithFallbackExoticFormat(t *testing.T) {
	bin := findSevenZip()
	if bin == "" {
		t.Skip("no system 7z/7zz binary")
	}
	dir := t.TempDir()
	src := filepath.Join(dir, "src")
	writeTestFile(t, src, "payload.txt", "xz payload")
	// The xz container carries no file name; 7z names the extracted file
	// after the archive base, so call the archive payload.txt.xz.
	archive := filepath.Join(dir, "payload.txt.xz")
	if out, err := exec.Command(bin, "a", "-txz", archive, filepath.Join(src, "payload.txt")).CombinedOutput(); err != nil {
		t.Fatalf("7z a -txz: %v\n%s", err, out)
	}

	tmp, err := NewTempManager(filepath.Join(dir, "tmpbase"))
	if err != nil {
		t.Fatalf("NewTempManager: %v", err)
	}
	fsys, _, cleanup, err := OpenWithFallback(archive, NewSevenZipFallback(""), tmp)
	if err != nil {
		t.Fatalf("OpenWithFallback: %v", err)
	}
	defer cleanup()
	got := fsTree(t, fsys)
	if got["payload.txt"] != "xz payload" {
		t.Errorf("tree = %v, want payload.txt", got)
	}
}
