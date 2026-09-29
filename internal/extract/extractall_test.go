// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package extract

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExtractAllZipHappyPath(t *testing.T) {
	dir := t.TempDir()
	zipPath := filepath.Join(dir, "mod.zip")
	writeTestZip(t, zipPath, []zipTestEntry{
		{name: "plugins/", content: ""},           // explicit dir entry
		{name: "plugins/a.esp", content: "aaaaa"}, // 5 bytes
		{name: "plugins/empty.txt", content: ""},  // 0 bytes
		{name: "readme.txt", content: "hello world"},
	})
	fsys, format, err := Open(zipPath)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer CloseFS(fsys)
	if format != FormatZip {
		t.Fatalf("format = %v, want zip", format)
	}

	dest := filepath.Join(dir, "out")
	report, err := ExtractAll(context.Background(), fsys, dest)
	if err != nil {
		t.Fatalf("ExtractAll: %v", err)
	}
	if report.FilesExtracted != 3 {
		t.Errorf("FilesExtracted = %d, want 3", report.FilesExtracted)
	}
	if report.BytesWritten != 5+0+11 {
		t.Errorf("BytesWritten = %d, want 16", report.BytesWritten)
	}
	if len(report.Skipped) != 0 {
		t.Errorf("Skipped = %v, want none", report.Skipped)
	}

	want := map[string]string{
		"plugins/a.esp":     "aaaaa",
		"plugins/empty.txt": "",
		"readme.txt":        "hello world",
	}
	got := readTree(t, dest)
	if len(got) != len(want) {
		t.Fatalf("extracted %d files, want %d: %v", len(got), len(want), got)
	}
	for _, f := range got {
		if want[f.path] != f.content {
			t.Errorf("%s content = %q, want %q", f.path, f.content, want[f.path])
		}
		if f.perm != 0o644 {
			t.Errorf("%s perm = %v, want 0644 (DOS-authored zip → default)", f.path, f.perm)
		}
	}
	if info, err := os.Stat(filepath.Join(dest, "plugins")); err != nil {
		t.Errorf("explicit dir not created: %v", err)
	} else if info.Mode().Perm() != 0o755 {
		t.Errorf("dir perm = %v, want 0755", info.Mode().Perm())
	}
}

func TestExtractAllSkipsSymlinksZip(t *testing.T) {
	dir := t.TempDir()
	zipPath := filepath.Join(dir, "links.zip")
	writeTestZip(t, zipPath, []zipTestEntry{
		{name: "real.txt", content: "data"},
		{name: "evil", content: "/etc/passwd", symlink: true},
		{name: "sneaky", content: "../outside.txt", symlink: true},
	})
	fsys, _, err := Open(zipPath)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer CloseFS(fsys)

	dest := filepath.Join(dir, "out")
	report, err := ExtractAll(context.Background(), fsys, dest)
	if err != nil {
		t.Fatalf("ExtractAll: %v", err)
	}
	if report.FilesExtracted != 1 {
		t.Errorf("FilesExtracted = %d, want 1", report.FilesExtracted)
	}
	var links int
	for _, s := range report.Skipped {
		if strings.Contains(s.Reason, "symlink") {
			links++
		}
	}
	if links != 2 {
		t.Errorf("Skipped = %v, want 2 symlink records", report.Skipped)
	}
	// Never created, never followed: the names must not exist on disk at all.
	for _, name := range []string{"evil", "sneaky"} {
		if _, err := os.Lstat(filepath.Join(dest, name)); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("symlink %s exists on disk (err = %v)", name, err)
		}
	}
}

func TestExtractAllSkipsLinksTar(t *testing.T) {
	dir := t.TempDir()
	tarPath := filepath.Join(dir, "links.tar")
	writeTestTar(t, tarPath, false, []tarTestEntry{
		{name: "real.txt", content: "data", mode: 0o644},
		{name: "sym", symlink: "../escape.txt"},
		{name: "hard", hardlink: "real.txt"},
	})
	fsys, format, err := Open(tarPath)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer CloseFS(fsys)
	if format != FormatTar {
		t.Fatalf("format = %v, want tar", format)
	}

	dest := filepath.Join(dir, "out")
	report, err := ExtractAll(context.Background(), fsys, dest)
	if err != nil {
		t.Fatalf("ExtractAll: %v", err)
	}
	if report.FilesExtracted != 1 {
		t.Errorf("FilesExtracted = %d, want 1", report.FilesExtracted)
	}
	if len(report.Skipped) != 2 {
		t.Fatalf("Skipped = %v, want symlink + hardlink records", report.Skipped)
	}
	if !strings.Contains(report.Skipped[0].Reason, "symlink") {
		t.Errorf("Skipped[0] = %+v, want symlink reason", report.Skipped[0])
	}
	if !strings.Contains(report.Skipped[1].Reason, "hardlink") {
		t.Errorf("Skipped[1] = %+v, want hardlink reason", report.Skipped[1])
	}
}

func TestExtractAllPreservesUnixModes(t *testing.T) {
	dir := t.TempDir()

	t.Run("zip unix creator", func(t *testing.T) {
		zipPath := filepath.Join(dir, "unix.zip")
		writeTestZip(t, zipPath, []zipTestEntry{
			{name: "script.sh", content: "#!/bin/sh\n", unix: true, mode: 0o750},
			{name: "data/inner.bin", content: "x", unix: true, mode: 0o640},
			{name: "dos.txt", content: "y"}, // DOS attrs → 0644 default
		})
		fsys, _, err := Open(zipPath)
		if err != nil {
			t.Fatalf("Open: %v", err)
		}
		defer CloseFS(fsys)
		dest := filepath.Join(dir, "out-zip")
		if _, err := ExtractAll(context.Background(), fsys, dest); err != nil {
			t.Fatalf("ExtractAll: %v", err)
		}
		for p, want := range map[string]fs.FileMode{
			"script.sh":      0o750,
			"data/inner.bin": 0o640,
			"dos.txt":        0o644,
		} {
			info, err := os.Stat(filepath.Join(dest, p))
			if err != nil {
				t.Fatalf("stat %s: %v", p, err)
			}
			if info.Mode().Perm() != want {
				t.Errorf("%s perm = %04o, want %04o", p, info.Mode().Perm(), want)
			}
		}
	})

	t.Run("tar header modes", func(t *testing.T) {
		tarPath := filepath.Join(dir, "modes.tar")
		writeTestTar(t, tarPath, false, []tarTestEntry{
			{name: "d/", dir: true, mode: 0o700},
			{name: "d/f.txt", content: "abc", mode: 0o600},
			{name: "nomode.txt", content: "abc", mode: 0},
		})
		fsys, _, err := Open(tarPath)
		if err != nil {
			t.Fatalf("Open: %v", err)
		}
		defer CloseFS(fsys)
		dest := filepath.Join(dir, "out-tar")
		if _, err := ExtractAll(context.Background(), fsys, dest); err != nil {
			t.Fatalf("ExtractAll: %v", err)
		}
		if info, err := os.Stat(filepath.Join(dest, "d")); err != nil {
			t.Fatalf("stat d: %v", err)
		} else if info.Mode().Perm() != 0o700 {
			t.Errorf("d perm = %04o, want 0700", info.Mode().Perm())
		}
		if info, err := os.Stat(filepath.Join(dest, "d", "f.txt")); err != nil {
			t.Fatalf("stat d/f.txt: %v", err)
		} else if info.Mode().Perm() != 0o600 {
			t.Errorf("d/f.txt perm = %04o, want 0600", info.Mode().Perm())
		}
		if info, err := os.Stat(filepath.Join(dest, "nomode.txt")); err != nil {
			t.Fatalf("stat nomode.txt: %v", err)
		} else if info.Mode().Perm() != 0o644 {
			t.Errorf("nomode.txt perm = %04o, want 0644 default", info.Mode().Perm())
		}
	})
}

// cancelAfterFS cancels the context once the nth distinct file has been
// opened, letting tests observe mid-walk cancellation.
type cancelAfterFS struct {
	fs.FS
	opens  int
	after  int
	cancel context.CancelFunc
}

func (c *cancelAfterFS) Open(name string) (fs.File, error) {
	f, err := c.FS.Open(name)
	if err == nil && name != "." {
		c.opens++
		if c.opens == c.after {
			c.cancel()
		}
	}
	return f, err
}

func TestExtractAllCancellation(t *testing.T) {
	dir := t.TempDir()
	zipPath := filepath.Join(dir, "three.zip")
	writeTestZip(t, zipPath, []zipTestEntry{
		{name: "a.txt", content: "a"},
		{name: "b.txt", content: "b"},
		{name: "c.txt", content: "c"},
	})

	t.Run("pre-canceled", func(t *testing.T) {
		fsys, _, err := Open(zipPath)
		if err != nil {
			t.Fatalf("Open: %v", err)
		}
		defer CloseFS(fsys)
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		dest := filepath.Join(dir, "out-pre")
		report, err := ExtractAll(ctx, fsys, dest)
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("err = %v, want context.Canceled", err)
		}
		if report.FilesExtracted != 0 {
			t.Errorf("FilesExtracted = %d, want 0", report.FilesExtracted)
		}
		if got := readTree(t, dest); len(got) != 0 {
			t.Errorf("files written despite cancellation: %v", got)
		}
	})

	t.Run("mid-walk", func(t *testing.T) {
		inner, _, err := Open(zipPath)
		if err != nil {
			t.Fatalf("Open: %v", err)
		}
		defer CloseFS(inner)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		wrapped := &cancelAfterFS{FS: inner, after: 2, cancel: cancel}
		dest := filepath.Join(dir, "out-mid")
		report, err := ExtractAll(ctx, wrapped, dest)
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("err = %v, want context.Canceled", err)
		}
		// Walk order is a.txt, b.txt, c.txt; b.txt's Open cancels, b.txt
		// still completes (copy is uninterruptible), c.txt is refused.
		if report.FilesExtracted != 2 {
			t.Errorf("FilesExtracted = %d, want 2", report.FilesExtracted)
		}
		got := readTree(t, dest)
		if len(got) != 2 {
			t.Errorf("partial extraction should leave 2 files, got %v", got)
		}
	})
}

// TestExtractAllPlainDirFS proves ExtractAll also works on arbitrary fs.FS
// inputs (the os.DirFS shape OpenWithFallback returns) and skips symlinks
// found on the walked filesystem.
func TestExtractAllPlainDirFS(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src")
	writeTestFile(t, src, "sub/file.txt", "content")
	writeTestFile(t, src, "top.txt", "top")
	if err := os.Symlink(filepath.Join(src, "top.txt"), filepath.Join(src, "sub", "link")); err != nil {
		t.Skipf("symlinks unsupported: %v", err)
	}

	dest := filepath.Join(dir, "dest")
	report, err := ExtractAll(context.Background(), os.DirFS(src), dest)
	if err != nil {
		t.Fatalf("ExtractAll: %v", err)
	}
	if report.FilesExtracted != 2 {
		t.Errorf("FilesExtracted = %d, want 2", report.FilesExtracted)
	}
	if len(report.Skipped) != 1 || !strings.Contains(report.Skipped[0].Reason, "symlink") {
		t.Errorf("Skipped = %v, want 1 symlink record", report.Skipped)
	}
	if _, err := os.Lstat(filepath.Join(dest, "sub", "link")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("symlink recreated on disk (err = %v)", err)
	}
	if b, err := os.ReadFile(filepath.Join(dest, "sub", "file.txt")); err != nil || string(b) != "content" {
		t.Errorf("sub/file.txt = (%q, %v), want content", b, err)
	}
}

func TestExtractAllNilContext(t *testing.T) {
	dir := t.TempDir()
	zipPath := filepath.Join(dir, "one.zip")
	writeTestZip(t, zipPath, []zipTestEntry{{name: "x.txt", content: "x"}})
	fsys, _, err := Open(zipPath)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer CloseFS(fsys)
	//nolint:staticcheck // deliberate: nil-context tolerance is a documented part of the ExtractAll contract
	report, err := ExtractAll(nil, fsys, filepath.Join(dir, "out"))
	if err != nil {
		t.Fatalf("ExtractAll: %v", err)
	}
	if report.FilesExtracted != 1 {
		t.Errorf("FilesExtracted = %d, want 1", report.FilesExtracted)
	}
}
