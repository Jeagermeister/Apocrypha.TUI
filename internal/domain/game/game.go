// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

// Package game defines the domain types for statically-known game definitions
// and detected installations.
//
// Game is the IGameData analog (spec: Sdk/Games/IGameData.cs — Analysis 04 §2);
// Installation is the GameLocatorResult analog (spec: Sdk/Games/Locators/
// GameLocatorResult.cs:14-68 — Analysis 04 §2). The registry holds the Wave-1
// supported games (D9: Bethesda first — Skyrim SE / Fallout 4; the generic and
// BepInEx data-driven families land with their modules in Phase 3, Plan 02 §6).
//
// Detection (internal/games/detect) returns ALL fully-installed store apps;
// registry matching annotates which are supported. Unsupported installations
// still surface on the Games screen as detected-but-unmanaged (spec: Analysis
// 03 Games page; wireframes/02-Games.md), mirroring how the C# fork shows
// unrecognized installs instead of hiding them.
package game

// Store identifies a digital storefront (spec: GameStore — Analysis 04 §2).
// Only Steam is in scope for v0.1; GOG/EGS are explicitly out (D10, Plan 02 §6).
type Store string

// Store constants.
const (
	StoreSteam Store = "steam"
)

// Module names the engine family that owns a game's installer chain,
// synchronizer and diagnostics (spec: Plan 02 §2 games table `module` column:
// generic|bethesda|bepinex|…).
type Module string

// Module families (D9 wave plan).
const (
	ModuleBethesda Module = "bethesda"
	ModuleGeneric  Module = "generic"
	ModuleBepInEx  Module = "bepinex"
)

// TargetOS values for an Installation. Linux-native installs report OSLinux;
// Windows games installed under Proton report OSWindows (spec: SteamLocator.cs:70
// — "linuxCompatibilityDataProvider is null ? Platform : OSPlatform.Windows").
type TargetOS string

// Installation target operating systems.
const (
	OSLinux   TargetOS = "linux"
	OSWindows TargetOS = "windows"
)

// Game is a statically-known game definition (IGameData analog).
type Game struct {
	// ID is the stable string identity, e.g. "CreationEngine.SkyrimSE"
	// (spec: SkyrimSE.cs:30 GameId.From).
	ID string
	// DisplayName is the human-readable name (spec: IGameData.DisplayName).
	DisplayName string
	// NexusGameID is the nexusmods.com domain id; 0 = not on Nexus
	// (spec: IGameData.NexusModsGameId).
	NexusGameID int
	// Module is the engine family owning installers/synchronizer (D9).
	Module Module
	// SteamAppIDs are the store identifiers (spec: StoreIdentifiers.SteamAppIds).
	SteamAppIDs []int
	// PrimaryFile is the launch target inside the game directory
	// (spec: GetPrimaryFile — SkyrimSE.cs:73-86, Fallout4.cs:107).
	PrimaryFile string
}

// Installation is one detected install of a game on disk (GameLocatorResult
// analog — spec: GameLocatorResult.cs:14-68).
type Installation struct {
	// Game is the registry match, nil when the app is detected but not
	// supported (see package doc).
	Game *Game
	// Store is the storefront the install came from.
	Store Store
	// StoreID is the store-local identifier (Steam: decimal appid).
	StoreID string
	// Name is the store-reported name (appmanifest "name").
	Name string
	// Path is the absolute installation directory.
	Path string
	// LocatorIDs are the installed depot manifest ids — the game-version
	// identity used by sync/hashdb and the 5.5 local recognizer
	// (spec: SteamLocator.cs:63-65 InstalledDepots → LocatorId).
	LocatorIDs []string
	// TargetOS is OSLinux for native installs, OSWindows under Proton
	// (spec: SteamLocator.cs:70).
	TargetOS TargetOS
	// ProtonPrefix is <library>/steamapps/compatdata/<appid>/pfx when a
	// compatdata dir exists, else "" (spec: SteamLocator.cs:67-68,
	// AppManifest.GetCompatabilityDataDirectoryPath).
	ProtonPrefix string
	// DepotCache is <steam root>/depotcache — global to the Steam install,
	// captured here because it cannot be derived from the game path
	// (spec: SteamLocator.cs:72-74, GameLocatorResult.cs:60-67).
	DepotCache string
	// BuildID is the appmanifest buildid (informational; version identity
	// is LocatorIDs, not BuildID — Analysis 04 §6).
	BuildID string
	// SizeOnDisk is the appmanifest SizeOnDisk in bytes.
	SizeOnDisk uint64
}

// registry holds the supported-game definitions. D9 originally made
// Bethesda wave 1; D17 (2026-10-03, owner-directed) pivoted the roadmap
// focus to games WITHOUT built-in mod management — the Bethesda entries
// stay (module code, tests and fixtures are built around them, and
// managing them is harmless) but no longer drive priorities.
//
// D17 focus games: Cyberpunk 2077, No Man's Sky, Mount & Blade II:
// Bannerlord, Subnautica. All register with their true module family;
// `generic` means "no game-specific intrinsic files or ignored-archive
// rules yet" — the indexer no-ops for it (indexer.ModuleIndexFilter),
// so manage/sync/launch all work today. Nexus ids verified against
// nexusmods.com tile URLs (images/games/v2/<id>/tile.jpg) 2026-10-03.
//
// PrimaryFile values for the D17 games are best-known paths — NONE of
// them is installed on the dev machine yet; verify against a real install
// when 1.7/G1 picks its target (the exe-in-use probe tolerates absence:
// missing file ⇒ not in use).
var registry = []Game{
	{
		ID:          "CreationEngine.SkyrimSE", // spec: SkyrimSE.cs:30
		DisplayName: "Skyrim Special Edition",  // spec: SkyrimSE.cs:31
		NexusGameID: 1704,                      // spec: SkyrimSE.cs:32
		Module:      ModuleBethesda,
		SteamAppIDs: []int{489830}, // spec: SkyrimSE.cs:36
		PrimaryFile: "SkyrimSE.exe",
	},
	{
		ID:          "CreationEngine.Fallout4", // spec: Fallout4.cs:30
		DisplayName: "Fallout 4",               // spec: Fallout4.cs:31
		NexusGameID: 1151,                      // spec: Fallout4.cs:32
		Module:      ModuleBethesda,
		SteamAppIDs: []int{377160},  // spec: Fallout4.cs:36
		PrimaryFile: "Fallout4.exe", // spec: Fallout4.cs:107
	},
	{
		// D17: REDengine 4. Future module work: REDmod load-order variety
		// (SortOrder.cs:37-40 cites RedMod as the canonical example) and
		// the `archive/pc/mod` loose-archive convention. Upstream NMA's
		// Cyberpunk support was still "in development" at fork time
		// (nexus-mods.github.io/NexusMods.App/users/games/Cyberpunk2077).
		ID:          "RedEngine.Cyberpunk2077",
		DisplayName: "Cyberpunk 2077",
		NexusGameID: 3333, // verified: nexusmods.com/games/cyberpunk2077 tile
		Module:      ModuleGeneric,
		SteamAppIDs: []int{1091500},
		PrimaryFile: "bin/x64/Cyberpunk2077.exe", // verify against install (D17 note)
	},
	{
		// D17: Hello Games proprietary engine. Future module work: the
		// post-5.50 loose-file mod convention — mods live in
		// `GAMEDATA/MODS/` (the root MODS/ and GAMEDATA/PCBANKS/MODS/
		// folders are DEPRECATED traps that silently load nothing —
		// nexusmods.com/nomanssky/articles/120).
		ID:          "HelloGames.NoMansSky",
		DisplayName: "No Man's Sky",
		NexusGameID: 1634, // verified: nexusmods.com/games/nomanssky tile
		Module:      ModuleGeneric,
		SteamAppIDs: []int{275850},
		PrimaryFile: "Binaries/NMS.exe", // exe lives in Binaries/ (verify per D17 note)
	},
	{
		// D17: TaleWorlds native engine, .NET-based; BLSE extends modding.
		// Upstream reference: nexus-mods.github.io/NexusMods.App/developers/
		// games/0004-MountAndBlade2Bannerlord (Steam 261550, GOG
		// 1802539526/1564781494, "Modding is supported out of the box" —
		// its launcher has basic built-in mod ordering; owner accepted it
		// as a partial exception to the no-built-in-manager criterion).
		ID:          "TaleWorlds.Bannerlord",
		DisplayName: "Mount & Blade II: Bannerlord",
		NexusGameID: 3174, // verified: nexusmods.com/games/mountandblade2bannerlord tile
		Module:      ModuleGeneric,
		SteamAppIDs: []int{261550},                                                     // spec: NMA dev docs 0004-MountAndBlade2Bannerlord
		PrimaryFile: "bin/Win64_Shipping_Client/TaleWorlds.MountAndBlade.Launcher.exe", // verify per D17 note
	},
	{
		// D17: Unity → BepInEx family. Confirmed member of the r2mm
		// ecosystem schema (spec: Games.BepInEx/Assets/ecosystem-schema.json
		// key "subnautica"; Below Zero listed separately) — the Phase-3
		// data-driven BepInEx pipeline covers it, incl. ror2mm:// handoff.
		// Native Linux build exists; detection annotates TargetOS per app.
		ID:          "Unity.Subnautica",
		DisplayName: "Subnautica",
		NexusGameID: 1155, // verified: nexusmods.com/games/subnautica tile
		Module:      ModuleBepInEx,
		SteamAppIDs: []int{264710},
		PrimaryFile: "Subnautica.exe", // verify per D17 note
	},
}

// Registry returns the supported-game definitions (copy-safe: callers must not
// mutate). It is the Go analog of AddSupportedGames (spec: Services.cs:132-141,
// filtered to the D9 Wave-1 scope).
func Registry() []Game {
	out := make([]Game, len(registry))
	copy(out, registry)
	for i := range out {
		// deep-copy the mutable slice field so callers cannot alias into the
		// package-level registry
		ids := make([]int, len(out[i].SteamAppIDs))
		copy(ids, out[i].SteamAppIDs)
		out[i].SteamAppIDs = ids
	}
	return out
}

// BySteamAppID resolves a Steam appid to its registry definition, or nil when
// the app is not a supported game (spec: SteamLocator.cs:50 registry lookup —
// the C# locator skips unknown apps entirely; the Go detect layer keeps them
// and annotates Game=nil instead, see package doc).
func BySteamAppID(appID int) *Game {
	for i := range registry {
		for _, id := range registry[i].SteamAppIDs {
			if id == appID {
				return &registry[i]
			}
		}
	}
	return nil
}

// ByGameID resolves a registry definition by its stable string id (e.g.
// "CreationEngine.SkyrimSE" — the games.id column), or nil when unknown.
func ByGameID(gameID string) *Game {
	for i := range registry {
		if registry[i].ID == gameID {
			return &registry[i]
		}
	}
	return nil
}
