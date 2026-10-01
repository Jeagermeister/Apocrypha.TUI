// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors
//
// Design-review mockup (backlog task 2.0). Fake hand-authored data — no domain
// coupling, no persistence. Numbers and rows exist to exercise layout only.

package main

import (
	"fmt"
	"strings"
)

// ---------- library ----------

type libraryMod struct {
	name      string
	game      string // short name of the game this mod belongs to
	version   string
	size      string
	source    string // nexus | thunderstore | modio | local
	installed int    // number of loadouts using it; 0 = not installed
	desc      string
}

func fakeLibrary() []libraryMod {
	return []libraryMod{
		{"Unofficial Skyrim Special Edition Patch", "Skyrim SE", "4.2.6a", "12 MB", "nexus", 2, "A comprehensive bugfix compilation covering hundreds of issues Bethesda never addressed."},
		{"SkyUI", "Skyrim SE", "5.2", "4 MB", "nexus", 2, "Overhauled interface for keyboard+mouse and gamepad: inventory, crafting, HUD."},
		{"SKSE64", "Skyrim SE", "2.2.6", "900 KB", "local", 2, "The Script Extender for Skyrim SE — required by most complex mods."},
		{"Static Mesh Improvement Mod", "Skyrim SE", "3.1", "45 MB", "nexus", 1, "Improves 15,000+ static meshes with smoother geometry and better UVs."},
		{"Alternate Start - Live Another Life", "Skyrim SE", "4.1.4", "1 MB", "nexus", 1, "New character start options; skip the Helgen cart intro entirely."},
		{"Immersive Citizens - AI Overhaul", "Skyrim SE", "0.4.2", "6 MB", "nexus", 0, "Enhances NPC AI: schedules, reactions to weather, combat behavior."},
		{"A Quality World Map", "Skyrim SE", "8.4", "8 MB", "nexus", 1, "High-quality world map textures with clearly visible roads."},
		{"Relationship Dialogue Overhaul", "Skyrim SE", "1.2", "200 KB", "nexus", 1, "Restores ~5,000 cut dialogue lines for followers and spouses."},
		{"Cutting Room Floor", "Skyrim SE", "2.0.4", "400 KB", "nexus", 1, "Restores content cut from the game: scenes, items, quests."},
		{"Ordinator - Perks of Skyrim", "Skyrim SE", "9.3.1", "15 MB", "nexus", 0, "Overhauls the perk trees with 400+ new perks and synergies."},
		{"Apocalypse - Magic of Skyrim", "Skyrim SE", "9.3", "10 MB", "nexus", 0, "Adds 155 new balanced spells with unique effects."},
		{"Campfire - Complete Camping System", "Skyrim SE", "1.9", "3 MB", "nexus", 1, "Feature-rich camping: fires, tents, bedrolls, wet/cold mechanics."},
		{"Frostfall - Hypothermia Camping Survival", "Skyrim SE", "3.3", "5 MB", "nexus", 1, "Exposure-based survival: cold, hypothermia, weather awareness."},
		{"Trade and Barter", "Skyrim SE", "5.3", "300 KB", "nexus", 0, "Merchant and economy tweaks; sell any item to any vendor type."},
		{"FNIS Behavior", "Skyrim SE", "7.6", "2 MB", "nexus", 1, "Animation engine required by most animation mods."},
		{"Bijin Warmaidens", "Skyrim SE", "4.1", "70 MB", "nexus", 0, "NPC appearance overhaul for 60+ female characters."},
		{"Unofficial Fallout 4 Patch", "Fallout 4", "2.1.3", "18 MB", "nexus", 1, "Comprehensive bugfix compilation for the Commonwealth."},
		{"Workshop Framework", "Fallout 4", "3.2", "2 MB", "nexus", 1, "Fixes and extends settlement workshop mechanics."},
		{"AWKCR", "Fallout 4", "8.1", "25 MB", "nexus", 0, "Armorsmith Workbench Combined Keywords Resource — craft and modify any armor."},
		{"F4SE", "Fallout 4", "0.6.23", "1 MB", "local", 1, "Fallout 4 Script Extender — required by most complex mods."},
		{"BepInEx Pack", "Lethal Company", "5.4.2100", "6 MB", "thunderstore", 1, "BepInEx modding framework for Unity games."},
		{"LethalLib", "Lethal Company", "0.14.0", "500 KB", "thunderstore", 1, "Library for registering custom content in Lethal Company."},
		{"TooManyEmotes", "Lethal Company", "2.1.2", "3 MB", "thunderstore", 1, "Adds 200+ emotes for players and NPCs."},
		{"BiggerLobby", "Lethal Company", "1.4.3", "200 KB", "thunderstore", 0, "Raises the lobby player cap with shared audio channels."},
	}
}

// ---------- loadouts / games ----------

type loMod struct {
	name    string
	version string
	enabled bool
	base    bool // enabled-state at last apply — pending = enabled != base
}

func (l loMod) isPending() bool { return l.enabled != l.base }

type loadout struct {
	name        string
	lastApplied string
	rev         int
	mods        []loMod
}

func (l *loadout) pendingCount() int {
	n := 0
	for _, md := range l.mods {
		if md.isPending() {
			n++
		}
	}
	return n
}

func (l *loadout) enabledCount() int {
	n := 0
	for _, md := range l.mods {
		if md.enabled {
			n++
		}
	}
	return n
}

func mkMods(picks []int, off []bool, lib []libraryMod) []loMod {
	out := make([]loMod, 0, len(picks))
	for i, p := range picks {
		en := true
		if i < len(off) {
			en = !off[i]
		}
		out = append(out, loMod{name: lib[p].name, version: lib[p].version, enabled: en, base: en})
	}
	return out
}

type game struct {
	name     string
	short    string
	store    string
	appid    string
	path     string
	proton   string
	managed  bool
	applied  int // index into loadouts of the applied loadout, -1 = none
	loadouts []*loadout
}

func fakeGames() []*game {
	lib := fakeLibrary()
	skyrim := &game{
		name: "Skyrim Special Edition", short: "Skyrim SE", store: "steam", appid: "489830",
		path:    "~/.local/share/Steam/steamapps/common/Skyrim Special Edition",
		proton:  "~/.local/share/Steam/steamapps/compatdata/489830/pfx",
		managed: true, applied: 0,
		loadouts: []*loadout{
			{name: "Vanilla+", lastApplied: "2 minutes ago", rev: 42,
				mods: mkMods([]int{0, 1, 2, 3, 4, 6, 7, 14}, []bool{false, false, true, false, false, false, false, false}, lib)},
			{name: "Modded Madness", lastApplied: "3 days ago", rev: 118,
				mods: mkMods([]int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 14}, []bool{false, false, false, true, false, true, false, false, false, false, false, false, true, false}, lib)},
			{name: "Testing", lastApplied: "never", rev: 4,
				mods: mkMods([]int{2, 9, 10}, nil, lib)},
		},
	}
	// Seed pending (unsynced) changes so the apply flow and warn states are
	// visible on first launch: one queued disable per big loadout.
	skyrim.loadouts[0].mods[2].base = true // Immersive Citizens: disabled, pending
	skyrim.loadouts[1].mods[3].base = true // SMIM: disabled, pending
	fo4 := &game{
		name: "Fallout 4", short: "Fallout 4", store: "steam", appid: "377160",
		path:    "~/.local/share/Steam/steamapps/common/Fallout 4",
		proton:  "~/.local/share/Steam/steamapps/compatdata/377160/pfx",
		managed: true, applied: 0,
		loadouts: []*loadout{
			{name: "Wasteland Reborn", lastApplied: "3 days ago", rev: 33, mods: []loMod{
				{name: "Unofficial Fallout 4 Patch", version: "2.1.3", enabled: true, base: true},
				{name: "Workshop Framework", version: "3.2", enabled: true, base: true},
				{name: "AWKCR", version: "8.1", enabled: false, base: false},
				{name: "F4SE", version: "0.6.23", enabled: true, base: true},
			}},
			{name: "Vanilla", lastApplied: "2 weeks ago", rev: 2, mods: nil},
		},
	}
	lethal := &game{
		name: "Lethal Company", short: "Lethal Company", store: "steam", appid: "1966720",
		path:    "~/.local/share/Steam/steamapps/common/Lethal Company",
		proton:  "~/.local/share/Steam/steamapps/compatdata/1966720/pfx",
		managed: true, applied: 0,
		loadouts: []*loadout{
			{name: "Modded", lastApplied: "1 week ago", rev: 21, mods: []loMod{
				{name: "BepInEx Pack", version: "5.4.2100", enabled: true, base: true},
				{name: "LethalLib", version: "0.14.0", enabled: true, base: true},
				{name: "TooManyEmotes", version: "2.1.2", enabled: true, base: true},
				{name: "BiggerLobby", version: "1.4.3", enabled: false, base: false},
			}},
		},
	}
	bg3 := &game{
		name: "Baldur's Gate 3", short: "Baldur's Gate 3", store: "steam", appid: "1086940",
		path:    "~/.local/share/Steam/steamapps/common/Baldurs Gate 3",
		proton:  "~/.local/share/Steam/steamapps/compatdata/1086940/pfx",
		managed: false, applied: -1,
	}
	return []*game{skyrim, fo4, lethal, bg3}
}

// ---------- downloads ----------

type dlRow struct {
	name  string
	size  string
	pct   float64 // 0..1
	rate  string
	state string // downloading | paused | done
}

func fakeDownloads() []dlRow {
	return []dlRow{
		{"Ordinator - Perks of Skyrim 9.3.1", "15 MB", 0.45, "3.2 MB/s", "downloading"},
		{"Apocalypse - Magic of Skyrim 9.3", "10 MB", 0.62, "—", "paused"},
		{"Static Mesh Improvement Mod 3.1", "45 MB", 1.0, "—", "done"},
	}
}

// ---------- settings ----------

type settingRow struct {
	section string
	name    string
	kind    string // toggle | combo | path
	value   string
	opts    []string
	hint    string
}

func fakeSettings() []settingRow {
	return []settingRow{
		{"General", "Storage location", "path", "/data/apocrypha", nil, "CAS + archives (restart)"},
		{"General", "Max parallel downloads", "combo", "4", []string{"1", "2", "4", "8", "16"}, ""},
		{"General", "Health check sensitivity", "combo", "Normal", []string{"Low", "Normal", "High"}, ""},
		{"General", "Log level", "combo", "info", []string{"debug", "info", "warn", "error"}, "restart"},
		{"General", "Theme", "combo", "dark", []string{"dark", "dracula", "nord", "tokyo night", "monokai", "light"}, "applies immediately"},
		{"Interface", "Use system 7z extractor", "toggle", "on", nil, "falls back to bundled reader"},
		{"Interface", "Register protocol handlers", "toggle", "on", nil, "nxm:// + ror2mm:// via xdg"},
		{"Experimental", "Enable Thunderstore", "toggle", "off", nil, "restart"},
		{"Experimental", "Enable mod.io", "toggle", "off", nil, "restart"},
		{"Advanced", "Show exception dialogs", "toggle", "on", nil, "restart"},
	}
}

// ---------- activity ----------

type activityRow struct {
	icon string
	text string
	when string
	col  string // ok | warn | err | accent | dim
}

func fakeActivity() []activityRow {
	return []activityRow{
		{"✓", "Applied Vanilla+ to Skyrim SE (rev 42)", "2m ago", "ok"},
		{"✓", "Installed SkyUI 5.2 → Vanilla+", "14m ago", "ok"},
		{"⇣", "Downloaded SKSE64 2.2.6", "1h ago", "accent"},
		{"+", "Managed Fallout 4", "3h ago", "dim"},
		{"!", "Frostfall.esp missing master Campfire.esm", "5h ago", "warn"},
		{"✓", "Applied Wasteland Reborn to Fallout 4 (rev 33)", "3d ago", "ok"},
	}
}

// ---------- revisions ----------

type revisionRow struct {
	rev     int
	label   string
	when    string
	changes string
	pending bool
}

func revisionsFor(l *loadout) []revisionRow {
	labels := []string{"enabled SkyUI", "installed SKSE64 2.2.6", "disabled Trade and Barter", "installed Campfire 1.9", "initial revision"}
	whens := []string{"2 minutes ago", "1 hour ago", "yesterday", "3 days ago", "2 weeks ago"}
	changes := []string{"+1", "+4", "−1", "+3 −1", "+128"}
	var rows []revisionRow
	if n := l.pendingCount(); n > 0 {
		rows = append(rows, revisionRow{rev: l.rev + 1, label: "(pending changes)", when: "—", changes: fmt.Sprintf("~%d", n), pending: true})
	}
	for i := 0; i < len(labels) && l.rev-i >= 1; i++ {
		rows = append(rows, revisionRow{rev: l.rev - i, label: labels[i], when: whens[i], changes: changes[i]})
	}
	return rows
}

// ---------- diagnostics (spec: Analysis 03 — severity filters, counts, plaintext details) ----------

type diagRow struct {
	sev    string // error | warn | info
	title  string
	source string
	detail string
}

func fakeDiagnostics() []diagRow {
	return []diagRow{
		{"error", "Frostfall.esp missing master Campfire.esm", "Frostfall - Hypothermia Camping Survival",
			"The plugin Frostfall.esp requires Campfire.esm to be loaded, but Campfire is disabled in this loadout.\n\nEnable Campfire - Complete Camping System, or remove Frostfall.\n\nAffected files:\n  Data/Frostfall.esp\n  Data/Campfire.esm (missing dependency)"},
		{"error", "Executable in use — cannot sync", "Skyrim Special Edition",
			"TESV.exe (via Proton) is currently running. Apply is blocked until the game exits.\n\nClose the game and press F9 again."},
		{"warn", "2 mods modify the same file", "Vanilla+",
			"Both Static Mesh Improvement Mod and A Quality World Map write:\n  Data/textures/worldspace/map.dds\n\nSMIM currently wins by priority. Open Rules → Conflicts to reorder."},
		{"warn", "Mod installed outside any collection", "Ordinator - Perks of Skyrim",
			"This item lives in the loadout root. Consider moving it into a collection for easier updates."},
		{"warn", "Game version unknown", "Fallout 4",
			"The installed game version could not be matched against the hash database.\nRun Recognize from the Apply footer, or check depotcache indexing."},
		{"info", "SKSE64 is up to date (2.2.6)", "SKSE64", "Local version matches the latest known release."},
		{"info", "Loadout applied 2 minutes ago", "Vanilla+", "Disk state matches revision 42. No pending changes besides the queued toggle."},
		{"info", "12 external changes ingested since last apply", "Skyrim Special Edition",
			"Files modified outside Apocrypha were backed up to the CAS and recorded as external changes.\nReview them under Game → External Changes before the next apply."},
	}
}

// ---------- apply-diff file tree (spec: Analysis 03 §b12 ApplyDiffPage / DiffTreeViewModel) ----------

type diffNode struct {
	name  string
	dir   bool
	state rune // '+' add, '−' remove, '~' replace
	size  string
	depth int
}

func fakeDiffTree() []diffNode {
	return []diffNode{
		{"Data", true, '~', "", 0},
		{"meshes", true, '~', "", 1},
		{"clutter", true, '~', "", 2},
		{"steelhelmet.nif", false, '~', "82 KB", 3},
		{"ironhelm.nif", false, '~', "76 KB", 3},
		{"Immersive Citizens", true, '−', "", 1},
		{"iCAI_overrides.esp", false, '−', "1.2 MB", 2},
		{"iCAI_data.pex", false, '−', "340 KB", 2},
		{"Ordinator", true, '+', "", 1},
		{"Ordinator.esm", false, '+', "2.4 MB", 2},
		{"perks_interface.swf", false, '+', "118 KB", 2},
		{"textures", true, '~', "", 1},
		{"worldspace", true, '~', "", 2},
		{"map.dds", false, '~', "4.1 MB", 3},
		{"SKSE", true, '+', "", 0},
		{"Plugins", true, '+', "", 1},
		{"fiss.cfg", false, '+', "1 KB", 2},
	}
}

// ---------- jobs panel (spec: Plan 02 §4 — IJobMonitor progress surface) ----------

type jobRow struct {
	name  string
	kind  string // download | sync | install | index
	pct   float64
	rate  string
	eta   string
	state string // running | paused | done | failed
}

func fakeJobs() []jobRow {
	return []jobRow{
		{"Ordinator - Perks of Skyrim 9.3.1", "download", 0.45, "3.2 MB/s", "3s", "running"},
		{"Apocalypse - Magic of Skyrim 9.3", "download", 0.62, "—", "—", "paused"},
		{"Apply Vanilla+ → Skyrim SE", "sync", 0.78, "—", "1s", "running"},
		{"Index Fallout 4 game files", "index", 1.0, "—", "—", "done"},
		{"Install SkyUI → Vanilla+", "install", 1.0, "—", "—", "done"},
		{"Fetch Nexus update feed", "download", 0.0, "—", "—", "failed"},
	}
}

// ---------- message log (spec: Plan 02 §4 — ctrl+L, fed by in-app event bus) ----------

type msgRow struct {
	when string
	sev  string // ok | warn | err | info
	text string
}

func fakeMessages() []msgRow {
	return []msgRow{
		{"14:02:11", "ok", "Applied Vanilla+ to Skyrim SE (rev 42) — 8 files changed"},
		{"14:01:58", "info", "sync: backed up 8 game files to CAS (12.4 MB)"},
		{"14:01:40", "info", "cli: loadout synchronize --id vanilla-plus (via IPC)"},
		{"13:58:02", "warn", "diagnostic: Frostfall.esp missing master Campfire.esm"},
		{"13:47:19", "ok", "Installed SkyUI 5.2 → Vanilla+ (revision 41)"},
		{"13:46:55", "info", "download: SKSE64-2.2.6.7z complete (900 KB, verified sha256)"},
		{"13:40:08", "err", "download: Nexus update feed — 429 rate limited, retry in 60s"},
		{"13:32:44", "info", "oauth: session refreshed (expires in 24h)"},
		{"13:30:01", "info", "nxm:// protocol handler registered for this install path"},
		{"13:29:58", "ok", "Welcome to Apocrypha — storage at /data/apocrypha (412 GB free)"},
	}
}

// ---------- FOMOD wizard (spec: Analysis 03 §b6 / Analysis 04 §3.3 — IGuidedInstaller step-walker) ----------

type fomodOpt struct {
	name     string
	desc     string
	required bool // locked-checked, cannot be toggled
	checked  bool
}

type fomodGroup struct {
	name string
	kind string // radio | check
	opts []fomodOpt
}

type fomodStep struct {
	title  string
	groups []fomodGroup
}

func fakeFomod() []fomodStep {
	return []fomodStep{
		{title: "Installation Type", groups: []fomodGroup{
			{name: "Choose a preset", kind: "radio", opts: []fomodOpt{
				{name: "Default (recommended)", desc: "Balanced appearance overhaul — works with most setups.", checked: true},
				{name: "Vanilla styles", desc: "Keeps stock face geometry; only textures are replaced."},
				{name: "Custom", desc: "Pick individual components on the next step."},
			}},
		}},
		{title: "Components", groups: []fomodGroup{
			{name: "Core", kind: "check", opts: []fomodOpt{
				{name: "Core files", desc: "Base textures and meshes. Cannot be skipped.", required: true, checked: true},
			}},
			{name: "Appearance", kind: "check", opts: []fomodOpt{
				{name: "Hair replacer", desc: "Replaces female hair meshes with higher-poly variants.", checked: true},
				{name: "Makeup overhaul", desc: "New makeup textures for all races."},
				{name: "Freckles", desc: "Adds high-resolution freckle overlays."},
			}},
			{name: "Compatibility", kind: "radio", opts: []fomodOpt{
				{name: "None", desc: "No compatibility patches.", checked: true},
				{name: "USSEP patch", desc: "Recommended if you run the Unofficial Patch."},
			}},
		}},
		{title: "Confirm", groups: []fomodGroup{
			{name: "Summary", kind: "check", opts: []fomodOpt{
				{name: "Install 42 files (68 MB) into Vanilla+", desc: "Existing files are backed up to the CAS before any change.", required: true, checked: true},
			}},
		}},
	}
}

// Library mods whose Install action routes through the FOMOD wizard (mockup flag).
var fomodMods = map[string]bool{
	"Bijin Warmaidens":                         true,
	"Campfire - Complete Camping System":       true,
	"Frostfall - Hypothermia Camping Survival": true,
}

func (md libraryMod) isFomod() bool { return fomodMods[md.name] }

// ---------- collection install wizard (spec: Analysis 03 §b8 — required/optional, manual MD5 verify) ----------

type collItem struct {
	name     string
	size     string
	source   string // nexus | external | manual
	required bool
	status   string // queued | downloading | downloaded | manual | installing | installed | failed
	pct      float64
}

func fakeCollection() (title, author string, desc string, items []collItem) {
	return "Curated Vanilla+", "Jaeger", "A hand-picked stability-first collection: bugfixes, UI, and light visuals.", []collItem{
		{"Unofficial Skyrim Special Edition Patch", "12 MB", "nexus", true, "downloaded", 1},
		{"SkyUI", "4 MB", "nexus", true, "installed", 1},
		{"SKSE64", "900 KB", "external", true, "manual", 0},
		{"Static Mesh Improvement Mod", "45 MB", "nexus", true, "downloading", 0.34},
		{"A Quality World Map", "8 MB", "nexus", true, "queued", 0},
		{"Ordinator - Perks of Skyrim", "15 MB", "nexus", false, "queued", 0},
		{"Apocalypse - Magic of Skyrim", "10 MB", "nexus", false, "queued", 0},
		{"Bijin Warmaidens", "70 MB", "nexus", false, "queued", 0},
	}
}

// ---------- load order & file conflicts (spec: Analysis 03 §b13 — move keys → resolver calls) ----------

type pluginRow struct {
	name string
	kind string // esm | esp | esl
	mod  string
}

func fakeLoadOrder() []pluginRow {
	return []pluginRow{
		{"Skyrim.esm", "esm", "(game)"},
		{"Update.esm", "esm", "(game)"},
		{"Dawnguard.esm", "esm", "(game)"},
		{"HearthFires.esm", "esm", "(game)"},
		{"Dragonborn.esm", "esm", "(game)"},
		{"Unofficial Skyrim Special Edition Patch.esp", "esp", "USSEP"},
		{"SkyUI.esp", "esp", "SkyUI"},
		{"SMIM-SE-MergedAll.esp", "esp", "Static Mesh Improvement Mod"},
		{"A Quality World Map.esp", "esp", "A Quality World Map"},
		{"iCAI_overrides.esp", "esp", "Immersive Citizens"},
	}
}

type conflictRow struct {
	path string
	// mods in priority order: first wins (ResolveFileConflicts semantics)
	mods  []string
	files int
}

func fakeConflicts() []conflictRow {
	return []conflictRow{
		{"Data/textures/worldspace/map.dds", []string{"Static Mesh Improvement Mod", "A Quality World Map"}, 1},
		{"Data/meshes/clutter/steelhelmet.nif", []string{"Static Mesh Improvement Mod", "Bijin Warmaidens"}, 3},
		{"Data/interface/inventory.swf", []string{"SkyUI", "Immersive Citizens"}, 1},
		{"Data/scripts/frostfall.pex", []string{"Frostfall", "Campfire"}, 12},
	}
}

// ---------- library collections tab + collection detail (spec: Analysis 03 pages 39/41) ----------

type collEntry struct {
	name      string
	game      string
	rev       int
	mods      int
	optional  int
	size      string
	status    string // installed | update available | downloaded
	endorse   string
	downloads string
	rating    string
	desc      string
}

func fakeCollections() []collEntry {
	return []collEntry{
		{"Curated Vanilla+", "Skyrim SE", 17, 5, 3, "76 MB", "update available", "412", "8.9K", "94%",
			"A hand-picked stability-first collection: bugfixes, UI, and light visuals. No gameplay overhauls."},
		{"Wasteland Reborn Essentials", "Fallout 4", 4, 4, 0, "46 MB", "installed", "88", "2.1K", "91%",
			"The essentials for a clean modded Commonwealth: UF4P, Workshop Framework, F4SE."},
	}
}

// ---------- group files + external changes (spec: Analysis 03 page 45; D-UI-10 $EDITOR handoff) ----------

func fakeGroupFiles(modName string) []diffNode {
	return []diffNode{
		{modName, true, ' ', "", 0},
		{"Data", true, ' ', "", 1},
		{"meshes", true, ' ', "", 2},
		{"steelhelmet.nif", false, ' ', "82 KB", 3},
		{"ironhelm.nif", false, ' ', "76 KB", 3},
		{"textures", true, ' ', "", 2},
		{"armor", true, ' ', "", 3},
		{"steel_d.dds", false, ' ', "2.1 MB", 4},
		{"steel_n.dds", false, ' ', "1.8 MB", 4},
		{modName + ".ini", false, ' ', "1 KB", 1},
	}
}

type extChangeRow struct {
	path   string
	change string // modified | added | deleted
	when   string
	size   string
}

func fakeExternalChanges() []extChangeRow {
	return []extChangeRow{
		{"Data/Skyrim.ini", "modified", "2 hours ago", "4 KB"},
		{"Data/SkyrimPrefs.ini", "modified", "2 hours ago", "9 KB"},
		{"Data/meshes/actor/dragon/dragon_skeleton.nif", "modified", "yesterday", "410 KB"},
		{"Data/screenshots/20260928_141201.png", "added", "2 days ago", "2.2 MB"},
		{"Data/old_save_backup.esp", "deleted", "3 days ago", "—"},
		{"skse64_steam_loader.dll", "modified", "4 days ago", "180 KB"},
	}
}

// fakeFilePreview returns plausible read-only preview lines for a file.
func fakeFilePreview(name string) []string {
	if strings.HasSuffix(name, ".ini") {
		return []string{
			"[General]",
			"sLanguage=ENGLISH",
			"uGridsToLoad=5",
			"[Display]",
			"iMaxAnisotropy=16",
			"fShadowDistance=3000.0",
			"",
			"… 142 lines total — full edit via $EDITOR (D-UI-10)",
		}
	}
	if strings.HasSuffix(name, ".swf") || strings.HasSuffix(name, ".nif") ||
		strings.HasSuffix(name, ".dds") || strings.HasSuffix(name, ".pex") {
		return []string{
			"(binary file — no text preview)",
			"",
			"sha256 3f2a9c41…b03a77 · stored in CAS",
			"Open in $EDITOR is not offered for binary files.",
		}
	}
	return []string{
		"(text file preview)",
		"",
		"… content rendered read-only; edit via $EDITOR (D-UI-10)",
	}
}
