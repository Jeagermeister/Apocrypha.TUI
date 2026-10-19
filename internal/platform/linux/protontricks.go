// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package linux

import (
	"os/exec"
)

// FlatpakProtontricksID is the Flathub app id for protontricks.
const FlatpakProtontricksID = "com.github.Matoking.protontricks"

// Protontricks describes a detected protontricks installation.
type Protontricks struct {
	// Path is the native binary or the flatpak launcher.
	Path string
	// Flatpak is true when only the Flatpak build is available.
	Flatpak bool
}

// FindProtontricks detects a native protontricks first, then the Flatpak
// build. It is a diagnostics/support probe: the app does not need protontricks
// today because the only Proton mutation (the BepInEx winhttp override) is a
// direct, backed-up user.reg patch.
func FindProtontricks() (Protontricks, bool) {
	return findProtontricks(exec.LookPath, func(name string, args ...string) error {
		return exec.Command(name, args...).Run()
	})
}

// findProtontricks is the pure seam (lookPath/run injected for tests).
func findProtontricks(lookPath func(string) (string, error), run func(string, ...string) error) (Protontricks, bool) {
	if p, err := lookPath("protontricks"); err == nil && p != "" {
		return Protontricks{Path: p}, true
	}
	if p, err := lookPath("flatpak"); err == nil && p != "" {
		if err := run(p, "info", FlatpakProtontricksID); err == nil {
			return Protontricks{Path: p, Flatpak: true}, true
		}
	}
	return Protontricks{}, false
}
