// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package release

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestLatestParsesRelease(t *testing.T) {
	var gotAuth, gotVersion string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotVersion = r.Header.Get("X-GitHub-Api-Version")
		if r.URL.Path != "/repos/o/r/releases/latest" {
			t.Errorf("path = %q", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"tag_name": "v0.2.0",
			"name": "v0.2.0",
			"html_url": "https://example.test/o/r/releases/tag/v0.2.0",
			"published_at": "2026-10-18T19:14:00Z",
			"assets": [
				{"name": "apocrypha_0.2.0_linux_amd64.tar.gz", "browser_download_url": "https://example.test/tar", "size": 12},
				{"name": "apocrypha_0.2.0_linux_amd64.deb", "browser_download_url": "https://example.test/deb", "size": 34}
			]
		}`))
	}))
	defer srv.Close()

	c := &Client{BaseURL: srv.URL + "/repos/o/r", Token: "secret", HTTP: srv.Client()}
	rel, err := c.Latest(context.Background())
	if err != nil {
		t.Fatalf("Latest: %v", err)
	}
	if rel.Tag != "v0.2.0" || rel.URL == "" || rel.PublishedAt.IsZero() {
		t.Fatalf("release = %+v", rel)
	}
	if len(rel.Assets) != 2 || rel.Assets[1].Size != 34 {
		t.Fatalf("assets = %+v", rel.Assets)
	}
	if gotAuth != "token secret" {
		t.Fatalf("Authorization = %q, want token secret", gotAuth)
	}
	if gotVersion == "" {
		t.Fatal("X-GitHub-Api-Version header is missing")
	}
}

func TestDefaultAPIBaseIsPublicGitHub(t *testing.T) {
	t.Setenv("APOCRYPHA_RELEASE_API", "")
	t.Setenv("APOCRYPHA_RELEASE_TOKEN", "")
	c := NewClient()
	if c.BaseURL != "https://api.github.com/repos/Jeagermeister/Apocrypha.TUI" || c.Token != "" {
		t.Fatalf("client = %+v, want the public GitHub feed with no token", c)
	}
}

func TestLatestAuthAndMissing(t *testing.T) {
	for _, tc := range []struct {
		status    int
		want      error
		remaining string
	}{
		{http.StatusForbidden, ErrAuthRequired, ""},
		{http.StatusForbidden, ErrAuthRequired, "12"},
		{http.StatusForbidden, ErrRateLimited, "0"},
		{http.StatusTooManyRequests, ErrRateLimited, ""},
		{http.StatusUnauthorized, ErrAuthRequired, ""},
		{http.StatusNotFound, ErrNoReleases, ""},
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			if tc.remaining != "" {
				w.Header().Set("X-RateLimit-Remaining", tc.remaining)
			}
			w.WriteHeader(tc.status)
		}))
		c := &Client{BaseURL: srv.URL, HTTP: srv.Client()}
		_, err := c.Latest(context.Background())
		if !errors.Is(err, tc.want) {
			t.Errorf("status %d (remaining %q): err = %v, want %v", tc.status, tc.remaining, err, tc.want)
		}
		srv.Close()
	}
}

func TestCompareVersions(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"v0.1.0", "v0.1.0", 0},
		{"v0.1.0-38-gabc-dirty", "v0.1.0", 0}, // dev suffix ignored
		{"v0.1.0", "v0.2.0", -1},
		{"v0.10.0", "v0.9.9", 1},
		{"1.0", "v1.0.0", 0},
		{"dev", "v0.1.0", -1},
		{"v1.2.3+meta", "v1.2.3", 0},
	}
	for _, c := range cases {
		if got := CompareVersions(c.a, c.b); got != c.want {
			t.Errorf("CompareVersions(%q,%q) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
	if !IsNewer("v0.1.0", "v0.1.1") || IsNewer("v0.1.1", "v0.1.1") {
		t.Error("IsNewer wrong")
	}
	if !SameVersion("v0.2.0", "0.2.0") {
		t.Error("SameVersion should ignore the v prefix")
	}
}

func TestDetectMethod(t *testing.T) {
	arch := "ID=arch\nID_LIKE=arch\n"
	deb := "ID=ubuntu\nID_LIKE=debian\n"
	rpm := "ID=fedora\n"
	suse := "ID=\"opensuse-tumbleweed\"\nID_LIKE=\"opensuse suse\"\n"
	cases := []struct {
		path, osRelease string
		want            Method
	}{
		{"/home/u/.local/bin/apocrypha", arch, MethodArchive},
		{"/usr/bin/apocrypha", arch, MethodArch},
		{"/usr/bin/apocrypha", deb, MethodDeb},
		{"/usr/bin/apocrypha", rpm, MethodRPM},
		{"/usr/bin/apocrypha", suse, MethodRPM},
		{"/usr/bin/apocrypha", "", MethodArchive},
	}
	for _, c := range cases {
		if got := detectMethod(c.path, c.osRelease); got != c.want {
			t.Errorf("detectMethod(%q, %q) = %s, want %s", c.path, c.osRelease, got, c.want)
		}
	}
}

func TestPickAsset(t *testing.T) {
	assets := []Asset{
		{Name: "apocrypha_0.2.0_linux_arm64.tar.gz"},
		{Name: "apocrypha_0.2.0_linux_amd64.tar.gz"},
		{Name: "apocrypha_0.2.0_linux_amd64.deb"},
		{Name: "apocrypha_0.2.0_linux_amd64.rpm"},
		{Name: "apocrypha_0.2.0_linux_amd64.pkg.tar.zst"},
		{Name: "checksums.txt"},
	}
	cases := []struct {
		method Method
		want   string
	}{
		{MethodArchive, "apocrypha_0.2.0_linux_amd64.tar.gz"},
		{MethodDeb, "apocrypha_0.2.0_linux_amd64.deb"},
		{MethodRPM, "apocrypha_0.2.0_linux_amd64.rpm"},
		{MethodArch, "apocrypha_0.2.0_linux_amd64.pkg.tar.zst"},
	}
	for _, c := range cases {
		got, ok := PickAsset(assets, "amd64", c.method)
		if !ok || got.Name != c.want {
			t.Errorf("PickAsset(%s) = %q/%v, want %q", c.method, got.Name, ok, c.want)
		}
	}
	// Missing preferred format falls back to the archive.
	onlyArchive := []Asset{{Name: "apocrypha_0.2.0_linux_amd64.tar.gz"}}
	if got, ok := PickAsset(onlyArchive, "amd64", MethodDeb); !ok || got.Name != onlyArchive[0].Name {
		t.Errorf("fallback = %q/%v", got.Name, ok)
	}
	if _, ok := PickAsset(assets, "riscv64", MethodArchive); ok {
		t.Error("unknown arch must not match")
	}
}
