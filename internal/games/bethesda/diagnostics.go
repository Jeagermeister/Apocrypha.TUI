// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package bethesda

// Creation Engine diagnostic templates (backlog 4.5) — the four
// [DiagnosticTemplate] fields of the C# Diagnostics.cs transcribed verbatim
// (ids "Apocrypha.Games.CreationEngine: 1-4", titles, severities, summary and
// details text). Severity maps to the wireframe's three levels: C# Critical →
// Error, Warning → Warn (Suggestion → Info; the four templates use none).
// Trailing spaces inside the C# raw-string literals are normalized away.
//
// The emitters that instantiate these live in emitters.go (story 2).

import "github.com/Jeagermeister/Apocrypha.TUI/internal/diagnosis"

// diagnosticsSource is the C# DiagnosticId source half (Diagnostics.cs:12).
const diagnosticsSource = "Apocrypha.Games.CreationEngine"

var templateMissingMaster = diagnosis.Template{
	ID:       diagnosticsSource + ": 1",
	Title:    "Missing Master",
	Severity: diagnosis.Error, // C# DiagnosticSeverity.Critical
	Summary:  "{PluginName} requires {MissingMasterPluginName} which is not installed",
	Details: `The mod **{PluginName}** requires **{MissingMasterPluginName}** to function, but **{MissingMasterPluginName}** is not provided by any mods.

This means the plugin can’t find one of its required “master files.” Masters contain important data that other mods depend on—without them, the plugin is left pointing to records that don’t exist.

If you try to launch the game in this state, it won’t start. Bethesda games stop loading when a master is missing to prevent crashes, broken saves, or corrupted load orders.
To fix this, you’ll need to install the missing master before playing.`,
}

var templateMissingMasterIsDisabled = diagnosis.Template{
	ID:       diagnosticsSource + ": 2",
	Title:    "Disabled Master",
	Severity: diagnosis.Error, // C# DiagnosticSeverity.Critical
	Summary:  "{PluginName} requires {MissingMasterPluginName} which is installed in {MissingMasterMod} but is disabled",
	Details: `The mod **{PluginName}** requires **{MissingMasterPluginName}** to function, but it is not provided by any enabled mods. The
mod **{MissingMasterMod}** provides this file, but it is disabled. Enable the mod to fix this issue.

This means the plugin can’t find one of its required “master files.” Masters contain important data that other mods depend on—without them, the plugin is left pointing to records that don’t exist.

If you try to launch the game in this state, it won’t start. Bethesda games stop loading when a master is missing to prevent crashes, broken saves, or corrupted load orders.
To fix this, you’ll need to install the missing master before playing.`,
}

var templateSaveBreaking = diagnosis.Template{
	ID:       diagnosticsSource + ": 3",
	Title:    "Load order change will break existing saves",
	Severity: diagnosis.Warn, // C# DiagnosticSeverity.Warning
	Summary:  "{SaveCount} existing save(s) were made with a different set of plugins ({AddedCount} added, {RemovedCount} removed)",
	Details: `Applying this loadout changes which plugins are loaded, and you have **{SaveCount}** save(s) for this game.

Added: {AddedPlugins}

Removed: {RemovedPlugins}

A Creation Engine save stores every object it knows about by *load order position*, not by name. Adding
or removing a plugin shifts the positions of the plugins after it, so a save written before the change
resolves its objects to the wrong plugins. In practice the game either refuses to load the save or
crashes shortly after you select it.

New games started after applying are unaffected. If you want to keep playing an existing save, restore
the previous set of plugins first — matching the plugins the save was made with is what matters, not
the mods' content.`,
}

// bt is the backtick, which a Go raw-string literal cannot hold (the template
// text cites TOML keys in `code` style).
const bt = "`"

var templateTooManyArchives = diagnosis.Template{
	ID:       diagnosticsSource + ": 4",
	Title:    "Too many archives for the engine",
	Severity: diagnosis.Warn, // C# DiagnosticSeverity.Warning
	Summary:  "{ArchiveCount} archives are loaded by enabled plugins, above the engine's limit of {ArchiveLimit}",
	Details: `Enabled plugins load **{ArchiveCount}** archives, but this engine can only handle **{ArchiveLimit}** at once.

The game will still launch — the failures happen later and look unrelated: purple or garbage textures, missing meshes and sounds, or a crash at the main menu with an access violation deep in texture code. Nothing in the game reports the real cause.

Current state: {CurrentMitigation}

The most effective fix is **Buffout 4** with both of these set in ` + bt + `Data/F4SE/Plugins/Buffout4/config.toml` + bt + `:

- ` + bt + `ArchiveLimit = true` + bt + ` — bypasses the archive ceiling
- ` + bt + `MaxStdIO = 2048` + bt + ` — raises the C-runtime's file-handle cap from its 512 default (2048 is the maximum the old runtime accepts; **larger values crash the game silently on startup**)

Alternatively, disable enough archive-loading mods to get under the limit.

Once both Buffout settings are in place, this warning goes away on its own.`,
}

// createMissingMaster mirrors the generated factory (Diagnostics.cs:14-35):
// mod is the owning group's display name (LoadoutItemGroupReference renders
// as its name), plugin and master are mod keys (ModKey renders verbatim).
func createMissingMaster(mod, pluginName, missingMasterPluginName string) diagnosis.MessageData {
	return diagnosis.MessageData{
		"Mod":                     diagnosis.Text(mod),
		"PluginName":              diagnosis.Text(pluginName),
		"MissingMasterPluginName": diagnosis.Text(missingMasterPluginName),
	}
}

// createMissingMasterIsDisabled mirrors the generated factory
// (Diagnostics.cs:38-61): missingMasterMod is the disabled group's name.
func createMissingMasterIsDisabled(mod, pluginName, missingMasterPluginName, missingMasterMod string) diagnosis.MessageData {
	return diagnosis.MessageData{
		"Mod":                     diagnosis.Text(mod),
		"PluginName":              diagnosis.Text(pluginName),
		"MissingMasterPluginName": diagnosis.Text(missingMasterPluginName),
		"MissingMasterMod":        diagnosis.Text(missingMasterMod),
	}
}

// createSaveBreaking mirrors the generated factory (Diagnostics.cs:64-95):
// addedPlugins/removedPlugins are the pre-rendered name lists.
func createSaveBreaking(saveCount, addedCount, removedCount int, addedPlugins, removedPlugins string) diagnosis.MessageData {
	return diagnosis.MessageData{
		"SaveCount":      diagnosis.Int(saveCount),
		"AddedCount":     diagnosis.Int(addedCount),
		"RemovedCount":   diagnosis.Int(removedCount),
		"AddedPlugins":   diagnosis.Text(addedPlugins),
		"RemovedPlugins": diagnosis.Text(removedPlugins),
	}
}

// createTooManyArchives mirrors the generated factory (Diagnostics.cs:98-127):
// currentMitigation describes the Buffout 4 state (see emitters.go).
func createTooManyArchives(archiveCount, archiveLimit int, currentMitigation string) diagnosis.MessageData {
	return diagnosis.MessageData{
		"ArchiveCount":      diagnosis.Int(archiveCount),
		"ArchiveLimit":      diagnosis.Int(archiveLimit),
		"CurrentMitigation": diagnosis.Text(currentMitigation),
	}
}
