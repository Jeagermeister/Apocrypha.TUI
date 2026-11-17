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

import (
	"maps"
	"strings"
)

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
	// NexusDomain is the site's human-friendly game id used in nxm:// links
	// and REST paths (e.g. "nomanssky"). Empty = not on Nexus.
	NexusDomain string
	// InstallTargets are the declarative folder targets the generic
	// pattern-match installer consumes (spec: Sdk/Games/InstallFolderTarget.cs
	// + Games.Generic/Installers/GenericPatternMatchInstaller.cs). Empty means
	// the game needs a game-specific installer that has not landed yet; the
	// install chain then reports "no installer supports this item".
	InstallTargets []InstallTarget
	// PluginRoutes are the BepInEx ecosystem schema's install rules (route,
	// extension filters, default flag) consumed by the plugin-router
	// installer. Only BepInEx-family games carry them.
	PluginRoutes []PluginRoute
	// GameWrittenPaths are slash-relative prefixes the GAME itself writes
	// during runs (settings, logs). D46 (backlog 7.7): their drift is
	// authoritative external state — switches adopt it ("game wins") and
	// never delete or overwrite these files.
	GameWrittenPaths []string
	// AppDataDir / PreferencesDir are the per-user folder names for the
	// Creation Engine locations (spec: SkyrimSE.cs:89-98, Fallout4.cs:97-105;
	// the GOG Preferences postfix " GOG" is applied at resolution time).
	AppDataDir     string
	PreferencesDir string
	// PluginsFile is the load-order file name inside AppData
	// (spec: SkyrimSE.cs:126, Fallout4KnownPaths.PluginsFile).
	PluginsFile string
	// DlcListFile + KnownDlc are FO4's DLC manifest (spec:
	// Fallout4KnownPaths.cs:20-36): the main menu walks it for DLC banners —
	// a stray entry crashes the menu. Empty = not managed (SkyrimSE ships
	// none).
	DlcListFile string
	KnownDlc    []string
	// MaxGeneralArchives is the engine archive cap (FO4: 256 — spec:
	// Fallout4.cs:137-141: 334 archives ⇒ main-menu access violations).
	MaxGeneralArchives int
	// ScriptExtender is the loader exe preferred at launch when present
	// (spec: KnownPaths.SKSE64Loader / F4SELoader).
	ScriptExtender string
	// StopPattern is the harvested StopPatternInstaller config (spec:
	// StopPatternInstaller.cs:45-105, values from SkyrimSE.cs:77-85 /
	// Fallout4.cs:77-93).
	StopPattern *StopPatternConfig
	// ModuleRoots is the module-folder install config for games whose mods
	// are folders rooted at a manifest file (Bannerlord's SubModule.xml).
	// When set, the module-root installer runs before the generic fallback.
	ModuleRoots *ModuleRootConfig
	// IgnoredBackupPaths are slash-relative paths or folder prefixes the
	// backup never ingests (spec: BannerlordLoadoutSynchronizer.cs:45-75):
	// base modules and runtime-generated files restore from the store or
	// reappear on the next run. Match is case-insensitive.
	IgnoredBackupPaths []string
	// ForceBackupFiles are file names that stay backed up even under an
	// IgnoredBackupPaths prefix (spec: ForceBackupList :79-82 — base-module
	// manifests feed diagnostics).
	ForceBackupFiles []string
}

// StopPatternConfig is the harvested StopPatternInstaller configuration
// (spec: StopPatternInstaller.cs:45-105).
type StopPatternConfig struct {
	DataFolderName string   // "Data"
	GameAliases    []string // game-folder names that map to the game root
	TopLevelDirs   []string // Data's top-level folders (CommonTopLevelFolders)
	StopPatterns   []string // extra regexes that mark the Data root
	EngineFiles    []string // regexes for files that belong at the game root
}

// ModuleRootConfig drives the module-root installer: each mod is a folder
// that holds Manifest at its root and installs under Destination/<folder>
// (spec: BannerlordModInstaller.cs:45-65,179-204 — SubModule.xml search).
type ModuleRootConfig struct {
	// Manifest is the module marker file name (Bannerlord: "SubModule.xml").
	Manifest string
	// Destination is the game-root-relative folder that holds the modules
	// (Bannerlord: "Modules").
	Destination string
}

// CommonTopLevelFolders are Data's top-level folders for the stop-pattern
// installer (spec: KnownPaths.cs:49-70 — verbatim).
var CommonTopLevelFolders = []string{
	"asi", "calientetools", "distantlod", "facegen", "fonts", "interface",
	"lodsettings", "lsdata", "menus", "meshes", "music", "scripts", "shaders",
	"sound", "strings", "textures", "tools", "trees", "video",
}

// PluginRoute is one BepInEx install rule from the harvested ecosystem schema
// (route + the extensions that belong there + whether it is the fallback).
type PluginRoute struct {
	Route      string
	Extensions []string
	Default    bool
}

// InstallTarget is the Go form of the C# InstallFolderTarget: where simple
// archives land and how their folder/file names are recognized.
type InstallTarget struct {
	// Destination is the game-root-relative destination folder
	// (DestinationGamePath).
	Destination string
	// WholeArchive installs the archive's full file tree under Destination,
	// preserving every relative path (NMS 5.50+ loose-file mods). The match
	// heuristics below are skipped and installation is deny-list: everything
	// outside FileExtensionsToDiscard/SubPathsToDiscard ships, so asset mods
	// (.dds/.pc/…) install whole (backlog 3.8). KnownValidFileExtensions is
	// not consulted for whole-archive targets.
	WholeArchive bool
	// KnownSourceFolderNames are archive folder paths that map directly to
	// Destination (e.g. "Data", "GAMEDATA/MODS"). Matching is by normalized
	// path suffix so a wrapper folder around the mod still resolves.
	KnownSourceFolderNames []string
	// Names are first-level subfolder names under Destination used to
	// recognize a mod root (e.g. "Textures", "Meshes").
	Names []string
	// KnownValidFileExtensions are file extensions that identify a direct
	// child of Destination (e.g. ".esp", ".pak").
	KnownValidFileExtensions []string
	// SubPathsToDiscard are target-relative paths dropped on install.
	SubPathsToDiscard []string
	// FileExtensionsToDiscard are extensions dropped on install.
	FileExtensionsToDiscard []string
	// ObsoleteFileExtensions maps file extensions that make an archive
	// un-installable for this game to the explanation surfaced in the
	// refusal (e.g. NMS ".pak" → the pre-5.50 format note). Files with these
	// extensions never install; if the matched tree contains any, the
	// installer refuses the whole item instead of half-installing
	// (backlog 3.8). Keys are lowercase with the leading dot.
	ObsoleteFileExtensions map[string]string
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
		ID:             "CreationEngine.SkyrimSE", // spec: SkyrimSE.cs:30
		NexusDomain:    "skyrimspecialedition",
		DisplayName:    "Skyrim Special Edition", // spec: SkyrimSE.cs:31
		NexusGameID:    1704,                     // spec: SkyrimSE.cs:32
		Module:         ModuleBethesda,
		SteamAppIDs:    []int{489830}, // spec: SkyrimSE.cs:36
		PrimaryFile:    "SkyrimSE.exe",
		InstallTargets: []InstallTarget{bethesdaDataTarget()},
		// Locations (spec: SkyrimSE.cs:89-98): AppData = LocalAppData/
		// "Skyrim Special Edition"; Preferences = MyGamesOrFallback/
		// "Skyrim Special Edition" with a " GOG" postfix for GOG installs.
		AppDataDir:     "Skyrim Special Edition",
		PreferencesDir: "Skyrim Special Edition",
		PluginsFile:    "Plugins.txt", // spec: SkyrimSE.cs:126
		// No DLC manifest: SkyrimSE ships the interface defaults
		// (spec: ICreationEngineGame.cs:25-30).
		ScriptExtender: "skse64_loader.exe", // spec: KnownPaths.cs:12
		StopPattern: &StopPatternConfig{ // spec: SkyrimSE.cs:77-85
			DataFolderName: "Data",
			GameAliases:    []string{"Skyrim Special Edition", "SkyrimSE", "SSE"},
			TopLevelDirs:   CommonTopLevelFolders,
			StopPatterns:   []string{"(^|/)skse(/|$)"},
			EngineFiles:    []string{`skse64_loader\.exe`, `skse64_.*\.dll`},
		},
	},
	{
		ID:             "CreationEngine.Fallout4", // spec: Fallout4.cs:30
		NexusDomain:    "fallout4",
		DisplayName:    "Fallout 4", // spec: Fallout4.cs:31
		NexusGameID:    1151,        // spec: Fallout4.cs:32
		Module:         ModuleBethesda,
		SteamAppIDs:    []int{377160},  // spec: Fallout4.cs:36
		PrimaryFile:    "Fallout4.exe", // spec: Fallout4.cs:107
		InstallTargets: []InstallTarget{bethesdaDataTarget()},
		AppDataDir:     "Fallout4", // spec: Fallout4.cs:97-105
		PreferencesDir: "Fallout4",
		PluginsFile:    "plugins.txt", // spec: Fallout4KnownPaths.cs:8
		DlcListFile:    "DLCList.txt", // spec: Fallout4KnownPaths.cs:14
		// The six official DLC in release order (spec: Fallout4KnownPaths.cs
		// :20-36) — also the order of the main-menu DLC banners; a stray
		// entry makes the menu walk a nonexistent banner texture and crash.
		KnownDlc: []string{
			"DLCRobot.esm", "DLCworkshop01.esm", "DLCCoast.esm",
			"DLCworkshop02.esm", "DLCworkshop03.esm", "DLCNukaWorld.esm",
		},
		MaxGeneralArchives: 256,               // spec: Fallout4.cs:137-141 (334 ⇒ menu crashes)
		ScriptExtender:     "f4se_loader.exe", // spec: KnownPaths.cs:13
		StopPattern: &StopPatternConfig{ // spec: Fallout4.cs:77-93
			DataFolderName: "Data",
			GameAliases:    []string{"Fallout 4", "Fallout4", "FO4", "F4"},
			TopLevelDirs:   CommonTopLevelFolders,
			StopPatterns:   []string{"(^|/)f4se(/|$)"},
			EngineFiles: []string{
				`f4se_loader\.exe`, `f4se_.*\.dll`, // F4SE
				`winhttp\.dll`, `xSE\ PluginPreloader\.xml`, // preloader (new)
				`IpHlpAPI\.dll`, // preloader (old)
			},
		},
	},
	{
		// D17: REDengine 4. Future module work: REDmod load-order variety
		// (SortOrder.cs:37-40 cites RedMod as the canonical example) and
		// the `archive/pc/mod` loose-archive convention. Upstream NMA's
		// Cyberpunk support was still "in development" at fork time
		// (nexus-mods.github.io/NexusMods.App/users/games/Cyberpunk2077).
		ID:          "RedEngine.Cyberpunk2077",
		NexusDomain: "cyberpunk2077",
		DisplayName: "Cyberpunk 2077",
		NexusGameID: 3333, // verified: nexusmods.com/games/cyberpunk2077 tile
		Module:      ModuleGeneric,
		SteamAppIDs: []int{1091500},
		PrimaryFile: "bin/x64/Cyberpunk2077.exe", // verify against install (D17 note)
		InstallTargets: []InstallTarget{{
			Destination:              "archive/pc/mod",
			KnownSourceFolderNames:   []string{"archive/pc/mod"},
			KnownValidFileExtensions: []string{".archive"},
		}},
	},
	{
		// D17: Hello Games proprietary engine. Future module work: the
		// post-5.50 loose-file mod convention — mods live in
		// `GAMEDATA/MODS/` (the root MODS/ and GAMEDATA/PCBANKS/MODS/
		// folders are DEPRECATED traps that silently load nothing —
		// nexusmods.com/nomanssky/articles/120).
		ID:          "HelloGames.NoMansSky",
		NexusDomain: "nomanssky",
		DisplayName: "No Man's Sky",
		NexusGameID: 1634, // verified: nexusmods.com/games/nomanssky tile
		Module:      ModuleGeneric,
		SteamAppIDs: []int{275850},
		PrimaryFile: "Binaries/NMS.exe", // exe lives in Binaries/ (verify per D17 note)
		// The game rewrites its settings and log during runs (D46/7.7):
		// switches must adopt them, never delete or clobber them.
		GameWrittenPaths: []string{"Binaries/SETTINGS", "GAMEDATA/FullLog.txt"},
		// NMS 5.50+ loads loose .MBIN/.EXML files under GAMEDATA/MODS and no
		// longer needs .pak repacking. Only GAMEDATA/MODS is live; the root
		// MODS/ and GAMEDATA/PCBANKS/MODS/ folders are deprecated traps.
		// Install is deny-list (backlog 3.8): asset mods (.dds/.pc) install
		// whole; Lua/AMUMSS sources and readmes are archive material, not
		// game files, and are dropped.
		InstallTargets: []InstallTarget{{
			Destination:              "GAMEDATA/MODS",
			WholeArchive:             true,
			KnownValidFileExtensions: []string{".exml", ".mbin", ".mxml"},
			SubPathsToDiscard:        []string{"__MACOSX"},
			FileExtensionsToDiscard:  []string{".lua", ".txt", ".md", ".png", ".jpg", ".jpeg"},
			// .pak never installs: the format died with the 2025 Worlds
			// update. Shipping one makes the whole mod unusable, so its
			// presence refuses the archive (never half-install).
			ObsoleteFileExtensions: map[string]string{
				".pak": "obsolete pre-5.50 format: No Man's Sky dropped .pak support in the 2025 Worlds update — the mod must be rebuilt from source (AMUMSS + current MBINCompiler) as loose .MBIN/.EXML",
			},
		}},
	},
	{
		// D17: TaleWorlds native engine, .NET-based; BLSE extends modding.
		// Upstream reference: nexus-mods.github.io/NexusMods.App/developers/
		// games/0004-MountAndBlade2Bannerlord (Steam 261550, GOG
		// 1802539526/1564781494, "Modding is supported out of the box" —
		// its launcher has basic built-in mod ordering; owner accepted it
		// as a partial exception to the no-built-in-manager criterion).
		ID:          "TaleWorlds.Bannerlord",
		NexusDomain: "mountandblade2bannerlord",
		DisplayName: "Mount & Blade II: Bannerlord",
		NexusGameID: 3174, // verified: nexusmods.com/games/mountandblade2bannerlord tile
		Module:      ModuleGeneric,
		SteamAppIDs: []int{261550},                                                     // spec: NMA dev docs 0004-MountAndBlade2Bannerlord
		PrimaryFile: "bin/Win64_Shipping_Client/TaleWorlds.MountAndBlade.Launcher.exe", // check per D17 note
		// Mods are module folders under Modules/, each rooted at a
		// SubModule.xml (spec: BannerlordModInstaller.cs:179-204). Workshop
		// mods live outside the game folder and stay Steam's to manage.
		ModuleRoots: &ModuleRootConfig{
			Manifest:    "SubModule.xml",
			Destination: "Modules",
		},
		// Backup skips the base modules and runtime-generated files (spec:
		// BannerlordLoadoutSynchronizer.cs:54-75,19-22); NavalDLC is the War
		// Sails module (checked on the 2026-11-16 install). Manifests stay
		// backed up for diagnostics (spec: ForceBackupList :79-82).
		IgnoredBackupPaths: []string{
			"Modules/Native", "Modules/SandBoxCore", "Modules/SandBox",
			"Modules/StoryMode", "Modules/CustomBattle", "Modules/BirthAndDeath",
			"Modules/Multiplayer", "Modules/NavalDLC",
			"XmlSchemas", "Sounds", "Shaders", "music", "Icons", "GUI",
			"DigitalCompanion", "Data", "bin/CrashUploader.Publish",
			"bin/Win64_Shipping_Client/imgui.ini",
			"bin/Win64_Shipping_Client/steam_appid.txt",
			"bin/Gaming.Desktop.x64_Shipping_Client/imgui.ini",
			"bin/Gaming.Desktop.x64_Shipping_Client/steam_appid.txt",
		},
		ForceBackupFiles: []string{"SubModule.xml"},
	},
	{
		// D17: Unity → BepInEx family. Confirmed member of the r2mm
		// ecosystem schema (spec: Games.BepInEx/Assets/ecosystem-schema.json
		// key "subnautica"; Below Zero listed separately) — the Phase-3
		// data-driven BepInEx pipeline covers it, incl. ror2mm:// handoff.
		// Native Linux build exists; detection annotates TargetOS per app.
		ID:          "Unity.Subnautica",
		NexusDomain: "subnautica",
		DisplayName: "Subnautica",
		NexusGameID: 1155, // verified: nexusmods.com/games/subnautica tile
		Module:      ModuleBepInEx,
		SteamAppIDs: []int{264710},
		PrimaryFile: "Subnautica.exe", // verify per D17 note
		// BepInEx plugins; the BepInEx pack itself and r2modman routing land
		// with the data-driven BepInEx module (Phase 3).
		InstallTargets: []InstallTarget{{
			Destination:              "BepInEx/plugins",
			KnownSourceFolderNames:   []string{"BepInEx/plugins", "plugins"},
			KnownValidFileExtensions: []string{".dll"},
		}},
		// Ecosystem-schema install rules (5.2): the plugin router honors
		// core/patchers/monomod/config routes and .mm.dll monomod routing.
		PluginRoutes: []PluginRoute{
			{Route: "BepInEx/plugins", Extensions: []string{".dll"}, Default: true},
			{Route: "BepInEx/core"},
			{Route: "BepInEx/patchers"},
			{Route: "BepInEx/monomod", Extensions: []string{".mm.dll"}},
			{Route: "BepInEx/config"},
		},
	},
}

// bethesdaDataTarget is the CreationEngine "Data" target shared by Skyrim SE
// and Fallout 4. The C# modules install FOMOD first and then a StopPattern
// installer; wave 1 has no FOMOD engine yet, so the generic target covers
// archives already rooted at Data/ or at a known Data subfolder.
func bethesdaDataTarget() InstallTarget {
	return InstallTarget{
		Destination:            "Data",
		KnownSourceFolderNames: []string{"Data"},
		Names: []string{
			"Textures", "Meshes", "Interface", "Sound", "Scripts", "Shaders",
			"SKSE", "Seq", "Music", "Video", "Vis", "LODSettings", "MCM",
			"CalienteTools", "Tools", "Source", "Strings", "Programs", "Materials",
		},
		KnownValidFileExtensions: []string{".esp", ".esm", ".esl", ".bsa", ".ba2", ".ini"},
		SubPathsToDiscard:        []string{"fomod", "Fomod", "__MACOSX"},
	}
}

// Registry returns the supported-game definitions (copy-safe: callers must not
// mutate). It is the Go analog of AddSupportedGames (spec: Services.cs:132-141,
// filtered to the D9 Wave-1 scope).
func Registry() []Game {
	out := make([]Game, len(registry))
	copy(out, registry)
	for i := range out {
		// deep-copy the mutable slice fields so callers cannot alias into the
		// package-level registry
		ids := make([]int, len(out[i].SteamAppIDs))
		copy(ids, out[i].SteamAppIDs)
		out[i].SteamAppIDs = ids
		// Value-copy first so scalar fields survive, then clone each
		// slice/map so callers cannot alias into the package registry.
		targets := make([]InstallTarget, len(out[i].InstallTargets))
		for j, t := range out[i].InstallTargets {
			c := t
			c.KnownSourceFolderNames = append([]string(nil), t.KnownSourceFolderNames...)
			c.Names = append([]string(nil), t.Names...)
			c.KnownValidFileExtensions = append([]string(nil), t.KnownValidFileExtensions...)
			c.SubPathsToDiscard = append([]string(nil), t.SubPathsToDiscard...)
			c.FileExtensionsToDiscard = append([]string(nil), t.FileExtensionsToDiscard...)
			if t.ObsoleteFileExtensions != nil {
				c.ObsoleteFileExtensions = maps.Clone(t.ObsoleteFileExtensions)
			}
			targets[j] = c
		}
		out[i].InstallTargets = targets
		out[i].IgnoredBackupPaths = append([]string(nil), out[i].IgnoredBackupPaths...)
		out[i].ForceBackupFiles = append([]string(nil), out[i].ForceBackupFiles...)
		routes := make([]PluginRoute, len(out[i].PluginRoutes))
		for j, r := range out[i].PluginRoutes {
			c := r
			c.Extensions = append([]string(nil), r.Extensions...)
			routes[j] = c
		}
		out[i].PluginRoutes = routes
		if out[i].ModuleRoots != nil {
			mr := *out[i].ModuleRoots
			out[i].ModuleRoots = &mr
		}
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

// ByNexusDomain resolves a registry definition by the site game domain used
// in nxm:// links/REST paths, or nil when unknown.
func ByNexusDomain(domain string) *Game {
	for i := range registry {
		if strings.EqualFold(registry[i].NexusDomain, domain) {
			return &registry[i]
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
