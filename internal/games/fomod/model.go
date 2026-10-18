// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

// Package fomod parses FOMOD ModuleConfig.xml, models the guided installation
// steps, validates selections, and turns them into copy instructions.
//
// The engine is deliberately UI-free: the TUI wizard and the eventual
// preset/collection installer both call the same model. Paths are sanitized
// before they reach the installer chain (4.1/4.2).
package fomod

import (
	"errors"
	"fmt"
	"strings"
)

// GroupType is the FOMOD group selection contract.
type GroupType string

const (
	SelectAny        GroupType = "SelectAny"
	SelectAll        GroupType = "SelectAll"
	SelectExactlyOne GroupType = "SelectExactlyOne"
	SelectAtLeastOne GroupType = "SelectAtLeastOne"
	SelectAtMostOne  GroupType = "SelectAtMostOne"
)

// OptionType is the plugin type descriptor.
type OptionType string

const (
	TypeRequired    OptionType = "Required"
	TypeRecommended OptionType = "Recommended"
	TypeOptional    OptionType = "Optional"
	TypePreSelected OptionType = "PreSelected"
	TypeNotUsable   OptionType = "NotUsable"
)

// Flag is a flag/value pair emitted by an option.
type Flag struct {
	Name  string
	Value string
}

// Dependency is a conditional-install predicate.
type Dependency struct {
	Kind  string // "flag" or "file"
	Flag  string
	Value string
	File  string
	State string
}

// InstallFile is one source→destination copy instruction.
type InstallFile struct {
	Source      string
	Destination string
	IsFolder    bool
}

// Option is one selectable plugin.
type Option struct {
	Name        string
	Description string
	Image       string
	Type        OptionType
	Files       []InstallFile
	Flags       []Flag
}

// Group is one optional-file group inside a step.
type Group struct {
	Name    string
	Type    GroupType
	Options []Option
}

// Step is one guided-installation page.
type Step struct {
	Name   string
	Groups []Group
}

// ConditionalInstall is a set of files installed when its dependency
// expression matches the flags produced by the selected options.
type ConditionalInstall struct {
	Operator     string // "And" (default) or "Or"
	Dependencies []Dependency
	Files        []InstallFile
}

// Config is a parsed ModuleConfig.xml.
type Config struct {
	ModuleName          string
	ModuleImage         string
	RequiredFiles       []InstallFile
	Steps               []Step
	ConditionalInstalls []ConditionalInstall
}

// Selection is the user's choice for every step/group/option. Steps and groups
// mirror Config; options are booleans so a wizard can toggle them directly.
type Selection struct {
	Steps []StepSelection
}

// StepSelection is one step's group choices.
type StepSelection struct {
	Groups []GroupSelection
}

// GroupSelection is one group's option booleans.
type GroupSelection struct {
	Options []bool
}

// DefaultSelection applies the FOMOD default-type rules: Required always,
// Recommended/PreSelected selected where legal, one pick for exactly-one, and
// all selectable options for SelectAll.
func (c *Config) DefaultSelection() Selection {
	var sel Selection
	for _, step := range c.Steps {
		ss := StepSelection{Groups: make([]GroupSelection, len(step.Groups))}
		for gi, g := range step.Groups {
			gs := GroupSelection{Options: make([]bool, len(g.Options))}
			for oi, o := range g.Options {
				if o.Type == TypeRequired || o.Type == TypeRecommended || o.Type == TypePreSelected {
					if o.Type != TypeNotUsable {
						gs.Options[oi] = true
					}
				}
			}
			switch g.Type {
			case SelectAll:
				for oi, o := range g.Options {
					gs.Options[oi] = o.Type != TypeNotUsable
				}
			case SelectExactlyOne, SelectAtMostOne:
				// Keep at most one recommended/preselected; if exactly-one has
				// no default, pick the first usable option.
				count := 0
				for oi := range gs.Options {
					if gs.Options[oi] {
						count++
						if count > 1 {
							gs.Options[oi] = false
						}
					}
				}
				if count == 0 && g.Type == SelectExactlyOne {
					for oi, o := range g.Options {
						if o.Type != TypeNotUsable {
							gs.Options[oi] = true
							break
						}
					}
				}
			case SelectAtLeastOne:
				any := false
				for _, on := range gs.Options {
					any = any || on
				}
				if !any {
					for oi, o := range g.Options {
						if o.Type != TypeNotUsable {
							gs.Options[oi] = true
							break
						}
					}
				}
			}
			ss.Groups[gi] = gs
		}
		sel.Steps = append(sel.Steps, ss)
	}
	return sel
}

// Validate checks group cardinality, Required/NotUsable semantics, and shape.
func (c *Config) Validate(sel Selection) error {
	if len(sel.Steps) != len(c.Steps) {
		return fmt.Errorf("fomod: selection has %d steps, config has %d", len(sel.Steps), len(c.Steps))
	}
	for si, step := range c.Steps {
		if len(sel.Steps[si].Groups) != len(step.Groups) {
			return fmt.Errorf("fomod: step %d has %d groups in selection, config has %d", si+1, len(sel.Steps[si].Groups), len(step.Groups))
		}
		for gi, g := range step.Groups {
			gs := sel.Steps[si].Groups[gi]
			if len(gs.Options) != len(g.Options) {
				return fmt.Errorf("fomod: step %d group %d has %d options in selection, config has %d", si+1, gi+1, len(gs.Options), len(g.Options))
			}
			count := 0
			for oi, o := range g.Options {
				on := gs.Options[oi]
				if on {
					count++
				}
				if o.Type == TypeRequired && !on {
					return fmt.Errorf("fomod: %s / %s / %s is required", step.Name, g.Name, o.Name)
				}
				if o.Type == TypeNotUsable && on {
					return fmt.Errorf("fomod: %s / %s / %s is not usable", step.Name, g.Name, o.Name)
				}
			}
			switch g.Type {
			case SelectExactlyOne:
				if count != 1 {
					return fmt.Errorf("fomod: %s / %s requires exactly one option (got %d)", step.Name, g.Name, count)
				}
			case SelectAtMostOne:
				if count > 1 {
					return fmt.Errorf("fomod: %s / %s allows at most one option (got %d)", step.Name, g.Name, count)
				}
			case SelectAtLeastOne:
				if count < 1 {
					return fmt.Errorf("fomod: %s / %s requires at least one option", step.Name, g.Name)
				}
			}
		}
	}
	return nil
}

// Instructions returns deduplicated copy instructions for required files,
// selected options, and matching conditional installs. Destination collisions
// are resolved last-wins, matching the installer's copy order.
func (c *Config) Instructions(sel Selection) ([]InstallFile, error) {
	if err := c.Validate(sel); err != nil {
		return nil, err
	}
	var out []InstallFile
	seen := map[string]int{}
	add := func(f InstallFile) error {
		src, err := SanitizePath(f.Source)
		if err != nil {
			return err
		}
		dst, err := InstallPath(f.Source, f.Destination)
		if err != nil {
			return err
		}
		nf := InstallFile{Source: src, Destination: dst, IsFolder: f.IsFolder}
		if i, ok := seen[dst]; ok {
			out[i] = nf
			return nil
		}
		seen[dst] = len(out)
		out = append(out, nf)
		return nil
	}
	allSources := map[string]bool{}
	for _, f := range c.RequiredFiles {
		allSources[fileKey(f.Source)] = true
	}
	for _, step := range c.Steps {
		for _, g := range step.Groups {
			for _, o := range g.Options {
				for _, f := range o.Files {
					allSources[fileKey(f.Source)] = true
				}
			}
		}
	}
	for _, f := range c.RequiredFiles {
		if err := add(f); err != nil {
			return nil, err
		}
	}
	flags := map[string]string{}
	selectedSources := map[string]bool{}
	for si, step := range c.Steps {
		for gi, g := range step.Groups {
			for oi, o := range g.Options {
				if !sel.Steps[si].Groups[gi].Options[oi] {
					continue
				}
				for _, f := range o.Files {
					selectedSources[fileKey(f.Source)] = true
					if err := add(f); err != nil {
						return nil, err
					}
				}
				for _, f := range o.Flags {
					flags[strings.ToLower(f.Name)] = f.Value
				}
			}
		}
	}
	for _, ci := range c.ConditionalInstalls {
		if !matches(ci, flags, selectedSources, allSources) {
			continue
		}
		for _, f := range ci.Files {
			if err := add(f); err != nil {
				return nil, err
			}
		}
	}
	return out, nil
}

func fileKey(p string) string {
	return strings.ToLower(strings.ReplaceAll(strings.TrimSpace(p), "\\", "/"))
}

func matches(ci ConditionalInstall, flags map[string]string, selected, all map[string]bool) bool {
	if len(ci.Dependencies) == 0 {
		return false
	}
	or := strings.EqualFold(ci.Operator, "Or")
	if or {
		for _, d := range ci.Dependencies {
			if matchOne(d, flags, selected, all) {
				return true
			}
		}
		return false
	}
	for _, d := range ci.Dependencies {
		if !matchOne(d, flags, selected, all) {
			return false
		}
	}
	return true
}

func matchOne(d Dependency, flags map[string]string, selected, all map[string]bool) bool {
	switch strings.ToLower(d.Kind) {
	case "flag":
		v, ok := flags[strings.ToLower(d.Flag)]
		if !ok {
			return false
		}
		return d.Value == "" || v == d.Value
	case "file":
		key := fileKey(d.File)
		state := "Missing"
		if selected[key] {
			state = "Active"
		} else if all[key] {
			state = "Inactive"
		}
		return strings.EqualFold(d.State, state)
	default:
		return false
	}
}

// Selectable reports whether the option can be toggled by the user.
func (o Option) Selectable() bool { return o.Type != TypeNotUsable }

// IsRadio reports whether the group renders as radio buttons.
func (g Group) IsRadio() bool {
	return g.Type != SelectAny && g.Type != SelectAll && g.Type != SelectAtLeastOne
}

var errNoSteps = errors.New("fomod: config has no install steps")
