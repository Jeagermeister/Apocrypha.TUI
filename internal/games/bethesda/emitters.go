// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package bethesda

// Creation Engine diagnostic emitters (backlog 4.5) — pure ports of the C#
// emitters over a facts struct. The app layer gathers the facts (loadout
// items, sync-tree presence, parsed headers, the saves directory count) and
// renders/collects the results; everything here is deterministic and I/O
// free (the Story 5 shape: pure core in bethesda, wiring in Services).
//
// MissingMasterEmitter.cs:33-116: every deployed plugin's master references
// are checked against (a) the deployed set and (b) the loadout. A master the
// loadout holds but does not deploy is DISABLED (template :2, naming its
// group); a master the loadout does not hold at all is missing (template :1).
// Names fold case — the engine's plugin names are case-insensitive and
// master references routinely disagree on casing (the NanoSuit.esp incident,
// MissingMasterEmitter.cs:43-45).
//
// SaveBreakingChangeEmitter.cs:37-73: when saves exist, a plugin APPEARING or
// DISAPPEARING renumbers the load order and breaks them; a plugin whose
// contents changed keeps its position and is safe. One diagnostic lists up to
// 10 names per side (Describe, :75-85), "none" for an empty side.
//
// Determinism deviation (D49): the C# enumerates dictionaries in insertion
// order; the port sorts by plugin name so the output is stable.

import (
	"path"
	"sort"
	"strconv"
	"strings"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/diagnosis"
)

// PluginFact is one loadout plugin as the emitters need it.
type PluginFact struct {
	// Name is the Data/-level plugin file name (the ModKey).
	Name string
	// Group is the owning group's display name (the "Mod" reference).
	Group string
	// Deployed marks an enabled winner that reaches the sync tree. A fact
	// with Deployed=false is in the loadout but disabled (or shadowed).
	Deployed bool
	// Masters are the parsed MAST names (deployed plugins only).
	Masters []string
}

// DiagnoseMasters reports missing and disabled masters (templates :1/:2).
func DiagnoseMasters(plugins []PluginFact) ([]diagnosis.Diagnostic, error) {
	deployed := map[string]bool{}
	inLoadout := map[string]PluginFact{}
	for _, p := range plugins {
		key := strings.ToLower(p.Name)
		inLoadout[key] = p
		if p.Deployed {
			deployed[key] = true
		}
	}

	sorted := make([]PluginFact, len(plugins))
	copy(sorted, plugins)
	sort.Slice(sorted, func(i, j int) bool {
		return strings.ToLower(sorted[i].Name) < strings.ToLower(sorted[j].Name)
	})

	var out []diagnosis.Diagnostic
	for _, p := range sorted {
		if !p.Deployed {
			continue // only deployed plugins can lack masters
		}
		for _, master := range p.Masters {
			mkey := strings.ToLower(master)
			if deployed[mkey] {
				continue
			}
			owner := p.Group
			if owner == "" {
				owner = p.Name // fallback (the C# falls back to the file entity)
			}
			if disabled, ok := inLoadout[mkey]; ok {
				dgroup := disabled.Group
				if dgroup == "" {
					dgroup = disabled.Name
				}
				d, err := templateMissingMasterIsDisabled.Instantiate(
					createMissingMasterIsDisabled(owner, p.Name, master, dgroup))
				if err != nil {
					return nil, err
				}
				out = append(out, d)
				continue
			}
			d, err := templateMissingMaster.Instantiate(createMissingMaster(owner, p.Name, master))
			if err != nil {
				return nil, err
			}
			out = append(out, d)
		}
	}
	return out, nil
}

// maxNamesListed is SaveBreakingChangeEmitter.cs:26.
const maxNamesListed = 10

// DiagnoseSaveBreaking reports the one save-breaking load-order change
// (template :3). It returns no entries when there are no saves or when the
// plugin set is unchanged (:45-62).
func DiagnoseSaveBreaking(added, removed []string, saveCount int) ([]diagnosis.Diagnostic, error) {
	if saveCount == 0 || (len(added) == 0 && len(removed) == 0) {
		return nil, nil
	}
	d, err := templateSaveBreaking.Instantiate(createSaveBreaking(
		saveCount, len(added), len(removed),
		describePluginNames(added), describePluginNames(removed)))
	if err != nil {
		return nil, err
	}
	return []diagnosis.Diagnostic{d}, nil
}

// describePluginNames is SaveBreakingChangeEmitter.cs:75-85: "none" for an
// empty list; otherwise case-insensitively sorted, the first 10 names and
// "and N more" past that.
func describePluginNames(names []string) string {
	if len(names) == 0 {
		return "none"
	}
	sorted := make([]string, len(names))
	copy(sorted, names)
	sort.Slice(sorted, func(i, j int) bool {
		return strings.ToLower(sorted[i]) < strings.ToLower(sorted[j])
	})
	if len(sorted) <= maxNamesListed {
		return strings.Join(sorted, ", ")
	}
	return strings.Join(sorted[:maxNamesListed], ", ") +
		" and " + strconv.Itoa(len(sorted)-maxNamesListed) + " more"
}

// RequiredMaxStdIO is the stdio cap that mitigates the archive-handle
// exhaustion — both floor and target (EngineLimitsEmitter.cs:42-46): the
// old C runtime fails fast on larger values.
const RequiredMaxStdIO = 2048

// BuffoutState is the Buffout 4 mitigation record
// (EngineLimitsEmitter.cs:100-115).
type BuffoutState struct {
	ConfigFound bool
	// ArchiveLimit is the config's ArchiveLimit key (must be true).
	ArchiveLimit bool
	MaxStdIO     int
}

// IsFullyMitigated reports whether both mitigations are in place
// (:104).
func (b BuffoutState) IsFullyMitigated() bool {
	return b.ConfigFound && b.ArchiveLimit && b.MaxStdIO >= RequiredMaxStdIO
}

// Describe renders the {CurrentMitigation} value (:106-114) verbatim.
func (b BuffoutState) Describe() string {
	if !b.ConfigFound {
		return "Buffout 4 is not installed (no `Buffout4/config.toml` deployed)."
	}
	state := "false"
	if b.ArchiveLimit {
		state = "true"
	}
	return "Buffout 4 is installed, but its config has `ArchiveLimit = " + state +
		"` and `MaxStdIO = " + strconv.Itoa(b.MaxStdIO) +
		"` — both must be set as below for the limit to be safe."
}

// ParseBuffoutConfig is the minimal line-based read of the two Buffout keys
// (EngineLimitsEmitter.cs:160-186): flat key = value TOML with # comments; a
// full TOML parser is more dependency than two keys warrant. The last
// occurrence of a key wins; a failed MaxStdIO parse counts as 0 (the C#
// TryParse out-param semantics).
func ParseBuffoutConfig(content string) BuffoutState {
	b := BuffoutState{ConfigFound: true}
	for _, raw := range strings.Split(content, "\n") {
		line := raw
		if i := strings.IndexByte(line, '#'); i >= 0 {
			line = line[:i]
		}
		i := strings.IndexByte(line, '=')
		if i < 0 {
			continue
		}
		key := strings.TrimSpace(line[:i])
		value := strings.TrimSpace(line[i+1:])
		switch {
		case strings.EqualFold(key, "ArchiveLimit"):
			b.ArchiveLimit = strings.EqualFold(value, "true")
		case strings.EqualFold(key, "MaxStdIO"):
			n, err := strconv.Atoi(value)
			if err != nil {
				n = 0
			}
			b.MaxStdIO = n
		}
	}
	return b
}

// DiagnoseArchives reports the engine archive-limit overrun (template :4;
// EngineLimitsEmitter.cs:58-92). It emits nothing when the game declares no
// limit, when the count fits, or when Buffout 4 fully mitigates the limit.
func DiagnoseArchives(pluginStems, archiveNames []string, limit int, buffout BuffoutState) ([]diagnosis.Diagnostic, error) {
	if limit <= 0 {
		return nil, nil
	}
	count := countArchivesOwnedByPlugins(archiveNames, pluginStems)
	if count <= limit || buffout.IsFullyMitigated() {
		return nil, nil
	}
	d, err := templateTooManyArchives.Instantiate(
		createTooManyArchives(count, limit, buffout.Describe()))
	if err != nil {
		return nil, err
	}
	return []diagnosis.Diagnostic{d}, nil
}

// countArchivesOwnedByPlugins is EngineLimitsEmitter.cs:98-115: an archive
// counts when its name prefix (the part before " - ", e.g.
// "SomeMod - Textures.ba2") matches an enabled plugin's stem; without that
// separator the whole file name (minus extension) must match. The separator
// at index 0 falls to the whole-name rule (the C# `separator > 0`).
func countArchivesOwnedByPlugins(archiveNames, pluginStems []string) int {
	stems := map[string]bool{}
	for _, s := range pluginStems {
		stems[strings.ToLower(s)] = true
	}
	count := 0
	for _, archive := range archiveNames {
		base := ""
		if i := strings.Index(archive, " - "); i > 0 {
			base = archive[:i]
		} else {
			base = strings.TrimSuffix(archive, path.Ext(archive))
		}
		if stems[strings.ToLower(base)] {
			count++
		}
	}
	return count
}
