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
	"strings"
	"testing"
	"time"

	nexusclient "github.com/Jeagermeister/Apocrypha.TUI/internal/sources/nexus/client"
	nexusprotocol "github.com/Jeagermeister/Apocrypha.TUI/internal/sources/protocol"
)

func modZipBytes(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create("Data/TestMod.esp")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = w.Write([]byte("esp"))
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestNXMModDownloadFlow(t *testing.T) {
	ctx := context.Background()
	svc, _, instID := launchFixture(t)
	if _, err := svc.Loadouts.Create(ctx, instID, ""); err != nil {
		t.Fatal(err)
	}
	body := modZipBytes(t)
	var sawKey string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/games/skyrimspecialedition/mods/123/files/456/download_link.json":
			sawKey = r.URL.Query().Get("key")
			_ = json.NewEncoder(w).Encode([]nexusclient.DownloadLink{{
				Name: "CDN", ShortName: "nexus", URI: srvURL(r) + "/download",
			}})
		case "/games/skyrimspecialedition/mods/123.json":
			_ = json.NewEncoder(w).Encode(nexusclient.ModInfo{
				ModID: 123, Name: "Test Mod", Version: "1.0", Author: "A", UpdatedTimestamp: 100,
			})
		case "/games/skyrimspecialedition/mods/123/files/456.json":
			_ = json.NewEncoder(w).Encode(nexusclient.ModFile{
				FileID: 456, Name: "Main", Version: "2.0", FileName: "TestMod.zip",
				SizeInBytes: int64(len(body)), UploadedTimestamp: 100,
			})
		case "/games/skyrimspecialedition/mods/updated.json":
			_ = json.NewEncoder(w).Encode([]nexusclient.ModUpdate{{
				ModID: 123, LatestModActivity: 200,
			}})
		case "/download":
			w.Header().Set("Content-Length", int64String(len(body)))
			w.Header().Set("Accept-Ranges", "bytes")
			_, _ = w.Write(body)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	if err := svc.NexusAuth.SetAPIKey(ctx, "test-key"); err != nil {
		t.Fatal(err)
	}
	svc.NexusAPI = nexusclient.New(srv.Client(), svc.NexusAuth, nexusclient.Config{
		APIURL: srv.URL, UsersURL: srv.URL, AppVersion: "test",
	})
	svc.NexusCache = nexusclient.NewStore(svc.app.DB.SQL())

	u := nexusprotocol.URL{
		Kind: nexusprotocol.KindMod, Game: "skyrimspecialedition", ModID: 123, FileID: 456,
		Key: "nxm-key", ExpiresAt: time.Now().Add(time.Hour),
	}
	text, err := svc.StartNXMModDownload(ctx, u)
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	if !strings.Contains(text, "Downloading Test Mod") {
		t.Fatalf("text = %q", text)
	}
	// Wait for the manager job to finish and ingest.
	deadline := time.Now().Add(5 * time.Second)
	for {
		rows := svc.Downloads.List()
		if len(rows) == 1 && rows[0].Status == "completed" {
			break
		}
		if len(rows) == 1 && (rows[0].Status == "failed" || rows[0].Status == "cancelled") {
			t.Fatalf("download failed: %+v", rows[0])
		}
		if time.Now().After(deadline) {
			t.Fatalf("download did not complete: %+v", rows)
		}
		time.Sleep(10 * time.Millisecond)
	}
	if sawKey != "nxm-key" {
		t.Fatalf("download link key = %q", sawKey)
	}

	item, ok, err := svc.Library.FindNexus(ctx, "skyrimspecialedition", 123, 456)
	if err != nil || !ok {
		t.Fatalf("library item: %+v, %v", item, err)
	}
	if item.Name != "Test Mod" || item.Version != "2.0" || item.Source != "nexus" ||
		item.SourcePageURL == "" || item.SourceUpdatedAt != 100 {
		t.Fatalf("item = %+v", item)
	}
	files, err := svc.Library.Files(ctx, item.ID)
	if err != nil || len(files) < 2 {
		t.Fatalf("files = %+v, %v", files, err)
	}

	// Dedupe: a second handoff is informational, not a new job.
	text, err = svc.StartNXMModDownload(ctx, u)
	if err != nil || !strings.Contains(text, "Already in library") {
		t.Fatalf("dedupe = %q, %v", text, err)
	}

	// Update badge from updated.json (source 100 < latest 200).
	n, err := svc.RefreshLibraryUpdates(ctx)
	if err != nil || n != 1 {
		t.Fatalf("updates = %d, %v", n, err)
	}
	item, _ = svc.Library.Get(ctx, item.ID)
	if !item.UpdateAvailable {
		t.Fatalf("update badge not set: %+v", item)
	}
}

func TestNXMModRequiresManagedGame(t *testing.T) {
	ctx := context.Background()
	svc, _, _ := launchFixture(t)
	if err := svc.NexusAuth.SetAPIKey(ctx, "test-key"); err != nil {
		t.Fatal(err)
	}
	_, err := svc.StartNXMModDownload(ctx, nexusprotocol.URL{
		Kind: nexusprotocol.KindMod, Game: "fallout4", ModID: 1, FileID: 2,
		Key: "k", ExpiresAt: time.Now().Add(time.Hour),
	})
	if err == nil || !strings.Contains(err.Error(), "not managed") {
		t.Fatalf("err = %v", err)
	}
}

func TestNXMModPremiumDenial(t *testing.T) {
	ctx := context.Background()
	svc, _, instID := launchFixture(t)
	if _, err := svc.Loadouts.Create(ctx, instID, ""); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"premium only"}`, http.StatusForbidden)
	}))
	defer srv.Close()
	if err := svc.NexusAuth.SetAPIKey(ctx, "test-key"); err != nil {
		t.Fatal(err)
	}
	svc.NexusAPI = nexusclient.New(srv.Client(), svc.NexusAuth, nexusclient.Config{APIURL: srv.URL, AppVersion: "test"})
	_, err := svc.StartNXMModDownload(ctx, nexusprotocol.URL{
		Kind: nexusprotocol.KindMod, Game: "skyrimspecialedition", ModID: 1, FileID: 2,
	})
	if err == nil || !strings.Contains(err.Error(), "Mod Manager Download") {
		t.Fatalf("err = %v", err)
	}
}

func srvURL(r *http.Request) string {
	return "http://" + r.Host
}

func int64String(n int) string {
	return strconvItoa(n)
}

func strconvItoa(n int) string {
	// tiny local helper to avoid another import in the test body
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}
