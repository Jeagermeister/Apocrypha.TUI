// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

// Package client is the Nexus REST v1 client (Analysis 05 §1.2/§1.5):
// validate/userinfo, mod/file metadata, updated.json, and the premium and
// free-NXM download-link lanes.
//
// AUP headers (Application-Name/Application-Version) ride every request; the
// x-rl-* budget headers are parsed into Metadata and fed to Traffic so the
// TUI can show the remaining budget and warn before exhaustion.
//
// GraphQL v2 (collection revision links/media upload) is deliberately deferred
// to Phase 4 collections: the free-account beta only needs the REST download
// lane, and codegen can land with the collection workflow that consumes it.
package client

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	nexusauth "github.com/Jeagermeister/Apocrypha.TUI/internal/sources/nexus/auth"
)

// Config locates the two API roots and the AUP identity.
type Config struct {
	APIURL     string
	UsersURL   string
	AppName    string
	AppVersion string
}

// DefaultConfig derives the URLs from the auth config and stamps the AUP
// identity.
func DefaultConfig(authCfg nexusauth.Config, version string) Config {
	users := strings.TrimSuffix(authCfg.OAuthURL, "/oauth")
	if version == "" {
		version = "dev"
	}
	return Config{
		APIURL: authCfg.APIURL, UsersURL: users,
		AppName: "Apocrypha", AppVersion: version,
	}
}

// Client is the authenticated REST client. Safe for concurrent use.
type Client struct {
	HTTP    *http.Client
	Auth    *nexusauth.Manager
	Config  Config
	Traffic *Traffic
}

// New builds a client with a 60-second HTTP timeout and a fresh Traffic
// monitor.
func New(hc *http.Client, authMgr *nexusauth.Manager, cfg Config) *Client {
	if hc == nil {
		hc = &http.Client{Timeout: 60 * time.Second}
	}
	if cfg.AppName == "" {
		cfg.AppName = "Apocrypha"
	}
	if cfg.AppVersion == "" {
		cfg.AppVersion = "dev"
	}
	return &Client{HTTP: hc, Auth: authMgr, Config: cfg, Traffic: NewTraffic()}
}

// Validate calls /users/validate.json (works with OAuth or API-key auth).
func (c *Client) Validate(ctx context.Context) (Response[ValidateInfo], error) {
	var out ValidateInfo
	meta, status, err := c.get(ctx, c.Config.APIURL+"/users/validate.json", &out)
	return Response[ValidateInfo]{Data: out, Metadata: meta, StatusCode: status}, err
}

// Identity is the token-free account summary used by `nexus validate`.
type Identity struct {
	UserID    uint64
	Name      string
	Premium   bool
	Supporter bool
	Metadata  Metadata
}

// Identity validates whichever auth mode is active: an API key uses
// /users/validate.json (the OAuth bearer is not accepted there); OAuth uses
// /oauth/userinfo and maps membership_roles.
func (c *Client) Identity(ctx context.Context) (Identity, error) {
	if c.Auth == nil {
		return Identity{}, errors.New("nexus: no auth manager")
	}
	if key, err := c.Auth.APIKey(ctx); err != nil {
		return Identity{}, err
	} else if strings.TrimSpace(key) != "" {
		resp, err := c.Validate(ctx)
		if err != nil {
			return Identity{}, err
		}
		return Identity{
			UserID: resp.Data.UserID, Name: resp.Data.Name,
			Premium: resp.Data.IsPremium, Supporter: resp.Data.IsSupporter,
			Metadata: resp.Metadata,
		}, nil
	}
	resp, err := c.UserInfo(ctx)
	if err != nil {
		return Identity{}, err
	}
	out := Identity{Name: resp.Data.Name, Metadata: resp.Metadata}
	out.UserID, _ = strconv.ParseUint(resp.Data.Sub, 10, 64)
	for _, role := range resp.Data.MembershipRoles {
		switch strings.ToLower(role) {
		case "premium", "lifetimepremium":
			out.Premium = true
		case "supporter":
			out.Supporter = true
		}
	}
	return out, nil
}

// UserInfo calls the OAuth userinfo endpoint.
func (c *Client) UserInfo(ctx context.Context) (Response[UserInfo], error) {
	var out UserInfo
	meta, status, err := c.get(ctx, c.Config.UsersURL+"/oauth/userinfo", &out)
	return Response[UserInfo]{Data: out, Metadata: meta, StatusCode: status}, err
}

// ModInfo calls /games/{domain}/mods/{mod}.json.
func (c *Client) ModInfo(ctx context.Context, domain string, modID uint64) (Response[ModInfo], error) {
	var out ModInfo
	u := fmt.Sprintf("%s/games/%s/mods/%d.json", c.Config.APIURL, url.PathEscape(domain), modID)
	meta, status, err := c.get(ctx, u, &out)
	return Response[ModInfo]{Data: out, Metadata: meta, StatusCode: status}, err
}

// ModFile calls /games/{domain}/mods/{mod}/files/{file}.json.
func (c *Client) ModFile(ctx context.Context, domain string, modID, fileID uint64) (Response[ModFile], error) {
	var out ModFile
	u := fmt.Sprintf("%s/games/%s/mods/%d/files/%d.json", c.Config.APIURL, url.PathEscape(domain), modID, fileID)
	meta, status, err := c.get(ctx, u, &out)
	return Response[ModFile]{Data: out, Metadata: meta, StatusCode: status}, err
}

// ModFiles calls /games/{domain}/mods/{mod}/files.json and returns the file
// list (newest/current mapping for 3.7).
func (c *Client) ModFiles(ctx context.Context, domain string, modID uint64) (Response[[]ModFile], error) {
	var out struct {
		Files []ModFile `json:"files"`
	}
	u := fmt.Sprintf("%s/games/%s/mods/%d/files.json", c.Config.APIURL, url.PathEscape(domain), modID)
	meta, status, err := c.get(ctx, u, &out)
	return Response[[]ModFile]{Data: out.Files, Metadata: meta, StatusCode: status}, err
}

// ModUpdates calls updated.json for one period.
func (c *Client) ModUpdates(ctx context.Context, domain string, period PastTime) (Response[[]ModUpdate], error) {
	switch period {
	case PastDay, PastWeek, PastMonth:
	default:
		return Response[[]ModUpdate]{}, fmt.Errorf("nexus: invalid update period %q", period)
	}
	var out []ModUpdate
	u := fmt.Sprintf("%s/games/%s/mods/updated.json?period=%s", c.Config.APIURL, url.PathEscape(domain), period)
	meta, status, err := c.get(ctx, u, &out)
	return Response[[]ModUpdate]{Data: out, Metadata: meta, StatusCode: status}, err
}

// DownloadLinksPremium is the no-key download_link.json lane. A non-premium
// account gets 401/403, surfaced as ErrPremiumRequired by ResolveDownloadLinks.
func (c *Client) DownloadLinksPremium(ctx context.Context, domain string, modID, fileID uint64) (Response[[]DownloadLink], error) {
	return c.downloadLinks(ctx, domain, modID, fileID, "", time.Time{})
}

// DownloadLinksWithKey is the free-user lane: the NXM key + expiry from the
// browser handoff are appended to the same endpoint.
func (c *Client) DownloadLinksWithKey(ctx context.Context, domain string, modID, fileID uint64, key string, expires time.Time) (Response[[]DownloadLink], error) {
	if strings.TrimSpace(key) == "" {
		return Response[[]DownloadLink]{}, errors.New("nexus: empty NXM key")
	}
	return c.downloadLinks(ctx, domain, modID, fileID, key, expires)
}

func (c *Client) downloadLinks(ctx context.Context, domain string, modID, fileID uint64, key string, expires time.Time) (Response[[]DownloadLink], error) {
	u := fmt.Sprintf("%s/games/%s/mods/%d/files/%d/download_link.json",
		c.Config.APIURL, url.PathEscape(domain), modID, fileID)
	if key != "" {
		q := url.Values{"key": {key}}
		if !expires.IsZero() {
			q.Set("expires", strconv.FormatInt(expires.Unix(), 10))
		}
		u += "?" + q.Encode()
	}
	var out []DownloadLink
	meta, status, err := c.get(ctx, u, &out)
	return Response[[]DownloadLink]{Data: out, Metadata: meta, StatusCode: status}, err
}

// ResolveDownloadLinks selects the lane: an NXM key always uses the free lane;
// without one it tries premium and translates a denial into
// ErrPremiumRequired so the caller can ask the browser for an NXM handoff.
func (c *Client) ResolveDownloadLinks(ctx context.Context, domain string, modID, fileID uint64, key string, expires time.Time) ([]DownloadLink, Metadata, error) {
	var (
		resp Response[[]DownloadLink]
		err  error
	)
	if strings.TrimSpace(key) != "" {
		resp, err = c.DownloadLinksWithKey(ctx, domain, modID, fileID, key, expires)
	} else {
		resp, err = c.DownloadLinksPremium(ctx, domain, modID, fileID)
		if err != nil && IsPremiumDenial(err) {
			return nil, resp.Metadata, fmt.Errorf("%w: %v", ErrPremiumRequired, err)
		}
	}
	if err != nil {
		return nil, resp.Metadata, err
	}
	if len(resp.Data) == 0 {
		return nil, resp.Metadata, errors.New("nexus: download_link returned no links")
	}
	return resp.Data, resp.Metadata, nil
}

// FirstDownloadURL is the reference's "first CDN link" rule.
func FirstDownloadURL(links []DownloadLink) (string, error) {
	for _, l := range links {
		if strings.TrimSpace(l.URI) != "" {
			return l.URI, nil
		}
	}
	return "", errors.New("nexus: no usable download URL")
}

func (c *Client) get(ctx context.Context, rawURL string, out any) (Metadata, int, error) {
	meta := Metadata{}
	if c.Auth == nil {
		return meta, 0, errors.New("nexus: no auth manager")
	}
	name, value, err := c.Auth.AuthHeader(ctx)
	if err != nil {
		return meta, 0, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return meta, 0, fmt.Errorf("nexus: request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Application-Name", c.Config.AppName)
	req.Header.Set("Application-Version", c.Config.AppVersion)
	if name == "apikey" {
		req.Header.Set("apikey", value)
	} else {
		req.Header.Set(name, value)
	}

	resp, err := c.HTTP.Do(req)
	if err != nil {
		c.record(rawURL, Metadata{}, 0)
		return meta, 0, fmt.Errorf("nexus: request %s: %w", rawURL, err)
	}
	defer func() { _ = resp.Body.Close() }()
	meta = ParseMetadata(resp.Header)
	c.record(rawURL, meta, resp.StatusCode)

	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return meta, resp.StatusCode, fmt.Errorf("nexus: read %s: %w", rawURL, err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		apiErr := &APIError{StatusCode: resp.StatusCode, URL: rawURL, Body: strings.TrimSpace(string(body))}
		if resp.StatusCode == http.StatusTooManyRequests {
			return meta, resp.StatusCode, fmt.Errorf("%w: %v", ErrRateLimited, apiErr)
		}
		return meta, resp.StatusCode, apiErr
	}
	if err := json.Unmarshal(body, out); err != nil {
		return meta, resp.StatusCode, fmt.Errorf("nexus: decode %s: %w", rawURL, err)
	}
	return meta, resp.StatusCode, nil
}

func (c *Client) record(rawURL string, meta Metadata, status int) {
	if c.Traffic != nil {
		c.Traffic.Record(ClassifyEndpoint(rawURL), meta, status)
	}
}
