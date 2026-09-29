// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package extract

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestExtractAllRejectsTraversalEntries crafts hostile zips with the
// stdlib writer (no sanitization) and asserts the spec-ported guard:
// nothing is written and a typed *UnsafePathError naming the entry aborts
// the whole extraction.
// spec: Analysis 02 §1–2 extraction path-escape guard.
func TestExtractAllRejectsTraversalEntries(t *testing.T) {
	cases := []struct {
		name  string
		entry string
	}{
		{"dotdot escape", "../evil.txt"},
		{"nested dotdot escape", "foo/../../evil.txt"},
		{"absolute tmp path", "/tmp/evil.txt"},
		{"backslash dotdot (windows style)", `..\evil.txt`},
		{"backslash absolute", `/tmp\evil.txt`},
		{"drive letter", `C:\evil.txt`},
		{"drive letter forward slash", "C:/evil.txt"},
		{"unc share", `\\server\share\evil.txt`},
		{"deep dotdot chain", "a/b/c/../../../../evil.txt"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			zipPath := filepath.Join(dir, "hostile.fomod")
			// A benign entry alongside the hostile one proves the whole
			// extraction aborts — not just the offending entry.
			writeTestZip(t, zipPath, []zipTestEntry{
				{name: tc.entry, content: "pwned"},
				{name: "ok.txt", content: "benign"},
			})

			dest := filepath.Join(dir, "out")
			fsys, format, err := Open(zipPath)
			if err != nil {
				t.Fatalf("Open: %v", err)
			}
			defer CloseFS(fsys)
			if format != FormatZip {
				t.Fatalf("format = %v, want zip", format)
			}

			report, err := ExtractAll(context.Background(), fsys, dest)
			if !errors.Is(err, ErrUnsafePath) {
				t.Fatalf("err = %v, want ErrUnsafePath", err)
			}
			var upe *UnsafePathError
			if !errors.As(err, &upe) {
				t.Fatalf("err = %v, want *UnsafePathError", err)
			}
			if upe.Entry != tc.entry {
				t.Errorf("UnsafePathError.Entry = %q, want %q", upe.Entry, tc.entry)
			}
			// The message names the offending entry (in %q form, so
			// backslash variants render escaped but unambiguously).
			if !strings.Contains(upe.Error(), fmt.Sprintf("%q", tc.entry)) {
				t.Errorf("error message %q must name the offending entry", upe.Error())
			}
			if report == nil || report.FilesExtracted != 0 {
				t.Errorf("report = %+v, want zero files extracted", report)
			}
			// The guard fires before the destination is even created.
			if _, err := os.Lstat(dest); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("destination %s must not exist after refusal (lstat err = %v)", dest, err)
			}
		})
	}
}

// TestUnsafeEntriesHiddenFromFS asserts the FS layer itself never exposes
// traversal names: walking shows only the benign entry and Open refuses the
// raw hostile name.
func TestUnsafeEntriesHiddenFromFS(t *testing.T) {
	dir := t.TempDir()
	zipPath := filepath.Join(dir, "hostile.zip")
	writeTestZip(t, zipPath, []zipTestEntry{
		{name: "../evil.txt", content: "pwned"},
		{name: "/abs/evil.txt", content: "pwned"},
		{name: "ok.txt", content: "benign"},
	})
	fsys, _, err := Open(zipPath)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer CloseFS(fsys)

	got := fsTree(t, fsys)
	if len(got) != 1 || got["ok.txt"] != "benign" {
		t.Errorf("walked tree = %v, want only ok.txt", got)
	}
	if _, err := fsys.Open("../evil.txt"); !errors.Is(err, fs.ErrInvalid) {
		t.Errorf("Open(../evil.txt) err = %v, want fs.ErrInvalid", err)
	}
	audit, ok := fsys.(archiveAudit)
	if !ok {
		t.Fatal("Open result must implement archiveAudit")
	}
	if n := len(audit.unsafeEntries()); n != 2 {
		t.Errorf("unsafeEntries = %d, want 2 (%v)", n, audit.unsafeEntries())
	}
}

func TestNormalizeEntryPath(t *testing.T) {
	ok := []struct{ raw, want string }{
		{"a.txt", "a.txt"},
		{"dir/a.txt", "dir/a.txt"},
		{"dir//a.txt", "dir/a.txt"},
		{"./a.txt", "a.txt"},
		{"a/./b/../c.txt", "a/c.txt"},
		{`dir\file.txt`, "dir/file.txt"},
		{"NestedWithImages/random subfolder name/fomod/ModuleConfig.xml", "NestedWithImages/random subfolder name/fomod/ModuleConfig.xml"},
	}
	for _, tc := range ok {
		got, err := normalizeEntryPath(tc.raw)
		if err != nil {
			t.Errorf("normalizeEntryPath(%q): unexpected err %v", tc.raw, err)
			continue
		}
		if got != tc.want {
			t.Errorf("normalizeEntryPath(%q) = %q, want %q", tc.raw, got, tc.want)
		}
	}

	unsafe := []string{
		"../evil", "..", "a/../../evil", "/abs", `C:\x`, "c:/x", `\\host\share`,
		"a\x00b", "/tmp/evil.txt",
	}
	for _, raw := range unsafe {
		_, err := normalizeEntryPath(raw)
		if !errors.Is(err, ErrUnsafePath) {
			t.Errorf("normalizeEntryPath(%q) err = %v, want ErrUnsafePath", raw, err)
		}
	}

	rootish := []string{"", ".", "./", `.\`}
	for _, raw := range rootish {
		if _, err := normalizeEntryPath(raw); !errors.Is(err, errRootEntry) {
			t.Errorf("normalizeEntryPath(%q) err = %v, want errRootEntry", raw, err)
		}
	}
}

func TestSafeJoin(t *testing.T) {
	dest := "/base/dir"
	got, err := safeJoin(dest, "a/b.txt")
	if err != nil || got != filepath.Join(dest, "a/b.txt") {
		t.Errorf("safeJoin = (%q, %v)", got, err)
	}
	for _, rel := range []string{"../x", "/abs", "a/../../x", ""} {
		if _, err := safeJoin(dest, rel); !errors.Is(err, ErrUnsafePath) {
			t.Errorf("safeJoin(%q) err = %v, want ErrUnsafePath", rel, err)
		}
	}
}
