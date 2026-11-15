// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package bethesda

// Load-order sorting (backlog 4.4) — the port of LoadOrderSorting.cs: the
// C# semantics are documented at :33-49 and the single-pop Kahn rationale at
// :92-105 (round-based emission breaks curated fidelity). The deterministic
// tie-break is the CODE_REVIEW_FIXES.md:101-110 fix: ESM/ESL/ESP class and
// master-reference rules dominate, then ordinal-ignore-case name, then input
// index — so the same set always yields byte-identical plugins.txt.
//
// Differences from the C# (4.4 decision, D47): the load class comes from the
// TES4 header flags via PluginKind (the C# used extensions only and records
// the misordering of an ESM-flagged .esp at docs/CODE_REVIEW.md:379).

import (
	"sort"
	"strings"
)

// PluginNode is one sortable plugin (the C# PluginNode(FileName, Masters)).
type PluginNode struct {
	Name    string
	Kind    PluginKind
	Masters []string // master file names, case-insensitive joins
}

// loadClass is the UESP load-order class: masters first, then light masters,
// then plugins (".esm files first, then .esl, then .esp").
func (k PluginKind) loadClass() int {
	switch k {
	case PluginMaster:
		return 0
	case PluginLight:
		return 1
	default:
		return 2
	}
}

// SortPlugins returns node indices in load order (the C# int[]-returning
// SortPlugins): masters before dependents as a hard constraint, curated
// positions preferred where unconstrained, uncurated plugins after curated
// ones by (class, name, index). Cycles never throw — the remainder is appended
// in preference order and the offending names are returned (the C# out
// cyclePlugins).
func SortPlugins(nodes []PluginNode, curated map[string]int) (order []int, cycles []string) {
	byName := map[string]int{}
	for i, n := range nodes {
		byName[strings.ToLower(n.Name)] = i
	}
	deps := make([][]int, len(nodes))
	for i, n := range nodes {
		for _, m := range n.Masters {
			if j, ok := byName[strings.ToLower(m)]; ok {
				deps[i] = append(deps[i], j)
			}
			// missing masters are ignored here — they are a diagnostic, not
			// a sort error (C# semantics :44-46)
		}
	}
	less := func(a, b int) bool {
		ca, cb := curatedOf(nodes[a], curated), curatedOf(nodes[b], curated)
		if ca != cb {
			return ca < cb
		}
		la, lb := nodes[a].Kind.loadClass(), nodes[b].Kind.loadClass()
		if la != lb {
			return la < lb
		}
		na, nb := strings.ToLower(nodes[a].Name), strings.ToLower(nodes[b].Name)
		if na != nb {
			return na < nb
		}
		return a < b // deterministic (CODE_REVIEW_FIXES:105)
	}
	order, cyc := topoSortByPriority(len(nodes), deps, less)
	for _, i := range cyc {
		cycles = append(cycles, nodes[i].Name)
	}
	return order, cycles
}

// curatedOf is the plugin's curated position, or int.MaxValue when absent
// (the C# CuratedOf comparer head).
func curatedOf(n PluginNode, curated map[string]int) int {
	if p, ok := curated[strings.ToLower(n.Name)]; ok {
		return p
	}
	return int(^uint(0) >> 1) // MaxInt
}

// topoSortByPriority is the C# TopoSortByPriority (LoadOrderSorting.cs:106-
// 159): SINGLE-POP Kahn — always emit the highest-preference unblocked node,
// never a whole round (round emission breaks curated fidelity :92-105). The
// cycle remainder is appended in preference order; nothing throws.
func topoSortByPriority(n int, deps [][]int, less func(a, b int) bool) (order, cycles []int) {
	remaining := make(map[int][]int, n)
	blocked := make([]int, n)
	for i := 0; i < n; i++ {
		seen := map[int]bool{}
		for _, d := range deps[i] {
			if d != i && !seen[d] {
				seen[d] = true
				remaining[i] = append(remaining[i], d)
			}
		}
		blocked[i] = len(remaining[i])
	}
	done := make([]bool, n)
	for len(order) < n {
		pick := -1
		for i := 0; i < n; i++ {
			if done[i] || blocked[i] > 0 {
				continue
			}
			if pick == -1 || less(i, pick) {
				pick = i
			}
		}
		if pick == -1 {
			break // everything left is cyclic
		}
		done[pick] = true
		order = append(order, pick)
		for i := 0; i < n; i++ {
			if done[i] {
				continue
			}
			for _, d := range remaining[i] {
				if d == pick {
					blocked[i]--
				}
			}
		}
	}
	rest := make([]int, 0, n-len(order))
	for i := 0; i < n; i++ {
		if !done[i] {
			rest = append(rest, i)
		}
	}
	sort.SliceStable(rest, func(x, y int) bool { return less(rest[x], rest[y]) })
	// The cycle remainder is appended in preference order (C# :148-158):
	// no plugin is ever dropped, nothing throws.
	return append(order, rest...), rest
}

// ApplyCuratedOrder ports PluginSortOrderVariety.ApplyCuratedOrder:160-233
// (and ReconcileSortOrder's append pass, which is this function with
// curated = current): curated plugins first in curated order (entries the
// loadout lacks are skipped), then persisted-but-unmentioned plugins in their
// current relative order, then the remaining loadout plugins appended in
// (class, name) order. Membership folds case; each name keeps the casing it
// arrives with — the C# persists curated strings as given
// (PluginSortOrderVarietyTests:37-47 keeps "ALPHA.esp" while the loadout
// displays "Alpha.esp"). Every loadout plugin appears exactly once.
func ApplyCuratedOrder(current, curated []string, plugins []PluginNode) []string {
	universe := map[string]PluginNode{}
	for _, p := range plugins {
		universe[strings.ToLower(p.Name)] = p
	}
	placed := map[string]bool{}
	out := make([]string, 0, len(plugins))

	// Tier 1 — the curated lead block (:195-200).
	for _, name := range curated {
		key := strings.ToLower(name)
		if _, ok := universe[key]; !ok || placed[key] {
			continue // missing from the loadout, or a duplicate
		}
		placed[key] = true
		out = append(out, name)
	}
	// Tier 2 — persisted but unmentioned, current relative order (:204-208).
	for _, name := range current {
		key := strings.ToLower(name)
		if _, ok := universe[key]; !ok || placed[key] {
			continue
		}
		placed[key] = true
		out = append(out, name)
	}
	// Tier 3 — newcomers appended in (class, name) order (:211-218).
	var rest []PluginNode
	for key, p := range universe {
		if !placed[key] {
			rest = append(rest, p)
		}
	}
	sort.Slice(rest, func(i, j int) bool {
		if ci, cj := rest[i].Kind.loadClass(), rest[j].Kind.loadClass(); ci != cj {
			return ci < cj
		}
		return pluginLess(rest[i], rest[j])
	})
	for _, p := range rest {
		out = append(out, p.Name)
	}
	return out
}
