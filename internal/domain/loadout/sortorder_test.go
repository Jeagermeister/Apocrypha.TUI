// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package loadout

// The ASortOrderVariety move semantics (:88-194), pinned on the C# test
// matrix (RedModDeployToolTests.MoveItemsMethodShouldWork:147-152): relative
// order kept, insert-point shift for movers ahead of the target, clamped
// deltas, case-folded keys.

import "testing"

func names12() []string {
	out := make([]string, 12)
	for i := range out {
		out[i] = "n0" + string(rune('0'+i/10)) + string(rune('0'+i%10))
	}
	return out
}

func eqNames(t *testing.T, label string, got, want []string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s = %v, want %v", label, got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("%s = %v, want %v", label, got, want)
		}
	}
}

func TestMoveItemsMatrix(t *testing.T) {
	// The six C# InlineData vectors (source indices, target index, position)
	// over a 12-entry order, with the expected outputs computed from
	// ASortOrderVariety.cs:126-147.
	cases := []struct {
		name   string
		movers []string
		target string
		after  bool
		wantAt []string // names expected in order after the move
	}{
		{"[0] before 3", []string{"n000"}, "n003", false,
			[]string{"n001", "n002", "n000", "n003", "n004", "n005", "n006", "n007", "n008", "n009", "n010", "n011"}},
		{"[0,1,2] after 11", []string{"n000", "n001", "n002"}, "n011", true,
			[]string{"n003", "n004", "n005", "n006", "n007", "n008", "n009", "n010", "n011", "n000", "n001", "n002"}},
		{"[0,11,2] after 5", []string{"n000", "n011", "n002"}, "n005", true,
			[]string{"n001", "n003", "n004", "n005", "n000", "n002", "n011", "n006", "n007", "n008", "n009", "n010"}},
		{"[0,5,11] before 5 (target among movers)", []string{"n000", "n005", "n011"}, "n005", false,
			[]string{"n001", "n002", "n003", "n004", "n000", "n005", "n011", "n006", "n007", "n008", "n009", "n010"}},
		{"[10,11] before 0", []string{"n010", "n011"}, "n000", false,
			[]string{"n010", "n011", "n000", "n001", "n002", "n003", "n004", "n005", "n006", "n007", "n008", "n009"}},
		{"[10,11] after 0", []string{"n010", "n011"}, "n000", true,
			[]string{"n000", "n010", "n011", "n001", "n002", "n003", "n004", "n005", "n006", "n007", "n008", "n009"}},
	}
	for _, c := range cases {
		got, ok := MoveItems(names12(), c.movers, c.target, c.after)
		if !ok {
			t.Errorf("%s: move refused", c.name)
			continue
		}
		eqNames(t, c.name, got, c.wantAt)
	}
}

func TestMoveItemsEdgeRules(t *testing.T) {
	order := []string{"A.esp", "B.esp", "C.esp"}
	// A missing target aborts the whole move (:119-124).
	if got, ok := MoveItems(order, []string{"A.esp"}, "Gone.esp", true); ok || len(got) != 3 {
		t.Errorf("missing target = %v/%v", got, ok)
	}
	// Missing movers are skipped; the rest still moves (:107-111).
	got, ok := MoveItems(order, []string{"Gone.esp", "A.esp"}, "C.esp", true)
	if !ok {
		t.Fatal("partial move refused")
	}
	eqNames(t, "partial move", got, []string{"B.esp", "C.esp", "A.esp"})
	// No known mover: no move.
	if _, ok := MoveItems(order, []string{"Gone.esp"}, "A.esp", true); ok {
		t.Error("an all-missing move must be refused")
	}
	// Keys fold case (SortItemKey semantics).
	got, ok = MoveItems(order, []string{"a.esp"}, "c.ESP", true)
	if !ok {
		t.Fatal("case-folded move refused")
	}
	eqNames(t, "case fold", got, []string{"B.esp", "C.esp", "A.esp"})
}

func TestMoveItemDelta(t *testing.T) {
	order := []string{"A", "B", "C", "D"}
	got, ok := MoveItemDelta(order, "C", -1)
	if !ok {
		t.Fatal("move up refused")
	}
	eqNames(t, "up", got, []string{"A", "C", "B", "D"})
	got, ok = MoveItemDelta(order, "B", 1)
	if !ok {
		t.Fatal("move down refused")
	}
	eqNames(t, "down", got, []string{"A", "C", "B", "D"})
	// Clamped to the ends (:173-176).
	got, ok = MoveItemDelta(order, "B", -5)
	if !ok {
		t.Fatal("clamped move refused")
	}
	eqNames(t, "clamp top", got, []string{"B", "A", "C", "D"})
	got, ok = MoveItemDelta(order, "C", 5)
	if !ok {
		t.Fatal("clamped move refused")
	}
	eqNames(t, "clamp bottom", got, []string{"A", "B", "D", "C"})
	// No-ops report false.
	if _, ok := MoveItemDelta(order, "A", -1); ok {
		t.Error("already at top must report false")
	}
	if _, ok := MoveItemDelta(order, "A", 0); ok {
		t.Error("delta 0 must report false")
	}
	if _, ok := MoveItemDelta(order, "Gone", 1); ok {
		t.Error("missing item must report false")
	}
	// Keys fold case.
	got, ok = MoveItemDelta(order, "b", 1)
	if !ok {
		t.Fatal("case-folded delta refused")
	}
	eqNames(t, "case fold", got, []string{"A", "C", "B", "D"})
}
