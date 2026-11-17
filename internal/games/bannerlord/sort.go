// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package bannerlord

import (
	"sort"
	"strings"
)

// LaunchArgs renders a load order as the game's module pin arguments (spec:
// BannerlordRunGameTool.cs:76-89): /singleplayer plus the
// _MODULES_*id*…*_MODULES_ selector. No modules means no arguments.
func LaunchArgs(ids []string) []string {
	if len(ids) == 0 {
		return nil
	}
	return []string{"/singleplayer", "_MODULES_*" + strings.Join(ids, "*") + "*_MODULES_"}
}

// AutoSort returns a deterministic load order for the installed modules.
// It ports the constraint shape of the BUTR SortHelper.AutoSort call in
// BannerlordRunGameTool.cs:76-89 over the base modules plus the mods.
//
// Rules: every DependsOn id loads before its dependent; a LoadBeforeThis
// hint loads the named id before the module and LoadHint Order
// OrderLoadAfterThis does the reverse; LoadAfter entries load the named ids
// after the module. Constraints on absent ids are dropped. A dependency
// cycle breaks at the lexicographically first id left, so the result is
// always complete and stable.
func AutoSort(mods []*Module) []string {
	byID := map[string]*Module{}
	var ids []string
	for _, m := range mods {
		if m == nil {
			continue
		}
		if _, seen := byID[m.ID]; seen {
			continue // first manifest with an id wins
		}
		byID[m.ID] = m
		ids = append(ids, m.ID)
	}
	sort.Strings(ids)

	// before[second] holds the ids that must load before second.
	before := map[string]map[string]bool{}
	addEdge := func(first, second string) {
		if first == second || byID[first] == nil || byID[second] == nil {
			return
		}
		if before[second] == nil {
			before[second] = map[string]bool{}
		}
		before[second][first] = true
	}
	for _, m := range byID {
		for _, r := range m.DependsOn {
			addEdge(r.ID, m.ID)
		}
		for _, h := range m.LoadHints {
			switch h.Order {
			case OrderLoadBeforeThis:
				addEdge(h.ID, m.ID)
			case OrderLoadAfterThis:
				addEdge(m.ID, h.ID)
			}
		}
		for _, id := range m.LoadAfter {
			addEdge(m.ID, id)
		}
	}

	done := map[string]bool{}
	out := make([]string, 0, len(ids))
	for len(out) < len(ids) {
		pick := ""
		for _, id := range ids {
			if done[id] {
				continue
			}
			ready := true
			for first := range before[id] {
				if !done[first] {
					ready = false
					break
				}
			}
			if ready {
				pick = id
				break
			}
		}
		if pick == "" {
			// A cycle: break it at the first id left, for a stable result.
			for _, id := range ids {
				if !done[id] {
					pick = id
					break
				}
			}
		}
		done[pick] = true
		out = append(out, pick)
	}
	return out
}
