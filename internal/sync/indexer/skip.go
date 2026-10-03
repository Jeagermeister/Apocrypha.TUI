// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package indexer

import (
	"path"
	"strings"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/domain/game"
)

// SkipRule decides whether a slash-relative path is excluded from the index.
// It is the IsIgnoredBackupPath analog (spec: ALoadoutSynchronizer.cs:1559 —
// default false; modules override). Ignored files never enter the sync tree
// and are never backed up to the CAS.
//
// Wave-1 note on scope: the C# "saves/ini" concern behind the backlog's
// skip-list wording lives in NON-game locations (AppData/Preferences —
// SkyrimSE.cs GetLocations), which the disk index never walks; inside the
// game directory the Bethesda modules ignore exactly one thing: BSA/BA2
// archives. Later modules bring folder-scoped rules (Stardew: Content/,
// BG3: Game/ + profiles — spec: StardewValleyLoadoutSynchronizer.cs,
// BaldursGate3Synchronizer.cs) — the SkipRule shape accommodates both.
type SkipRule func(rel string) bool

// SkipNone indexes everything (base-class default,
// spec: ALoadoutSynchronizer.cs:1559 `=> false`).
func SkipNone() SkipRule { return func(string) bool { return false } }

// BethesdaSkip ignores Creation-engine archive files:
// "Don't backup BSA files by default"
// (spec: ACreationEngineSynchronizer.cs:41-45 — KnownCEExtensions.BSA/BA2).
// Case-insensitive, matching the C# GamePath.Extension comparison on Linux
// where Bethesda archives appear as both .bsa and .BSA in the wild.
func BethesdaSkip() SkipRule {
	return func(rel string) bool {
		switch strings.ToLower(path.Ext(rel)) {
		case ".bsa", ".ba2":
			return true
		}
		return false
	}
}

// ModuleSkip resolves a game module's skip rule (D9 wave plan). Unknown or
// not-yet-ported modules get SkipNone — faithful to the C# base class, and
// safe: over-indexing only wastes hash time, under-indexing loses files.
func ModuleSkip(m game.Module) SkipRule {
	switch m {
	case game.ModuleBethesda:
		return BethesdaSkip()
	default:
		return SkipNone()
	}
}
