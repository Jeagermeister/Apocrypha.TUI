// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

// Package release checks the project's release feed for a newer version and
// matches the right download asset to this installation (5.4 self-update
// checker). It deliberately does not install anything: downloading and
// replacing the binary lands with the 7.5 self-updater.
//
// The release host is the project GitHub repository. Its release feed is
// public. A token (APOCRYPHA_RELEASE_TOKEN) is optional: it raises the API rate
// limit and opens a private feed. Both the API base and the token are
// env-overridable for forks/tests, and a Gitea repo API base also works.
package release

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// DefaultAPIBase is the GitHub "repo API" base (releases live under it).
const DefaultAPIBase = "https://api.github.com/repos/Jeagermeister/Apocrypha.TUI"

// ErrAuthRequired reports a release feed that refused the request.
var ErrAuthRequired = errors.New("release feed refused the request — if the feed is private, set APOCRYPHA_RELEASE_TOKEN")

// ErrRateLimited reports that the API rate limit is used up for now.
var ErrRateLimited = errors.New("release feed rate limit reached — try again later, or set APOCRYPHA_RELEASE_TOKEN for a higher limit")

// ErrNoReleases reports a repository with no published release.
var ErrNoReleases = errors.New("no published releases")

// Asset is one downloadable release artifact.
type Asset struct {
	Name        string `json:"name"`
	DownloadURL string `json:"browser_download_url"`
	Size        int64  `json:"size"`
}

// Release is one published release (the fields the checker needs).
type Release struct {
	Tag         string    `json:"tag_name"`
	Name        string    `json:"name"`
	URL         string    `json:"html_url"`
	PublishedAt time.Time `json:"published_at"`
	Prerelease  bool      `json:"prerelease"`
	Assets      []Asset   `json:"assets"`
}

// Client talks to the release API.
type Client struct {
	BaseURL string
	Token   string
	HTTP    *http.Client
}

// NewClient resolves the default client from the environment.
func NewClient() *Client {
	base := strings.TrimSpace(os.Getenv("APOCRYPHA_RELEASE_API"))
	if base == "" {
		base = DefaultAPIBase
	}
	return &Client{
		BaseURL: strings.TrimRight(base, "/"),
		Token:   strings.TrimSpace(os.Getenv("APOCRYPHA_RELEASE_TOKEN")),
		HTTP:    &http.Client{Timeout: 20 * time.Second},
	}
}

// Latest fetches the newest release. A 429, or a 403 with no requests left,
// maps to ErrRateLimited. Other 401/403 map to ErrAuthRequired, and 404 to
// ErrNoReleases, so callers can print actionable guidance.
func (c *Client) Latest(ctx context.Context) (*Release, error) {
	client := c.HTTP
	if client == nil {
		client = &http.Client{Timeout: 20 * time.Second}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+"/releases/latest", nil)
	if err != nil {
		return nil, fmt.Errorf("release: build request: %w", err)
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	if c.Token != "" {
		req.Header.Set("Authorization", "token "+c.Token)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("release: fetch latest: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusTooManyRequests:
		return nil, ErrRateLimited
	case http.StatusForbidden:
		// GitHub reports a used-up rate limit as 403 with x-ratelimit-remaining: 0.
		if resp.Header.Get("X-RateLimit-Remaining") == "0" {
			return nil, ErrRateLimited
		}
		return nil, ErrAuthRequired
	case http.StatusUnauthorized:
		return nil, ErrAuthRequired
	case http.StatusNotFound:
		return nil, ErrNoReleases
	default:
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return nil, fmt.Errorf("release: unexpected HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var rel Release
	if err := json.NewDecoder(resp.Body).Decode(&rel); err != nil {
		return nil, fmt.Errorf("release: decode: %w", err)
	}
	if rel.Tag == "" {
		return nil, fmt.Errorf("release: response carried no tag_name")
	}
	return &rel, nil
}

// Method is how this binary was installed; it decides which asset is offered.
type Method string

// Installation methods (the asset families the release pipeline produces).
const (
	MethodArchive Method = "archive" // tar.gz under a prefix
	MethodDeb     Method = "deb"
	MethodRPM     Method = "rpm"
	MethodArch    Method = "arch" // .pkg.tar.zst
)

// DetectMethod heuristically classifies this install from the executable path
// and the distro family. Anything not under /usr is treated as an archive
// install (make install / install.sh into a prefix).
func DetectMethod(execPath string) Method {
	return detectMethod(execPath, readOSRelease())
}

// detectMethod is the pure seam (os-release contents injected for tests).
func detectMethod(execPath, osRelease string) Method {
	if !strings.HasPrefix(execPath, "/usr/") {
		return MethodArchive
	}
	fields := map[string]string{}
	for _, line := range strings.Split(osRelease, "\n") {
		key, val, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		fields[strings.TrimSpace(key)] = strings.ToLower(strings.Trim(strings.TrimSpace(val), `"'`))
	}
	family := fields["ID"] + " " + fields["ID_LIKE"]
	switch {
	case strings.Contains(family, "arch"):
		return MethodArch
	case strings.Contains(family, "fedora"), strings.Contains(family, "rhel"),
		strings.Contains(family, "centos"), strings.Contains(family, "suse"):
		return MethodRPM
	case strings.Contains(family, "debian"), strings.Contains(family, "ubuntu"):
		return MethodDeb
	default:
		return MethodArchive
	}
}

func readOSRelease() string {
	data, err := os.ReadFile("/etc/os-release")
	if err != nil {
		return ""
	}
	return string(data)
}

// PickAsset chooses the release asset for arch + method, falling back to the
// tar.gz archive when the preferred package format is absent.
func PickAsset(assets []Asset, arch string, method Method) (Asset, bool) {
	if arch == "" {
		arch = runtime.GOARCH
	}
	suffixes := []string{assetSuffix(method)}
	if method != MethodArchive {
		suffixes = append(suffixes, ".tar.gz")
	}
	for _, suffix := range suffixes {
		needle := "_linux_" + arch + suffix
		for _, a := range assets {
			if strings.HasSuffix(a.Name, needle) {
				return a, true
			}
		}
	}
	return Asset{}, false
}

func assetSuffix(m Method) string {
	switch m {
	case MethodDeb:
		return ".deb"
	case MethodRPM:
		return ".rpm"
	case MethodArch:
		return ".pkg.tar.zst"
	default:
		return ".tar.gz"
	}
}

// AssetHint is the human label for a method ("tar.gz archive", ".deb package").
func AssetHint(m Method) string {
	switch m {
	case MethodDeb:
		return ".deb package"
	case MethodRPM:
		return ".rpm package"
	case MethodArch:
		return "Arch package"
	default:
		return "tar.gz archive"
	}
}

// CompareVersions compares semver-ish strings ("v0.1.0-38-gabc-dirty" vs
// "v0.1.0"), returning -1, 0 or 1. Build suffixes after -/+ are ignored; a
// non-numeric core ("dev") compares as 0.0.0.
func CompareVersions(a, b string) int {
	pa, pb := parseVersion(a), parseVersion(b)
	for i := 0; i < 3; i++ {
		switch {
		case pa[i] < pb[i]:
			return -1
		case pa[i] > pb[i]:
			return 1
		}
	}
	return 0
}

// IsNewer reports latest > current.
func IsNewer(current, latest string) bool { return CompareVersions(latest, current) > 0 }

// SameVersion reports whether two tags name the same version (v-prefix and
// build suffix insensitive).
func SameVersion(a, b string) bool { return CompareVersions(a, b) == 0 }

func parseVersion(v string) [3]int {
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	if i := strings.IndexAny(v, "-+"); i >= 0 {
		v = v[:i]
	}
	var out [3]int
	parts := strings.Split(v, ".")
	for i := 0; i < 3 && i < len(parts); i++ {
		n, err := strconv.Atoi(parts[i])
		if err != nil {
			return [3]int{}
		}
		out[i] = n
	}
	return out
}
