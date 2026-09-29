# Bethesda Installer Dogfood Corpus — Harvested

> Harvested 2026-09-28 from `tests/Games/Apocrypha.Games.CreationEngine.Tests/{SkyrimSE,
> Fallout4}/LibraryArchiveInstallerTests.cs` (Apocrypha, GPL-3.0-only). These are
> `[Trait("RequiresNetworking")]` theories in the reference implementation: real Nexus
> mods curated to exercise packaging edge cases. The Go port uses them as the Phase 4.4
> validation corpus (network-lane tests, skipped by default per CI filter conventions)
> and as the manual dogfood list (Risk R2 mitigation).

## Skyrim SE (`CanInstallMod`, modId/fileId on Nexus)

| Mod | modId | fileId | Exercises |
|---|---|---|---|
| SKSE (Steam) | 30379 | 462377 | engine files at root (skse64_loader.exe, dlls) |
| JContainers (SE) | 16495 | 463765 | SKSE plugin layout |
| Nordic Chair | 102400 | 439688 | meshes/textures furniture mod |
| Better Dialogue Controls | 1429 | 11022 | classic simple layout |
| Floating Ash Pile Fix | 63434 | 264466 | scripts-heavy fix mod |
| Misc Voice Consistency Fixes | 135051 | 568516 | sound/voice assets |
| Magic Student (WIChangeLocation04) Quest Fix | 80676 | 340731 | quest patch |
| Lightened Skyrim - Base Object Swapper edition | 111475 | 652709 | BOS-dependent layout |
| Vanilla Purity Patch | 157236 | 659486 | texture replacer |
| Exit Sneak On Sprint | 138669 | 584283 | SKSE plugin |
| Creation Club Item Descriptions | 106048 | 598464 | CC-content interfacing |

### Skyrim SE `CanReadPluginData` (ESP header parsing, Phase 4.4)

| Mod | modId | fileId |
|---|---|---|
| Honeystrand Grove is an Actual Grove | 158433 | 662320 |
| JK's Interiors Patch Collection | 35910 | 549166 |

## Fallout 4 (`CanInstallMod`) — edge-case notes are the C# test comments, verbatim

| Mod | modId | fileId | Edge case (reference comment) |
|---|---|---|---|
| xSE Plugin Preloader F4 | 33946 | 323314 | DLL and INI file in the root folder (winhttp.dll) |
| xSE Plugin Preloader F4 (older) | 33946 | 221778 | DLL with a different name (iphlapi.dll) |
| Shortcut to Curie | 31766 | 129553 | Has a fomod folder, but with no actual fomod installer script, just info.xml |
| Zap Gun -ESL version | 53998 | 217156 | Has BA2/ESL files in a sub-folder named "zapgun" |
| Collective Modding Toolkit | 87907 | 344771 | A tool installed to the Tools folder |
| A StoryWealth - Point Lookout | 60927 | 243052 | Files in a `strings` sub-folder |
| Natural Landscapes - Invisible Dirt Fix | 71554 | 278064 | Folder named "Materials" in root |
| Disk Cache Enabler | 74841 | 290028 | Data folder with top level license files |
| Red Shift PA | 46589 | 188004 | Preview .jpg files in root, ESL/ESPs in sub-folders |
| Fallout 4 Downgrader | 81630 | 364228 | Just an archive with the exe in the root |
| Customizable Character Rim Lighting Settings | 60927 | 343009 | Config folder at root, that puts files into Data/Config |

Reference game version used by the FO4 theory: `1.10.163` (universal game locator).
