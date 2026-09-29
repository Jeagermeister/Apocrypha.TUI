# Bethesda (Creation Engine) Stop-Pattern Installer — Harvested Spec

> Harvested 2026-09-28 from the Apocrypha C# reference implementation (GPL-3.0-only).
> Spec cites: `src/Apocrypha.Games.CreationEngine/Installers/StopPatternInstaller.cs`,
> `src/Apocrypha.Games.CreationEngine/KnownPaths.cs`, `KnownCEExtensions.cs`,
> `SkyrimSE/SkyrimSE.cs:77-85`, `Fallout4/Fallout4.cs:77-93`.
> This is the behavioral spec for the Go port (Phase 4.4, backlog item 4.4); port the
> *behavior*, cite this file in `// spec:` comments.

## 1. Purpose

Routes files from a mod archive to either the game's `Data/` folder (default) or the
game root (engine files: script extenders, preloaders), handling the common archive
packaging variations (wrapper folders, nested `Data/`, game-alias folders).

## 2. Per-game configuration

### Skyrim SE (`SkyrimSE.cs:82-83`)
| Field | Value |
|---|---|
| GameAliases | `Skyrim Special Edition`, `SkyrimSE`, `SSE` |
| StopPatterns (extra) | `(^|/)skse(/|$)` |
| EngineFiles | `skse64_loader\.exe`, `skse64_.*\.dll` |

### Fallout 4 (`Fallout4.cs:82-92`)
| Field | Value |
|---|---|
| GameAliases | `Fallout 4`, `Fallout4`, `FO4`, `F4` |
| StopPatterns (extra) | `(^|/)f4se(/|$)` |
| EngineFiles | `f4se_loader\.exe`, `f4se_.*\.dll`, `winhttp\.dll`, `xSE\ PluginPreloader\.xml`, `IpHlpAPI\.dll` |

### Shared defaults (`StopPatternInstaller.cs` property initializers)
| Field | Value |
|---|---|
| DataPath | `{Game}/Data` |
| EnginePath | `{Game}` (root) |
| DataFolderName | `Data` |
| TopLevelDirs | `KnownPaths.CommonTopLevelFolders` (below) |
| PluginLikeExtensions | `.esm`, `.esp`, `.esl` |
| ArchiveLikeExtensions | `.bsa`, `.ba2` |

### CommonTopLevelFolders (`KnownPaths.cs:49-70`)
```
asi, calientetools, distantlod, facegen, fonts, interface, lodsettings, lsdata,
menus, meshes, music, scripts, shaders, sound, strings, textures, tools, trees, video
```

## 3. Regex construction (`Build()`, StopPatternInstaller.cs:120-152)

All patterns are OR-combined into one regex as `(?:p1)|(?:p2)|…`, **case-insensitive**.

Combined **stop patterns** consist of:
1. Plugin extensions: `\.esm$`, `\.esp$`, `\.esl$`
2. Archive extensions: `\.bsa$`, `\.ba2$`
3. Each top-level dir: `(^|/)(<dir>)(/|$)`
4. Each game-specific StopPattern (e.g. `(^|/)skse(/|$)`)

**Engine-files regex**: OR-combination of the EngineFiles list, matched against the
file path *relative to the effective root, after `Data/` stripping*.

> ⚠ **Reference-implementation quirk (do not port):** the C# builds plugin patterns as
> `$"\\{ext}$"` and archive patterns as `$"\\.{ext}$"` where `ext.ToString()` includes
> the leading dot (`new Extension(".esm")`). One of the two therefore compiles to a
> subtly wrong regex in .NET (`\e` is the ESC escape; `\..bsa$` demands an extra char).
> The **intent is unambiguous** — the six extensions above act as stop patterns — and
> the Go port implements the intent, with table-driven tests covering `.esm/.esp/.esl/
> .bsa/.ba2` matching at end-of-path. Flagged here so nobody "fixes" the Go code to
> match a C# bug.

## 4. Effective root prefix (`ComputeEffectiveRootPrefix`, :209-254)

Given all archive file paths, take the distinct set of **first path segments**:

**Exactly one distinct top segment `top`:**
- Case A — `top == "Data"` → root = `top` (step into it)
- Case B — `top` ∈ GameAliases → root = `top`
- `top` ∈ TopLevelDirs → root = *empty* (contents belong directly in Data/)
- Case C — generic wrapper (mod-name folder): root = `top` **iff** any file below it
  matches the combined stop patterns (`FolderLikelyWrapper`), else root = *empty*

**Multiple top segments:**
- A stop pattern matches at-or-below root → root = *empty* (`HasStopPatternAtOrBelow`)
- Else any segment == `Data` → root = `Data`
- Else any segment ∈ GameAliases → that segment
- Else root = *empty*

Then for every file under the root: `rel = StripLeadingData(path.RelativeTo(root))`
(strip one more leading `Data/` if present), and route:
`EngineFiles.IsMatch(rel) ? game-root/Data-path… ` — precisely:
- engine-file match → target = `{Game}/<rel>`
- otherwise → target = `{Game}/Data/<rel>`

Empty archive → installer fails with reason "The provided library archive has no files".
Result: every routed file becomes a loadout file with archive hash+size.

## 5. `My Games` fallback (`KnownPaths.cs:MyGamesOrFallback`)

On Linux, `MyDocuments` resolves to a *relative junk path* when `~/Documents` does not
exist (headless/minimal setups). Fallback: `$HOME/Documents/My Games` — do **not**
create the directory (the synchronizer creates it at first write). Game save/config
locations (`GetLocations`) use this; Proton-prefix games map known paths into the prefix
instead (rooted → primary branch).

## 6. Dogfooding corpus

See `dogfood-corpus.md` (harvested from the C# installer test theories — real Nexus
mods chosen to exercise each packaging edge case).
