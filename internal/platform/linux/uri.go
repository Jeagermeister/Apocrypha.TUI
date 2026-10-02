// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

// Package linux holds Linux platform integration: URI opening, steam://
// launch URLs, and process-based launch tracking.
//
// The C# reference opens URIs through the XDG Desktop Portal with interop
// fallbacks (spec: Backend/OS/LinuxInterop.cs:73-84,113-117); the Go port uses
// xdg-open, which itself routes through the portal when available
// (spec: backlog 1.1 — "steam://run/<appid>//<args>/ launch via xdg-open").
package linux

import (
	"context"
	"fmt"
	"os/exec"
)

// OpenURI hands a URI to the desktop environment via xdg-open. Used for
// steam:// launch URLs, https:// authorization pages (OAuth flow) and
// nxm:// deep links once the protocol handler is registered (Phase 3).
func OpenURI(ctx context.Context, uri string) error {
	cmd := exec.CommandContext(ctx, "xdg-open", uri)
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("linux: xdg-open %q: %w", uri, err)
	}
	return nil
}
