// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package bannerlord

import "testing"

func mustParse(t *testing.T, data string) *Module {
	t.Helper()
	m, err := Parse([]byte(data))
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// TestAutoSortFrameworkChain — the real constraint shape of the set on this
// machine: the frameworks before Native, the gameplay mods after it.
func TestAutoSortFrameworkChain(t *testing.T) {
	mods := []*Module{
		mustParse(t, `<Module><Id value="ArenaOverhaul"/><DependedModules>
			<DependedModule Id="Bannerlord.Harmony"/>
			<DependedModule Id="Bannerlord.MBOptionScreen"/>
			<DependedModule Id="Native"/>
			<DependedModule Id="StoryMode"/>
		</DependedModules></Module>`),
		mustParse(t, butterLibManifest),
		mustParse(t, `<Module><Id value="Native"/></Module>`),
		mustParse(t, `<Module><Id value="StoryMode"/></Module>`),
		mustParse(t, `<Module><Id value="Bannerlord.Harmony"/></Module>`),
		mustParse(t, `<Module><Id value="Bannerlord.UIExtenderEx"/>
			<DependedModules><DependedModule Id="Bannerlord.Harmony"/></DependedModules></Module>`),
		mustParse(t, `<Module><Id value="Bannerlord.MBOptionScreen"/><DependedModules>
			<DependedModule Id="Bannerlord.Harmony"/>
			<DependedModule Id="Bannerlord.ButterLib"/>
			<DependedModule Id="Bannerlord.UIExtenderEx"/>
		</DependedModules></Module>`),
	}
	order := AutoSort(mods)
	if len(order) != 7 {
		t.Fatalf("order = %v, want 7 ids", order)
	}
	pos := map[string]int{}
	for i, id := range order {
		pos[id] = i
	}
	for _, pair := range [][2]string{
		{"Bannerlord.Harmony", "Bannerlord.ButterLib"},
		{"Bannerlord.Harmony", "Bannerlord.UIExtenderEx"},
		{"Bannerlord.ButterLib", "Bannerlord.MBOptionScreen"},
		{"Bannerlord.UIExtenderEx", "Bannerlord.MBOptionScreen"},
		{"Bannerlord.MBOptionScreen", "Native"}, // ButterLib LoadAfterThis hint
		{"Native", "ArenaOverhaul"},
		{"StoryMode", "ArenaOverhaul"},
	} {
		if pos[pair[0]] >= pos[pair[1]] {
			t.Errorf("%s must load before %s: %v", pair[0], pair[1], order)
		}
	}
}

// TestAutoSortIsDeterministic — equal inputs give equal orders, with or
// without constraints between the tail modules.
func TestAutoSortIsDeterministic(t *testing.T) {
	mods := []*Module{
		mustParse(t, `<Module><Id value="Zulu"/></Module>`),
		mustParse(t, `<Module><Id value="Alpha"/></Module>`),
		mustParse(t, `<Module><Id value="Mike"/></Module>`),
	}
	first := AutoSort(mods)
	for i := 0; i < 5; i++ {
		got := AutoSort(mods)
		if len(got) != len(first) {
			t.Fatalf("order length changed: %v vs %v", got, first)
		}
		for j := range got {
			if got[j] != first[j] {
				t.Fatalf("order not stable: %v vs %v", got, first)
			}
		}
	}
	if first[0] != "Alpha" || first[1] != "Mike" || first[2] != "Zulu" {
		t.Fatalf("unconstrained order must be lexicographic: %v", first)
	}
}

// TestAutoSortDropsAbsentIds — constraints on missing modules are dropped
// (diagnostics reports them; the sort must not fail on them).
func TestAutoSortDropsAbsentIds(t *testing.T) {
	mods := []*Module{
		mustParse(t, `<Module><Id value="Mod"/><DependedModules>
			<DependedModule Id="MissingLib"/>
		</DependedModules><ModulesToLoadAfterThis>
			<Module Id="AlsoMissing"/>
		</ModulesToLoadAfterThis></Module>`),
		mustParse(t, `<Module><Id value="Base"/></Module>`),
	}
	order := AutoSort(mods)
	if len(order) != 2 || order[0] != "Base" && order[1] != "Base" {
		t.Fatalf("order = %v, want both present ids", order)
	}
}

// TestAutoSortBreaksCycles — a dependency cycle still yields every id, in a
// stable order, and breaks at the lexicographically first id of the cycle.
func TestAutoSortBreaksCycles(t *testing.T) {
	a := mustParse(t, `<Module><Id value="A"/><DependedModules><DependedModule Id="B"/></DependedModules></Module>`)
	b := mustParse(t, `<Module><Id value="B"/><DependedModules><DependedModule Id="A"/></DependedModules></Module>`)
	order := AutoSort([]*Module{a, b})
	if len(order) != 2 || order[0] != "A" || order[1] != "B" {
		t.Fatalf("cycle must break at the first id of the cycle: %v", order)
	}
	again := AutoSort([]*Module{a, b})
	if again[0] != order[0] || again[1] != order[1] {
		t.Fatalf("cycle break not stable: %v vs %v", order, again)
	}
	// An unconstrained id still lands in the order, complete and stable.
	c := mustParse(t, `<Module><Id value="C"/></Module>`)
	withC := AutoSort([]*Module{a, b, c})
	if len(withC) != 3 {
		t.Fatalf("order = %v, want 3 ids", withC)
	}
	if again := AutoSort([]*Module{a, b, c}); again[0] != withC[0] || again[1] != withC[1] || again[2] != withC[2] {
		t.Fatalf("order not stable with an extra id: %v vs %v", withC, again)
	}
}
