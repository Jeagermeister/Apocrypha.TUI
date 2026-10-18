// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/app"
	nexusauth "github.com/Jeagermeister/Apocrypha.TUI/internal/sources/nexus/auth"
)

// newNexusCmd builds the Nexus auth surface (3.1): browser PKCE login with a
// paste-callback path (the callback is an nxm:// URL, not a localhost
// listener), status/logout, and the API-key fallback.
func newNexusCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "nexus",
		Short: "Nexus Mods account, OAuth session, and API-key management",
	}
	cmd.AddCommand(newNexusLoginCmd(), newNexusStatusCmd(), newNexusLogoutCmd(), newNexusAPIKeyCmd(), newNexusValidateCmd())
	return cmd
}

func newNexusLoginCmd() *cobra.Command {
	var callback string
	var noBrowser bool
	var timeout time.Duration
	var loginCmd *cobra.Command
	loginCmd = &cobra.Command{
		Use:   "login",
		Short: "Log in with a browser (OAuth2 + PKCE) and persist the session",
		Long: "Starts the Nexus OAuth2 authorization-code + PKCE flow. The browser opens\n" +
			"the authorize URL; the callback is an nxm://oauth/callback URL that the\n" +
			"browser hands back (via protocol registration / the running TUI). Paste that\n" +
			"URL at the prompt, or pass it with --callback for scripts/SSH. The session\n" +
			"token is stored in the local SQLite datastore; rotating refresh tokens are\n" +
			"handled automatically.",
		Args: cobra.NoArgs,
		RunE: withServices(func(ctx context.Context, _ *app.App, svc *app.Services, out io.Writer, _ []string) error {
			flow, err := nexusauth.NewFlow(svc.NexusAuth.Config)
			if err != nil {
				return err
			}
			errOut := loginCmd.ErrOrStderr()
			if callback == "" {
				fmt.Fprintln(errOut, "Open this URL in your browser:")
				fmt.Fprintln(errOut, "")
				fmt.Fprintln(errOut, "  "+flow.AuthorizeURL)
				fmt.Fprintln(errOut, "")
				if !noBrowser {
					if err := openBrowser(flow.AuthorizeURL); err != nil {
						fmt.Fprintln(errOut, "could not open a browser automatically:", err)
						fmt.Fprintln(errOut, "open the URL above manually.")
					}
				}
				fmt.Fprintf(errOut, "Paste the callback URL (nxm://oauth/callback?code=…&state=…): ")
			}

			raw := callback
			if raw == "" {
				raw, err = readCallbackLine(ctx, loginCmd.InOrStdin(), timeout)
				if err != nil {
					return err
				}
			}
			code, err := flow.ValidateCallback(raw)
			if err != nil {
				return err
			}
			tok, err := svc.NexusAuth.Login(ctx, flow, code)
			if err != nil {
				return err
			}
			if jsonOutput {
				return renderJSON(out, map[string]any{
					"logged_in":  true,
					"expires_at": tok.ExpiresAt.UTC().Format(time.RFC3339),
				})
			}
			fmt.Fprintf(out, "✓ logged in to Nexus Mods (access token expires %s)\n",
				tok.ExpiresAt.Local().Format("2006-01-02 15:04"))
			return nil
		}),
	}
	loginCmd.Flags().StringVar(&callback, "callback", "", "nxm://oauth/callback URL (skips the interactive prompt)")
	loginCmd.Flags().BoolVar(&noBrowser, "no-browser", false, "do not try to open the authorize URL")
	loginCmd.Flags().DurationVar(&timeout, "timeout", nexusauth.LoginWindow, "callback prompt timeout")
	return loginCmd
}

func newNexusStatusCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "status",
		Short: "Show the Nexus session/API-key status (never prints secrets)",
		Args:  cobra.NoArgs,
		RunE: withServices(func(ctx context.Context, _ *app.App, svc *app.Services, out io.Writer, _ []string) error {
			st, err := svc.NexusAuth.Status(ctx)
			if err != nil {
				return err
			}
			if jsonOutput {
				return renderJSON(out, nexusStatusJSON(st))
			}
			switch {
			case st.APIKeySet:
				src := "stored"
				if !st.APIKeyStored && st.APIKeyEnv {
					src = "environment (NEXUS_API_KEY)"
				}
				fmt.Fprintf(out, "✓ API key configured (%s) — takes precedence over OAuth\n", src)
			case st.LoggedIn && !st.Expired:
				fmt.Fprintf(out, "✓ logged in to Nexus Mods — token expires %s\n",
					st.ExpiresAt.Local().Format("2006-01-02 15:04"))
			case st.LoggedIn && st.Expired:
				fmt.Fprintln(out, "! Nexus session expired — run `apocrypha nexus login`")
			default:
				fmt.Fprintln(out, "not logged in — run `apocrypha nexus login` or set NEXUS_API_KEY")
			}
			return nil
		}),
	}
	return cmd
}

type nexusStatus struct {
	LoggedIn     bool   `json:"logged_in"`
	Expired      bool   `json:"expired"`
	ExpiresAt    string `json:"expires_at,omitempty"`
	APIKeySet    bool   `json:"api_key_set"`
	APIKeyStored bool   `json:"api_key_stored"`
	APIKeyEnv    bool   `json:"api_key_env"`
}

func nexusStatusJSON(st nexusauth.Status) nexusStatus {
	out := nexusStatus{
		LoggedIn: st.LoggedIn, Expired: st.Expired,
		APIKeySet: st.APIKeySet, APIKeyStored: st.APIKeyStored, APIKeyEnv: st.APIKeyEnv,
	}
	if !st.ExpiresAt.IsZero() {
		out.ExpiresAt = st.ExpiresAt.UTC().Format(time.RFC3339)
	}
	return out
}

type nexusValidate struct {
	Name        string `json:"name"`
	UserID      uint64 `json:"user_id"`
	Premium     bool   `json:"premium"`
	Supporter   bool   `json:"supporter"`
	HourlyLimit int    `json:"hourly_limit,omitempty"`
	HourlyLeft  int    `json:"hourly_remaining,omitempty"`
}

func newNexusValidateCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "validate",
		Short: "Check the Nexus session/API key and show the account tier",
		Args:  cobra.NoArgs,
		RunE: withServices(func(ctx context.Context, _ *app.App, svc *app.Services, out io.Writer, _ []string) error {
			who, err := svc.NexusAPI.Identity(ctx)
			if err != nil {
				return err
			}
			info := nexusValidate{
				Name: who.Name, UserID: who.UserID,
				Premium: who.Premium, Supporter: who.Supporter,
				HourlyLimit: who.Metadata.HourlyLimit, HourlyLeft: who.Metadata.HourlyRemaining,
			}
			if jsonOutput {
				return renderJSON(out, info)
			}
			tier := "free"
			if info.Premium {
				tier = "premium"
			} else if info.Supporter {
				tier = "supporter"
			}
			fmt.Fprintf(out, "✓ %s (user %d, %s)\n", info.Name, info.UserID, tier)
			if who.Metadata.Seen && (who.Metadata.HourlyLimit > 0 || who.Metadata.DailyLimit > 0) {
				fmt.Fprintf(out, "  API budget: hourly %d/%d · daily %d/%d\n",
					who.Metadata.HourlyRemaining, who.Metadata.HourlyLimit,
					who.Metadata.DailyRemaining, who.Metadata.DailyLimit)
			}
			return nil
		}),
	}
}

func newNexusLogoutCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "logout",
		Short: "Log out of Nexus Mods (clears the stored OAuth token)",
		Args:  cobra.NoArgs,
		RunE: withServices(func(ctx context.Context, _ *app.App, svc *app.Services, out io.Writer, _ []string) error {
			if err := svc.NexusAuth.Logout(ctx); err != nil {
				return err
			}
			if jsonOutput {
				return renderJSON(out, map[string]any{"logged_in": false})
			}
			fmt.Fprintln(out, "✓ logged out of Nexus Mods")
			return nil
		}),
	}
}

func newNexusAPIKeyCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "api-key",
		Short: "Store or clear a Nexus API key (headless fallback)",
	}
	set := &cobra.Command{
		Use:   "set <key>",
		Short: "Store an API key in the local datastore",
		Args:  cobra.ExactArgs(1),
		RunE: withServices(func(ctx context.Context, _ *app.App, svc *app.Services, out io.Writer, args []string) error {
			if err := svc.NexusAuth.SetAPIKey(ctx, args[0]); err != nil {
				return err
			}
			if jsonOutput {
				return renderJSON(out, map[string]any{"api_key_set": true})
			}
			fmt.Fprintf(out, "✓ stored Nexus API key (%s)\n", maskKey(strings.TrimSpace(args[0])))
			return nil
		}),
	}
	clear := &cobra.Command{
		Use:   "clear",
		Short: "Remove the stored API key (NEXUS_API_KEY is unaffected)",
		Args:  cobra.NoArgs,
		RunE: withServices(func(ctx context.Context, _ *app.App, svc *app.Services, out io.Writer, _ []string) error {
			if err := svc.NexusAuth.ClearAPIKey(ctx); err != nil {
				return err
			}
			if jsonOutput {
				return renderJSON(out, map[string]any{"api_key_set": false})
			}
			fmt.Fprintln(out, "✓ cleared the stored Nexus API key")
			return nil
		}),
	}
	cmd.AddCommand(set, clear)
	return cmd
}

// readCallbackLine waits for one pasted callback URL, bounded by timeout and
// the command context. Reading happens on a goroutine so the timeout cannot
// wedge a headless invocation.
func readCallbackLine(ctx context.Context, r io.Reader, timeout time.Duration) (string, error) {
	type result struct {
		line string
		err  error
	}
	ch := make(chan result, 1)
	go func() {
		line, err := bufio.NewReader(r).ReadString('\n')
		if errors.Is(err, io.EOF) || errors.Is(err, bufio.ErrBufferFull) {
			err = nil
		}
		ch <- result{line: strings.TrimSpace(line), err: err}
	}()
	var timer <-chan time.Time
	if timeout > 0 {
		t := time.NewTimer(timeout)
		defer t.Stop()
		timer = t.C
	}
	select {
	case res := <-ch:
		if res.err != nil {
			return "", fmt.Errorf("nexus login: read callback: %w", res.err)
		}
		if res.line == "" {
			return "", errors.New("nexus login: empty callback URL")
		}
		return res.line, nil
	case <-timer:
		return "", fmt.Errorf("nexus login: no callback within %s — run the flow again", timeout)
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

func openBrowser(rawURL string) error {
	cmd := exec.Command("xdg-open", rawURL)
	if err := cmd.Start(); err != nil {
		return err
	}
	// Reap the child so it does not become a zombie; xdg-open usually exits
	// immediately after handing the URL to the desktop.
	go func() { _ = cmd.Wait() }()
	return nil
}

func maskKey(key string) string {
	if len(key) <= 4 {
		return "****"
	}
	return "…" + key[len(key)-4:]
}
