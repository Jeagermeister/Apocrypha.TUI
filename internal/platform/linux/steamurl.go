// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package linux

import (
	"fmt"
	"strings"
)

// SteamRunURL builds the Steam browser-protocol launch URL.
//
// Spec: RunGameTool.cs:182-191 — `steam://run/{appId}`, and when command-line
// args are present each arg is individually Uri.EscapeDataString-encoded, the
// encoded args are joined with a LITERAL space, and the whole is wrapped as
// `//{args}/` → `steam://run/{appId}//{args}/`
// (https://developer.valvesoftware.com/wiki/Steam_browser_protocol).
// No args ⇒ bare `steam://run/{appId}` with no trailing `//…/`.
func SteamRunURL(appID int, args []string) string {
	base := fmt.Sprintf("steam://run/%d", appID)
	if len(args) == 0 {
		return base
	}
	encoded := make([]string, len(args))
	for i, a := range args {
		encoded[i] = EscapeDataString(a)
	}
	return base + "//" + strings.Join(encoded, " ") + "/"
}

// EscapeDataString percent-encodes everything outside the RFC 3986 unreserved
// set (ALPHA / DIGIT / '-' / '_' / '.' / '~'), matching .NET's
// Uri.EscapeDataString byte-for-byte for UTF-8 input (spec: RunGameTool.cs:186
// uses Uri.EscapeDataString; Go's url.PathEscape deliberately differs on
// sub-delims, so the escaper is hand-rolled).
func EscapeDataString(s string) string {
	var sb strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') ||
			c == '-' || c == '_' || c == '.' || c == '~' {
			sb.WriteByte(c)
		} else {
			fmt.Fprintf(&sb, "%%%02X", c)
		}
	}
	return sb.String()
}
