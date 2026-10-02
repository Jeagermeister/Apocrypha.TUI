// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package linux

import "testing"

func TestSteamRunURL(t *testing.T) {
	cases := []struct {
		name  string
		appID int
		args  []string
		want  string
	}{
		// spec: RunGameTool.cs:182-191 — no args ⇒ bare URL, no trailing //…/
		{"no args", 489830, nil, "steam://run/489830"},
		{"empty args", 489830, []string{}, "steam://run/489830"},
		// args: each EscapeDataString'd, joined with a LITERAL space, wrapped //…/
		{"single arg", 489830, []string{"-console"}, "steam://run/489830//-console/"},
		{"arg with space", 377160, []string{"hello world"}, "steam://run/377160//hello%20world/"},
		{"two args", 489830, []string{"-a", "b c"}, "steam://run/489830//-a b%20c/"},
		{"special chars", 1, []string{"a/b?c=d&e"}, "steam://run/1//a%2Fb%3Fc%3Dd%26e/"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := SteamRunURL(c.appID, c.args); got != c.want {
				t.Errorf("SteamRunURL(%d, %v) = %q, want %q", c.appID, c.args, got, c.want)
			}
		})
	}
}

func TestEscapeDataString(t *testing.T) {
	// must match .NET Uri.EscapeDataString: RFC 3986 unreserved set only
	// (ALPHA / DIGIT / - _ . ~), everything else percent-encoded from UTF-8
	cases := []struct{ in, want string }{
		{"abcXYZ019", "abcXYZ019"},
		{"-_.~", "-_.~"},
		{" ", "%20"},
		{"/", "%2F"},
		{"!", "%21"},
		{"'", "%27"},
		{"(", "%28"},
		{")", "%29"},
		{"*", "%2A"},
		{"+", "%2B"},
		{"=", "%3D"},
		{":", "%3A"},
		{"ü", "%C3%BC"},    // UTF-8 multi-byte
		{"日", "%E6%97%A5"}, // 3-byte UTF-8
	}
	for _, c := range cases {
		if got := EscapeDataString(c.in); got != c.want {
			t.Errorf("EscapeDataString(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}
