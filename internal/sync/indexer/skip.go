// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package indexer

import (
	"path"
	"strings"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/domain/game"
)

// The C# reference has TWO distinct path filters — they are not the same
// mechanism and must not be conflated:
//
//  1. GamePathFilter — INDEX-time exclusion (spec: IGameLocationsService.cs:33
//     + :41-50 GamePathFilters.Create; IndexGame applies it at
//     GameLocationsService.cs:50). Excluded paths never enter the disk index
//     at all. CreationEngine's filter excludes the Saves folder — which is a
//     (Preferences, "Saves") GamePath (spec: ACreationEngineSynchronizer.cs:36-37),
//     NOT under the Game root.
//
//  2. IsIgnoredBackupPath — CLASSIFICATION-time only (spec:
//     ALoadoutSynchronizer.cs:1559 default false; modules override, e.g.
//     ACreationEngineSynchronizer.cs:41-45 BSA/BA2). Ignored files ARE indexed
//     and DO enter the sync tree; the predicate only sets the PathIsIgnored
//     signature bit (ProcessSyncTree, ALoadoutSynchronizer.cs:456) and the rule
//     table modulates actions per-state (e.g. xxA→IngestFromDisk WITHOUT
//     BackupFile — "don't backup BSA by default" — while AxB_xxx_IL still
//     backs up; the table decides, not the predicate).
//
// This file provides both: SkipRule/ModuleIndexFilter for (1), consumed via
// Options.Skip, and ModuleIgnoredBackup for (2), consumed by the executor as
// its IsIgnored input (task 1.5).

// SkipRule decides whether a slash-relative path is excluded from the index —
// the GamePathFilter analog (see the two-filter note above).
type SkipRule func(rel string) bool

// SkipNone indexes everything (base default — the C# EmptyFilter,
// spec: IGameLocationsService.cs:48).
func SkipNone() SkipRule { return func(string) bool { return false } }

// ModuleIndexFilter resolves a game module's index-time filter (D9 wave
// plan). Bethesda's Saves-folder exclusion targets the Preferences location
// (spec: ACreationEngineSynchronizer.cs:36-37), which the Game-root index
// never walks — so wave-1 modules filter nothing at index time today. The
// seam exists for when additional locations get indexed (later waves) and
// for modules whose Game-root excludes are real. Unknown modules get
// SkipNone — safe: over-indexing only wastes hash time.
func ModuleIndexFilter(m game.Module) SkipRule {
	switch m {
	default:
		return SkipNone()
	}
}

// BethesdaIgnoredBackup reports Creation-engine archive files:
// "Don't backup BSA files by default"
// (spec: ACreationEngineSynchronizer.cs:41-45 — KnownCEExtensions.BSA/BA2).
// Case-insensitive, matching the C# GamePath.Extension comparison on Linux
// where Bethesda archives appear as both .bsa and .BSA in the wild.
// Classification-time predicate — see the two-filter note above.
func BethesdaIgnoredBackup() SkipRule {
	return func(rel string) bool {
		switch strings.ToLower(path.Ext(rel)) {
		case ".bsa", ".ba2":
			return true
		}
		return false
	}
}

// ModuleIgnoredBackup resolves a game module's IsIgnoredBackupPath analog
// (the executor's PathIsIgnored input). Unknown or not-yet-ported modules
// get SkipNone — faithful to the C# base class (ALoadoutSynchronizer.cs:1559
// `=> false`). Later modules bring folder-scoped rules (Stardew: Content/,
// BG3: Game/ + profiles — spec: StardewValleyLoadoutSynchronizer.cs,
// BaldursGate3Synchronizer.cs).
func ModuleIgnoredBackup(m game.Module) SkipRule {
	switch m {
	case game.ModuleBethesda:
		return BethesdaIgnoredBackup()
	default:
		return SkipNone()
	}
}

// PathListIgnoredBackup is the explicit-list IsIgnoredBackupPath analog
// (spec: BannerlordLoadoutSynchronizer.cs:98-125): a ForceBackupFiles file
// name wins over the ignore list, which matches a path or a folder prefix.
// The match is case-insensitive like the other path rules in this package.
func PathListIgnoredBackup(ignore, force []string) SkipRule {
	return func(rel string) bool {
		rel = strings.Trim(path.Clean(rel), "/")
		for _, f := range force {
			if strings.EqualFold(f, path.Base(rel)) {
				return false
			}
		}
		lower := strings.ToLower(rel)
		for _, p := range ignore {
			p = strings.ToLower(strings.Trim(path.Clean(p), "/"))
			if p == "" {
				continue
			}
			if lower == p || strings.HasPrefix(lower, p+"/") {
				return true
			}
		}
		return false
	}
}

// GameIgnoredBackup composes a game's explicit lists with its module-family
// rule into the executor's IsIgnored input (services.go).
func GameIgnoredBackup(g *game.Game) SkipRule {
	family := ModuleIgnoredBackup(g.Module)
	list := PathListIgnoredBackup(g.IgnoredBackupPaths, g.ForceBackupFiles)
	return func(rel string) bool { return list(rel) || family(rel) }
}
