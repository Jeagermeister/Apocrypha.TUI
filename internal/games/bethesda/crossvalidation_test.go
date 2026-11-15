// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package bethesda

// The executable form of docs/tes4-mutagen-cross-validation.md (backlog 4.4).
// The C# has no first-party TES4 parser — it consumes Mutagen — so this port
// cross-validates against the Mutagen parse table the C# tests checked in.
// The vector is the C#'s own test mod; the expected values come from
// LibraryArchiveInstallerTests.CanReadPluginData_name=NAME_modId=Honeystrand
// Grove is an Actual Grove.verified.md (5 masters in order, all Master).
//
// Run (after the download described in the doc):
//
//	APOCRYPHA_PLUGIN_CROSSVALIDATE=/path/to/Honeystrand*.esp \
//	  go test ./internal/games/bethesda -run TestLiveMutagenCrossValidation -v

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// honeystrandMasters is the checked-in Mutagen golden (order matters).
var honeystrandMasters = []string{
	"Skyrim.esm",
	"Update.esm",
	"Dawnguard.esm",
	"HearthFires.esm",
	"Dragonborn.esm",
}

func TestLiveMutagenCrossValidation(t *testing.T) {
	path := os.Getenv("APOCRYPHA_PLUGIN_CROSSVALIDATE")
	if path == "" {
		t.Skip("set APOCRYPHA_PLUGIN_CROSSVALIDATE to the extracted Honeystrand Grove plugin to run the cross-validation")
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("open plugin: %v", err)
	}
	defer func() { _ = f.Close() }()

	hdr, err := ParsePluginHeader(filepath.Base(path), f)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	t.Logf("parsed: kind=%v version=%.2f records=%d next=%#x author=%q masters=%d",
		hdr.Kind, hdr.Version, hdr.NumRecords, hdr.NextObjectID, hdr.Author, len(hdr.Masters))

	if hdr.Kind != PluginRegular {
		t.Errorf("kind = %v, want Regular (the golden's ModType)", hdr.Kind)
	}
	if len(hdr.Masters) != len(honeystrandMasters) {
		t.Fatalf("masters = %d, want %d (the Mutagen golden)", len(hdr.Masters), len(honeystrandMasters))
	}
	for i, want := range honeystrandMasters {
		got := hdr.Masters[i].Name
		if !strings.EqualFold(got, want) {
			t.Errorf("master[%d] = %q, want %q (golden order is exact)", i, got, want)
		}
		// The golden's Master column: each master's ModType from its name.
		if k := Classify(got, 0); k != PluginMaster {
			t.Errorf("master[%d] %q classifies as %v, want Master", i, got, k)
		}
	}
}
