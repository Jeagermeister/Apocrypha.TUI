// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package fomod

import (
	"fmt"
	"strings"
)

// Preset is the recorded choice set for a FOMOD (4.4). Its JSON shape is
// deliberately the C# collection `Choices` shape — steps → groups → selected
// option names — so one format serves manual reinstalls and Phase 6
// collections:
//
//	{"type":"fomod","options":[{"name":"Step 1","groups":[
//	    {"name":"Speed","choices":[{"name":"1 Sec.","idx":0}]}]}]}
//
// Matching is name-first (case-insensitive fallback) with the occurrence index
// for duplicate names; `idx` is also the fallback when names changed but the
// option order did not.
type Preset struct {
	Type    string       `json:"type"`
	Options []PresetStep `json:"options"`
}

// PresetStep is one recorded step.
type PresetStep struct {
	Name   string        `json:"name"`
	Groups []PresetGroup `json:"groups"`
}

// PresetGroup is one recorded group and its selected options.
type PresetGroup struct {
	Name    string         `json:"name"`
	Choices []PresetChoice `json:"choices"`
}

// PresetChoice is one selected option (name + its index at record time).
type PresetChoice struct {
	Name string `json:"name"`
	Idx  int    `json:"idx"`
}

// Empty reports whether the preset carries no recorded steps.
func (p Preset) Empty() bool { return len(p.Options) == 0 }

// PresetFromSelection converts a confirmed wizard selection into the stable,
// name-based preset tree. Steps/groups with no selections are still recorded
// (with empty choice lists) so a replay can tell "intentionally none" from
// "the preset predates this group".
func (c *Config) PresetFromSelection(sel Selection) Preset {
	p := Preset{Type: "fomod"}
	for si, step := range c.Steps {
		ps := PresetStep{Name: step.Name}
		for gi, g := range step.Groups {
			pg := PresetGroup{Name: g.Name}
			if si < len(sel.Steps) && gi < len(sel.Steps[si].Groups) {
				gs := sel.Steps[si].Groups[gi]
				for oi, o := range g.Options {
					if oi < len(gs.Options) && gs.Options[oi] && o.Type != TypeNotUsable {
						pg.Choices = append(pg.Choices, PresetChoice{Name: o.Name, Idx: oi})
					}
				}
			}
			ps.Groups = append(ps.Groups, pg)
		}
		p.Options = append(p.Options, ps)
	}
	return p
}

// PresetReport explains every deviation between a preset and the config it was
// replayed against. An empty (Clean) report means the preset applied exactly.
type PresetReport struct {
	// UsedDefaults is set when the preset was empty and the model defaults
	// were used instead.
	UsedDefaults bool
	// Applied is the number of recorded choices matched to options.
	Applied int
	// MissingSteps/Groups/Options are preset entries the config no longer has.
	MissingSteps   []string
	MissingGroups  []string
	MissingOptions []string
	// RemappedSteps are preset steps matched by position because their names
	// no longer matched.
	RemappedSteps []string
	// Repaired are cardinality repairs (required restored, exactly-one
	// trimmed/filled, at-most-one trimmed).
	Repaired []string
}

// Clean reports whether nothing was missing, remapped, or repaired.
func (r PresetReport) Clean() bool {
	return !r.UsedDefaults &&
		len(r.MissingSteps) == 0 && len(r.MissingGroups) == 0 &&
		len(r.MissingOptions) == 0 && len(r.RemappedSteps) == 0 && len(r.Repaired) == 0
}

// Summary renders the one-line surface used by the wizard and install logs.
func (r PresetReport) Summary() string {
	if r.UsedDefaults {
		return "defaults used (no preset)"
	}
	repaired := len(r.RemappedSteps) + len(r.Repaired)
	missing := len(r.MissingSteps) + len(r.MissingGroups) + len(r.MissingOptions)
	if missing == 0 && repaired == 0 {
		return fmt.Sprintf("preset restored (%d choice(s))", r.Applied)
	}
	return fmt.Sprintf("preset restored (%d choice(s) · %d missing · %d repaired)", r.Applied, missing, repaired)
}

// ApplyPreset replays a preset against this config. An empty preset yields the
// model defaults (the C# empty-preset behavior). Stale entries are reported and
// repaired to a valid selection — never silently applied to the wrong option.
func (c *Config) ApplyPreset(p Preset) (Selection, PresetReport) {
	var rep PresetReport
	if p.Empty() {
		rep.UsedDefaults = true
		return c.DefaultSelection(), rep
	}

	sel := Selection{Steps: make([]StepSelection, len(c.Steps))}
	for si, step := range c.Steps {
		sel.Steps[si] = StepSelection{Groups: make([]GroupSelection, len(step.Groups))}
		for gi, g := range step.Groups {
			sel.Steps[si].Groups[gi] = GroupSelection{Options: make([]bool, len(g.Options))}
		}
	}

	stepUsed := make([]bool, len(c.Steps))
	for pi, ps := range p.Options {
		si := matchName(c.Steps, stepUsed, ps.Name, func(i int) string { return c.Steps[i].Name })
		if si < 0 {
			// Name matching failed: fall back to the recorded position when it
			// still exists, but surface the remap.
			if pi < len(c.Steps) && !stepUsed[pi] {
				si = pi
				rep.RemappedSteps = append(rep.RemappedSteps, fmt.Sprintf("%q → %q", ps.Name, c.Steps[pi].Name))
			} else {
				rep.MissingSteps = append(rep.MissingSteps, ps.Name)
				continue
			}
		}
		stepUsed[si] = true
		step := c.Steps[si]
		groupUsed := make([]bool, len(step.Groups))
		for _, pg := range ps.Groups {
			gi := matchName(step.Groups, groupUsed, pg.Name, func(i int) string { return step.Groups[i].Name })
			if gi < 0 {
				rep.MissingGroups = append(rep.MissingGroups, step.Name+"/"+pg.Name)
				continue
			}
			groupUsed[gi] = true
			g := step.Groups[gi]
			optUsed := make([]bool, len(g.Options))
			for _, pc := range pg.Choices {
				oi := matchOption(g.Options, optUsed, pc)
				if oi < 0 {
					rep.MissingOptions = append(rep.MissingOptions, step.Name+"/"+g.Name+"/"+pc.Name)
					continue
				}
				optUsed[oi] = true
				if g.Options[oi].Type == TypeNotUsable {
					rep.MissingOptions = append(rep.MissingOptions, step.Name+"/"+g.Name+"/"+pc.Name+" (not usable)")
					continue
				}
				sel.Steps[si].Groups[gi].Options[oi] = true
				rep.Applied++
			}
		}
	}

	// Steps the preset predates are reported so a curator sees the drift.
	for si, step := range c.Steps {
		if !stepUsed[si] {
			for _, g := range step.Groups {
				rep.MissingGroups = append(rep.MissingGroups, step.Name+"/"+g.Name+" (step not in preset)")
			}
		}
	}

	rep.Repaired = append(rep.Repaired, c.repairSelection(sel)...)
	return sel, rep
}

// repairSelection makes a replayed selection valid without changing recorded
// choices beyond what cardinality requires.
func (c *Config) repairSelection(sel Selection) []string {
	var repairs []string
	for si, step := range c.Steps {
		for gi, g := range step.Groups {
			gs := &sel.Steps[si].Groups[gi]
			label := step.Name + "/" + g.Name

			for oi, o := range g.Options {
				if o.Type == TypeRequired && !gs.Options[oi] {
					gs.Options[oi] = true
					repairs = append(repairs, label+": required option restored")
				}
			}

			count := 0
			for _, on := range gs.Options {
				if on {
					count++
				}
			}
			switch g.Type {
			case SelectExactlyOne:
				if count > 1 {
					keep := firstSelected(gs.Options)
					for oi := range gs.Options {
						if oi != keep {
							gs.Options[oi] = false
						}
					}
					repairs = append(repairs, label+": multiple selections trimmed to one")
				} else if count == 0 {
					if oi := fallbackOption(g.Options); oi >= 0 {
						gs.Options[oi] = true
						repairs = append(repairs, label+": missing selection filled")
					}
				}
			case SelectAtMostOne:
				if count > 1 {
					keep := firstSelected(gs.Options)
					for oi := range gs.Options {
						if oi != keep {
							gs.Options[oi] = false
						}
					}
					repairs = append(repairs, label+": multiple selections trimmed to one")
				}
			case SelectAtLeastOne:
				if count == 0 {
					if oi := fallbackOption(g.Options); oi >= 0 {
						gs.Options[oi] = true
						repairs = append(repairs, label+": missing selection filled")
					}
				}
			}
		}
	}
	return repairs
}

// matchName matches a preset name to an unused config entry: exact first, then
// case-insensitive. Returns -1 when nothing matches.
func matchName[T any](items []T, used []bool, name string, nameOf func(int) string) int {
	for i := range items {
		if !used[i] && nameOf(i) == name {
			return i
		}
	}
	for i := range items {
		if !used[i] && strings.EqualFold(nameOf(i), name) {
			return i
		}
	}
	return -1
}

// matchOption resolves one preset choice: its recorded index when the name
// still matches there, else the first unused name match (exact, then folded).
func matchOption(options []Option, used []bool, pc PresetChoice) int {
	if pc.Idx >= 0 && pc.Idx < len(options) && !used[pc.Idx] && strings.EqualFold(options[pc.Idx].Name, pc.Name) {
		return pc.Idx
	}
	return matchName(options, used, pc.Name, func(i int) string { return options[i].Name })
}

func firstSelected(on []bool) int {
	for i, v := range on {
		if v {
			return i
		}
	}
	return -1
}

// fallbackOption picks the PreSelected option, else the first usable one.
func fallbackOption(options []Option) int {
	for i, o := range options {
		if o.Type == TypePreSelected {
			return i
		}
	}
	for i, o := range options {
		if o.Type != TypeNotUsable {
			return i
		}
	}
	return -1
}
