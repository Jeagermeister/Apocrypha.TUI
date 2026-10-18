// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package theme

import (
	"os"
	"strings"
)

// ColorProfile is the terminal color capability the theme should emit.
// TrueColor is the default for direct construction/tests; the application asks
// DetectColorProfile so real terminals get a safe downgrade.
type ColorProfile int

const (
	ColorTrueColor ColorProfile = iota
	ColorANSI256
	ColorANSI16
	ColorNone
)

// String is the profile's config/status name.
func (p ColorProfile) String() string {
	switch p {
	case ColorANSI256:
		return "ansi256"
	case ColorANSI16:
		return "ansi16"
	case ColorNone:
		return "none"
	default:
		return "truecolor"
	}
}

// ParseColorProfile matches a profile by loose name.
func ParseColorProfile(s string) (ColorProfile, bool) {
	switch normalize(s) {
	case "truecolor", "24bit", "24", "rgb":
		return ColorTrueColor, true
	case "ansi256", "256", "256color":
		return ColorANSI256, true
	case "ansi16", "16", "16color", "basic":
		return ColorANSI16, true
	case "none", "nocolor", "off", "mono":
		return ColorNone, true
	}
	return ColorTrueColor, false
}

// DetectColorProfile inspects the standard color environment. APOCRYPHA_COLOR
// is an explicit override (useful for tests and broken terminals); NO_COLOR
// wins over automatic detection; otherwise COLORTERM/TERM select truecolor,
// 256-color, or basic color.
func DetectColorProfile() ColorProfile {
	if os.Getenv("NO_COLOR") != "" {
		return ColorNone
	}
	if v := os.Getenv("APOCRYPHA_COLOR"); v != "" {
		if p, ok := ParseColorProfile(v); ok {
			return p
		}
	}
	ct := strings.ToLower(os.Getenv("COLORTERM"))
	if strings.Contains(ct, "truecolor") || strings.Contains(ct, "24bit") || strings.Contains(ct, "24-bit") {
		return ColorTrueColor
	}
	term := strings.ToLower(os.Getenv("TERM"))
	switch {
	case term == "" || term == "dumb":
		return ColorNone
	case strings.Contains(term, "256color"):
		return ColorANSI256
	case strings.Contains(term, "color"), strings.Contains(term, "xterm"),
		strings.Contains(term, "screen"), strings.Contains(term, "tmux"):
		return ColorANSI16
	default:
		return ColorTrueColor
	}
}
