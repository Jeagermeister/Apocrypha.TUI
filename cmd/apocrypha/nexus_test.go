// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package main

import (
	"bufio"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestNexusStatusAndAPIKey(t *testing.T) {
	isolateXDG(t)
	t.Setenv("NEXUS_API_KEY", "")

	out, err := runVerb(t, "nexus", "status", "--json")
	if err != nil {
		t.Fatalf("status: %v\n%s", err, out)
	}
	var st nexusStatus
	if err := json.Unmarshal([]byte(out), &st); err != nil {
		t.Fatalf("status JSON: %v\n%s", err, out)
	}
	if st.LoggedIn || st.APIKeySet {
		t.Fatalf("fresh status = %+v", st)
	}

	out, err = runVerb(t, "nexus", "api-key", "set", "abcd-1234", "--json")
	if err != nil {
		t.Fatalf("api-key set: %v\n%s", err, out)
	}
	out, err = runVerb(t, "nexus", "status", "--json")
	if err != nil {
		t.Fatalf("status after key: %v\n%s", err, out)
	}
	if err := json.Unmarshal([]byte(out), &st); err != nil {
		t.Fatalf("status JSON: %v\n%s", err, out)
	}
	if !st.APIKeySet || st.APIKeyEnv {
		t.Fatalf("stored key status = %+v", st)
	}

	if out, err := runVerb(t, "nexus", "api-key", "clear", "--json"); err != nil {
		t.Fatalf("api-key clear: %v\n%s", err, out)
	}
	out, err = runVerb(t, "nexus", "status")
	if err != nil {
		t.Fatalf("status text: %v\n%s", err, out)
	}
	if !strings.Contains(out, "not logged in") {
		t.Fatalf("status text = %q", out)
	}

	if out, err := runVerb(t, "nexus", "logout", "--json"); err != nil {
		t.Fatalf("logout: %v\n%s", err, out)
	}
}

func TestNexusLoginPasteCallback(t *testing.T) {
	isolateXDG(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/token" {
			http.NotFound(w, r)
			return
		}
		_ = r.ParseForm()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"access_token": "access", "token_type": "Bearer", "expires_in": 3600,
			"refresh_token": "refresh", "scope": "openid", "created_at": time.Now().Unix(),
		})
	}))
	defer srv.Close()
	t.Setenv("NMA_NEXUS_MODS_OAUTH_URL", srv.URL)

	root := newRootCmd()
	root.SetArgs([]string{"nexus", "login", "--no-browser", "--json"})
	stdoutR, stdoutW := io.Pipe()
	stderrR, stderrW := io.Pipe()
	stdinR, stdinW := io.Pipe()
	root.SetOut(stdoutW)
	root.SetErr(stderrW)
	root.SetIn(stdinR)
	defer func() { _ = stdoutR.Close(); _ = stderrR.Close(); _ = stdinR.Close() }()

	done := make(chan error, 1)
	go func() { done <- root.Execute() }()
	stdoutCh := make(chan []byte, 1)
	go func() {
		b, _ := io.ReadAll(stdoutR)
		stdoutCh <- b
	}()

	// The URL (and its random state) goes to stderr; parse it, then feed the
	// matching callback URL back through stdin.
	var state string
	br := bufio.NewReader(stderrR)
	for state == "" {
		line, err := br.ReadString('\n')
		if err != nil {
			t.Fatalf("reading login URL: %v", err)
		}
		if !strings.Contains(line, "state=") {
			continue
		}
		u, err := url.Parse(strings.TrimSpace(line))
		if err != nil {
			t.Fatalf("authorize URL: %v (%q)", err, line)
		}
		state = u.Query().Get("state")
	}
	go func() { _, _ = io.Copy(io.Discard, br) }() // drain the prompt
	if _, err := io.WriteString(stdinW, "nxm://oauth/callback?code=the-code&state="+state+"\n"); err != nil {
		t.Fatal(err)
	}
	_ = stdinW.Close()

	if err := <-done; err != nil {
		t.Fatalf("login: %v", err)
	}
	_ = stdoutW.Close()
	out := <-stdoutCh
	var res map[string]any
	if err := json.Unmarshal(out, &res); err != nil {
		t.Fatalf("login JSON: %v\n%s", err, out)
	}
	if res["logged_in"] != true {
		t.Fatalf("login result = %+v", res)
	}
	_ = stderrW.Close()

	// The stored session must be visible to a fresh status invocation.
	statusOut, err := runVerb(t, "nexus", "status", "--json")
	if err != nil {
		t.Fatalf("status: %v\n%s", err, statusOut)
	}
	var st nexusStatus
	if err := json.Unmarshal([]byte(statusOut), &st); err != nil || !st.LoggedIn || st.Expired {
		t.Fatalf("status = %+v, %v\n%s", st, err, statusOut)
	}
}

func TestNexusValidateCLI(t *testing.T) {
	isolateXDG(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/users/validate.json" {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("apikey") != "test-key" {
			t.Errorf("apikey = %q", r.Header.Get("apikey"))
		}
		w.Header().Set("x-rl-hourly-limit", "200")
		w.Header().Set("x-rl-hourly-remaining", "180")
		w.Header().Set("x-rl-daily-limit", "20000")
		w.Header().Set("x-rl-daily-remaining", "19000")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"user_id": 42, "name": "Jaeger", "is_premium": true, "is_supporter": false,
		})
	}))
	defer srv.Close()
	t.Setenv("NMA_NEXUS_MODS_API_URL", srv.URL)
	t.Setenv("NEXUS_API_KEY", "test-key")

	out, err := runVerb(t, "nexus", "validate", "--json")
	if err != nil {
		t.Fatalf("validate: %v\n%s", err, out)
	}
	var v nexusValidate
	if err := json.Unmarshal([]byte(out), &v); err != nil {
		t.Fatalf("JSON: %v\n%s", err, out)
	}
	if v.Name != "Jaeger" || !v.Premium || v.UserID != 42 || v.HourlyLeft != 180 {
		t.Fatalf("validate = %+v", v)
	}
}

func TestNexusAPIKeyFromEnvironment(t *testing.T) {
	isolateXDG(t)
	t.Setenv("NEXUS_API_KEY", "env-secret")
	out, err := runVerb(t, "nexus", "status", "--json")
	if err != nil {
		t.Fatalf("status: %v\n%s", err, out)
	}
	var st nexusStatus
	if err := json.Unmarshal([]byte(out), &st); err != nil {
		t.Fatalf("JSON: %v\n%s", err, out)
	}
	if !st.APIKeySet || !st.APIKeyEnv {
		t.Fatalf("env status = %+v", st)
	}
}
