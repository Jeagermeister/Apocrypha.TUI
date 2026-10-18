// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package client

import (
	"errors"
	"fmt"
	"net/http"
	"time"
)

// Sentinel errors for the download-link tier routing.
var (
	// ErrPremiumRequired means the premium endpoint rejected an account
	// without a premium entitlement and no NXM key was supplied. The caller
	// must fall back to the browser handoff (free lane), never fail silently.
	ErrPremiumRequired = errors.New("nexus: premium account or nxm key required")
	// ErrRateLimited wraps HTTP 429.
	ErrRateLimited = errors.New("nexus: rate limited")
)

// APIError is a non-2xx Nexus response.
type APIError struct {
	StatusCode int
	URL        string
	Body       string
}

// Error implements error.
func (e *APIError) Error() string {
	b := e.Body
	if len(b) > 300 {
		b = b[:300] + "…"
	}
	if b == "" {
		return fmt.Sprintf("nexus: HTTP %d for %s", e.StatusCode, e.URL)
	}
	return fmt.Sprintf("nexus: HTTP %d for %s: %s", e.StatusCode, e.URL, b)
}

// IsPremiumDenial reports whether err is an auth/forbidden denial that should
// route to the NXM key lane.
func IsPremiumDenial(err error) bool {
	var api *APIError
	if errors.As(err, &api) {
		return api.StatusCode == http.StatusUnauthorized || api.StatusCode == http.StatusForbidden
	}
	return errors.Is(err, ErrPremiumRequired)
}

// Metadata carries the x-rl-* / x-runtime headers (ResponseMetadata.cs).
type Metadata struct {
	DailyLimit      int
	DailyRemaining  int
	DailyReset      time.Time
	HourlyLimit     int
	HourlyRemaining int
	HourlyReset     time.Time
	Runtime         float64
	Seen            bool
}

// Response is one typed API result.
type Response[T any] struct {
	Data       T
	Metadata   Metadata
	StatusCode int
}

// ValidateInfo is /users/validate.json.
type ValidateInfo struct {
	UserID      uint64 `json:"user_id"`
	Key         string `json:"key"`
	Name        string `json:"name"`
	Email       string `json:"email"`
	ProfileURL  string `json:"profile_url"`
	IsSupporter bool   `json:"is_supporter"`
	IsPremium   bool   `json:"is_premium"`
}

// UserInfo is the OAuth userinfo endpoint.
type UserInfo struct {
	Sub             string   `json:"sub"`
	Name            string   `json:"name"`
	Avatar          string   `json:"avatar"`
	MembershipRoles []string `json:"membership_roles"`
}

// DownloadLink is one CDN link from download_link.json. The reference always
// chooses the first link.
type DownloadLink struct {
	Name      string `json:"name"`
	ShortName string `json:"short_name"`
	URI       string `json:"URI"`
}

// ModUpdate is one item from updated.json.
type ModUpdate struct {
	ModID             uint64 `json:"mod_id"`
	LatestFileUpdate  int64  `json:"latest_file_update"`
	LatestModActivity int64  `json:"latest_mod_activity"`
}

// ModInfo is the REST v1 mod-page payload (subset cached in nexus_mods).
type ModInfo struct {
	UID              int64  `json:"uid"`
	ModID            int64  `json:"mod_id"`
	GameID           int64  `json:"game_id"`
	DomainName       string `json:"domain_name"`
	Name             string `json:"name"`
	Summary          string `json:"summary"`
	Version          string `json:"version"`
	Author           string `json:"author"`
	CategoryID       int64  `json:"category_id"`
	Available        bool   `json:"available"`
	UpdatedTimestamp int64  `json:"updated_timestamp"`
}

// ModFile is the REST v1 file payload (subset cached in nexus_files).
type ModFile struct {
	UID               int64  `json:"uid"`
	FileID            uint64 `json:"file_id"`
	Name              string `json:"name"`
	Version           string `json:"version"`
	ModVersion        string `json:"mod_version"`
	FileName          string `json:"file_name"`
	CategoryName      string `json:"category_name"`
	IsPrimary         bool   `json:"is_primary"`
	SizeKB            int64  `json:"size_kb"`
	SizeInBytes       int64  `json:"size_in_bytes"`
	UploadedTimestamp int64  `json:"uploaded_timestamp"`
}

// PastTime is the updated.json period.
type PastTime string

// updated.json periods (ModUpdatesAsync).
const (
	PastDay   PastTime = "1d"
	PastWeek  PastTime = "1w"
	PastMonth PastTime = "1m"
)
