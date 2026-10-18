// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

// Package auth implements Nexus Mods OAuth2 (authorization code + PKCE) and
// the rotating-token session store.
//
// Behavior port: Analysis 05 §1.1 — OAuthJob/OAuth/JWTToken/OAuth2MessageFactory
// and ApiKeyMessageFactory. The browser callback is an nxm:// protocol
// invocation, not a localhost listener; the CLI therefore accepts the pasted
// callback URL (or a second process hands it over through the app's
// single-instance socket in Phase 3.3).
package auth

import (
	"os"
	"strings"
	"time"
)

// OAuth constants fixed by the Nexus backend (OAuth.cs :19-22, :139).
const (
	ClientID    = "nma"
	RedirectURL = "nxm://oauth/callback"
	Scope       = "openid profile email"

	// DefaultOAuthURL is the users.nexusmods.com OAuth base (ClientConfig.cs).
	DefaultOAuthURL = "https://users.nexusmods.com/oauth"
	// DefaultAPIURL is the REST v1 base used by the client in 3.4.
	DefaultAPIURL = "https://api.nexusmods.com/v1"

	// LoginWindow is the reference's 3-minute callback window (OAuthJob.cs:66).
	LoginWindow = 3 * time.Minute
	// ExpirySkew refreshes 5 minutes before the server expiry (JWTToken.cs:79).
	ExpirySkew = 5 * time.Minute
)

// Config is the OAuth endpoint set. The NMA_* environment overrides mirror the
// reference's EnvironmentVariableNames (NexusModsBaseDomain/UsersSubdomain);
// NMA_NEXUS_MODS_OAUTH_URL is a Go-side override for tests/private deployments.
type Config struct {
	OAuthURL string
	APIURL   string
}

// DefaultConfig resolves the endpoints from the environment.
func DefaultConfig() Config {
	base := envOr("NMA_NEXUS_MODS_BASE_DOMAIN", "nexusmods.com")
	users := envOr("NMA_NEXUS_MODS_USERS_SUBDOMAIN", "users")
	api := envOr("NMA_NEXUS_MODS_API_SUBDOMAIN", "api")

	oauth := os.Getenv("NMA_NEXUS_MODS_OAUTH_URL")
	if oauth == "" {
		oauth = "https://" + users + "." + base + "/oauth"
	}
	apiURL := "https://" + api + "." + base + "/v1"
	if v := os.Getenv("NMA_NEXUS_MODS_API_URL"); v != "" {
		apiURL = strings.TrimRight(v, "/")
	}
	return Config{
		OAuthURL: strings.TrimRight(oauth, "/"),
		APIURL:   apiURL,
	}
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
