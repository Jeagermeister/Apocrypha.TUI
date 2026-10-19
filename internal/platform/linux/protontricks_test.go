// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package linux

import (
	"errors"
	"testing"
)

func TestFindProtontricks(t *testing.T) {
	native := func(name string) (string, error) {
		if name == "protontricks" {
			return "/usr/bin/protontricks", nil
		}
		return "", errors.New("missing")
	}
	if pt, ok := findProtontricks(native, nil); !ok || pt.Flatpak || pt.Path != "/usr/bin/protontricks" {
		t.Fatalf("native = %+v/%v", pt, ok)
	}

	// No native binary, Flatpak installed → flatpak launcher.
	flatpakOnly := func(name string) (string, error) {
		if name == "flatpak" {
			return "/usr/bin/flatpak", nil
		}
		return "", errors.New("missing")
	}
	run := func(name string, args ...string) error {
		if name == "/usr/bin/flatpak" && len(args) == 2 && args[0] == "info" && args[1] == FlatpakProtontricksID {
			return nil
		}
		return errors.New("unexpected")
	}
	if pt, ok := findProtontricks(flatpakOnly, run); !ok || !pt.Flatpak || pt.Path != "/usr/bin/flatpak" {
		t.Fatalf("flatpak = %+v/%v", pt, ok)
	}

	// Flatpak exists but not the protontricks app.
	runMissing := func(string, ...string) error { return errors.New("not installed") }
	if _, ok := findProtontricks(flatpakOnly, runMissing); ok {
		t.Fatal("protoctricks reported without the app installed")
	}

	absent := func(string) (string, error) { return "", errors.New("missing") }
	if _, ok := findProtontricks(absent, nil); ok {
		t.Fatal("protontricks reported on a clean system")
	}
}
