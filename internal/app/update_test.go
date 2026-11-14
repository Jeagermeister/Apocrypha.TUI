// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package app

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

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

func TestRefreshLibraryUpdatesCooldown(t *testing.T) {
	ctx := context.Background()
	svc, _, _ := launchFixture(t)
	svc.lastUpdateCheck = time.Now()
	_, err := svc.RefreshLibraryUpdates(ctx)
	if !errors.Is(err, ErrUpdateCheckCooldown) {
		t.Fatalf("cooldown err = %v", err)
	}
	var cooldown *UpdateCheckCooldownError
	if !errors.As(err, &cooldown) || cooldown.Remaining <= 0 || cooldown.Remaining > updateCheckCooldown {
		t.Fatalf("cooldown = %+v", cooldown)
	}
	// A failed check does not start the cooldown: rewinding the timestamp must
	// reach the auth check, not the throttle.
	svc.lastUpdateCheck = time.Now().Add(-updateCheckCooldown - time.Second)
	_, err = svc.RefreshLibraryUpdates(ctx)
	if err == nil || errors.Is(err, ErrUpdateCheckCooldown) {
		t.Fatalf("after cooldown err = %v, want a non-cooldown error", err)
	}
}

// updateServer serves one updatable mod and fails 124, for the bulk flows.
func updateServer(t *testing.T, newBytes []byte) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/games/skyrimspecialedition/mods/123/files.json":
			_ = json.NewEncoder(w).Encode(map[string]any{"files": []nexusclient.ModFile{
				{FileID: 1, Version: "1.0", UploadedTimestamp: 100, SizeInBytes: int64(len(newBytes))},
				{FileID: 2, Version: "2.0", UploadedTimestamp: 200, SizeInBytes: int64(len(newBytes))},
			}})
		case "/games/skyrimspecialedition/mods/124/files.json":
			http.Error(w, "boom", http.StatusInternalServerError)
		case "/games/skyrimspecialedition/mods/123/files/2/download_link.json":
			_ = json.NewEncoder(w).Encode([]nexusclient.DownloadLink{{URI: "http://" + r.Host + "/download"}})
		case "/games/skyrimspecialedition/mods/123.json":
			_ = json.NewEncoder(w).Encode(nexusclient.ModInfo{ModID: 123, Name: "Mod A", UpdatedTimestamp: 200})
		case "/download":
			w.Header().Set("Content-Length", intToString(len(newBytes)))
			_, _ = w.Write(newBytes)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func addNexusItem(t *testing.T, svc *Services, name string, modID int64, updatedAt int64) library.Item {
	t.Helper()
	it, err := svc.Library.AddFromPath(context.Background(), writeTempZip(t, zipWith(t, name+".esp")), library.AddOptions{
		Name: name, Version: "1.0", Source: library.SourceNexus,
		SourceGame: "skyrimspecialedition", SourceModID: modID, SourceFileID: 1,
		SourceUpdatedAt: updatedAt,
	})
	if err != nil {
		t.Fatal(err)
	}
	return it
}

func TestUpdateLibraryItemsCollectsFailures(t *testing.T) {
	ctx := context.Background()
	svc, _, _ := launchFixture(t)
	newBytes := zipWith(t, "new.esp")
	a := addNexusItem(t, svc, "Mod A", 123, 100)
	b := addNexusItem(t, svc, "Mod B", 124, 100)

	srv := updateServer(t, newBytes)
	_ = svc.NexusAuth.SetAPIKey(ctx, "test-key")
	svc.NexusAPI = nexusclient.New(srv.Client(), svc.NexusAuth, nexusclient.Config{APIURL: srv.URL, AppVersion: "test"})
	svc.NexusCache = nexusclient.NewStore(svc.app.DB.SQL())

	rep, err := svc.UpdateLibraryItems(ctx, []int64{a.ID, b.ID}, false)
	if err != nil {
		t.Fatalf("bulk update: %v", err)
	}
	if rep.Requested != 2 || rep.Updated != 1 || rep.Skipped != 0 {
		t.Fatalf("report = %+v", rep)
	}
	if len(rep.Failures) != 1 || rep.Failures[0].ItemID != b.ID || !strings.Contains(rep.Failures[0].Error, "500") {
		t.Fatalf("failures = %+v", rep.Failures)
	}
	if rep.Err() == nil || !strings.Contains(rep.Summary(), "1 of 2") {
		t.Fatalf("summary = %q, err = %v", rep.Summary(), rep.Err())
	}
	if _, err := svc.Library.Get(ctx, a.ID); err == nil {
		t.Fatal("updated item survived the swap")
	}
	if _, err := svc.Library.Get(ctx, b.ID); err != nil {
		t.Fatalf("failed item was removed: %v", err)
	}
}

func TestUpdateVisibleLibraryItemsSkipsHiddenAndCurrent(t *testing.T) {
	ctx := context.Background()
	svc, _, _ := launchFixture(t)
	newBytes := zipWith(t, "new.esp")
	a := addNexusItem(t, svc, "Mod A", 123, 100)
	b := addNexusItem(t, svc, "Hidden Mod", 124, 100)
	c := addNexusItem(t, svc, "Current Mod", 125, 500)
	for _, it := range []library.Item{a, b} {
		if err := svc.Library.SetUpdateAvailable(ctx, it.ID, 200); err != nil {
			t.Fatal(err)
		}
	}
	if err := svc.Library.SetUpdateHidden(ctx, b.ID, true); err != nil {
		t.Fatal(err)
	}
	if err := svc.Library.SetUpdateAvailable(ctx, c.ID, 500); err != nil {
		t.Fatal(err)
	}

	srv := updateServer(t, newBytes)
	_ = svc.NexusAuth.SetAPIKey(ctx, "test-key")
	svc.NexusAPI = nexusclient.New(srv.Client(), svc.NexusAuth, nexusclient.Config{APIURL: srv.URL, AppVersion: "test"})
	svc.NexusCache = nexusclient.NewStore(svc.app.DB.SQL())

	rep, err := svc.UpdateVisibleLibraryItems(ctx, false)
	if err != nil {
		t.Fatalf("update all: %v", err)
	}
	if rep.Requested != 1 || rep.Updated != 1 || len(rep.Failures) != 0 {
		t.Fatalf("report = %+v", rep)
	}
	if _, err := svc.Library.Get(ctx, b.ID); err != nil {
		t.Fatalf("hidden item was updated: %v", err)
	}
	if _, err := svc.Library.Get(ctx, c.ID); err != nil {
		t.Fatalf("current item was touched: %v", err)
	}
}
