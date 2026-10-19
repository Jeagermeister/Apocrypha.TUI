// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package linux

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// WinhttpOverride is the Wine DLL override BepInEx's winhttp proxy needs.
const WinhttpOverride = "native,builtin"

// EnsureWinhttpOverride adds `"winhttp"="native,builtin"` to a Proton prefix's
// user.reg. It backs the original up once and writes atomically (temp+rename).
// The game must not be running while this runs.
func EnsureWinhttpOverride(prefix string) (changed bool, err error) {
	if prefix == "" {
		return false, fmt.Errorf("linux: empty Proton prefix")
	}
	path := filepath.Join(prefix, "user.reg")
	data, err := os.ReadFile(path)
	if err != nil {
		return false, fmt.Errorf("linux: read Wine user.reg: %w", err)
	}
	updated, changed := setDllOverride(string(data), "winhttp", WinhttpOverride)
	if !changed {
		return false, nil
	}

	backup := path + ".apocrypha.bak"
	if _, statErr := os.Stat(backup); os.IsNotExist(statErr) {
		if err := os.WriteFile(backup, data, 0o644); err != nil {
			return false, fmt.Errorf("linux: back up Wine user.reg: %w", err)
		}
	}

	tmp, err := os.CreateTemp(prefix, "user.reg.apocrypha.*")
	if err != nil {
		return false, fmt.Errorf("linux: create user.reg temp: %w", err)
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	if _, err := tmp.WriteString(updated); err != nil {
		_ = tmp.Close()
		return false, fmt.Errorf("linux: write user.reg temp: %w", err)
	}
	if err := tmp.Chmod(0o644); err != nil {
		_ = tmp.Close()
		return false, fmt.Errorf("linux: chmod user.reg temp: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return false, fmt.Errorf("linux: close user.reg temp: %w", err)
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return false, fmt.Errorf("linux: replace Wine user.reg: %w", err)
	}
	return true, nil
}

// HasWinhttpOverride reports whether a Proton prefix already carries the
// BepInEx DLL override. Diagnostics use it to flag a prefix that needs the
// automatic pre-launch patch.
func HasWinhttpOverride(prefix string) (bool, error) {
	if prefix == "" {
		return false, fmt.Errorf("linux: empty Proton prefix")
	}
	path := filepath.Join(prefix, "user.reg")
	data, err := os.ReadFile(path)
	if err != nil {
		return false, fmt.Errorf("linux: read Wine user.reg: %w", err)
	}
	_, changed := setDllOverride(string(data), "winhttp", WinhttpOverride)
	return !changed, nil
}

// setDllOverride performs the pure text transform. It preserves the existing
// section/order and only inserts/replaces the one value.
func setDllOverride(content, dll, value string) (string, bool) {
	lines := strings.SplitAfter(content, "\n")
	section := -1
	for i, line := range lines {
		if strings.HasPrefix(strings.TrimSpace(line), "[Software\\\\Wine\\\\DllOverrides]") {
			section = i
			break
		}
	}
	newLine := fmt.Sprintf("%q=%q\n", dll, value)

	if section < 0 {
		if content != "" && !strings.HasSuffix(content, "\n") {
			content += "\n"
		}
		return content + "\n[Software\\\\Wine\\\\DllOverrides]\n" + newLine, true
	}

	end := len(lines)
	for i := section + 1; i < len(lines); i++ {
		if strings.HasPrefix(strings.TrimSpace(lines[i]), "[") {
			end = i
			break
		}
	}
	for i := section + 1; i < end; i++ {
		trim := strings.TrimSpace(lines[i])
		if strings.HasPrefix(strings.ToLower(trim), `"winhttp"=`) {
			if strings.TrimSpace(lines[i]) == strings.TrimSpace(newLine) {
				return content, false
			}
			lines[i] = newLine
			return strings.Join(lines, ""), true
		}
	}
	// Insert after the section header (and its #time line when present).
	at := section + 1
	if at < end && strings.HasPrefix(strings.TrimSpace(lines[at]), "#time=") {
		at++
	}
	lines = append(lines[:at], append([]string{newLine}, lines[at:]...)...)
	return strings.Join(lines, ""), true
}
