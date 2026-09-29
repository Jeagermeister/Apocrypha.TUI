// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package extract

import (
	"bytes"
	"compress/gzip"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"
)

// corpusFixture resolves a harvested fixture under testdata/fomod/packed.
func corpusFixture(t *testing.T, name string) string {
	t.Helper()
	p := filepath.Join("..", "..", "testdata", "fomod", "packed", name)
	if _, err := os.Stat(p); err != nil {
		t.Skipf("fixture %s unavailable: %v", name, err)
	}
	return p
}

func TestOpenZipRoundTrip(t *testing.T) {
	dir := t.TempDir()
	zipPath := filepath.Join(dir, "mod.zip")
	writeTestZip(t, zipPath, []zipTestEntry{
		{name: "wrapper/", content: ""},
		{name: "wrapper/fomod/ModuleConfig.xml", content: "<config/>"},
		{name: "wrapper/plugin.esp", content: "esp-bytes"},
	})
	fsys, format, err := Open(zipPath)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer CloseFS(fsys)
	if format != FormatZip {
		t.Fatalf("format = %v, want zip", format)
	}

	// Full fs.FS contract conformance (stdlib tester).
	if err := fstest.TestFS(fsys, "wrapper/fomod/ModuleConfig.xml", "wrapper/plugin.esp"); err != nil {
		t.Errorf("fstest.TestFS: %v", err)
	}

	got := fsTree(t, fsys)
	want := map[string]string{
		"wrapper/fomod/ModuleConfig.xml": "<config/>",
		"wrapper/plugin.esp":             "esp-bytes",
	}
	if len(got) != len(want) {
		t.Fatalf("tree = %v, want %v", got, want)
	}
	for p, c := range want {
		if got[p] != c {
			t.Errorf("%s = %q, want %q", p, got[p], c)
		}
	}

	// Files can be re-opened and Stat sizes match content.
	for p, c := range want {
		info, err := fs.Stat(fsys, p)
		if err != nil {
			t.Fatalf("Stat(%s): %v", p, err)
		}
		if info.Size() != int64(len(c)) {
			t.Errorf("Stat(%s).Size = %d, want %d", p, info.Size(), len(c))
		}
	}
}

func TestOpenTarRoundTrip(t *testing.T) {
	for _, gz := range []bool{false, true} {
		name := "plain"
		if gz {
			name = "gz"
		}
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			ext := ".tar"
			if gz {
				ext = ".tar.gz"
			}
			tarPath := filepath.Join(dir, "mod"+ext)
			writeTestTar(t, tarPath, gz, []tarTestEntry{
				{name: "first/a.txt", content: "aaa", mode: 0o644},
				{name: "second/b.txt", content: "bbb", mode: 0o600},
				{name: "root.txt", content: "rrr", mode: 0o644},
			})
			fsys, format, err := Open(tarPath)
			if err != nil {
				t.Fatalf("Open: %v", err)
			}
			defer CloseFS(fsys)
			if format != FormatTar {
				t.Fatalf("format = %v, want tar (tar.gz must report tar)", format)
			}
			if err := fstest.TestFS(fsys, "first/a.txt", "second/b.txt", "root.txt"); err != nil {
				t.Errorf("fstest.TestFS: %v", err)
			}

			// Out-of-order reads exercise the rescan materialization.
			for _, p := range []string{"root.txt", "second/b.txt", "first/a.txt", "root.txt"} {
				b, err := fs.ReadFile(fsys, p)
				if err != nil {
					t.Fatalf("ReadFile(%s): %v", p, err)
				}
				if len(b) != 3 {
					t.Errorf("%s = %q, want 3 bytes", p, b)
				}
			}
			got := fsTree(t, fsys)
			if got["first/a.txt"] != "aaa" || got["second/b.txt"] != "bbb" || got["root.txt"] != "rrr" {
				t.Errorf("tree = %v", got)
			}
		})
	}
}

func TestOpenGzipSingleFile(t *testing.T) {
	dir := t.TempDir()

	t.Run("with FNAME", func(t *testing.T) {
		payload := "standalone gzip payload content"
		p := filepath.Join(dir, "whatever.gz")
		var buf bytes.Buffer
		gw, _ := gzip.NewWriterLevel(&buf, gzip.DefaultCompression)
		gw.Name = "original.txt"
		if _, err := io.WriteString(gw, payload); err != nil {
			t.Fatal(err)
		}
		if err := gw.Close(); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, buf.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}

		fsys, format, err := Open(p)
		if err != nil {
			t.Fatalf("Open: %v", err)
		}
		defer CloseFS(fsys)
		if format != FormatGzip {
			t.Fatalf("format = %v, want gzip", format)
		}
		got := fsTree(t, fsys)
		if len(got) != 1 || got["original.txt"] != payload {
			t.Fatalf("tree = %v, want {original.txt: payload}", got)
		}
		info, err := fs.Stat(fsys, "original.txt")
		if err != nil {
			t.Fatalf("Stat: %v", err)
		}
		if info.Size() != int64(len(payload)) {
			t.Errorf("Stat.Size = %d, want %d (ISIZE trailer)", info.Size(), len(payload))
		}
	})

	t.Run("without FNAME derives from file name", func(t *testing.T) {
		p := filepath.Join(dir, "payload.gz")
		var buf bytes.Buffer
		gw := gzip.NewWriter(&buf)
		if _, err := io.WriteString(gw, "data"); err != nil {
			t.Fatal(err)
		}
		if err := gw.Close(); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, buf.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
		fsys, _, err := Open(p)
		if err != nil {
			t.Fatalf("Open: %v", err)
		}
		defer CloseFS(fsys)
		got := fsTree(t, fsys)
		if len(got) != 1 || got["payload"] != "data" {
			t.Fatalf("tree = %v, want {payload: data}", got)
		}
	})
}

func TestOpenSevenZipFixture(t *testing.T) {
	path := corpusFixture(t, "SimpleInstaller-7z.fomod")
	fsys, format, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer CloseFS(fsys)
	if format != FormatSevenZip {
		t.Fatalf("format = %v, want 7z", format)
	}
	if err := fstest.TestFS(fsys,
		"fomod/ModuleConfig.xml", "g1p1f1.esp", "g1p2f1.esp", "g2p1f1.esp", "g2p2f1.esp"); err != nil {
		t.Errorf("fstest.TestFS: %v", err)
	}
	// Out-of-order re-reads.
	first, err := fs.ReadFile(fsys, "g2p2f1.esp")
	if err != nil {
		t.Fatalf("read g2p2f1.esp: %v", err)
	}
	xml, err := fs.ReadFile(fsys, "fomod/ModuleConfig.xml")
	if err != nil {
		t.Fatalf("read ModuleConfig.xml: %v", err)
	}
	if len(first) != 35 || !bytes.Contains(xml, []byte("moduleName")) {
		t.Errorf("unexpected payloads: esp=%d bytes, xml=%d bytes", len(first), len(xml))
	}
}

// TestOpenRarFixture covers the sequential adapter against the harvested
// rar4 fixture: indexing, out-of-order materialization and repeated reads.
func TestOpenRarFixture(t *testing.T) {
	path := corpusFixture(t, "SimpleInstaller-rar.fomod")
	fsys, format, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer CloseFS(fsys)
	if format != FormatRar {
		t.Fatalf("format = %v, want rar", format)
	}
	want := []string{
		"fomod/ModuleConfig.xml",
		"g1p1f1.esp", "g1p2f1.esp", "g2p1f1.esp", "g2p2f1.esp",
	}
	if err := fstest.TestFS(fsys, want...); err != nil {
		t.Errorf("fstest.TestFS: %v", err)
	}

	// Read the LAST entry first, then the first — the adapter must rescan
	// from the stream start in both directions.
	last, err := fs.ReadFile(fsys, "g2p2f1.esp")
	if err != nil {
		t.Fatalf("read g2p2f1.esp: %v", err)
	}
	xml, err := fs.ReadFile(fsys, "fomod/ModuleConfig.xml")
	if err != nil {
		t.Fatalf("read fomod/ModuleConfig.xml: %v", err)
	}
	// Same file again (fresh rescan per open).
	xml2, err := fs.ReadFile(fsys, "fomod/ModuleConfig.xml")
	if err != nil {
		t.Fatalf("re-read fomod/ModuleConfig.xml: %v", err)
	}
	if !bytes.Equal(xml, xml2) {
		t.Error("repeated reads of the same rar entry differ")
	}
	if len(last) != 35 || !bytes.Contains(xml, []byte("moduleName")) {
		t.Errorf("unexpected payloads: esp=%d bytes, xml=%d bytes", len(last), len(xml))
	}
}

func TestOpenUnknownFormat(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "mystery.fomod")
	if err := os.WriteFile(p, []byte{0xde, 0xad, 0xbe, 0xef, 'n', 'o', 't', ' ', 'a', 'n', ' ', 'a', 'r', 'c', 'h', 'i', 'v', 'e'}, 0o644); err != nil {
		t.Fatal(err)
	}
	_, format, err := Open(p)
	if !errors.Is(err, ErrUnknownFormat) {
		t.Fatalf("err = %v, want ErrUnknownFormat", err)
	}
	if format != FormatUnknown {
		t.Errorf("format = %v, want unknown", format)
	}
	if !bytes.Contains([]byte(err.Error()), []byte("de ad be ef")) {
		t.Errorf("error %q should carry the hex preview", err)
	}
}

func TestOpenMissingFile(t *testing.T) {
	_, _, err := Open(filepath.Join(t.TempDir(), "nope.zip"))
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("err = %v, want os.ErrNotExist", err)
	}
}

// TestOpenCorruptContainer asserts decode failures surface as errors (this
// is what triggers the 7z-binary fallback in OpenWithFallback).
func TestOpenCorruptContainer(t *testing.T) {
	dir := t.TempDir()
	zipPath := filepath.Join(dir, "good.zip")
	writeTestZip(t, zipPath, []zipTestEntry{{name: "a.txt", content: "data"}})
	raw, err := os.ReadFile(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	// Sniff still sees PK\x03\x04, but the central directory is gone.
	corrupt := filepath.Join(dir, "corrupt.fomod")
	if err := os.WriteFile(corrupt, raw[:len(raw)-20], 0o644); err != nil {
		t.Fatal(err)
	}
	_, _, err = Open(corrupt)
	if err == nil {
		t.Fatal("Open on truncated zip should fail")
	}
	if errors.Is(err, ErrUnknownFormat) {
		t.Errorf("err = %v: truncated zip should fail at decode, not at sniff", err)
	}
}

// TestListFSDirectorySemantics checks ReadDir batching, sorted order and
// error cases of the synthesized tree.
func TestListFSDirectorySemantics(t *testing.T) {
	dir := t.TempDir()
	zipPath := filepath.Join(dir, "dirs.zip")
	// No explicit directory entries: the tree must be synthesized from files.
	writeTestZip(t, zipPath, []zipTestEntry{
		{name: "z/b.txt", content: "b"},
		{name: "a/c/d.txt", content: "d"},
		{name: "a/x.txt", content: "x"},
		{name: "m.txt", content: "m"},
	})
	fsys, _, err := Open(zipPath)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer CloseFS(fsys)

	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		t.Fatalf("ReadDir(.): %v", err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	want := []string{"a", "m.txt", "z"}
	if len(names) != len(want) {
		t.Fatalf("ReadDir(.) = %v, want %v", names, want)
	}
	for i := range want {
		if names[i] != want[i] {
			t.Fatalf("ReadDir(.) = %v, want %v (sorted)", names, want)
		}
	}

	// Batched ReadDirFile.
	d, err := fsys.Open("a")
	if err != nil {
		t.Fatalf("Open(a): %v", err)
	}
	defer d.Close()
	rd := d.(fs.ReadDirFile)
	first, err := rd.ReadDir(1)
	if err != nil || len(first) != 1 || first[0].Name() != "c" {
		t.Fatalf("ReadDir(1) = (%v, %v), want [c]", first, err)
	}
	rest, err := rd.ReadDir(-1)
	if err != nil || len(rest) != 1 || rest[0].Name() != "x.txt" {
		t.Fatalf("ReadDir(-1) = (%v, %v), want [x.txt] with nil error", rest, err)
	}

	// Missing / invalid / not-a-dir lookups.
	if _, err := fsys.Open("missing.txt"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Open(missing) err = %v, want ErrNotExist", err)
	}
	if _, err := fsys.Open("a/../m.txt"); !errors.Is(err, fs.ErrInvalid) {
		t.Errorf("Open(a/../m.txt) err = %v, want ErrInvalid", err)
	}
	if _, err := fs.ReadDir(fsys, "m.txt"); err == nil {
		t.Error("ReadDir on a file should fail")
	}
	rootInfo, err := fs.Stat(fsys, ".")
	if err != nil || !rootInfo.IsDir() || rootInfo.Name() != "." {
		t.Errorf("Stat(.) = (%v, %v), want dir named '.'", rootInfo, err)
	}
}
