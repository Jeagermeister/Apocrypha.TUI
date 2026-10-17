// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package theme

import (
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestParseLoose(t *testing.T) {
	for in, want := range map[string]PaletteID{
		"dracula": Dracula, "Tokyo Night": TokyoNight, "tokyo-night": TokyoNight,
		"MONOKAI": Monokai, "light": Light, "dark": Dark,
	} {
		if got, ok := ParsePalette(in); !ok || got != want {
			t.Errorf("ParsePalette(%q) = %v,%v want %v", in, got, ok, want)
		}
	}
	if _, ok := ParsePalette("solarized"); ok {
		t.Error("unknown palette accepted")
	}
	for in, want := range map[string]Density{"compact": Compact, "Standard": Standard, "HEAVY": Heavy} {
		if got, ok := ParseDensity(in); !ok || got != want {
			t.Errorf("ParseDensity(%q) = %v,%v want %v", in, got, ok, want)
		}
	}
}

func TestPaintFullBleed(t *testing.T) {
	th := New(Dracula, Standard)
	if !th.Palette.FullBleed() {
		t.Fatal("dracula should be full-bleed")
	}
	// two rows; row 0 is the status row → alternate background
	painted := th.Paint("ab\x1b[mcd\nef", 6, 0)
	lines := strings.Split(painted, "\n")
	if len(lines) != 2 {
		t.Fatalf("rows = %d, want 2", len(lines))
	}
	if !strings.HasPrefix(lines[0], th.statusSeq+th.fgSeq) {
		t.Fatalf("status row missing the alt-bg prefix: %q", lines[0])
	}
	if !strings.HasPrefix(lines[1], th.bgSeq+th.fgSeq) {
		t.Fatalf("body row missing the bg prefix: %q", lines[1])
	}
	// padding: each painted row is exactly the frame width when stripped
	for i, l := range lines {
		if got := lipgloss.Width(ansi.Strip(l)); got != 6 {
			t.Fatalf("row %d width = %d, want 6", i, got)
		}
	}
	// re-apply after a child-span reset
	if !strings.Contains(lines[0], "\x1b[m"+th.statusSeq) {
		t.Fatal("paint did not re-apply the background after an SGR reset")
	}
}

func TestPaintNoOpForTerminalPalette(t *testing.T) {
	th := New(Dark, Standard)
	frame := "hello"
	if got := th.Paint(frame, 10, 0); got != frame {
		t.Fatalf("dark palette should not paint: %q", got)
	}
}

func TestDensityGeometry(t *testing.T) {
	if c := New(Dark, Compact); c.RuleLines != 0 || c.PadX != 1 {
		t.Fatalf("compact geometry = rule %d pad %d, want 0/1", c.RuleLines, c.PadX)
	}
	for _, d := range []Density{Standard, Heavy} {
		th := New(Dark, d)
		if th.RuleLines != 1 {
			t.Fatalf("%s RuleLines = %d, want 1", d, th.RuleLines)
		}
	}
}

func TestLookLabel(t *testing.T) {
	if got := New(TokyoNight, Heavy).LookLabel(); got != "heavy · tokyo night" {
		t.Fatalf("look label = %q", got)
	}
}
