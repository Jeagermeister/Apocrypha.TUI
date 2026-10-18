// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package app

import (
	"archive/zip"
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/domain/library"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/store/cas"
)

func makeModZip(t *testing.T, files map[string][]byte) string {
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
	p := filepath.Join(t.TempDir(), "TestMod.zip")
	if err := os.WriteFile(p, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestLibraryInstallAndDeleteCycle(t *testing.T) {
	ctx := context.Background()
	svc, _, instID := launchFixture(t)
	l, err := svc.Loadouts.Create(ctx, instID, "")
	if err != nil {
		t.Fatalf("create loadout: %v", err)
	}
	src := makeModZip(t, map[string][]byte{
		"Data/Textures/rock.dds": []byte("dds"),
		"Data/TestMod.esp":       []byte("esp"),
		"readme.txt":             []byte("readme"),
	})
	item, err := svc.AddLibraryFile(ctx, src, library.AddOptions{})
	if err != nil {
		t.Fatalf("add: %v", err)
	}
	res, err := svc.InstallLibraryItem(ctx, l.ID, item.ID)
	if err != nil {
		t.Fatalf("install: %v", err)
	}
	if !res.Supported || res.GroupID == 0 {
		t.Fatalf("install result = %+v", res)
	}
	groups, err := svc.Loadouts.Groups(ctx, l.ID)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, g := range groups {
		if g.ID == res.GroupID && g.LibraryItemID != nil && *g.LibraryItemID == item.ID {
			found = true
		}
	}
	if !found {
		t.Fatalf("installed group not linked to library item: %+v", groups)
	}
	warns, err := svc.LibraryWarnings(ctx, []int64{item.ID})
	if err != nil {
		t.Fatal(err)
	}
	if len(warns) != 1 || !warns[0].InLoadouts || len(warns[0].Usages) != 1 {
		t.Fatalf("warnings = %+v", warns)
	}

	rep, err := svc.DeleteLibraryItems(ctx, []int64{item.ID})
	if err != nil {
		t.Fatalf("delete: %v", err)
	}
	if rep.Items != 1 || rep.Groups != 1 {
		t.Fatalf("delete report = %+v", rep)
	}
	if _, err := svc.Library.Get(ctx, item.ID); err == nil {
		t.Fatal("library item still present")
	}
	if svc.app.CAS.Exists(cas.Hash(item.SHA256)) {
		t.Fatal("top blob survived delete + gc")
	}
	groups, err = svc.Loadouts.Groups(ctx, l.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, g := range groups {
		if g.ID == res.GroupID {
			t.Fatal("linked loadout group survived delete")
		}
	}
}
