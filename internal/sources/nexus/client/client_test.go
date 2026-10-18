// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package client

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	nexusauth "github.com/Jeagermeister/Apocrypha.TUI/internal/sources/nexus/auth"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/store/db"
)

func testClient(t *testing.T, handler http.Handler) (*Client, *Store) {
	t.Helper()
	ctx := context.Background()
	d, err := db.Open(ctx, filepath.Join(t.TempDir(), "apocrypha.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	authMgr := nexusauth.NewManager(nexusauth.NewStore(d.SQL()), nexusauth.Config{APIURL: srv.URL})
	if err := authMgr.SetAPIKey(ctx, "test-key"); err != nil {
		t.Fatal(err)
	}
	c := New(srv.Client(), authMgr, Config{APIURL: srv.URL, UsersURL: srv.URL, AppVersion: "1.2.3"})
	return c, NewStore(d.SQL())
}

func rateHeaders(w http.ResponseWriter) {
	w.Header().Set("x-rl-daily-limit", "20000")
	w.Header().Set("x-rl-daily-remaining", "19000")
	w.Header().Set("x-rl-hourly-limit", "200")
	w.Header().Set("x-rl-hourly-remaining", "180")
	w.Header().Set("x-runtime", "0.012")
}

func TestValidateHeadersAndMetadata(t *testing.T) {
	var calls atomic.Int32
	c, _ := testClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.URL.Path != "/users/validate.json" {
			http.NotFound(w, r)
			return
		}
		if got := r.Header.Get("Application-Name"); got != "Apocrypha" {
			t.Errorf("Application-Name = %q", got)
		}
		if got := r.Header.Get("Application-Version"); got != "1.2.3" {
			t.Errorf("Application-Version = %q", got)
		}
		if got := r.Header.Get("apikey"); got != "test-key" {
			t.Errorf("apikey = %q", got)
		}
		rateHeaders(w)
		_ = json.NewEncoder(w).Encode(ValidateInfo{UserID: 42, Name: "Jaeger", IsPremium: true})
	}))
	resp, err := c.Validate(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if resp.Data.UserID != 42 || resp.Data.Name != "Jaeger" || !resp.Data.IsPremium {
		t.Fatalf("data = %+v", resp.Data)
	}
	if resp.Metadata.HourlyRemaining != 180 || resp.Metadata.DailyLimit != 20000 || !resp.Metadata.Seen {
		t.Fatalf("metadata = %+v", resp.Metadata)
	}
	if calls.Load() != 1 {
		t.Fatalf("calls = %d", calls.Load())
	}
	if snap := c.Traffic.Snapshot(); snap.Total != 1 || snap.HourlyRemaining != 180 {
		t.Fatalf("traffic = %+v", snap)
	}
}

func TestDownloadLinkLanes(t *testing.T) {
	var sawKey, sawExpires string
	c, _ := testClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/games/skyrimspecialedition/mods/1/files/2/download_link.json" {
			http.NotFound(w, r)
			return
		}
		sawKey, sawExpires = r.URL.Query().Get("key"), r.URL.Query().Get("expires")
		_ = json.NewEncoder(w).Encode([]DownloadLink{{Name: "CDN", ShortName: "nexus", URI: "https://cdn.example/file"}})
	}))
	exp := time.Unix(1700000000, 0)
	links, _, err := c.ResolveDownloadLinks(context.Background(), "skyrimspecialedition", 1, 2, "nxm-key", exp)
	if err != nil {
		t.Fatal(err)
	}
	if sawKey != "nxm-key" || sawExpires != "1700000000" {
		t.Fatalf("key/expires = %q/%q", sawKey, sawExpires)
	}
	if u, err := FirstDownloadURL(links); err != nil || u != "https://cdn.example/file" {
		t.Fatalf("url = %q, %v", u, err)
	}

	// Premium lane: no key query.
	c2, _ := testClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("key") != "" {
			t.Errorf("premium lane sent a key")
		}
		_ = json.NewEncoder(w).Encode([]DownloadLink{{URI: "https://cdn.example/premium"}})
	}))
	links, _, err = c2.ResolveDownloadLinks(context.Background(), "skyrimspecialedition", 1, 2, "", time.Time{})
	if err != nil || len(links) != 1 {
		t.Fatalf("premium = %+v, %v", links, err)
	}
}

func TestIdentityUsesOAuthUserinfo(t *testing.T) {
	ctx := context.Background()
	d, err := db.Open(ctx, filepath.Join(t.TempDir(), "apocrypha.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = d.Close() }()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/oauth/userinfo" {
			t.Errorf("unexpected path %s", r.URL.Path)
			http.NotFound(w, r)
			return
		}
		if got := r.Header.Get("Authorization"); got != "Bearer oauth-token" {
			t.Errorf("Authorization = %q", got)
		}
		_ = json.NewEncoder(w).Encode(UserInfo{
			Sub: "42", Name: "Jaeger", MembershipRoles: []string{"member", "premium"},
		})
	}))
	defer srv.Close()
	authStore := nexusauth.NewStore(d.SQL())
	if err := authStore.Save(ctx, nexusauth.Token{
		AccessToken: "oauth-token", RefreshToken: "refresh",
		ExpiresAt: time.Now().Add(time.Hour), CreatedAt: time.Now(),
	}); err != nil {
		t.Fatal(err)
	}
	mgr := nexusauth.NewManager(authStore, nexusauth.Config{APIURL: srv.URL})
	c := New(srv.Client(), mgr, Config{APIURL: srv.URL, UsersURL: srv.URL})
	who, err := c.Identity(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if who.UserID != 42 || who.Name != "Jaeger" || !who.Premium {
		t.Fatalf("identity = %+v", who)
	}
}

func TestPremiumDenialRoutesToNXM(t *testing.T) {
	c, _ := testClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"premium only"}`, http.StatusForbidden)
	}))
	_, _, err := c.ResolveDownloadLinks(context.Background(), "skyrimspecialedition", 1, 2, "", time.Time{})
	if !errors.Is(err, ErrPremiumRequired) {
		t.Fatalf("err = %v, want ErrPremiumRequired", err)
	}
	if !IsPremiumDenial(err) {
		t.Fatal("IsPremiumDenial = false")
	}
}

func TestModMetadataCache(t *testing.T) {
	var calls atomic.Int32
	c, store := testClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if strings.Contains(r.URL.Path, "/files/") {
			_ = json.NewEncoder(w).Encode(ModFile{FileID: 2, Name: "Main", FileName: "main.zip", SizeKB: 10})
			return
		}
		_ = json.NewEncoder(w).Encode(ModInfo{ModID: 1, Name: "Mod", Version: "1.0", Author: "A"})
	}))
	ctx := context.Background()
	m, err := store.GetOrAddMod(ctx, c, "skyrimspecialedition", 1, time.Hour)
	if err != nil || m.Name != "Mod" || m.Author != "A" {
		t.Fatalf("mod = %+v, %v", m, err)
	}
	if _, err := store.GetOrAddMod(ctx, c, "skyrimspecialedition", 1, time.Hour); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 1 {
		t.Fatalf("mod fetch calls = %d, want 1 (cache hit)", calls.Load())
	}
	f, err := store.GetOrAddFile(ctx, c, "skyrimspecialedition", 1, 2, time.Hour)
	if err != nil || f.FileName != "main.zip" || f.SizeKB != 10 {
		t.Fatalf("file = %+v, %v", f, err)
	}
	if _, err := store.GetOrAddFile(ctx, c, "skyrimspecialedition", 1, 2, time.Hour); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 2 {
		t.Fatalf("total calls = %d, want 2", calls.Load())
	}
}

func TestMetadataParseDefaultRemaining(t *testing.T) {
	h := http.Header{}
	h.Set("x-runtime", "0.1")
	m := ParseMetadata(h)
	if m.HourlyRemaining != -1 || m.DailyRemaining != -1 {
		t.Fatalf("missing remaining = %d/%d, want -1/-1", m.HourlyRemaining, m.DailyRemaining)
	}
	h.Set("x-rl-hourly-remaining", "0")
	m = ParseMetadata(h)
	if m.HourlyRemaining != 0 {
		t.Fatalf("hourly remaining = %d", m.HourlyRemaining)
	}
}

func TestTrafficWarnsOncePerDrop(t *testing.T) {
	tr := NewTraffic()
	var low, limited int
	tr.OnLowBudget = func(Metadata) { low++ }
	tr.OnRateLimited = func(string, Metadata) { limited++ }
	meta := Metadata{Seen: true, HourlyRemaining: 10, DailyRemaining: 100}
	tr.Record("a", meta, 200)
	tr.Record("a", meta, 200)
	if low != 1 {
		t.Fatalf("low warnings = %d, want 1", low)
	}
	tr.Record("a", meta, 429)
	tr.Record("a", meta, 429)
	if limited != 1 {
		t.Fatalf("429 warnings = %d, want 1", limited)
	}
}

func TestClassifyEndpoint(t *testing.T) {
	cases := map[string]string{
		"https://api.nexusmods.com/v1/games/skyrimspecialedition/mods/123/files/456/download_link.json": "api.nexusmods.com/v1/games/skyrimspecialedition/mods/{id}/files/{id}/download_link.json",
		"https://api.nexusmods.com/v1/users/validate.json":                                              "api.nexusmods.com/v1/users/validate.json",
	}
	for in, want := range cases {
		if got := ClassifyEndpoint(in); got != want {
			t.Errorf("ClassifyEndpoint(%q) = %q, want %q", in, got, want)
		}
	}
}
