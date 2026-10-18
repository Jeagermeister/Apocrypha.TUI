// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package shell

// PadFrame pads/clips lines to exactly height rows, each ≤ width cells — the
// D-UI-4 frame contract. Screens use it to render their bodies.
func PadFrame(lines []string, width, height int) string { return padFrame(lines, width, height) }

// Clip truncates s to at most width display cells, ANSI-aware.
func Clip(s string, width int) string { return clip(s, width) }
