// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"strings"
)

// ErrStateMismatch means the callback's state does not match the pending flow.
var ErrStateMismatch = errors.New("nexus auth: OAuth state mismatch")

// Flow is one PKCE authorization request (OAuthJob.cs :47-66).
type Flow struct {
	Verifier     string // code_verifier: base64(UUIDv4 string), per the reference
	Challenge    string // S256 challenge, base64url without padding
	State        string // UUIDv4
	AuthorizeURL string // browser URL
}

// NewFlow creates a fresh PKCE flow and authorize URL.
func NewFlow(cfg Config) (Flow, error) {
	verifier := base64.StdEncoding.EncodeToString([]byte(newUUIDv4()))
	sum := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(sum[:])
	state := newUUIDv4()

	u, err := url.Parse(cfg.OAuthURL + "/authorize")
	if err != nil {
		return Flow{}, fmt.Errorf("nexus auth: authorize URL: %w", err)
	}
	q := u.Query()
	q.Set("response_type", "code")
	q.Set("scope", Scope)
	q.Set("code_challenge_method", "S256")
	q.Set("client_id", ClientID)
	q.Set("redirect_uri", RedirectURL)
	q.Set("code_challenge", challenge)
	q.Set("state", state)
	u.RawQuery = q.Encode()

	return Flow{
		Verifier: verifier, Challenge: challenge, State: state,
		AuthorizeURL: u.String(),
	}, nil
}

// ValidateCallback parses an nxm://oauth/callback URL, checks the state, and
// returns the authorization code. It accepts an optional trailing slash and
// query-only orderings; the scheme/host are fixed by the backend.
func (f Flow) ValidateCallback(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return "", fmt.Errorf("nexus auth: callback URL: %w", err)
	}
	if !strings.EqualFold(u.Scheme, "nxm") || !strings.EqualFold(u.Host, "oauth") ||
		strings.TrimRight(u.Path, "/") != "/callback" {
		return "", fmt.Errorf("nexus auth: not an nxm://oauth/callback URL: %s", raw)
	}
	q := u.Query()
	if q.Get("state") != f.State {
		return "", ErrStateMismatch
	}
	code := q.Get("code")
	if code == "" {
		return "", errors.New("nexus auth: callback has no code")
	}
	return code, nil
}

// StateFromCallback extracts the state from a callback URL without validating
// it (the CLI uses this only for helpful diagnostics).
func StateFromCallback(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return ""
	}
	return u.Query().Get("state")
}

// newUUIDv4 returns a random RFC 4122 version-4 UUID string. crypto/rand is
// always available; a failure is treated as fatal by panicking on a zero
// read (the reference's IIDGenerator has the same security expectation).
func newUUIDv4() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic("nexus auth: crypto/rand unavailable: " + err.Error())
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	const hex = "0123456789abcdef"
	out := make([]byte, 36)
	pos := 0
	for i, v := range b {
		if i == 4 || i == 6 || i == 8 || i == 10 {
			out[pos] = '-'
			pos++
		}
		out[pos] = hex[v>>4]
		out[pos+1] = hex[v&0x0f]
		pos += 2
	}
	return string(out)
}
