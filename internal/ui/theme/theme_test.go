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

func TestColorProfileParsing(t *testing.T) {
	for in, want := range map[string]ColorProfile{
		"truecolor": ColorTrueColor, "24bit": ColorTrueColor,
		"ansi256": ColorANSI256, "256": ColorANSI256,
		"ansi16": ColorANSI16, "basic": ColorANSI16,
		"none": ColorNone, "no-color": ColorNone,
	} {
		if got, ok := ParseColorProfile(in); !ok || got != want {
			t.Errorf("ParseColorProfile(%q) = %v,%v want %v", in, got, ok, want)
		}
	}
	if _, ok := ParseColorProfile("sparkles"); ok {
		t.Error("unknown color profile accepted")
	}
}

func TestDetectColorProfile(t *testing.T) {
	clear := func() {
		t.Setenv("NO_COLOR", "")
		t.Setenv("APOCRYPHA_COLOR", "")
		t.Setenv("COLORTERM", "")
		t.Setenv("TERM", "")
	}
	cases := []struct {
		name string
		set  func()
		want ColorProfile
	}{
		{"no color", func() { t.Setenv("NO_COLOR", "1") }, ColorNone},
		{"no color wins", func() { t.Setenv("NO_COLOR", "1"); t.Setenv("APOCRYPHA_COLOR", "truecolor") }, ColorNone},
		{"override", func() { t.Setenv("APOCRYPHA_COLOR", "256") }, ColorANSI256},
		{"truecolor", func() { t.Setenv("COLORTERM", "truecolor"); t.Setenv("TERM", "xterm-256color") }, ColorTrueColor},
		{"256", func() { t.Setenv("TERM", "xterm-256color") }, ColorANSI256},
		{"dumb", func() { t.Setenv("TERM", "dumb") }, ColorNone},
		{"basic", func() { t.Setenv("TERM", "xterm") }, ColorANSI16},
	}
	for _, c := range cases {
		clear()
		c.set()
		if got := DetectColorProfile(); got != c.want {
			t.Errorf("%s = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestColorProfilePaint(t *testing.T) {
	th256 := NewLookProfile(ModConsole, Standard, BorderHeavy, ShapeB, ColorANSI256)
	if got := th256.Paint("ab", 2, 0); !strings.HasPrefix(got, "\x1b[48;5;") {
		t.Fatalf("ansi256 paint prefix = %q", got)
	}
	th16 := NewLookProfile(ModConsole, Standard, BorderHeavy, ShapeB, ColorANSI16)
	if got := th16.Paint("ab", 2, 0); !strings.HasPrefix(got, "\x1b[4") && !strings.HasPrefix(got, "\x1b[10") {
		t.Fatalf("ansi16 paint prefix = %q", got)
	}
	thNone := NewLookProfile(ModConsole, Standard, BorderHeavy, ShapeB, ColorNone)
	if got := thNone.Paint("ab", 2, 0); got != "ab" {
		t.Fatalf("none paint changed frame: %q", got)
	}
}

func TestNoColorFallback(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	th := NewLook(ModConsole, Standard, BorderHeavy, ShapeB)
	if got := th.Paint("hello", 5, 0); got != "hello" {
		t.Fatalf("NO_COLOR paint changed the frame: %q", got)
	}
	heading := th.HeadingText("managed games")
	if strings.Contains(heading, "\x1b[38") || strings.Contains(heading, "\x1b[48") {
		t.Fatalf("NO_COLOR heading still has color: %q", heading)
	}
	panel := th.PanelBox("Panel", []string{"row"}, 24)
	if strings.Contains(panel, "\x1b[38") || strings.Contains(panel, "\x1b[48") {
		t.Fatalf("NO_COLOR panel still has color: %q", panel)
	}
	if !strings.Contains(ansi.Strip(panel), "╔") || !strings.Contains(ansi.Strip(panel), "PANEL") {
		t.Fatalf("NO_COLOR panel lost its border/title:\n%s", ansi.Strip(panel))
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

func TestParseLookTokens(t *testing.T) {
	for in, want := range map[string]PaletteID{
		"mod console": ModConsole, "Mod-Console": ModConsole, "MOD CONSOLE": ModConsole,
	} {
		if got, ok := ParsePalette(in); !ok || got != want {
			t.Errorf("ParsePalette(%q) = %v,%v want %v", in, got, ok, want)
		}
	}
	for in, want := range map[string]BorderStyle{
		"rounded": BorderRounded, "round": BorderRounded,
		"heavy": BorderHeavy, "double": BorderHeavy,
		"ascii": BorderASCII, "none": BorderNone,
	} {
		if got, ok := ParseBorderStyle(in); !ok || got != want {
			t.Errorf("ParseBorderStyle(%q) = %v,%v want %v", in, got, ok, want)
		}
	}
	for in, want := range map[string]LayoutShape{
		"A": ShapeA, "control room": ShapeA, "b": ShapeB, "mod-console": ShapeB,
		"C": ShapeC, "editorial": ShapeC,
	} {
		if got, ok := ParseLayoutShape(in); !ok || got != want {
			t.Errorf("ParseLayoutShape(%q) = %v,%v want %v", in, got, ok, want)
		}
	}
	if _, ok := ParseBorderStyle("sparkles"); ok {
		t.Error("unknown border style accepted")
	}
	if _, ok := ParseLayoutShape("D"); ok {
		t.Error("unknown layout shape accepted")
	}
}

func TestModConsoleLook(t *testing.T) {
	th := NewLook(ModConsole, Standard, BorderHeavy, ShapeB)
	if th.Palette != ModConsole || th.BorderStyle != BorderHeavy || th.Shape != ShapeB {
		t.Fatalf("look = %v/%v/%v", th.Palette, th.BorderStyle, th.Shape)
	}
	if !th.Palette.FullBleed() {
		t.Fatal("mod console must be full-bleed")
	}
	for name, c := range map[string]interface{}{
		"canvas": th.Canvas, "panel": th.Panel, "raised": th.PanelRaised,
		"heading": th.Heading, "border": th.Border, "focus": th.BorderFocus,
		"selected bg": th.SelectedBg, "selected fg": th.SelectedFg,
	} {
		if c == nil {
			t.Errorf("%s token is nil", name)
		}
	}
	if got := ansi.Strip(th.HeadingText("managed games")); got != "MANAGED GAMES" {
		t.Errorf("heading = %q, want CAPS", got)
	}
	if got := ansi.Strip(th.LabelText("Version")); got != "VERSION" {
		t.Errorf("label = %q, want CAPS", got)
	}
	if got := ansi.Strip(th.BodyText("Better Rewards")); got != "Better Rewards" {
		t.Errorf("body casing changed: %q", got)
	}
	if got := ansi.Strip(th.HintText("enter open · esc back")); got != "enter open · esc back" {
		t.Errorf("hint casing changed: %q", got)
	}
}

// TestEveryPaletteBuilds — all bundled themes must resolve complete token sets
// with every border language. This is the multi-theme guard: adding a palette
// or a border variant cannot silently leave a role unset.
func TestEveryPaletteBuilds(t *testing.T) {
	for _, p := range Palettes() {
		if got, ok := ParsePalette(p.String()); !ok || got != p {
			t.Fatalf("palette round trip %v -> %v,%v", p, got, ok)
		}
		for _, bs := range BorderStyles() {
			th := NewLook(p, Standard, bs, ShapeB)
			if th.Palette != p || th.BorderStyle != bs {
				t.Fatalf("%v/%v resolved %v/%v", p, bs, th.Palette, th.BorderStyle)
			}
			for name, c := range map[string]interface{}{
				"accent": th.Accent, "ok": th.OK, "warn": th.Warn, "err": th.Err,
				"heading": th.Heading, "border": th.Border,
			} {
				if c == nil {
					t.Fatalf("%v: %s token is nil", p, name)
				}
			}
			if th.HeadingStyle.GetForeground() == nil || th.BodyStyle.GetForeground() == nil {
				t.Fatalf("%v/%v: type styles missing foreground", p, bs)
			}
			if !p.FullBleed() {
				continue
			}
			if th.SelectedStyle.GetBackground() == nil {
				t.Fatalf("%v: full palette has no selection background", p)
			}
			if bs != BorderNone && th.PanelStyle.GetBorderStyle().Top == "" {
				t.Fatalf("%v/%v: panel border missing", p, bs)
			}
		}
	}
}

func TestWithLookPreservesOtherAxes(t *testing.T) {
	base := NewLook(ModConsole, Heavy, BorderASCII, ShapeC)
	alt := base.WithPalette(Dracula)
	if alt.Palette != Dracula || alt.Density != Heavy || alt.BorderStyle != BorderASCII || alt.Shape != ShapeC {
		t.Fatalf("WithPalette changed another axis: %+v", alt)
	}
	if got := alt.WithDensity(Compact); got.Palette != Dracula || got.Density != Compact || got.Shape != ShapeC {
		t.Fatalf("WithDensity changed another axis: %+v", got)
	}
	if got := alt.WithBorderStyle(BorderRounded); got.BorderStyle != BorderRounded || got.Palette != Dracula {
		t.Fatalf("WithBorderStyle changed another axis: %+v", got)
	}
	if got := alt.WithShape(ShapeA); got.Shape != ShapeA || got.Density != Heavy {
		t.Fatalf("WithShape changed another axis: %+v", got)
	}
	if got := alt.WithLook(TokyoNight, Compact, BorderHeavy, ShapeB); got.Palette != TokyoNight ||
		got.Density != Compact || got.BorderStyle != BorderHeavy || got.Shape != ShapeB {
		t.Fatalf("WithLook = %+v", got)
	}
	if got := PalettesByName(); len(got) != len(Palettes()) || got[1] != "mod console" {
		t.Fatalf("PalettesByName = %v", got)
	}
}

func TestPanelBoxBorderLanguages(t *testing.T) {
	for _, bs := range BorderStyles() {
		th := NewLook(ModConsole, Standard, bs, ShapeB)
		out := th.PanelBox("Panel", []string{"first", "second"}, 32)
		lines := strings.Split(out, "\n")
		wantRows := 4
		if bs == BorderNone {
			wantRows = 2
		}
		if len(lines) != wantRows {
			t.Fatalf("%v: rows = %d, want %d", bs, len(lines), wantRows)
		}
		for i, l := range lines {
			if got := lipgloss.Width(ansi.Strip(l)); got != 32 {
				t.Fatalf("%v: row %d width = %d, want 32: %q", bs, i, got, ansi.Strip(l))
			}
		}
		plain := ansi.Strip(out)
		switch bs {
		case BorderHeavy:
			if !strings.Contains(plain, "╔") || !strings.Contains(plain, "PANEL") {
				t.Errorf("heavy panel missing double border/title:\n%s", plain)
			}
		case BorderRounded:
			if !strings.Contains(plain, "╭") {
				t.Errorf("rounded panel missing rounded corner:\n%s", plain)
			}
		case BorderASCII:
			if !strings.Contains(plain, "+") {
				t.Errorf("ascii panel missing corner:\n%s", plain)
			}
		}
	}
}

func TestPanelBoxClipsLongLines(t *testing.T) {
	th := New(ModConsole, Standard)
	out := th.PanelBox("", []string{strings.Repeat("x", 200)}, 24)
	for i, l := range strings.Split(out, "\n") {
		if got := lipgloss.Width(ansi.Strip(l)); got != 24 {
			t.Fatalf("row %d width = %d, want 24", i, got)
		}
	}
}

func TestPanelBoxNarrowFallback(t *testing.T) {
	th := New(ModConsole, Standard)
	out := th.PanelBox("title", []string{"abcdef"}, 4)
	for i, l := range strings.Split(out, "\n") {
		if got := lipgloss.Width(ansi.Strip(l)); got != 4 {
			t.Fatalf("narrow row %d width = %d, want 4", i, got)
		}
	}
}

func TestRuleLineUsesBorderLanguage(t *testing.T) {
	if got := ansi.Strip(NewLook(ModConsole, Standard, BorderHeavy, ShapeB).RuleLine(5)); got != "═════" {
		t.Errorf("heavy rule = %q", got)
	}
	if got := ansi.Strip(NewLook(ModConsole, Standard, BorderASCII, ShapeB).RuleLine(5)); got != "-----" {
		t.Errorf("ascii rule = %q", got)
	}
}
