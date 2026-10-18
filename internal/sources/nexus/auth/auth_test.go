// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package auth

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/store/db"
)

func testStore(t *testing.T) *Store {
	t.Helper()
	d, err := db.Open(context.Background(), filepath.Join(t.TempDir(), "apocrypha.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })
	return NewStore(d.SQL())
}

func TestPKCEFlowAndCallback(t *testing.T) {
	flow, err := NewFlow(Config{OAuthURL: "https://users.example.test/oauth"})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := base64.StdEncoding.DecodeString(flow.Verifier)
	if err != nil {
		t.Fatalf("verifier is not base64: %v", err)
	}
	if len(raw) != 36 || len(strings.Split(string(raw), "-")) != 5 {
		t.Fatalf("verifier UUID = %q", raw)
	}
	sum := sha256.Sum256([]byte(flow.Verifier))
	if want := base64.RawURLEncoding.EncodeToString(sum[:]); flow.Challenge != want {
		t.Fatalf("challenge = %q, want %q", flow.Challenge, want)
	}
	u, err := url.Parse(flow.AuthorizeURL)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	for k, want := range map[string]string{
		"response_type": "code", "code_challenge_method": "S256", "client_id": ClientID,
		"redirect_uri": RedirectURL, "scope": Scope, "code_challenge": flow.Challenge,
		"state": flow.State,
	} {
		if got := q.Get(k); got != want {
			t.Errorf("%s = %q, want %q", k, got, want)
		}
	}

	cb := "nxm://oauth/callback?code=the-code&state=" + url.QueryEscape(flow.State)
	code, err := flow.ValidateCallback(cb)
	if err != nil || code != "the-code" {
		t.Fatalf("callback = %q, %v", code, err)
	}
	if _, err := flow.ValidateCallback("nxm://oauth/callback?code=x&state=wrong"); !errors.Is(err, ErrStateMismatch) {
		t.Fatalf("wrong state = %v", err)
	}
	if _, err := flow.ValidateCallback("https://evil/callback?code=x&state=" + flow.State); err == nil {
		t.Fatal("non-nxm callback accepted")
	}
}

func tokenServer(t *testing.T, status int, handler func(form url.Values) map[string]any) (*httptest.Server, *int32) {
	t.Helper()
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&calls, 1)
		if r.URL.Path != "/token" {
			http.NotFound(w, r)
			return
		}
		if err := r.ParseForm(); err != nil {
			t.Errorf("form: %v", err)
		}
		if status != 0 {
			w.WriteHeader(status)
			_, _ = w.Write([]byte(`{"error":"invalid_grant"}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(handler(r.PostForm))
	}))
	t.Cleanup(srv.Close)
	return srv, &calls
}

func TestExchangeAndRefresh(t *testing.T) {
	now := time.Now().Unix()
	srv, calls := tokenServer(t, 0, func(form url.Values) map[string]any {
		if form.Get("grant_type") == "authorization_code" {
			if form.Get("code_verifier") != "verifier" || form.Get("code") != "code" {
				t.Errorf("exchange form = %v", form)
			}
			return map[string]any{
				"access_token": "a1", "token_type": "Bearer", "expires_in": 3600,
				"refresh_token": "r1", "scope": "openid", "created_at": now,
			}
		}
		if form.Get("refresh_token") != "r1" {
			t.Errorf("refresh form = %v", form)
		}
		return map[string]any{
			"access_token": "a2", "expires_in": 3600, "refresh_token": "r2", "created_at": now,
		}
	})
	cfg := Config{OAuthURL: srv.URL}
	tok, err := Exchange(context.Background(), srv.Client(), cfg, "code", "verifier")
	if err != nil {
		t.Fatal(err)
	}
	if tok.AccessToken != "a1" || tok.RefreshToken != "r1" || tok.Expired(time.Unix(now, 0)) {
		t.Fatalf("token = %+v", tok)
	}
	tok2, err := Refresh(context.Background(), srv.Client(), cfg, tok.RefreshToken)
	if err != nil {
		t.Fatal(err)
	}
	if tok2.AccessToken != "a2" || tok2.RefreshToken != "r2" {
		t.Fatalf("refreshed = %+v", tok2)
	}
	if got := atomic.LoadInt32(calls); got != 2 {
		t.Fatalf("calls = %d", got)
	}
}

func TestRefreshSessionExpired(t *testing.T) {
	srv, _ := tokenServer(t, http.StatusBadRequest, nil)
	_, err := Refresh(context.Background(), srv.Client(), Config{OAuthURL: srv.URL}, "dead")
	if !errors.Is(err, ErrSessionExpired) {
		t.Fatalf("refresh = %v, want ErrSessionExpired", err)
	}
}

func TestManagerRefreshIsSerialized(t *testing.T) {
	now := time.Now()
	srv, calls := tokenServer(t, 0, func(url.Values) map[string]any {
		return map[string]any{
			"access_token": "fresh", "expires_in": 3600, "refresh_token": "r2", "created_at": now.Unix(),
		}
	})
	store := testStore(t)
	if err := store.Save(context.Background(), Token{
		AccessToken: "stale", RefreshToken: "r1",
		ExpiresAt: now.Add(-time.Hour), CreatedAt: now.Add(-2 * time.Hour),
	}); err != nil {
		t.Fatal(err)
	}
	m := NewManager(store, Config{OAuthURL: srv.URL})
	m.HTTP = srv.Client()
	m.Now = func() time.Time { return now }

	var wg sync.WaitGroup
	errs := make(chan error, 16)
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			tok, err := m.AccessToken(context.Background())
			if err != nil {
				errs <- err
				return
			}
			if tok != "fresh" {
				errs <- errors.New("got token " + tok)
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
	if got := atomic.LoadInt32(calls); got != 1 {
		t.Fatalf("refresh calls = %d, want 1 (rotating refresh token must be serialized)", got)
	}
}

func TestManagerSessionExpiredOnce(t *testing.T) {
	now := time.Now()
	srv, _ := tokenServer(t, http.StatusUnauthorized, nil)
	store := testStore(t)
	if err := store.Save(context.Background(), Token{
		AccessToken: "stale", RefreshToken: "dead",
		ExpiresAt: now.Add(-time.Hour), CreatedAt: now.Add(-2 * time.Hour),
	}); err != nil {
		t.Fatal(err)
	}
	m := NewManager(store, Config{OAuthURL: srv.URL})
	m.HTTP = srv.Client()
	m.Now = func() time.Time { return now }
	var notified int32
	m.OnSessionExpired = func() { atomic.AddInt32(&notified, 1) }

	if _, err := m.AccessToken(context.Background()); !errors.Is(err, ErrSessionExpired) {
		t.Fatalf("first = %v", err)
	}
	if _, err := m.AccessToken(context.Background()); !errors.Is(err, ErrNotLoggedIn) {
		t.Fatalf("second = %v", err)
	}
	if got := atomic.LoadInt32(&notified); got != 1 {
		t.Fatalf("notifications = %d, want 1", got)
	}
	if _, err := store.Load(context.Background()); !errors.Is(err, ErrNoToken) {
		t.Fatalf("token still stored: %v", err)
	}
}

func TestAPIKeyPrecedenceAndAuthHeader(t *testing.T) {
	ctx := context.Background()
	store := testStore(t)
	m := NewManager(store, Config{})
	t.Setenv("NEXUS_API_KEY", "env-key")

	if st, err := m.Status(ctx); err != nil || st.APIKeyEnv != true {
		t.Fatalf("status = %+v, %v", st, err)
	}
	if name, value, err := m.AuthHeader(ctx); err != nil || name != "apikey" || value != "env-key" {
		t.Fatalf("auth header = %q %q %v", name, value, err)
	}
	if err := m.SetAPIKey(ctx, " db-key "); err != nil {
		t.Fatal(err)
	}
	if name, value, err := m.AuthHeader(ctx); err != nil || name != "apikey" || value != "db-key" {
		t.Fatalf("db key should win: %q %q %v", name, value, err)
	}
	if err := m.ClearAPIKey(ctx); err != nil {
		t.Fatal(err)
	}
	if name, value, err := m.AuthHeader(ctx); err != nil || name != "apikey" || value != "env-key" {
		t.Fatalf("env fallback = %q %q %v", name, value, err)
	}
}

func TestStoreTokenRoundTrip(t *testing.T) {
	ctx := context.Background()
	store := testStore(t)
	now := time.Now().UTC().Truncate(time.Second)
	want := Token{AccessToken: "a", TokenType: "Bearer", RefreshToken: "r", Scope: "s",
		ExpiresAt: now.Add(time.Hour), CreatedAt: now}
	if err := store.Save(ctx, want); err != nil {
		t.Fatal(err)
	}
	got, err := store.Load(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got.AccessToken != want.AccessToken || got.RefreshToken != want.RefreshToken ||
		!got.ExpiresAt.Equal(want.ExpiresAt) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	if err := store.Clear(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Load(ctx); !errors.Is(err, ErrNoToken) {
		t.Fatalf("after clear = %v", err)
	}
}
