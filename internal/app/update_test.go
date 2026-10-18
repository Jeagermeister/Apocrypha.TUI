// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package app

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/domain/library"
	nexusclient "github.com/Jeagermeister/Apocrypha.TUI/internal/sources/nexus/client"
)

func zipWith(t *testing.T, name string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create("Data/" + name)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = w.Write([]byte(name))
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestUpdateLibraryItemPremium(t *testing.T) {
	ctx := context.Background()
	svc, _, instID := launchFixture(t)
	lo, err := svc.Loadouts.Create(ctx, instID, "")
	if err != nil {
		t.Fatal(err)
	}
	oldBytes := zipWith(t, "old.esp")
	newBytes := zipWith(t, "new.esp")
	oldPath := writeTempZip(t, oldBytes)
	oldItem, err := svc.Library.AddFromPath(ctx, oldPath, library.AddOptions{
		Name: "Test Mod", Version: "1.0", Source: library.SourceNexus,
		SourceGame: "skyrimspecialedition", SourceModID: 123, SourceFileID: 1,
		SourceUpdatedAt: 100,
	})
	if err != nil {
		t.Fatal(err)
	}
	res, err := svc.InstallLibraryItem(ctx, lo.ID, oldItem.ID)
	if err != nil {
		t.Fatal(err)
	}
	_ = res

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/games/skyrimspecialedition/mods/123/files.json":
			_ = json.NewEncoder(w).Encode(map[string]any{"files": []nexusclient.ModFile{
				{FileID: 1, Name: "Old", Version: "1.0", UploadedTimestamp: 100, SizeInBytes: int64(len(oldBytes))},
				{FileID: 2, Name: "New", Version: "2.0", UploadedTimestamp: 200, SizeInBytes: int64(len(newBytes))},
			}})
		case "/games/skyrimspecialedition/mods/123/files/2/download_link.json":
			_ = json.NewEncoder(w).Encode([]nexusclient.DownloadLink{{URI: "http://" + r.Host + "/download"}})
		case "/games/skyrimspecialedition/mods/123.json":
			_ = json.NewEncoder(w).Encode(nexusclient.ModInfo{ModID: 123, Name: "Test Mod", UpdatedTimestamp: 200})
		case "/download":
			w.Header().Set("Content-Length", intToString(len(newBytes)))
			_, _ = w.Write(newBytes)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	if err := svc.NexusAuth.SetAPIKey(ctx, "test-key"); err != nil {
		t.Fatal(err)
	}
	svc.NexusAPI = nexusclient.New(srv.Client(), svc.NexusAuth, nexusclient.Config{APIURL: srv.URL, AppVersion: "test"})
	svc.NexusCache = nexusclient.NewStore(svc.app.DB.SQL())

	text, err := svc.UpdateLibraryItem(ctx, oldItem.ID, false)
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if !strings.Contains(text, "Updated Test Mod") {
		t.Fatalf("text = %q", text)
	}
	if _, err := svc.Library.Get(ctx, oldItem.ID); err == nil {
		t.Fatal("old library item survived update")
	}
	newItem, ok, err := svc.Library.FindNexus(ctx, "skyrimspecialedition", 123, 2)
	if err != nil || !ok {
		t.Fatalf("new item: %+v, %v", newItem, err)
	}
	groups, err := svc.Loadouts.Groups(ctx, lo.ID)
	if err != nil {
		t.Fatal(err)
	}
	var linked bool
	for _, g := range groups {
		if g.LibraryItemID != nil && *g.LibraryItemID == newItem.ID {
			linked = true
			items, _ := svc.Loadouts.Items(ctx, g.ID)
			if len(items) != 1 {
				t.Fatalf("items = %+v", items)
			}
			files, _ := svc.Loadouts.ItemFiles(ctx, items[0].ID)
			if len(files) != 1 || files[0].TargetPath != "Data/new.esp" {
				t.Fatalf("files = %+v", files)
			}
		}
	}
	if !linked {
		t.Fatalf("new item not linked to a group: %+v", groups)
	}
}

func TestUpdateLibraryItemKeepOld(t *testing.T) {
	// keepOld retains the old library row after the groups are swapped.
	ctx := context.Background()
	svc, _, instID := launchFixture(t)
	lo, _ := svc.Loadouts.Create(ctx, instID, "")
	oldBytes := zipWith(t, "old.esp")
	newBytes := zipWith(t, "new.esp")
	oldPath := writeTempZip(t, oldBytes)
	oldItem, err := svc.Library.AddFromPath(ctx, oldPath, library.AddOptions{
		Name: "Test Mod", Source: library.SourceNexus, SourceGame: "skyrimspecialedition",
		SourceModID: 123, SourceFileID: 1, SourceUpdatedAt: 100,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.InstallLibraryItem(ctx, lo.ID, oldItem.ID); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/games/skyrimspecialedition/mods/123/files.json":
			_ = json.NewEncoder(w).Encode(map[string]any{"files": []nexusclient.ModFile{
				{FileID: 2, Version: "2.0", UploadedTimestamp: 200, SizeInBytes: int64(len(newBytes))},
			}})
		case "/games/skyrimspecialedition/mods/123/files/2/download_link.json":
			_ = json.NewEncoder(w).Encode([]nexusclient.DownloadLink{{URI: "http://" + r.Host + "/download"}})
		case "/download":
			w.Header().Set("Content-Length", intToString(len(newBytes)))
			_, _ = w.Write(newBytes)
		default:
			_ = json.NewEncoder(w).Encode(nexusclient.ModInfo{ModID: 123, Name: "Test Mod"})
		}
	}))
	defer srv.Close()
	_ = svc.NexusAuth.SetAPIKey(ctx, "test-key")
	svc.NexusAPI = nexusclient.New(srv.Client(), svc.NexusAuth, nexusclient.Config{APIURL: srv.URL, AppVersion: "test"})
	svc.NexusCache = nexusclient.NewStore(svc.app.DB.SQL())
	if _, err := svc.UpdateLibraryItem(ctx, oldItem.ID, true); err != nil {
		t.Fatalf("update: %v", err)
	}
	if _, err := svc.Library.Get(ctx, oldItem.ID); err != nil {
		t.Fatalf("keep-old removed the old item: %v", err)
	}
}

func writeTempZip(t *testing.T, body []byte) string {
	t.Helper()
	p := t.TempDir() + "/mod.zip"
	if err := os.WriteFile(p, body, 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func intToString(n int) string {
	return strconvItoa(n)
}
