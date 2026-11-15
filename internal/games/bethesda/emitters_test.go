// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package bethesda

// The MissingMasterEmitter.cs:33-116 and SaveBreakingChangeEmitter.cs:37-104
// semantics, ported: deployed-only checks, disabled-vs-absent masters,
// case-insensitive joins (the NanoSuit.esp incident), master order,
// determinism, the appear/disappear rule, and Describe's 10-name cap.

import (
	"strconv"
	"strings"
	"testing"
)

func TestDiagnoseMasters(t *testing.T) {
	facts := []PluginFact{
		{Name: "A.esp", Group: "Mod A", Deployed: true, Masters: []string{"B.esm", "C.esm"}},
		{Name: "B.esm", Group: "Mod B", Deployed: true},
		{Name: "C.esm", Group: "Mod C"}, // in the loadout but disabled
		{Name: "D.esp", Group: "Mod D", Deployed: true, Masters: []string{"Gone.esm"}},
		{Name: "Off.esp", Group: "Mod Off", Masters: []string{"AlsoGone.esm"}}, // disabled plugin
	}
	got, err := DiagnoseMasters(facts)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("diagnostics = %d (%+v), want 2: C disabled for A, Gone missing for D, and nothing for Off", len(got), got)
	}
	// Sorted by plugin name: A.esp's disabled master first, then D.esp's
	// missing one (in master order).
	if got[0].ID != diagnosticsSource+": 2" || got[0].Title != "A.esp requires C.esm which is installed in Mod C but is disabled" {
		t.Errorf("[0] = %q/%q", got[0].ID, got[0].Title)
	}
	if got[1].ID != diagnosticsSource+": 1" || got[1].Title != "D.esp requires Gone.esm which is not installed" {
		t.Errorf("[1] = %q/%q", got[1].ID, got[1].Title)
	}
	// The disabled-master body names the group that holds the disabled file
	// (template :2's Details: "mod **{MissingMasterMod}** provides this file").
	if !strings.Contains(got[0].Detail, "mod **Mod C** provides this file, but it is disabled") {
		t.Errorf("[0] detail must name the disabled group: %q", got[0].Detail)
	}
}

func TestDiagnoseMastersFoldsCase(t *testing.T) {
	// The NanoSuit.esp/Nanosuit.esp incident (MissingMasterEmitter.cs:43-45):
	// master references routinely disagree on casing with the on-disk name.
	facts := []PluginFact{
		{Name: "A.esp", Group: "Mod A", Deployed: true, Masters: []string{"Nanosuit.esp"}},
		{Name: "NANOSUIT.ESP", Group: "Mod N", Deployed: true},
	}
	got, err := DiagnoseMasters(facts)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Errorf("case-variant master must resolve: %+v", got)
	}
}

func TestDiagnoseMastersOrderAndDeterminism(t *testing.T) {
	facts := []PluginFact{
		{Name: "Y.esp", Group: "Y", Deployed: true, Masters: []string{"M2.esm", "M1.esm"}},
		{Name: "X.esp", Group: "X", Deployed: true, Masters: []string{"Gone.esm"}},
	}
	got, err := DiagnoseMasters(facts)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 {
		t.Fatalf("want one diagnostic per missing master, got %d", len(got))
	}
	if !strings.Contains(got[0].Title, "X.esp") || !strings.Contains(got[1].Title, "Y.esp") {
		t.Errorf("output must be sorted by plugin: %q, %q", got[0].Title, got[1].Title)
	}
	// Y's two masters keep their MAST order.
	if !strings.Contains(got[1].Title, "M2.esm") || !strings.Contains(got[2].Title, "M1.esm") {
		t.Errorf("master order must follow the header: %q, %q", got[1].Title, got[2].Title)
	}
	shuffled := []PluginFact{facts[1], facts[0]}
	again, err := DiagnoseMasters(shuffled)
	if err != nil {
		t.Fatal(err)
	}
	for i := range got {
		if got[i].Title != again[i].Title {
			t.Errorf("input order changed output: %q vs %q", got[i].Title, again[i].Title)
		}
	}
}

func TestDescribePluginNames(t *testing.T) {
	if got := describePluginNames(nil); got != "none" {
		t.Errorf("empty = %q, want none", got)
	}
	if got := describePluginNames([]string{"b.esp", "A.esp"}); got != "A.esp, b.esp" {
		t.Errorf("sorted = %q", got)
	}
	many := []string{"p12.esp", "p11.esp", "p1.esp", "p2.esp", "p3.esp", "p4.esp", "p5.esp", "p6.esp", "p7.esp", "p8.esp", "p9.esp", "p10.esp"}
	got := describePluginNames(many)
	if !strings.HasSuffix(got, " and 2 more") {
		t.Errorf("cap = %q, want the 10-name cap with 'and 2 more'", got)
	}
	if !strings.HasPrefix(got, "p1.esp, p10.esp, p11.esp, p12.esp, p2.esp") {
		t.Errorf("order = %q, want case-insensitive name sort", got)
	}
}

func TestDiagnoseSaveBreaking(t *testing.T) {
	// No saves: nothing (the emitter never warns without saves to break).
	if got, err := DiagnoseSaveBreaking([]string{"A.esp"}, nil, 0); err != nil || len(got) != 0 {
		t.Errorf("zero saves = %v/%v", got, err)
	}
	// Unchanged plugin set: nothing (a content change keeps positions).
	if got, err := DiagnoseSaveBreaking(nil, nil, 5); err != nil || len(got) != 0 {
		t.Errorf("no changes = %v/%v", got, err)
	}
	// The change: one diagnostic with counts and both lists.
	got, err := DiagnoseSaveBreaking([]string{"B.esp", "A.esp"}, []string{"C.esp"}, 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("want 1 diagnostic, got %d", len(got))
	}
	if got[0].ID != diagnosticsSource+": 3" {
		t.Errorf("id = %q", got[0].ID)
	}
	want := "3 existing save(s) were made with a different set of plugins (2 added, 1 removed)"
	if got[0].Title != want {
		t.Errorf("summary = %q, want %q", got[0].Title, want)
	}
	if !strings.Contains(got[0].Detail, "Added: A.esp, B.esp") || !strings.Contains(got[0].Detail, "Removed: C.esp") {
		t.Errorf("detail lists = %q", got[0].Detail)
	}
	// The >10 side collapses to "and N more" (Describe).
	facts := make([]string, 12)
	for i := range facts {
		facts[i] = "p" + string(rune('a'+i)) + ".esp"
	}
	got, err = DiagnoseSaveBreaking(facts, nil, 1)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got[0].Detail, " and 2 more") {
		t.Errorf("capped list = %q", got[0].Detail)
	}
	if !strings.Contains(got[0].Detail, "Removed: none") {
		t.Errorf("empty side must read 'none': %q", got[0].Detail)
	}
}

func TestParseBuffoutConfig(t *testing.T) {
	got := ParseBuffoutConfig("# comment\nArchiveLimit = true\nMaxStdIO = 2048 # raised\n")
	want := BuffoutState{ConfigFound: true, ArchiveLimit: true, MaxStdIO: 2048}
	if got != want {
		t.Errorf("parse = %+v, want %+v", got, want)
	}
	// Key and value fold case; an unparsable MaxStdIO counts as 0 (TryParse).
	got = ParseBuffoutConfig("archivelimit = TRUE\nmaxstdio = lots\n")
	if got != (BuffoutState{ConfigFound: true, ArchiveLimit: true, MaxStdIO: 0}) {
		t.Errorf("case/parse = %+v", got)
	}
	// The last occurrence of a key wins.
	got = ParseBuffoutConfig("MaxStdIO = 2048\nMaxStdIO = 512\n")
	if got.MaxStdIO != 512 {
		t.Errorf("last wins: %+v", got)
	}
}

func TestBuffoutStateDescribe(t *testing.T) {
	if got := (BuffoutState{}).Describe(); got != "Buffout 4 is not installed (no `Buffout4/config.toml` deployed)." {
		t.Errorf("absent = %q", got)
	}
	got := BuffoutState{ConfigFound: true, MaxStdIO: 512}.Describe()
	if got != "Buffout 4 is installed, but its config has `ArchiveLimit = false` and `MaxStdIO = 512` — both must be set as below for the limit to be safe." {
		t.Errorf("partial = %q", got)
	}
	full := BuffoutState{ConfigFound: true, ArchiveLimit: true, MaxStdIO: RequiredMaxStdIO}
	if !full.IsFullyMitigated() {
		t.Error("ArchiveLimit=true with MaxStdIO=2048 must fully mitigate")
	}
	if (BuffoutState{ConfigFound: true, ArchiveLimit: true, MaxStdIO: 2047}).IsFullyMitigated() {
		t.Error("MaxStdIO below 2048 must not mitigate")
	}
}

func TestCountArchivesOwnedByPlugins(t *testing.T) {
	stems := []string{"SomeMod", "Solo"}
	got := countArchivesOwnedByPlugins([]string{
		"SomeMod - Textures.ba2",   // prefix match
		"Solo.bsa",                 // whole-name match
		"Other - Textures.ba2",     // prefix not a plugin
		"Stray.bsa",                // no owner
		" - lead.ba2",              // separator at 0 → whole-name rule
		"SOMEMOD - normal - x.ba2", // prefix match, case-folded
	}, stems)
	if got != 3 {
		t.Errorf("count = %d, want 3", got)
	}
}

func TestDiagnoseArchives(t *testing.T) {
	stems := []string{"SomeMod"}
	archives := make([]string, 3)
	for i := range archives {
		archives[i] = "SomeMod - pack" + strconv.Itoa(i) + ".ba2"
	}
	// No declared limit (SkyrimSE): nothing.
	if got, err := DiagnoseArchives(stems, archives, 0, BuffoutState{}); err != nil || len(got) != 0 {
		t.Errorf("no limit = %v/%v", got, err)
	}
	// At or under the limit: nothing.
	if got, err := DiagnoseArchives(stems, archives, 3, BuffoutState{}); err != nil || len(got) != 0 {
		t.Errorf("at limit = %v/%v", got, err)
	}
	// Over the limit: one warning with the count, limit and mitigation text.
	got, err := DiagnoseArchives(stems, archives, 2, BuffoutState{})
	if err != nil || len(got) != 1 {
		t.Fatalf("over limit = %v/%v", got, err)
	}
	if got[0].ID != diagnosticsSource+": 4" ||
		got[0].Title != "3 archives are loaded by enabled plugins, above the engine's limit of 2" {
		t.Errorf("entry = %q/%q", got[0].ID, got[0].Title)
	}
	if !strings.Contains(got[0].Detail, "Current state: Buffout 4 is not installed") {
		t.Errorf("mitigation text = %q", got[0].Detail)
	}
	// Fully mitigated: the warning stands down.
	full := BuffoutState{ConfigFound: true, ArchiveLimit: true, MaxStdIO: RequiredMaxStdIO}
	if got, err := DiagnoseArchives(stems, archives, 2, full); err != nil || len(got) != 0 {
		t.Errorf("mitigated = %v/%v", got, err)
	}
}
