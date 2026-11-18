// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package bannerlord

import (
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/diagnosis"
)

// Origin values for Candidate.
const (
	OriginLoadout  = "loadout"
	OriginWorkshop = "workshop"
	OriginGameDir  = "game folder"
)

// Candidate is one module the game can load and where it comes from. The
// loadout origin is the managed set; workshop and game-folder origins exist
// beside it (Steam Workshop items and base modules).
type Candidate struct {
	Module *Module
	Origin string
	// Binaries are the base names of the module's DLL files. Mods name
	// their game target in the DLL name (ArenaOverhaul.1.4.5.dll,
	// Bannerlord.MBOptionScreen.v1.5.5.dll), so these names feed the
	// game-target check. Empty means no check is possible.
	Binaries []string
}

// Diagnostic templates (the C# BannerlordDiagnosticEmitter message family).
var (
	templateMissingDependency = diagnosis.Template{
		ID:       "Apocrypha.Games.MountAndBlade2Bannerlord: 1",
		Title:    "Missing module dependency",
		Severity: diagnosis.Error,
		Summary:  "{Mod} needs {Dependency}, which is not installed.",
		Details:  "Module {Mod} requires {Dependency} ({Required}). Install {Dependency}, or disable {Mod}.",
	}
	templateDependencyTooOld = diagnosis.Template{
		ID:       "Apocrypha.Games.MountAndBlade2Bannerlord: 2",
		Title:    "Module dependency is too old",
		Severity: diagnosis.Error,
		Summary:  "{Dependency} is too old for {Mod}.",
		Details:  "{Mod} needs {Dependency} {Required} or newer; {Have} is installed.",
	}
	templateIncompatible = diagnosis.Template{
		ID:       "Apocrypha.Games.MountAndBlade2Bannerlord: 3",
		Title:    "Incompatible modules are enabled",
		Severity: diagnosis.Error,
		Summary:  "{First} and {Second} must not run together.",
		Details:  "The manifest of {First} lists {Second} as incompatible. Disable one of them.",
	}
	templateCycle = diagnosis.Template{
		ID:       "Apocrypha.Games.MountAndBlade2Bannerlord: 4",
		Title:    "Modules depend on each other in a cycle",
		Severity: diagnosis.Error,
		Summary:  "These modules depend on each other: {Cycle}.",
		Details:  "No load order can satisfy the manifests. Break the cycle, or drop one module.",
	}
	templateOrder = diagnosis.Template{
		ID:       "Apocrypha.Games.MountAndBlade2Bannerlord: 5",
		Title:    "Load order breaks a module rule",
		Severity: diagnosis.Warn,
		Summary:  "{First} must load before {Second}.",
		Details:  "Move {First} above {Second} in the load order.",
	}
	templateDuplicateID = diagnosis.Template{
		ID:       "Apocrypha.Games.MountAndBlade2Bannerlord: 6",
		Title:    "Two modules share one id",
		Severity: diagnosis.Warn,
		Summary:  "Two modules share the id {Id}.",
		Details:  "One copy comes from {First} and one from {Second}. Keep only one copy.",
	}
	templateGameTarget = diagnosis.Template{
		ID:       "Apocrypha.Games.MountAndBlade2Bannerlord: 7",
		Title:    "Mod built for another game version",
		Severity: diagnosis.Warn,
		Summary:  "{Mod} was built for game {Targets}, not for {Game}.",
		Details:  "Game {Game} is installed and the mod ships binaries for {Targets}. Expect crashes or missing features. Install a build for {Game}, or disable the mod.",
	}
)

func createMissing(mod, dependency, required string) diagnosis.MessageData {
	if required == "" {
		required = "any version"
	}
	return diagnosis.MessageData{
		"Mod": diagnosis.Text(mod), "Dependency": diagnosis.Text(dependency),
		"Required": diagnosis.Text(required),
	}
}

func createTooOld(mod, dependency, required, have string) diagnosis.MessageData {
	return diagnosis.MessageData{
		"Mod": diagnosis.Text(mod), "Dependency": diagnosis.Text(dependency),
		"Required": diagnosis.Text(required), "Have": diagnosis.Text(have),
	}
}

func createIncompatible(first, second string) diagnosis.MessageData {
	return diagnosis.MessageData{
		"First": diagnosis.Text(first), "Second": diagnosis.Text(second),
	}
}

func createCycle(cycle string) diagnosis.MessageData {
	return diagnosis.MessageData{"Cycle": diagnosis.Text(cycle)}
}

func createOrder(first, second string) diagnosis.MessageData {
	return diagnosis.MessageData{
		"First": diagnosis.Text(first), "Second": diagnosis.Text(second),
	}
}

func createDuplicate(id, first, second string) diagnosis.MessageData {
	return diagnosis.MessageData{
		"Id": diagnosis.Text(id), "First": diagnosis.Text(first),
		"Second": diagnosis.Text(second),
	}
}

func createGameTarget(mod, targets, game string) diagnosis.MessageData {
	return diagnosis.MessageData{
		"Mod": diagnosis.Text(mod), "Targets": diagnosis.Text(targets),
		"Game": diagnosis.Text(game),
	}
}

// gameTargetPattern catches the game version in a binary name: the name ends
// with ".<version>.dll" or ".v<version>.dll" (ArenaOverhaul.1.4.5.dll,
// ArenaOverhaulRedux.v1.5.7.dll, Bannerlord.ButterLib.Implementation.1.5.1.dll).
// One number group (MCMv5.dll, 0Harmony.dll) is not a version.
var gameTargetPattern = regexp.MustCompile(`(?i)\.v?(\d+\.\d+(?:\.\d+){0,2})\.dll$`)

// buildTargets returns the game versions the module's binary names target,
// sorted and without duplicates. Empty means the names carry no version.
func buildTargets(names []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, n := range names {
		m := gameTargetPattern.FindStringSubmatch(n)
		if m == nil || seen[m[1]] {
			continue
		}
		seen[m[1]] = true
		out = append(out, m[1])
	}
	sort.Strings(out)
	return out
}

// coversGame reports whether any target serves the installed game version. A
// per-version loader (ButterLib, MCM) ships one DLL per game version and the
// closest one serves its whole minor line: the 1.5.1 implementation serves
// game 1.5.7. So the match is on major and minor, not on the exact version.
// ok is false when the game version or the targets are unknown, and the check
// must then be skipped.
func coversGame(targets []string, gameVersion string) (covered bool, ok bool) {
	gp, _, gOK := parseVersion(gameVersion)
	if !gOK || len(gp) < 2 || len(targets) == 0 {
		return false, false
	}
	for _, t := range targets {
		tp, _, tOK := parseVersion(t)
		if tOK && len(tp) >= 2 && tp[0] == gp[0] && tp[1] == gp[1] {
			return true, true
		}
	}
	return false, true
}

// modLabel names a module in a message: its display name, else its id.
func modLabel(m *Module) string {
	if m.Name != "" {
		return m.Name
	}
	return m.ID
}

// edge is one (first before second) load-order constraint.
type edge struct{ first, second string }

// constraintEdges returns the order rules of one module — the AutoSort edge
// shapes.
func constraintEdges(m *Module) []edge {
	var out []edge
	for _, r := range m.DependsOn {
		out = append(out, edge{r.ID, m.ID})
	}
	for _, h := range m.LoadHints {
		switch h.Order {
		case OrderLoadBeforeThis:
			out = append(out, edge{h.ID, m.ID})
		case OrderLoadAfterThis:
			out = append(out, edge{m.ID, h.ID})
		}
	}
	for _, id := range m.LoadAfter {
		out = append(out, edge{m.ID, id})
	}
	return out
}

// Diagnose reports dependency, compatibility and order problems over the
// candidates (spec: BannerlordDiagnosticEmitter.cs — the ValidateModuleEx
// checks, with base modules present like Hack.GetDummyBaseGameModules).
// order is the planned load order (module ids); empty skips the order
// checks.
//
// Version checks cover DependedModules minimums only. The metadata version
// ranges are not compared: base modules report marketing versions (Native
// "v1.5.7") that do not follow the vv1.4.5.* scheme.
//
// gameVersion is the installed game version ("1.5.7", from Version.xml). It
// feeds the game-target check: a mod whose binaries target another game
// version is flagged. Empty skips that check.
func Diagnose(candidates []Candidate, order []string, gameVersion string) ([]diagnosis.Diagnostic, error) {
	present := map[string]Candidate{}
	byID := map[string][]Candidate{}
	for _, c := range candidates {
		if c.Module == nil {
			continue
		}
		byID[c.Module.ID] = append(byID[c.Module.ID], c)
		if cur, ok := present[c.Module.ID]; !ok || cur.Origin != OriginLoadout {
			present[c.Module.ID] = c
		}
	}
	ids := make([]string, 0, len(byID))
	for id := range byID {
		ids = append(ids, id)
	}
	sort.Strings(ids)

	var out []diagnosis.Diagnostic
	emit := func(t diagnosis.Template, data diagnosis.MessageData) error {
		d, err := t.Instantiate(data)
		if err != nil {
			return err
		}
		out = append(out, d)
		return nil
	}

	// Duplicate ids: two copies of one module conflict at load.
	for _, id := range ids {
		cs := byID[id]
		if len(cs) < 2 {
			continue
		}
		origins := make([]string, 0, len(cs))
		for _, c := range cs {
			origins = append(origins, c.Origin)
		}
		sort.Strings(origins)
		if err := emit(templateDuplicateID, createDuplicate(id, origins[0], origins[1])); err != nil {
			return nil, err
		}
	}

	// Dependency presence and minimum versions.
	for _, id := range ids {
		c := present[id]
		if c.Origin != OriginLoadout {
			continue
		}
		for _, req := range c.Module.DependsOn {
			if req.Optional {
				continue
			}
			dep, ok := present[req.ID]
			if !ok {
				if err := emit(templateMissingDependency,
					createMissing(c.Module.Name, req.ID, req.Version)); err != nil {
					return nil, err
				}
				continue
			}
			if req.Version == "" || dep.Module.Version == "" {
				continue
			}
			if enough, known := VersionAtLeast(dep.Module.Version, req.Version); known && !enough {
				if err := emit(templateDependencyTooOld, createTooOld(
					c.Module.Name, req.ID, req.Version, dep.Module.Version)); err != nil {
					return nil, err
				}
			}
		}
	}

	// Incompatible pairs, each reported once, from the declaring side.
	seenPair := map[[2]string]bool{}
	for _, id := range ids {
		c := present[id]
		if c.Origin != OriginLoadout {
			continue
		}
		for _, other := range c.Module.Incompatible {
			if _, ok := present[other]; !ok {
				continue
			}
			key := [2]string{id, other}
			if id > other {
				key = [2]string{other, id}
			}
			if seenPair[key] {
				continue
			}
			seenPair[key] = true
			if err := emit(templateIncompatible, createIncompatible(id, other)); err != nil {
				return nil, err
			}
		}
	}

	// Game targets: a mod built for another game version. The binary names
	// carry the target (ArenaOverhaul.1.4.5.dll). Base modules name no
	// version and stay quiet.
	if gameVersion != "" {
		for _, id := range ids {
			c := present[id]
			targets := buildTargets(c.Binaries)
			if covered, known := coversGame(targets, gameVersion); !known || covered {
				continue
			}
			if err := emit(templateGameTarget, createGameTarget(
				modLabel(c.Module), strings.Join(targets, ", "), gameVersion)); err != nil {
				return nil, err
			}
		}
	}

	// Constraint cycles inside the candidate set.
	if cycle := findCycle(ids, present); len(cycle) > 0 {
		if err := emit(templateCycle, createCycle(strings.Join(cycle, ", "))); err != nil {
			return nil, err
		}
	}

	// Order violations against the planned load order.
	if len(order) > 0 {
		pos := map[string]int{}
		for i, id := range order {
			if _, seen := pos[id]; !seen {
				pos[id] = i
			}
		}
		var violated []edge
		for _, id := range ids {
			c := present[id]
			if c.Origin != OriginLoadout {
				continue
			}
			for _, e := range constraintEdges(c.Module) {
				i, ok := pos[e.first]
				j, ok2 := pos[e.second]
				if ok && ok2 && i > j {
					violated = append(violated, e)
				}
			}
		}
		sort.Slice(violated, func(i, j int) bool {
			if violated[i].first != violated[j].first {
				return violated[i].first < violated[j].first
			}
			return violated[i].second < violated[j].second
		})
		for _, v := range violated {
			if err := emit(templateOrder, createOrder(v.first, v.second)); err != nil {
				return nil, err
			}
		}
	}
	return out, nil
}

// findCycle returns the ids caught in a dependency cycle, sorted; empty when
// the constraint graph is acyclic.
func findCycle(ids []string, present map[string]Candidate) []string {
	inCycle := map[string]bool{}
	for _, id := range ids {
		state := map[string]int{} // 0 unseen, 1 on stack, 2 done
		var stack []string
		var walk func(cur string) bool
		walk = func(cur string) bool {
			switch state[cur] {
			case 1:
				// The cycle is the stack slice from the first visit of cur.
				for i, s := range stack {
					if s == cur {
						for _, t := range stack[i:] {
							inCycle[t] = true
						}
						break
					}
				}
				inCycle[cur] = true
				return true
			case 2:
				return false
			}
			state[cur] = 1
			stack = append(stack, cur)
			if c, ok := present[cur]; ok {
				for _, e := range constraintEdges(c.Module) {
					if e.second == cur {
						if _, there := present[e.first]; there && walk(e.first) {
							return true
						}
					}
				}
			}
			stack = stack[:len(stack)-1]
			state[cur] = 2
			return false
		}
		walk(id)
	}
	if len(inCycle) == 0 {
		return nil
	}
	out := make([]string, 0, len(inCycle))
	for id := range inCycle {
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}

// VersionAtLeast reports whether have meets the want minimum. Manifests
// spell versions "v1.2.3", sometimes with a doubled v ("vv1.4.5"); a
// trailing ".*" wildcard matches any tail. known is false when either side
// is not numeric, and the check must then be skipped.
func VersionAtLeast(have, want string) (ok bool, known bool) {
	wantParts, wildcard, wantOK := parseVersion(want)
	haveParts, _, haveOK := parseVersion(have)
	if !wantOK || !haveOK {
		return false, false
	}
	if wildcard {
		if len(haveParts) < len(wantParts) {
			return false, true
		}
		for i := range wantParts {
			if haveParts[i] != wantParts[i] {
				return false, true
			}
		}
		return true, true
	}
	n := len(wantParts)
	if len(haveParts) > n {
		n = len(haveParts)
	}
	for i := 0; i < n; i++ {
		hv, wv := 0, 0
		if i < len(haveParts) {
			hv = haveParts[i]
		}
		if i < len(wantParts) {
			wv = wantParts[i]
		}
		if hv != wv {
			return hv > wv, true
		}
	}
	return true, true
}

func parseVersion(s string) (parts []int, wildcard, ok bool) {
	s = strings.TrimSpace(s)
	s = strings.TrimLeft(s, "vV")
	if s == "" {
		return nil, false, false
	}
	if strings.HasSuffix(s, ".*") {
		wildcard = true
		s = strings.TrimSuffix(s, ".*")
	}
	for _, seg := range strings.Split(s, ".") {
		n, err := strconv.Atoi(seg)
		if err != nil {
			return nil, false, false
		}
		parts = append(parts, n)
	}
	return parts, wildcard, true
}
