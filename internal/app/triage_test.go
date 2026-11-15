// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package app

import (
	"context"
	"strings"
	"testing"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/domain/library"
)

func TestTriageReportsFormatsCompilerAndDrift(t *testing.T) {
	ctx := context.Background()
	svc, _, instID := launchFixture(t)
	l, err := svc.Loadouts.Create(ctx, instID, "")
	if err != nil {
		t.Fatalf("create loadout: %v", err)
	}

	// The loadout's installed mod proves 7.14.0.1 on this box (shaped to the
	// fixture game's Data/.esp target so it installs; the EXML rides along).
	prov, err := svc.AddLibraryFile(ctx, makeModZip(t, map[string][]byte{
		"Data/Proven.esp":     []byte("esp"),
		"Data/GLOBALS/X.EXML": []byte("<!--MBINCompiler version (7.14.0.1)-->\n<Data/>"),
	}), library.AddOptions{Name: "Proven Mod"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.InstallLibraryItem(ctx, l.ID, prov.ID); err != nil {
		t.Fatalf("install proven: %v", err)
	}

	// The triaged mod: old compiler header, pre-compiled MBIN, assets, junk.
	item, err := svc.AddLibraryFile(ctx, makeModZip(t, map[string][]byte{
		"OldMod/A.EXML":     []byte("<!--MBINCompiler version (6.17.0.2)-->\n<Data/>"),
		"OldMod/scene.MBIN": []byte{0xCC, 0xCC, 0xCC, 0xCC},
		"OldMod/tex.dds":    []byte("dds bytes"),
		"OldMod/readme.txt": []byte("readme"),
	}), library.AddOptions{Name: "Old Mod"})
	if err != nil {
		t.Fatal(err)
	}

	rep, err := svc.TriageItem(ctx, l.ID, item.ID)
	if err != nil {
		t.Fatalf("triage: %v", err)
	}

	if rep.CompilerMin != "6.17.0.2" || rep.CompilerMax != "6.17.0.2" {
		t.Fatalf("compiler range = %q..%q", rep.CompilerMin, rep.CompilerMax)
	}
	if rep.ProvenMin != "7.14.0.1" || rep.ProvenMax != "7.14.0.1" {
		t.Fatalf("proven range = %q..%q", rep.ProvenMin, rep.ProvenMax)
	}
	got := map[string]FormatStat{}
	for _, f := range rep.Formats {
		got[f.Ext] = f
	}
	for _, want := range []string{".exml", ".mbin", ".dds", ".txt"} {
		st, ok := got[want]
		if !ok || st.Count != 1 {
			t.Fatalf("format %s = %+v (present %v)", want, st, ok)
		}
	}
	// Sorted by bytes desc.
	for i := 1; i < len(rep.Formats); i++ {
		if rep.Formats[i-1].Bytes < rep.Formats[i].Bytes {
			t.Fatalf("formats not sorted by bytes: %+v", rep.Formats)
		}
	}

	warn := strings.Join(rep.Warnings, "\n")
	for _, want := range []string{"pre-compiled .MBIN", "predate the 7.14.0.1 range proven working on this box"} {
		if !strings.Contains(warn, want) {
			t.Fatalf("warnings %v missing %q", rep.Warnings, want)
		}
	}
	lines := strings.Join(rep.Lines(), "\n")
	for _, want := range []string{"triage: ", "compiler headers: 6.17.0.2", "proven on this box: 7.14.0.1"} {
		if !strings.Contains(lines, want) {
			t.Fatalf("lines missing %q:\n%s", want, lines)
		}
	}
}

func TestTriageWithoutHeadersOrProvenRange(t *testing.T) {
	ctx := context.Background()
	svc, _, instID := launchFixture(t)
	l, err := svc.Loadouts.Create(ctx, instID, "")
	if err != nil {
		t.Fatalf("create loadout: %v", err)
	}
	item, err := svc.AddLibraryFile(ctx, makeModZip(t, map[string][]byte{
		"Only/scene.MBIN": []byte{0xCC},
	}), library.AddOptions{Name: "No Headers"})
	if err != nil {
		t.Fatal(err)
	}
	rep, err := svc.TriageItem(ctx, l.ID, item.ID)
	if err != nil {
		t.Fatalf("triage: %v", err)
	}
	if rep.CompilerMin != "" || rep.ProvenMin != "" {
		t.Fatalf("ranges = %q..%q / %q..%q, want empty", rep.CompilerMin, rep.CompilerMax, rep.ProvenMin, rep.ProvenMax)
	}
	lines := strings.Join(rep.Lines(), "\n")
	if !strings.Contains(lines, "compiler headers: none") {
		t.Fatalf("lines missing 'none':\n%s", lines)
	}
	if strings.Contains(lines, "proven on this box") {
		t.Fatalf("proven line with empty loadout:\n%s", lines)
	}
	if !strings.Contains(lines, "pre-compiled .MBIN") {
		t.Fatalf("missing MBIN drift warning:\n%s", lines)
	}
}

func TestParseVerOrdersDottedVersions(t *testing.T) {
	if !parseVer("6.17.0.2").less(parseVer("7.14.0.1")) {
		t.Fatal("6.17.0.2 must sort before 7.14.0.1")
	}
	if !parseVer("7.14").less(parseVer("7.14.0.1")) {
		t.Fatal("7.14 must sort before 7.14.0.1")
	}
	if parseVer("7.14.0.1").less(parseVer("7.14.0.1")) {
		t.Fatal("equal versions must not sort before each other")
	}
}
