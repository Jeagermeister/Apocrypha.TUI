// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package auth

import (
	"context"
	"errors"
	"net/http"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Manager owns the session lifecycle: login exchange, serialized refresh with
// a fresh-read double-check, logout, and API-key fallback. It is safe for
// concurrent use.
//
// The reference bug this port deliberately fixes: N parallel requests that
// all observe an expired token must not each refresh (refresh tokens rotate
// single-use). The mutex + post-wait re-read makes exactly one network refresh
// per expiry (OAuth2MessageFactory.cs:57-124).
type Manager struct {
	Store  *Store
	Config Config
	HTTP   *http.Client
	// Now is the clock seam (tests); nil = time.Now.
	Now func() time.Time
	// OnSessionExpired is called once when a refresh is rejected. The TUI
	// wires it to the shell bus in 3.2; the CLI leaves it nil.
	OnSessionExpired func()

	refreshMu       sync.Mutex
	sessionNotified atomic.Bool
}

// NewManager builds a manager with a default 30-second HTTP client.
func NewManager(store *Store, cfg Config) *Manager {
	return &Manager{
		Store: store, Config: cfg,
		HTTP: &http.Client{Timeout: 30 * time.Second},
	}
}

func (m *Manager) now() time.Time {
	if m.Now != nil {
		return m.Now()
	}
	return time.Now()
}

// Login exchanges a validated authorization code, persists the rotated token,
// and clears any prior session-expired notification.
func (m *Manager) Login(ctx context.Context, flow Flow, code string) (Token, error) {
	tok, err := Exchange(ctx, m.HTTP, m.Config, code, flow.Verifier)
	if err != nil {
		return Token{}, err
	}
	if err := m.Store.Save(ctx, tok); err != nil {
		return Token{}, err
	}
	m.sessionNotified.Store(false)
	return tok, nil
}

// AccessToken returns a live access token, refreshing it once if needed.
func (m *Manager) AccessToken(ctx context.Context) (string, error) {
	tok, err := m.Store.Load(ctx)
	if errors.Is(err, ErrNoToken) {
		return "", ErrNotLoggedIn
	}
	if err != nil {
		return "", err
	}
	if !tok.Expired(m.now()) {
		m.sessionNotified.Store(false)
		return tok.AccessToken, nil
	}

	m.refreshMu.Lock()
	defer m.refreshMu.Unlock()

	// Double-check after waiting: another request may have refreshed.
	tok, err = m.Store.Load(ctx)
	if errors.Is(err, ErrNoToken) {
		return "", ErrNotLoggedIn
	}
	if err != nil {
		return "", err
	}
	if !tok.Expired(m.now()) {
		m.sessionNotified.Store(false)
		return tok.AccessToken, nil
	}

	refreshed, err := Refresh(ctx, m.HTTP, m.Config, tok.RefreshToken)
	if err != nil {
		if errors.Is(err, ErrSessionExpired) {
			_ = m.Store.Clear(ctx)
			m.notifyExpired()
			return "", ErrSessionExpired
		}
		return "", err
	}
	if err := m.Store.Save(ctx, refreshed); err != nil {
		return "", err
	}
	m.sessionNotified.Store(false)
	return refreshed.AccessToken, nil
}

// Logout clears the stored token. The API key (if any) is separate.
func (m *Manager) Logout(ctx context.Context) error {
	m.sessionNotified.Store(false)
	return m.Store.Clear(ctx)
}

// Status is the safe, token-free session summary.
type Status struct {
	LoggedIn     bool      `json:"logged_in"`
	Expired      bool      `json:"expired"`
	ExpiresAt    time.Time `json:"expires_at,omitempty"`
	APIKeySet    bool      `json:"api_key_set"`
	APIKeyStored bool      `json:"api_key_stored"`
	APIKeyEnv    bool      `json:"api_key_env"`
}

// Status reads the current session state.
func (m *Manager) Status(ctx context.Context) (Status, error) {
	var st Status
	key, err := m.APIKey(ctx)
	if err != nil {
		return st, err
	}
	stored, err := m.Store.APIKey(ctx)
	if err != nil {
		return st, err
	}
	st.APIKeyStored = strings.TrimSpace(stored) != ""
	st.APIKeySet = key != ""
	st.APIKeyEnv = strings.TrimSpace(os.Getenv("NEXUS_API_KEY")) != ""
	tok, err := m.Store.Load(ctx)
	if errors.Is(err, ErrNoToken) {
		return st, nil
	}
	if err != nil {
		return st, err
	}
	st.LoggedIn = true
	st.ExpiresAt = tok.ExpiresAt
	st.Expired = tok.Expired(m.now())
	return st, nil
}

// APIKey returns the persisted key, falling back to NEXUS_API_KEY. The
// reference checks the stored key first, then the environment
// (ApiKeyMessageFactory.cs:20-28).
func (m *Manager) APIKey(ctx context.Context) (string, error) {
	if key, err := m.Store.APIKey(ctx); err != nil {
		return "", err
	} else if strings.TrimSpace(key) != "" {
		return strings.TrimSpace(key), nil
	}
	return strings.TrimSpace(os.Getenv("NEXUS_API_KEY")), nil
}

// SetAPIKey persists a key; whitespace clears it.
func (m *Manager) SetAPIKey(ctx context.Context, key string) error {
	key = strings.TrimSpace(key)
	if key == "" {
		return m.Store.ClearAPIKey(ctx)
	}
	return m.Store.SetAPIKey(ctx, key)
}

// ClearAPIKey removes the persisted key.
func (m *Manager) ClearAPIKey(ctx context.Context) error { return m.Store.ClearAPIKey(ctx) }

// AuthHeader returns the header pair the REST/GraphQL clients should send:
// API-key mode wins when configured, otherwise the bearer access token.
func (m *Manager) AuthHeader(ctx context.Context) (name, value string, err error) {
	key, err := m.APIKey(ctx)
	if err != nil {
		return "", "", err
	}
	if key != "" {
		return "apikey", key, nil
	}
	token, err := m.AccessToken(ctx)
	if err != nil {
		return "", "", err
	}
	return "Authorization", "Bearer " + token, nil
}

func (m *Manager) notifyExpired() {
	if m.sessionNotified.CompareAndSwap(false, true) && m.OnSessionExpired != nil {
		m.OnSessionExpired()
	}
}
