// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Session/lookup sentinels.
var (
	// ErrNotLoggedIn — no token exists (or it was cleared after expiry).
	ErrNotLoggedIn = errors.New("nexus auth: not logged in")
	// ErrSessionExpired — the refresh token was rejected; the user must log in.
	ErrSessionExpired = errors.New("nexus auth: session expired")
	// ErrOAuth — the OAuth server returned an error response.
	ErrOAuth = errors.New("nexus auth: OAuth error")
)

// Token is the persisted session (JWTToken.cs).
type Token struct {
	AccessToken  string    `json:"access_token"`
	TokenType    string    `json:"token_type"`
	RefreshToken string    `json:"refresh_token"`
	Scope        string    `json:"scope,omitempty"`
	ExpiresAt    time.Time `json:"expires_at"`
	CreatedAt    time.Time `json:"created_at"`
}

// Expired reports whether the access token is inside the 5-minute skew.
func (t Token) Expired(now time.Time) bool {
	return !t.ExpiresAt.After(now.Add(ExpirySkew))
}

// tokenReply is the OAuth token endpoint JSON (JwtTokenReply.cs).
type tokenReply struct {
	AccessToken  string `json:"access_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int64  `json:"expires_in"`
	RefreshToken string `json:"refresh_token"`
	Scope        string `json:"scope"`
	CreatedAt    int64  `json:"created_at"`
	Error        string `json:"error"`
	ErrorDesc    string `json:"error_description"`
}

// Exchange trades an authorization code + verifier for a token.
func Exchange(ctx context.Context, hc *http.Client, cfg Config, code, verifier string) (Token, error) {
	form := url.Values{
		"grant_type":    {"authorization_code"},
		"client_id":     {ClientID},
		"redirect_uri":  {RedirectURL},
		"code":          {code},
		"code_verifier": {verifier},
	}
	reply, err := postToken(ctx, hc, cfg.OAuthURL+"/token", form)
	if err != nil {
		if errors.Is(err, ErrSessionExpired) {
			return Token{}, fmt.Errorf("%w: authorization code rejected: %v", ErrOAuth, err)
		}
		return Token{}, err
	}
	if reply.AccessToken == "" || reply.RefreshToken == "" {
		return Token{}, fmt.Errorf("%w: token response missing access/refresh token", ErrOAuth)
	}
	return tokenFromReply(reply, time.Now()), nil
}

// Refresh rotates the session using a refresh token. 400/401/403 are
// ErrSessionExpired (the backend rejected the session); other statuses are
// transient and keep the stored token (OAuth.cs :84-112).
func Refresh(ctx context.Context, hc *http.Client, cfg Config, refreshToken string) (Token, error) {
	form := url.Values{
		"grant_type":    {"refresh_token"},
		"client_id":     {ClientID},
		"refresh_token": {refreshToken},
	}
	reply, err := postToken(ctx, hc, cfg.OAuthURL+"/token", form)
	if err != nil {
		return Token{}, err
	}
	if reply.AccessToken == "" {
		return Token{}, fmt.Errorf("%w: refresh response missing access token", ErrOAuth)
	}
	if reply.RefreshToken == "" {
		reply.RefreshToken = refreshToken // rotation may omit the replacement
	}
	return tokenFromReply(reply, time.Now()), nil
}

func tokenFromReply(reply *tokenReply, now time.Time) Token {
	created := now
	if reply.CreatedAt > 0 {
		created = time.Unix(reply.CreatedAt, 0).UTC()
	}
	tt := reply.TokenType
	if tt == "" {
		tt = "Bearer"
	}
	return Token{
		AccessToken:  reply.AccessToken,
		TokenType:    tt,
		RefreshToken: reply.RefreshToken,
		Scope:        reply.Scope,
		ExpiresAt:    created.Add(time.Duration(reply.ExpiresIn) * time.Second),
		CreatedAt:    created,
	}
}

func postToken(ctx context.Context, hc *http.Client, endpoint string, form url.Values) (*tokenReply, error) {
	if hc == nil {
		hc = http.DefaultClient
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint,
		strings.NewReader(form.Encode()))
	if err != nil {
		return nil, fmt.Errorf("nexus auth: token request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")

	resp, err := hc.Do(req)
	if err != nil {
		return nil, fmt.Errorf("nexus auth: token request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, fmt.Errorf("nexus auth: read token response: %w", err)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		if resp.StatusCode == http.StatusBadRequest || resp.StatusCode == http.StatusUnauthorized ||
			resp.StatusCode == http.StatusForbidden {
			return nil, fmt.Errorf("%w: HTTP %d: %s", ErrSessionExpired, resp.StatusCode, truncateBody(body))
		}
		return nil, fmt.Errorf("nexus auth: token endpoint HTTP %d: %s", resp.StatusCode, truncateBody(body))
	}

	var reply tokenReply
	if err := json.Unmarshal(body, &reply); err != nil {
		return nil, fmt.Errorf("%w: decode token response: %v", ErrOAuth, err)
	}
	if reply.Error != "" {
		msg := reply.Error
		if reply.ErrorDesc != "" {
			msg += ": " + reply.ErrorDesc
		}
		if reply.Error == "invalid_grant" {
			return nil, fmt.Errorf("%w: %s", ErrSessionExpired, msg)
		}
		return nil, fmt.Errorf("%w: %s", ErrOAuth, msg)
	}
	return &reply, nil
}

func truncateBody(b []byte) string {
	s := strings.TrimSpace(string(b))
	if len(s) > 300 {
		return s[:300] + "…"
	}
	return s
}
