// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package library

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/store/cas"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/store/db"
)

func testStore(t *testing.T) (*Store, *cas.Store, *db.DB) {
	t.Helper()
	ctx := context.Background()
	d, err := db.Open(ctx, filepath.Join(t.TempDir(), "apocrypha.db"))
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	t.Cleanup(func() { _ = d.Close() })
	c, err := cas.Open(filepath.Join(t.TempDir(), "cas"), d.SQL())
	if err != nil {
		t.Fatalf("cas: %v", err)
	}
	s, err := New(d.SQL(), c, t.TempDir())
	if err != nil {
		t.Fatalf("library: %v", err)
	}
	return s, c, d
}

func writeZip(t *testing.T, path string, files map[string][]byte) {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(body); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestAddLooseFile(t *testing.T) {
	ctx := context.Background()
	s, c, _ := testStore(t)
	src := filepath.Join(t.TempDir(), "readme.txt")
	if err := os.WriteFile(src, []byte("hello library"), 0o600); err != nil {
		t.Fatal(err)
	}
	it, err := s.AddFromPath(ctx, src, AddOptions{})
	if err != nil {
		t.Fatalf("add: %v", err)
	}
	if it.Name != "readme.txt" || it.Source != SourceLocal || it.IsArchive {
		t.Fatalf("item = %+v", it)
	}
	if !c.Exists(cas.Hash(it.SHA256)) {
		t.Fatal("top blob missing")
	}
	files, err := s.Files(ctx, it.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 || files[0].ParentID != nil || files[0].Path != "readme.txt" {
		t.Fatalf("files = %+v", files)
	}
	n, err := c.RefCount(ctx, cas.Hash(it.SHA256))
	if err != nil || n == 0 {
		t.Fatalf("refcount = %d, %v (want > 0)", n, err)
	}
}

func TestAddArchiveTreeAndNested(t *testing.T) {
	ctx := context.Background()
	s, _, _ := testStore(t)

	inner := filepath.Join(t.TempDir(), "inner.zip")
	writeZip(t, inner, map[string][]byte{"inner.txt": []byte("inner")})
	innerBytes, err := os.ReadFile(inner)
	if err != nil {
		t.Fatal(err)
	}
	outer := filepath.Join(t.TempDir(), "mod.zip")
	writeZip(t, outer, map[string][]byte{
		"Data/Textures/rock.dds": []byte("dds"),
		"Data/example.esp":       []byte("esp"),
		"nested.zip":             innerBytes,
		"docs/readme.txt":        []byte("docs"),
	})

	it, err := s.AddFromPath(ctx, outer, AddOptions{Name: "Example Mod", Version: "1.2.3"})
	if err != nil {
		t.Fatalf("add: %v", err)
	}
	if !it.IsArchive || it.Name != "Example Mod" || it.Version != "1.2.3" {
		t.Fatalf("item = %+v", it)
	}
	files, err := s.Files(ctx, it.ID)
	if err != nil {
		t.Fatal(err)
	}
	// top + Data/Textures/rock.dds + Data/example.esp + nested.zip +
	// nested.zip/inner.txt + docs/readme.txt
	if len(files) != 6 {
		t.Fatalf("files = %d (%+v), want 6", len(files), files)
	}
	tree, err := s.Tree(ctx, it.ID)
	if err != nil {
		t.Fatal(err)
	}
	if tree.File == nil || tree.File.ParentID != nil {
		t.Fatalf("root = %+v", tree)
	}
	data := child(tree, "Data")
	if data == nil || data.File != nil {
		t.Fatalf("Data dir missing: %+v", tree.Children)
	}
	if child(data, "Textures") == nil {
		t.Fatalf("Textures dir missing under Data")
	}
	nested := child(tree, "nested.zip")
	if nested == nil || nested.File == nil || !nested.File.IsArchive {
		t.Fatalf("nested archive node = %+v", nested)
	}
	if child(nested, "inner.txt") == nil {
		t.Fatalf("nested inner.txt missing: %+v", nested.Children)
	}
}

func TestNestedExtensionWithoutArchiveContentIsNotMarked(t *testing.T) {
	ctx := context.Background()
	s, _, _ := testStore(t)
	src := filepath.Join(t.TempDir(), "outer.zip")
	writeZip(t, src, map[string][]byte{"fake.zip": []byte("not a zip")})
	it, err := s.AddFromPath(ctx, src, AddOptions{})
	if err != nil {
		t.Fatal(err)
	}
	files, err := s.Files(ctx, it.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if f.Path == "fake.zip" && f.IsArchive {
			t.Fatalf("mislabeled nested file kept is_archive: %+v", f)
		}
	}
}

func TestDefaultItemNameTrimsArchiveExtensions(t *testing.T) {
	cases := map[string]string{
		"SkyUI.zip":   "SkyUI",
		"Mod.tar.gz":  "Mod",
		"Thing.fomod": "Thing",
		"readme.txt":  "readme.txt",
		"Archive.7z":  "Archive",
	}
	for in, want := range cases {
		if got := defaultItemName(in); got != want {
			t.Errorf("defaultItemName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestRemoveReleasesPins(t *testing.T) {
	ctx := context.Background()
	s, c, _ := testStore(t)
	src := filepath.Join(t.TempDir(), "file.bin")
	if err := os.WriteFile(src, []byte("payload"), 0o600); err != nil {
		t.Fatal(err)
	}
	it, err := s.AddFromPath(ctx, src, AddOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Remove(ctx, []int64{it.ID}); err != nil {
		t.Fatalf("remove: %v", err)
	}
	if _, err := s.Get(ctx, it.ID); err == nil {
		t.Fatal("item still present after remove")
	}
	n, err := c.RefCount(ctx, cas.Hash(it.SHA256))
	if err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("refcount = %d, want 0", n)
	}
}

func TestWarningsCategorizeLocal(t *testing.T) {
	ctx := context.Background()
	s, _, d := testStore(t)
	src := filepath.Join(t.TempDir(), "local.zip")
	writeZip(t, src, map[string][]byte{"a.txt": []byte("a")})
	it, err := s.AddFromPath(ctx, src, AddOptions{})
	if err != nil {
		t.Fatal(err)
	}
	warn, err := s.Warnings(ctx, []int64{it.ID})
	if err != nil {
		t.Fatal(err)
	}
	if len(warn) != 1 {
		t.Fatalf("warnings = %+v", warn)
	}
	w := warn[0]
	if !w.NonPermanent || !w.ManuallyAdded || w.InLoadouts {
		t.Fatalf("warning = %+v", w)
	}
	_ = d
}

func child(n *TreeNode, name string) *TreeNode {
	for _, c := range n.Children {
		if c.Name == name {
			return c
		}
	}
	return nil
}

func TestUpdateHiddenLifecycle(t *testing.T) {
	ctx := context.Background()
	s, _, _ := testStore(t)
	p := filepath.Join(t.TempDir(), "mod.zip")
	writeZip(t, p, map[string][]byte{"Data/Mod.esp": []byte("esp")})
	it, err := s.AddFromPath(ctx, p, AddOptions{
		Name: "Hidden Mod", Source: SourceNexus, SourceGame: "skyrimspecialedition",
		SourceModID: 1, SourceFileID: 1, SourceUpdatedAt: 100,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetUpdateAvailable(ctx, it.ID, 200); err != nil {
		t.Fatal(err)
	}
	got, err := s.Get(ctx, it.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !got.UpdateAvailable || got.UpdateHidden || !got.UpdateVisible() {
		t.Fatalf("fresh badge = %+v", got)
	}
	if err := s.SetUpdateHidden(ctx, it.ID, true); err != nil {
		t.Fatal(err)
	}
	got, _ = s.Get(ctx, it.ID)
	if !got.UpdateAvailable || !got.UpdateHidden || got.UpdateVisible() {
		t.Fatalf("hidden badge = %+v", got)
	}
	// A later comparison must not un-hide the item.
	if err := s.SetUpdateAvailable(ctx, it.ID, 300); err != nil {
		t.Fatal(err)
	}
	got, _ = s.Get(ctx, it.ID)
	if !got.UpdateHidden || got.UpdateVisible() {
		t.Fatalf("SetUpdateAvailable un-hid the item: %+v", got)
	}
	list, err := s.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || !list[0].UpdateHidden {
		t.Fatalf("list = %+v", list)
	}
	if err := s.SetUpdateHidden(ctx, it.ID, false); err != nil {
		t.Fatal(err)
	}
	got, _ = s.Get(ctx, it.ID)
	if got.UpdateHidden || !got.UpdateVisible() {
		t.Fatalf("shown badge = %+v", got)
	}
	if err := s.SetUpdateHidden(ctx, 9999, true); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown id err = %v", err)
	}
}
