// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package bannerlord

import (
	"strings"
	"testing"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/diagnosis"
)

func cand(t *testing.T, origin, manifest string) Candidate {
	t.Helper()
	return Candidate{Module: mustParse(t, manifest), Origin: origin}
}

func titles(ds []diagnosis.Diagnostic) []string {
	out := make([]string, 0, len(ds))
	for _, d := range ds {
		out = append(out, d.Title)
	}
	return out
}

// TestDiagnoseMissingDependency — a hard requirement that no origin
// provides is an error; an optional one is not.
func TestDiagnoseMissingDependency(t *testing.T) {
	ds, err := Diagnose([]Candidate{
		cand(t, OriginLoadout, `<Module><Id value="GameMod"/><Name value="Game Mod"/>
			<DependedModules>
				<DependedModule Id="MissingLib" DependentVersion="v1.2.0"/>
				<DependedModule Id="OptionalLib" Optional="true"/>
			</DependedModules></Module>`),
	}, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(ds) != 1 || ds[0].Severity != diagnosis.Error {
		t.Fatalf("diagnostics = %+v, want one error", ds)
	}
	if ds[0].ID != "Apocrypha.Games.MountAndBlade2Bannerlord: 1" {
		t.Fatalf("id = %q", ds[0].ID)
	}
	if !strings.Contains(ds[0].Detail, "MissingLib") || !strings.Contains(ds[0].Detail, "v1.2.0") {
		t.Fatalf("detail = %q", ds[0].Detail)
	}
}

// TestDiagnoseDependencyTooOld — an installed dependency below the minimum
// version is an error.
func TestDiagnoseDependencyTooOld(t *testing.T) {
	ds, err := Diagnose([]Candidate{
		cand(t, OriginLoadout, `<Module><Id value="GameMod"/><Name value="Game Mod"/>
			<DependedModules><DependedModule Id="Lib" DependentVersion="v2.0.0"/></DependedModules></Module>`),
		cand(t, OriginLoadout, `<Module><Id value="Lib"/><Name value="Lib"/><Version value="v1.9.0"/></Module>`),
	}, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(ds) != 1 || !strings.Contains(ds[0].Title, "too old") {
		t.Fatalf("diagnostics = %+v", ds)
	}
	if !strings.Contains(ds[0].Detail, "v1.9.0") || !strings.Contains(ds[0].Detail, "v2.0.0") {
		t.Fatalf("detail = %q", ds[0].Detail)
	}
}

// TestDiagnoseWorkshopSatisfiesDependency — a Workshop copy counts as
// installed (and then also flags the duplicate id).
func TestDiagnoseWorkshopSatisfiesDependency(t *testing.T) {
	ds, err := Diagnose([]Candidate{
		cand(t, OriginLoadout, `<Module><Id value="GameMod"/>
			<DependedModules><DependedModule Id="Bannerlord.Harmony"/></DependedModules></Module>`),
		cand(t, OriginWorkshop, `<Module><Id value="Bannerlord.Harmony"/></Module>`),
	}, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range ds {
		if strings.Contains(d.Title, "Missing module dependency") {
			t.Fatalf("workshop copy must satisfy the dependency: %+v", ds)
		}
	}
}

// TestDiagnoseDuplicateID — one id from two origins warns and names both.
func TestDiagnoseDuplicateID(t *testing.T) {
	ds, err := Diagnose([]Candidate{
		cand(t, OriginLoadout, `<Module><Id value="Bannerlord.Harmony"/></Module>`),
		cand(t, OriginWorkshop, `<Module><Id value="Bannerlord.Harmony"/></Module>`),
	}, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, d := range ds {
		if d.ID == "Apocrypha.Games.MountAndBlade2Bannerlord: 6" {
			found = true
			if !strings.Contains(d.Detail, OriginWorkshop) || !strings.Contains(d.Detail, OriginLoadout) {
				t.Fatalf("detail must name both origins: %q", d.Detail)
			}
		}
	}
	if !found {
		t.Fatalf("diagnostics = %+v, want the duplicate-id warning", ds)
	}
}

// TestDiagnoseIncompatible — a one-directional incompatible declaration
// reports the pair once.
func TestDiagnoseIncompatible(t *testing.T) {
	ds, err := Diagnose([]Candidate{
		cand(t, OriginLoadout, `<Module><Id value="Alpha"/>
			<IncompatibleModules><Module Id="Beta"/></IncompatibleModules></Module>`),
		cand(t, OriginLoadout, `<Module><Id value="Beta"/></Module>`),
	}, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(ds) != 1 || ds[0].ID != "Apocrypha.Games.MountAndBlade2Bannerlord: 3" {
		t.Fatalf("diagnostics = %+v, want one incompatible pair", ds)
	}
}

// TestDiagnoseCycle — a dependency cycle is one error listing the members.
func TestDiagnoseCycle(t *testing.T) {
	ds, err := Diagnose([]Candidate{
		cand(t, OriginLoadout, `<Module><Id value="A"/>
			<DependedModules><DependedModule Id="B"/></DependedModules></Module>`),
		cand(t, OriginLoadout, `<Module><Id value="B"/>
			<DependedModules><DependedModule Id="A"/></DependedModules></Module>`),
		cand(t, OriginLoadout, `<Module><Id value="X"/>
			<DependedModules><DependedModule Id="A"/></DependedModules></Module>`),
	}, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	var cycle *diagnosis.Diagnostic
	for i := range ds {
		if ds[i].ID == "Apocrypha.Games.MountAndBlade2Bannerlord: 4" {
			cycle = &ds[i]
		}
	}
	if cycle == nil {
		t.Fatalf("diagnostics = %+v, want the cycle error", ds)
	}
	if !strings.Contains(cycle.Title, "A, B") || strings.Contains(cycle.Title, "X") {
		t.Fatalf("cycle members = %q, want A, B only", cycle.Title)
	}
}

// TestDiagnoseOrderViolation — a load order that contradicts a manifest rule
// warns and names the pair.
func TestDiagnoseOrderViolation(t *testing.T) {
	cands := []Candidate{
		cand(t, OriginLoadout, `<Module><Id value="GameMod"/>
			<DependedModules><DependedModule Id="Lib"/></DependedModules></Module>`),
		cand(t, OriginLoadout, `<Module><Id value="Lib"/></Module>`),
	}
	ds, err := Diagnose(cands, []string{"GameMod", "Lib"}, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(ds) != 1 || ds[0].Severity != diagnosis.Warn {
		t.Fatalf("diagnostics = %+v, want one warning", ds)
	}
	if !strings.Contains(ds[0].Detail, "Lib") || !strings.Contains(ds[0].Detail, "GameMod") {
		t.Fatalf("detail = %q", ds[0].Detail)
	}
	// The sorted order is clean.
	ds, err = Diagnose(cands, []string{"Lib", "GameMod"}, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(ds) != 0 {
		t.Fatalf("clean order still warns: %+v", ds)
	}
}

// TestDiagnoseHealthySet — the real set shape: frameworks, base modules from
// the game folder, gameplay mods after — no diagnostics.
func TestDiagnoseHealthySet(t *testing.T) {
	ds, err := Diagnose([]Candidate{
		cand(t, OriginLoadout, `<Module><Id value="Bannerlord.Harmony"/></Module>`),
		cand(t, OriginGameDir, `<Module><Id value="Native"/><Version value="v1.5.7"/></Module>`),
		cand(t, OriginLoadout, butterLibManifest),
		cand(t, OriginLoadout, `<Module><Id value="ArenaOverhaul"/>
			<DependedModules>
				<DependedModule Id="Bannerlord.Harmony" DependentVersion="v2.3.3"/>
				<DependedModule Id="Bannerlord.ButterLib" DependentVersion="v2.9.18"/>
				<DependedModule Id="Native" DependentVersion="vv1.4.5"/>
			</DependedModules></Module>`),
	}, []string{"Bannerlord.Harmony", "Bannerlord.ButterLib", "Native", "ArenaOverhaul"}, "1.5.7")
	if err != nil {
		t.Fatal(err)
	}
	if len(ds) != 0 {
		t.Fatalf("healthy set diagnosed: %+v", titles(ds))
	}
}

func TestVersionAtLeast(t *testing.T) {
	cases := []struct {
		have, want string
		ok, known  bool
	}{
		{"v2.4.0", "v2.3.3", true, true},
		{"v2.3.3", "v2.3.3", true, true},
		{"v2.3.2", "v2.3.3", false, true},
		{"v1.5.7", "vv1.4.5", true, true}, // doubled v (ArenaOverhaul's spelling)
		{"1.0.0.7", "1.0.0.*", true, true},
		{"1.0.1.0", "1.0.0.*", false, true},
		{"not a version", "v1.0.0", false, false},
		{"v1.0.0", "vv1.4.5.*", false, true},
	}
	for _, c := range cases {
		ok, known := VersionAtLeast(c.have, c.want)
		if ok != c.ok || known != c.known {
			t.Errorf("VersionAtLeast(%q, %q) = %v, %v; want %v, %v", c.have, c.want, ok, known, c.ok, c.known)
		}
	}
}
