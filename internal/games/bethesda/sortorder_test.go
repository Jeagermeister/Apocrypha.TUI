// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package bethesda

// The eight sort semantics of LoadOrderSortingTests.cs:23-133, ported:
// masters block dependents, curated wins where unconstrained, the master
// constraint overrides curated preference, uncurated plugins append after
// curated ones, dependency depth stays faithful, missing masters are
// tolerated, cycles degrade (never throw), and the result is deterministic
// under input permutation (CODE_REVIEW_FIXES.md:101-110).

import "testing"

func node(name string, kind PluginKind, masters ...string) PluginNode {
	return PluginNode{Name: name, Kind: kind, Masters: masters}
}

func names(nodes []PluginNode, order []int) []string {
	out := make([]string, 0, len(order))
	for _, i := range order {
		out = append(out, nodes[i].Name)
	}
	return out
}

func eq(t *testing.T, got, want []string, label string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s = %v, want %v", label, got, want)
	}
	for i := range got {
		if got[i] != want[i] {
			t.Fatalf("%s = %v, want %v", label, got, want)
		}
	}
}

func TestSortMastersBlockDependents(t *testing.T) {
	nodes := []PluginNode{
		node("Patch.esp", PluginRegular, "Base.esm"),
		node("Base.esm", PluginMaster),
	}
	order, cycles := SortPlugins(nodes, nil)
	eq(t, names(nodes, order), []string{"Base.esm", "Patch.esp"}, "masters block")
	if len(cycles) != 0 {
		t.Errorf("cycles = %v", cycles)
	}
}

func TestSortCuratedWinsWhereUnconstrained(t *testing.T) {
	nodes := []PluginNode{
		node("A.esp", PluginRegular),
		node("B.esp", PluginRegular),
		node("C.esp", PluginRegular),
	}
	order, _ := SortPlugins(nodes, map[string]int{"c.esp": 0, "a.esp": 1, "b.esp": 2})
	eq(t, names(nodes, order), []string{"C.esp", "A.esp", "B.esp"}, "curated order")
}

func TestSortMasterConstraintOverridesCurated(t *testing.T) {
	nodes := []PluginNode{
		node("Patch.esp", PluginRegular, "Base.esm"),
		node("Base.esm", PluginMaster),
	}
	// Curated wants the dependent first — the master rule dominates.
	order, _ := SortPlugins(nodes, map[string]int{"patch.esp": 0, "base.esm": 1})
	eq(t, names(nodes, order), []string{"Base.esm", "Patch.esp"}, "constraint over curated")
}

func TestSortUncuratedAppendByClassThenName(t *testing.T) {
	nodes := []PluginNode{
		node("Zebra.esp", PluginRegular),
		node("Alpha.esp", PluginRegular),
		node("Mid.esl", PluginLight),
		node("Top.esm", PluginMaster),
		node("Curated.esp", PluginRegular),
	}
	order, _ := SortPlugins(nodes, map[string]int{"curated.esp": 0})
	eq(t, names(nodes, order),
		[]string{"Curated.esp", "Top.esm", "Mid.esl", "Alpha.esp", "Zebra.esp"},
		"uncurated append")
}

func TestSortDependencyDepthFaithful(t *testing.T) {
	nodes := []PluginNode{
		node("L3.esp", PluginRegular, "L2.esp"),
		node("L2.esp", PluginRegular, "L1.esm"),
		node("L1.esm", PluginMaster),
		node("Other.esp", PluginRegular),
	}
	// Curated prefers L3 first, but the chain forces depth order; Other is
	// uncurated and appends after the curated entries.
	order, _ := SortPlugins(nodes, map[string]int{"l3.esp": 0, "l2.esp": 1, "l1.esm": 2})
	eq(t, names(nodes, order), []string{"L1.esm", "L2.esp", "L3.esp", "Other.esp"}, "depth")
}

func TestSortMissingMasterTolerated(t *testing.T) {
	nodes := []PluginNode{
		node("Patch.esp", PluginRegular, "Absent.esm"),
		node("Solo.esp", PluginRegular),
	}
	order, cycles := SortPlugins(nodes, nil)
	if len(order) != 2 || len(cycles) != 0 {
		t.Fatalf("order = %v, cycles = %v", names(nodes, order), cycles)
	}
}

func TestSortCycleDegrades(t *testing.T) {
	nodes := []PluginNode{
		node("X.esp", PluginRegular, "Y.esp"),
		node("Y.esp", PluginRegular, "X.esp"),
		node("Free.esp", PluginRegular),
	}
	order, cycles := SortPlugins(nodes, nil)
	if len(order) != 3 {
		t.Fatalf("cycle must not drop plugins: %v", names(nodes, order))
	}
	if names(nodes, order)[0] != "Free.esp" {
		t.Errorf("unblocked plugin must lead: %v", names(nodes, order))
	}
	if len(cycles) != 2 {
		t.Errorf("cycles = %v, want both members reported", cycles)
	}
}

func TestSortDeterministicUnderPermutation(t *testing.T) {
	nodes := []PluginNode{
		node("B.esp", PluginRegular, "A.esm"),
		node("A.esm", PluginMaster),
		node("C.esp", PluginRegular),
		node("D.esl", PluginLight),
	}
	permuted := []PluginNode{nodes[2], nodes[0], nodes[3], nodes[1]}
	base, _ := SortPlugins(nodes, map[string]int{"c.esp": 5})
	baseNames := names(nodes, base)
	ord, _ := SortPlugins(permuted, map[string]int{"c.esp": 5})
	eq(t, names(permuted, ord), baseNames, "permutation must not change the order")
}

// TestApplyCuratedOrderGolden pins PluginSortOrderVarietyTests
// .CuratedOrderPersistsAndReconciles (:27-68) stage by stage: the curated
// lead block (with its arrival casing — "ALPHA.esp" persists while the
// loadout displays "Alpha.esp"), missing curated entries skipped, the
// unmentioned persisted plugin kept, newcomers appended in (class, name)
// order, and ReconcileSortOrder = ApplyCuratedOrder with curated = current.
func TestApplyCuratedOrderGolden(t *testing.T) {
	plugins := []PluginNode{
		node("Alpha.esp", PluginRegular),
		node("Bravo.esp", PluginRegular),
		node("Charlie.esm", PluginMaster),
	}
	got := ApplyCuratedOrder(nil,
		[]string{"Bravo.esp", "ALPHA.esp", "NotInstalled.esp"}, plugins)
	eq(t, got, []string{"Bravo.esp", "ALPHA.esp", "Charlie.esm"}, "curated seed")

	// Two plugins install later; reconcile (curated = current) appends them
	// in (class, name): Anna.esl (light) before Delta.esp (regular).
	plugins = append(plugins,
		node("Delta.esp", PluginRegular),
		node("Anna.esl", PluginLight))
	got = ApplyCuratedOrder(got, got, plugins)
	eq(t, got,
		[]string{"Bravo.esp", "ALPHA.esp", "Charlie.esm", "Anna.esl", "Delta.esp"},
		"reconcile appends newcomers")

	// Idempotent: re-running either pass changes nothing.
	again := ApplyCuratedOrder(got, got, plugins)
	eq(t, again, got, "reconcile must be idempotent")
}

func TestApplyCuratedOrderConverges(t *testing.T) {
	// CuratedOrderConvergenceTests:51-83 — a curated list that covers the
	// loadout converges to it whatever the perturbed current order is.
	plugins := []PluginNode{
		node("A.esp", PluginRegular),
		node("B.esm", PluginMaster),
		node("C.esl", PluginLight),
	}
	curated := []string{"C.esl", "A.esp", "B.esm"}
	for _, current := range [][]string{
		{"B.esm", "C.esl", "A.esp"},
		{"A.esp", "B.esm", "C.esl"},
		{"C.esl", "B.esm", "A.esp"},
	} {
		got := ApplyCuratedOrder(current, curated, plugins)
		eq(t, got, curated, "perturbed current must converge to the curated order")
	}
	// Duplicates fold and every plugin appears exactly once.
	got := ApplyCuratedOrder([]string{"A.esp", "A.esp"}, []string{"A.esp", "a.esp"}, plugins)
	if len(got) != 3 {
		t.Errorf("dedupe = %v, want each plugin once", got)
	}
}
