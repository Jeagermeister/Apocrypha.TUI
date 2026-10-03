// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package rules

import (
	"testing"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/store/cas"
)

// ---------------------------------------------------------------------------
// The generator: a faithful port of SynchronizerRuleTests.AllSignatures
// (tests/Apocrypha.DataModel.Tests/SynchronizerRuleTests.cs:112-139).
//
// The C# suite does not hand-list the valid signature space — it enumerates
// it from first principles (hash triple × ignored × archived-subsets ×
// file type, DistinctBy signature bits) and snapshot-verifies the generated
// SignatureShorthand enum against it (RulesAreAsExpected :73-96). Porting
// the generator means TestTableMatchesCSharpEnumeration below proves the
// transcribed table.go equals the C# enumeration — names, bits, order —
// rather than merely asserting we copied it carefully.
// ---------------------------------------------------------------------------

// Distinct test hashes — Hash1/2/3 of the C# suite (:99-101).
const (
	hash1 = cas.Hash("hash-1")
	hash2 = cas.Hash("hash-2")
	hash3 = cas.Hash("hash-3")
)

// sigRow is one enumerated state: the built signature, its shorthand, and
// the inputs that produced it (the C# TestRows tuple, :103-110).
type sigRow struct {
	sig       Signature
	shorthand string
	disk      cas.Hash // "" = Optional.None
	prev      cas.Hash
	loadout   cas.Hash
	itemType  SourceItemType
}

// allSignatures reproduces the C# LINQ enumeration exactly — including
// iteration order (disk outermost → fileType innermost) and DistinctBy's
// keep-first-occurrence semantics, both of which fix which shorthand name
// represents each equivalence class of signatures.
func allSignatures() []sigRow {
	hashes := []cas.Hash{"", hash1, hash2, hash3}
	ignoredStates := []bool{false, true}
	archivedStates := [][]cas.Hash{
		{},
		{hash1},
		{hash2},
		{hash3},
		{hash1, hash2},
		{hash1, hash3},
		{hash2, hash3},
		{hash1, hash2, hash3},
	}
	fileTypes := []SourceItemType{SourceLoadout, SourceIntrinsic, SourceGame}

	contains := func(set []cas.Hash, h cas.Hash) bool {
		for _, s := range set {
			if s == h {
				return true
			}
		}
		return false
	}

	seen := make(map[Signature]bool)
	var out []sigRow
	for _, disk := range hashes {
		for _, prev := range hashes {
			for _, loadout := range hashes {
				for _, isIgnored := range ignoredStates {
					for _, archived := range archivedStates {
						for _, fileType := range fileTypes {
							// where (disk|prev|loadout has value) || fileType == Intrinsic (:122)
							if disk == "" && prev == "" && loadout == "" && fileType != SourceIntrinsic {
								continue
							}
							// where fileType != Intrinsic || !loadout.HasValue (:124) —
							// intrinsic files come from the game module, never the loadout
							if fileType == SourceIntrinsic && loadout != "" {
								continue
							}
							sig := BuildSignature(disk, prev, loadout,
								disk != "" && contains(archived, disk),
								prev != "" && contains(archived, prev),
								loadout != "" && contains(archived, loadout),
								isIgnored, fileType)
							if seen[sig] { // DistinctBy(o => o.sig) (:138)
								continue
							}
							seen[sig] = true
							out = append(out, sigRow{
								sig:       sig,
								shorthand: makeShorthand(sig, disk, prev, loadout),
								disk:      disk,
								prev:      prev,
								loadout:   loadout,
								itemType:  fileType,
							})
						}
					}
				}
			}
		}
	}
	return out
}

// makeShorthand is the MakeShorthand port (:141-157): uppercase = data
// exists, lowercase = absent/false; hash letters are fixed identities
// (hash1→A, hash2→B, hash3→C), NOT first-appearance.
func makeShorthand(sig Signature, disk, prev, loadout cas.Hash) string {
	code := func(h cas.Hash) string {
		switch h {
		case "":
			return "x"
		case hash1:
			return "A"
		case hash2:
			return "B"
		case hash3:
			return "C"
		}
		panic("makeShorthand: unknown test hash")
	}
	arch := func(h cas.Hash, flag Signature) string {
		if h != "" && sig.Has(flag) {
			return "X"
		}
		return "x"
	}
	ign := "i"
	if sig.Has(PathIsIgnored) {
		ign = "I"
	}
	typ := "L"
	if sig.Has(IsGameFile) {
		typ = "G"
	}
	if sig.Has(IsIntrinsicFile) {
		typ = "I"
	}
	return code(disk) + code(prev) + code(loadout) + "_" +
		arch(disk, DiskArchived) + arch(prev, PrevArchived) + arch(loadout, LoadoutArchived) + "_" +
		ign + typ
}

// ---------------------------------------------------------------------------
// The verify tests
// ---------------------------------------------------------------------------

// TestTableMatchesCSharpEnumeration is the RulesAreAsExpected port: the
// from-first-principles enumeration must reproduce table.go exactly —
// count, order, shorthand names, and signature bits. Any transcription
// error (dropped row, flipped bit, mis-parsed arm) fails here.
func TestTableMatchesCSharpEnumeration(t *testing.T) {
	generated := allSignatures()
	if len(generated) != 206 {
		t.Fatalf("enumerated %d signatures, want 206 (SignatureShorthand.cs doc: \"all 206 possible signatures\")", len(generated))
	}
	if len(actionTable) != len(generated) {
		t.Fatalf("table has %d rows, enumeration produced %d", len(actionTable), len(generated))
	}
	for i, want := range generated {
		got := actionTable[i]
		if got.shorthand != want.shorthand {
			t.Errorf("row %d: shorthand = %q, enumeration says %q (sig %#04x)", i, got.shorthand, want.shorthand, uint16(want.sig))
		}
		if got.sig != want.sig {
			t.Errorf("row %d (%s): sig = %#04x, enumeration says %#04x", i, want.shorthand, uint16(got.sig), uint16(want.sig))
		}
	}
	// the Shorthand() index agrees with the table
	for _, want := range generated {
		name, ok := Shorthand(want.sig)
		if !ok || name != want.shorthand {
			t.Errorf("Shorthand(%#04x) = %q, %v; want %q, true", uint16(want.sig), name, ok, want.shorthand)
		}
	}
}

// TestClassifyExhaustive walks the ENTIRE 12-bit signature space: every
// valid row classifies to its mapped actions, every other combination is
// rejected (the C# Debug.Assert(Enum.IsDefined) + SwitchExpressionException
// behavior — undefined must never silently become DoNothing).
func TestClassifyExhaustive(t *testing.T) {
	// every table row classifies to its own actions
	for _, row := range actionTable {
		got, ok := Classify(row.sig)
		if !ok {
			t.Fatalf("Classify(%s) = !ok, want %v", row.shorthand, row.actions)
		}
		if got != row.actions {
			t.Errorf("Classify(%s) = %v, want %v", row.shorthand, got, row.actions)
		}
		if got == 0 {
			t.Errorf("Classify(%s) = 0 — every signature must have an action (SynchronizerRuleTests.cs:25)", row.shorthand)
		}
	}

	// full-space sweep: exactly the 206 valid signatures classify
	okCount := 0
	for v := 0; v < 1<<12; v++ {
		if _, ok := Classify(Signature(v)); ok {
			okCount++
		}
	}
	if okCount != len(actionTable) {
		t.Errorf("%d of 4096 signatures classify, want exactly %d (table rows)", okCount, len(actionTable))
	}

	// named invalid combinations must be rejected
	invalid := []struct {
		name string
		sig  Signature
	}{
		{"Empty (uninitialized)", Empty},
		{"game AND intrinsic (mutually exclusive per Build)", IsGameFile | IsIntrinsicFile},
		{"DiskEqualsPrev without existence bits", DiskEqualsPrev},
		{"equality without both sides", DiskExists | DiskEqualsLoadout},
		{"archived without existing", LoadoutArchived},
		{"xxx_xxx_iL — nothing exists, non-intrinsic (generator constraint :122)", 0},
		{"undefined bit 12+ is outside the mask", 1 << 12},
	}
	for _, tc := range invalid {
		if a, ok := Classify(tc.sig); ok {
			t.Errorf("Classify(%s) = %v, true — want !ok", tc.name, a)
		}
	}
}

// TestActionSanityChecks ports SynchronizerRuleTests.ActionSanityChecks
// (:20-71) — the cross-row invariants that keep the table semantically
// sound, run over the enumerated rows (which carry the input hashes and
// item type the checks need).
func TestActionSanityChecks(t *testing.T) {
	for _, row := range allSignatures() {
		action, ok := Classify(row.sig)
		if !ok {
			t.Fatalf("row %s: unclassifiable", row.shorthand)
		}
		if action == 0 {
			t.Errorf("row %s: every signature should have a corresponding action (:25)", row.shorthand)
		}

		// the row's hash columns must agree with its signature flags (:29-31)
		if (row.disk != "") != row.sig.Has(DiskExists) {
			t.Errorf("row %s: disk hash presence must match DiskExists", row.shorthand)
		}
		if (row.prev != "") != row.sig.Has(PrevExists) {
			t.Errorf("row %s: prev hash presence must match PrevExists", row.shorthand)
		}
		if (row.loadout != "") != row.sig.Has(LoadoutExists) {
			t.Errorf("row %s: loadout hash presence must match LoadoutExists", row.shorthand)
		}

		if action.Has(ExtractToDisk) && !row.sig.Has(LoadoutArchived) {
			t.Errorf("row %s: extracting to disk requires an archived loadout file (:33-34)", row.shorthand)
		}
		if action.Has(WarnOfUnableToExtract) && row.sig.Has(LoadoutArchived) {
			t.Errorf("row %s: unable-to-extract warning contradicts archived loadout file (:36-37)", row.shorthand)
		}
		if action.Has(AdaptLoadout) && row.itemType != SourceIntrinsic {
			t.Errorf("row %s: only intrinsic files can adapt the loadout (:39-40)", row.shorthand)
		}
		if action.Has(WriteIntrinsic) && row.itemType != SourceIntrinsic {
			t.Errorf("row %s: only intrinsic files are written via WriteIntrinsic (:42-43)", row.shorthand)
		}

		if row.itemType == SourceIntrinsic {
			// intrinsic files are never extracted, backed up, or deleted (:45-50)
			for _, bad := range []Actions{ExtractToDisk, WarnOfUnableToExtract, BackupFile, DeleteFromDisk} {
				if action.Has(bad) {
					t.Errorf("row %s: intrinsic file must never carry %v (:47-50)", row.shorthand, bad)
				}
			}
			// (:52-58) — vacuous under the generator's intrinsic constraint
			// (loadout absent ⇒ PrevEqualsLoadout unset), ported for fidelity
			if row.sig.Has(PrevEqualsLoadout) && !row.sig.Has(DiskEqualsLoadout) {
				if row.sig.Has(DiskExists) {
					if !action.Has(AdaptLoadout) {
						t.Errorf("row %s: changed on-disk intrinsic must AdaptLoadout (:55)", row.shorthand)
					}
				} else if !action.Has(WriteIntrinsic) {
					t.Errorf("row %s: deleted on-disk intrinsic must WriteIntrinsic (:57)", row.shorthand)
				}
			}
		} else {
			if action.Has(DoNothing) && !row.sig.Has(DiskExists) && row.sig.Has(LoadoutExists) {
				t.Errorf("row %s: doing nothing with no disk file requires no loadout file (:62-63)", row.shorthand)
			}
			if action.Has(DoNothing) && row.sig.Has(DiskExists) {
				if !row.sig.Has(LoadoutExists) || !row.sig.Has(DiskEqualsLoadout) {
					t.Errorf("row %s: doing nothing with a disk file requires loadout == disk (:65-69)", row.shorthand)
				}
			}
		}
	}
}

// ---------------------------------------------------------------------------
// Unit + spot checks
// ---------------------------------------------------------------------------

func TestBuildSignature(t *testing.T) {
	// nothing anywhere → Empty, which is NOT classifiable
	if sig := BuildSignature("", "", "", false, false, false, false, SourceLoadout); sig != Empty {
		t.Errorf("empty build = %#04x, want 0", uint16(sig))
	}

	// all three equal → the AAA existence+equality bits, nothing else
	want := DiskExists | PrevExists | LoadoutExists | DiskEqualsPrev | PrevEqualsLoadout | DiskEqualsLoadout
	if sig := BuildSignature(hash1, hash1, hash1, false, false, false, false, SourceLoadout); sig != want {
		t.Errorf("AAA build = %#04x, want %#04x", uint16(sig), uint16(want))
	}

	// all three distinct → existence bits only
	want = DiskExists | PrevExists | LoadoutExists
	if sig := BuildSignature(hash1, hash2, hash3, false, false, false, false, SourceLoadout); sig != want {
		t.Errorf("ABC build = %#04x, want %#04x", uint16(sig), uint16(want))
	}

	// equality bits need BOTH sides present (Signature.cs:98-105)
	if sig := BuildSignature(hash1, "", hash1, false, false, false, false, SourceLoadout); sig.Has(DiskEqualsPrev) || sig.Has(PrevEqualsLoadout) {
		t.Errorf("missing prev must not produce equality bits: %#04x", uint16(sig))
	}

	// flags pass through
	sig := BuildSignature(hash1, "", "", true, false, false, true, SourceGame)
	if !sig.Has(DiskArchived) || !sig.Has(PathIsIgnored) || !sig.Has(IsGameFile) || sig.Has(IsIntrinsicFile) {
		t.Errorf("flag passthrough: %#04x", uint16(sig))
	}
	sig = BuildSignature("", "", "", false, false, false, false, SourceIntrinsic)
	if !sig.Has(IsIntrinsicFile) || sig.Has(IsGameFile) {
		t.Errorf("intrinsic build: %#04x", uint16(sig))
	}

	// SourceDeleted builds like SourceLoadout — C# Build checks only Game
	// and Intrinsic (Signature.cs:119-122)
	d := BuildSignature(hash1, "", "", false, false, false, false, SourceDeleted)
	l := BuildSignature(hash1, "", "", false, false, false, false, SourceLoadout)
	if d != l {
		t.Errorf("deleted %#04x != loadout %#04x, want identical", uint16(d), uint16(l))
	}
}

// TestScenarioSpotChecks anchors readable real-world situations to their
// table rows — the bridge between the bitmask algebra and the scenario
// catalog (task 1.4) the executor must satisfy.
func TestScenarioSpotChecks(t *testing.T) {
	cases := []struct {
		shorthand string
		want      Actions
		scenario  string
	}{
		{"AAA_xxx_iL", DoNothing, "in sync: disk == prev == loadout"},
		{"Axx_xxx_iL", BackupFile | IngestFromDisk, "external change: file appeared on disk unannounced → back up + ingest (catalog: external-changes ingest)"},
		{"AAx_xxx_iL", BackupFile | DeleteFromDisk, "mod removed from loadout: disk still matches prev → back up + delete"},
		{"xxA_xxX_iL", ExtractToDisk, "mod added to loadout, archived → extract (catalog: loadout switch A→B)"},
		{"xxA_xxx_iL", WarnOfUnableToExtract, "mod added but content not in archive store → warn"},
		{"AxA_xxx_iL", BackupFile, "game updated a file the loadout also has: disk == loadout, prev differs → just back up"},
		{"ABA_xxx_iL", BackupFile, "user edit reverted to loadout content: disk == loadout, prev stale → back up"},
		{"AxB_xxx_iL", BackupFile | IngestFromDisk, "user edit preserved: disk unique, prev == loadout → back up + ingest (catalog: user-edit preservation)"},
		{"AxB_xxX_iL", BackupFile | IngestFromDisk, "user edit wins even against archived loadout content (non-ignored path) → back up + ingest"},
		{"AxB_xxX_IL", BackupFile | DeleteFromDisk | ExtractToDisk, "IGNORED path (e.g. BSA): loadout wins over the user's disk edit → backup, delete, extract (canonical action ORDER matters)"},
		{"ABC_xxx_iL", WarnOfConflict, "three-way divergence: all hashes distinct → undecidable conflict"},
		{"xAA_xXX_iL", AddReifiedDelete, "vanilla game file removed by loadout, archived → reified delete (catalog: reset-to-vanilla, no round-trip)"},
		{"xAA_xxx_iL", WarnOfUnableToExtract, "game file deleted from loadout but not archived → cannot reify, warn"},
		{"AAx_xxx_iG", BackupFile | DeleteFromDisk, "game file deleted via loadout, on disk matching prev → back up + delete"},
		{"AAA_xxx_iG", DoNothing, "vanilla game file untouched"},
		{"Axx_xxx_iI", AdaptLoadout, "intrinsic file (plugins.txt) changed on disk → adapt loadout (catalog: external-changes)"},
		{"xxx_xxx_iI", WriteIntrinsic, "intrinsic file missing from disk → write it"},
		{"xAx_xxx_iI", WriteIntrinsic, "intrinsic file deleted from disk (prev knows it) → rewrite"},
		{"xxA_xxx_iI", 0, "impossible: intrinsic files never come from the loadout (generator constraint :124)"},
	}
	for _, tc := range cases {
		var row *ruleRow
		for i := range actionTable {
			if actionTable[i].shorthand == tc.shorthand {
				row = &actionTable[i]
				break
			}
		}
		if tc.want == 0 { // asserted-absent row
			if row != nil {
				t.Errorf("%s: row must NOT exist in the table (%s)", tc.shorthand, tc.scenario)
			}
			continue
		}
		if row == nil {
			t.Errorf("%s: row not found in table (%s)", tc.shorthand, tc.scenario)
			continue
		}
		got, ok := Classify(row.sig)
		if !ok || got != tc.want {
			t.Errorf("%s: Classify = %v, %v; want %v — %s", tc.shorthand, got, ok, tc.want, tc.scenario)
		}
	}
}

func TestStringers(t *testing.T) {
	if got := (BackupFile | DeleteFromDisk | ExtractToDisk).String(); got != "BackupFile|DeleteFromDisk|ExtractToDisk" {
		t.Errorf("Actions.String = %q (canonical order required)", got)
	}
	if got := DoNothing.String(); got != "DoNothing" {
		t.Errorf("DoNothing.String = %q", got)
	}
	if got := Actions(0).String(); got != "Actions(0)" {
		t.Errorf("zero Actions.String = %q", got)
	}
	// valid signature → shorthand; invalid → hex (table row 0 is xxx_xxx_iI)
	if got := actionTable[0].sig.String(); got != "xxx_xxx_iI" {
		t.Errorf("Signature.String = %q, want xxx_xxx_iI", got)
	}
	if got := Signature(0xffff).String(); got != "Signature(0xffff)" {
		t.Errorf("invalid Signature.String = %q", got)
	}
}

func TestHasFlagSemantics(t *testing.T) {
	s := DiskExists | LoadoutExists
	if !s.Has(DiskExists) || !s.Has(DiskExists|LoadoutExists) {
		t.Error("Has must be subset-containment (C# HasFlag semantics)")
	}
	if s.Has(DiskExists | PrevExists) {
		t.Error("Has of a superset must be false")
	}
	if s.Has(0) {
		t.Error("Has(0) is deliberately false in the Go port (C# HasFlag(0) is vacuously true)")
	}
}
