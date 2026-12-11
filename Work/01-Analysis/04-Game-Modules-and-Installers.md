# Analysis 04 — Game Modules & Installer Technology

> **Status (2026-09-27, Go-rewrite revision):** this is the **per-game behavior spec** for the Go rewrite — FOMOD engine contract (§3.3), Bethesda/BepInEx/SMAPI specifics, Proton/winhttp handling, depotcache recognition (§6). Game scope is waved per Plan D9; C# code is not reused (fixtures are harvested).

> Source: [Apocrypha](https://github.com/Jeagermeister/Apocrypha). Paths relative to repo root.

## 1. The game module system

### Core contracts
- **`IGame`** (`Abstractions.Games/IGame.cs`) extends `IGameData` + exactly four members: `ILibraryItemInstaller[] LibraryItemInstallers` (installer chain), `IDiagnosticEmitter[] DiagnosticEmitters`, `ILoadoutSynchronizer Synchronizer`, `ISortOrderManager SortOrderManager`.
- **`IGameData`** (`Sdk/Games/IGameData.cs`): `GameId` (string-hashed ulong), `StoreIdentifiers` (Steam/GOG/EGS/Xbox/EA ids), `DisplayName`, optional `NexusModsGameId`, `IconImage`/`TileImage` as **`IStreamFactory`** (raw embedded webp streams — not Avalonia bitmaps), `GetLocations(IFileSystem, GameLocatorResult)` → `ImmutableDictionary<LocationId, AbsolutePath>` (Game/Saves/Preferences/AppData…), `GetPrimaryFile`, `GetLocalVersion`, `GetFallbackCollectionInstallDirectory`. Static-abstract CRTP variant `IGameData<TSelf>`.
- **`GameInstallation`** (`Sdk/Games/GameInstallation.cs`): record(LocatorResult, GameLocations); `GameLocations` resolves GamePath ↔ AbsolutePath + nesting.

### Registration
`Abstractions.Games/Extensions.cs`: `AddGame<TGame>()` → `AddAllSingleton<IGame, TGame>()` + `IGameData` forwarder; discovered as `IEnumerable<IGame>`. Composition: `App/Services.cs AddSupportedGames() (:132-141)` calls each module's `AddXxx()`. A module = game class + installers + synchronizer + sort-order varieties + diagnostic emitters + tools + DB models — **all plain DI, no UI types** (only embedded webp icon streams are UI-adjacent).

### Sort orders
`Abstractions.Games/SortOrder/`: `ISortOrderManager` (per game; RegisterSortOrderVarieties, UpdateLoadOrders, GetSortOrderVarieties), `ISortOrderVariety`, `ASortOrderVariety`, `IReactiveSortItem`, `SortOrderQueries.sql`. `SortOrderUiMetadata.cs` is **pure strings** (headers/tooltips) — usable verbatim in a TUI.

## 2. Module survey (verdicts for TUI reuse)

| Module | Verdict | Notes |
|---|---|---|
| `Sdk/Games`, `Abstractions.Games` | **as-is** | `RunGameTool` headless (CliWrap + `steam://`/`heroic://` URIs); icons are stream factories |
| `Abstractions.GuidedInstallers` | **as-is** | The TUI's main integration point (§3.3) |
| `Backend/Games` (registry+locators) | **as-is** | GameFinder-based; Linux/Proton/Heroic/Wine-prefix aware |
| `Games.Generic` | **as-is** | `GenericPatternMatchInstaller` (declarative `InstallFolderTarget` matching); `GameToolRunner` rewrites commands through **protontricks** on Linux+Steam (`:46-52`); `WineDiagnosticHelper` emits remediation **markdown text**; protontricks native/flatpak dependency checks |
| `Games.CreationEngine` (SkyrimSE/FO4) | **as-is** | Mutagen-based plugin parsing (`ICreationEngineGame.ParsePlugin`); `StopPatternInstaller` (config via object initializers in game ctor, incl. `winhttp\.dll`/`IpHlpAPI\.dll` stop patterns for FO4 preloader `Fallout4.cs:83-92`); `RunGameViaScriptExtenderTool` (skse64/f4se); plugin sort order (`PluginSortOrderVariety`, `LoadOrderSorting`, `CuratedLoadOrder`, `CollectionPluginOrderSeeder`); emitters: MissingMaster, SaveBreakingChange, EngineLimits; `ACreationEngineSynchronizer` + PluginsFile/DlcListFile; `KnownPaths.cs` handles Linux `MyGames` + Proton overlays |
| `Games.FOMOD` | **as-is** | Headless core (§3); `PresetGuidedInstaller` even allows unattended installs |
| `Games.FOMOD.UI` | **drop & replace** | Replace `GuidedInstallerUi` with terminal `IGuidedInstaller` |
| `Games.Larian` (BG3) | **as-is** | `IModIoGame`; locations incl. LocalAppData mods/profiles/SE config; installers: BG3SE + 3 declarative pattern targets (pak mods / NativeMods / Data loose); `.pak` metadata + LSX XML parsing via resource pipelines; dependency emitter (Nexus API) + BG3SE WINEDLLOVERRIDE advice |
| `Games.RedEngine` (Cyberpunk) | **as-is (minor)** | Installer chain: FOMOD → RedMod → SimpleOverlay → AppearancePreset → Folderless; launch appends `-modded`; `RedModDeployTool` writes `modlist.txt` into the Proton prefix and runs embedded `deploy_redmod.bat` via protontricks-launch (`:58-84`); REDmod sort order; emitters incl. protontricks/wine-prefix checks. **Delete stale `UI.Sdk` csproj ref (`.csproj:12`, zero code usage).** |
| `Games.StardewValley` + `.SMAPI` | **as-is** | `SMAPIInstaller` = fully headless re-implementation of the official SMAPI installer (inner `install.dat`, launcher remapping per-OS, `deps.json` copy sourced from FileHashes DB + FileStore `:160-193`, `SMAPILoadoutItem` tags); SmapiRunGameTool (`UseShell=true` for its console); emitters (MissingSMAPI, version/compat via SMAPI mod database, overwrites); `.SMAPI` project vendors SMAPI Toolkit sources (not on NuGet) |
| `Games.BepInEx` | **as-is** | Data-driven family of ~200 games from embedded r2modman ecosystem schema (`Schema/EcosystemSchemaParser.cs`, `Assets/ecosystem-schema.json` + `bepinex-nexus-ids.json` → one `GenericBepInExGame` per row via `GameHolder`, `Services.cs:34-51`); `IThunderstoreCommunityGame`; art via disk-cached HTTP streams w/ embedded placeholder; `BepInExPackInstaller` + `BepInExPluginInstaller` routed by schema install rules (`InstallRuleRouter`); **`WinhttpRegPatcher`** (§4.3); MissingBepInEx emitter |
| `Games.MountAndBlade2Bannerlord` | **as-is** | Xbox Game Pass-aware locations; BLSE installer; `SubModule.xml` parsing via BUTR LauncherManager NuGet; run tool injects sorted `_MODULES_*a*b*c*_MODULES_` args, prefers BLSE exe, `/forcenetcore` on Linux, protontricks via GameToolRunner (`:35-89`); **LauncherManager's `DialogProvider`/`NotificationProvider` already stubbed no-ops**; Bannerlord synchronizer + diagnostics |
| `Games.AdvancedInstaller` | **as-is** | `AdvancedManualInstaller` lazily resolves optional `IAdvancedInstallerHandler`; absent → `NotSupported("No UI is available")` (`:43-44`). `DeploymentData` = pure model (`ArchiveToOutputMap: Dictionary<RelativePath, GamePath>` + `CreateLoadoutItems(tx)`) |
| `Games.AdvancedInstaller.UI` | **needs TUI handler (deferrable)** | Avalonia modal: archive tree ↔ target tree w/ suggested locations + preview + create-folder; produces DeploymentData. **Cleanest swap seam in the codebase: implement `IAdvancedInstallerHandler`.** |
| Diagnostics (`Abstractions.Games.Diagnostics`, `App.Generators.Diagnostics`, `DataModel/Diagnostics`) | **as-is** | See §5 |
| FileHashes (`Abstractions.Games.FileHashes`, `Games.FileHashes`, `Networking.Steam/Local`) | **as-is** | See §6 — already CLI-first |

## 3. FOMOD deep-dive

### Parsing & execution (`Games.FOMOD/FomodXmlInstaller.cs`)
- XML parsing/execution delegated to NuGet `FomodInstaller.Interface` + `FomodInstaller.Scripting.XmlScript` (XML only — no C#/MScript).
- Flow: find `fomod/ModuleConfig.xml` in the `LibraryArchive` (`:84-96`) → build `Mod`, init **without touching filesystem**, load raw script from `IFileStore` by hash (`:98-109,172-177`) → **delegate gate**: `ICoreDelegates` process singleton serialized by `SemaphoreSlim` so parallel collection installs don't cross-contaminate (`:111-153`) → `executor.Execute(...)` returns flat `IList<Instruction>`; `copy` → `LoadoutFile` entities (`ConvertInstructionCopy :289-326`); `error` → throw; zero copies → `NotSupported` (`:155-169`).
- Hardening: `FixScript`/`FixPath` normalize script paths against real archive listing; `SanitizeDestination (:219-245)` strips roots/`..`/dot-segments — path-traversal defense (tested in `tests/Games/Apocrypha.Games.FOMOD.Tests/FomodXmlInstallerTests.cs`).
- `CoreDelegates/`: `InstallerDelegates` (context+plugin+ui; `ini` throws NotImplemented), `ContextDelegates`, `PluginDelegates`, `UiDelegate`, `PresetGuidedInstaller`.

### Headless? **Yes — core headless; UI is one pluggable delegate.**
- `CoreDelegates/UiDelegate.cs` implements the library's `IUIDelegates` and **translates each step into `IGuidedInstaller.RequestUserChoice(...)`** (`:106-218`), with heavy synchronization workarounds (semaphore, EventWaitHandle, CAS) because the FOMOD library assumes JS-style threading — none of it UI-specific.
- Non-interactive paths already exercised: `PresetGuidedInstaller` (replays recorded `FomodOption[]`; empty preset = headless "defaults" install w/ validity repair `ApplyDefaultsAndRepair :98-132`); `NullGuidedInstaller` (test framework); `MockDelegates` (tests).
- Only Avalonia part: `Games.FOMOD.UI/` — `GuidedInstallerUi.cs` (opens `GuidedInstallerWindow.axaml` on AvaloniaScheduler), step VM (groups/options + highlighted option's image via App.UI ImagePipelines), footer stepper. Registered via `Services.cs:AddGuidedInstallerUi()`.

### 3.3 The `IGuidedInstaller` contract (`Abstractions.GuidedInstallers/`) — maps 1:1 to a terminal wizard

| Type | Shape |
|---|---|
| `IGuidedInstaller` | `SetupInstaller(name)`, `CleanupInstaller()`, `Task<UserChoice> RequestUserChoice(GuidedInstallationStep, Percent progress, CancellationToken)`; IDisposable |
| `GuidedInstallationStep` | StepId, Name, `OptionGroup[]`, HasPreviousStep/HasNextStep |
| `OptionGroup` | GroupId, Name, `OptionGroupType` (Any / AtLeastOne / AtMostOne / ExactlyOne), `Option[]` |
| `Option` | OptionId, `OptionType` (Available/Required/PreSelected/Disabled), Name, Description?, Image?, HoverText? |
| `OptionImage` | `OneOf<Uri, ImageStoredFile(Hash)>` — remote URL or FileStore hash inside the archive |
| `UserChoice` | `OneOf<CancelInstallation, GoToPreviousStep, GoToNextStep(SelectedOption[])>` |
| Validation | `GuidedInstallationStepValidator.ValidateStepSelections` — **pure functions** enforcing group-type rules |

File mappings never pass through this abstraction — it only collects choices; the executor produces the copies. **Terminal mapping:** one screen per step; radios for ExactlyOne/AtMostOne, checkboxes for Any/AtLeastOne; Required pre-checked/locked; Disabled greyed; plain-text Name/Description/HoverText; `Percent` progress; back/next/cancel = `UserChoice`. Only non-trivial element: `OptionImage` (skip, or kitty/sixel later). **~150-line class replacing `GuidedInstallerUi`; nothing else changes.**

## 4. Game detection & launching

### Detection — `Backend/Games/`
- `GameRegistry.cs` (`IGameRegistry`): runs every `IGameLocator`, calls `game.GetLocations(...)`, builds `GameInstallation`s, caches; resolves loadout→installation via persisted `GameInstallMetadata` (path-based disambiguation for Nexus-less games `:107-127`).
- Locators (`Backend/ServiceExtensions.cs AddGameLocators :27-60`): **Windows** = Steam, GOG, EGS, optional Xbox; **Linux** = Steam, HeroicGOG, + `WinePrefixWrappingLocator` re-running GOG/EGS handlers inside every discovered WINE prefix (overlay filesystem, `WinePrefixWrappingLocator.cs:34-71`).
- All are thin adapters over the **GameFinder NuGet**: `SteamLocator.cs` (fork: skips non-FullyInstalled `:52-59`; InstalledDepots manifest ids → LocatorIds; **Proton prefix → `ILinuxCompatabilityDataProvider`** `:67-87`; captures `<SteamRoot>/depotcache`), `GOGLocator.cs` (build+DLC ids; forces Platform=Windows on Linux), `EGSLocator.cs`, `XboxLocator.cs`, `HeroicGOGLocator.cs`.
- `GameLocatorResult` (`Sdk/Games/Locators/`): store, identifier, locator ids, Platform/TargetOS, `ILinuxCompatabilityDataProvider?`, `SteamDepotCachePath?`.
- `GameLocationsService.cs`: indexes game files on disk (hash+size) for the synchronizer, consulting `IFileHashesService`.

### Launching — headless by design
- `RunGameTool<T>` (`Abstractions.Games/RunGameTool.cs`): Linux+Steam → `steam://run/{appId}//{args}/` via `IOSInterop.OpenUri` + waits for `steam`+`reaper` processes (`:64-78,172-204`); Linux+GOG → `heroic://launch/gog/{id}` (`:206-217`); else direct process (CliWrap/`IProcessRunner`) or `UseShell`; tracks preloader-spawned processes (skse_loader → SkyrimSE.exe) until exit (`:88-130`). `IOSInterop` impls: `Backend/OS/LinuxInterop.cs` (XDG Desktop Portal), `WindowsInterop.cs`.
- `IToolManager.RunTool` (`DataModel/ToolManager.cs`) = synchronize → run tool job → re-synchronize/ingest. The GUI merely picks `IRunGameTool` from `GetTools(...)`. **A TUI calls the same ToolManager + JobMonitor.**
- Per-game overrides: script extenders (CreationEngine), `-modded` (Cyberpunk), SMAPI shell tool, Bannerlord module-args tool, BepInEx winhttp tool, RedModDeployTool (deployment, not launch).

### 4.3 Proton / winhttp.dll handling
`Games.BepInEx/RunBepInExGameTool.cs` (`EnsureWinhttpOverride :44-89`): locate Proton prefix via `LocatorResult.LinuxCompatabilityDataProvider.WinePrefixDirectoryPath` → read `user.reg` → patch with `WinhttpRegPatcher.cs` (pure string transform ensuring `[Software\Wine\DllOverrides]` has `"winhttp"="native,builtin"`, replaces conflicting values in place) → backup `user.reg.bak` → atomic write (temp+rename). No-ops for native Linux builds; failures never block launch. Prefix data: `ILinuxCompatabilityDataProvider` (`Sdk/Games/Locators/`) — wine prefix path, `GetWineDllOverrides()` (parsed from Steam `localconfig.vdf` launch options `SteamLocator.cs:110-121` or Heroic config), `GetInstalledWinetricksComponents()`.

## 5. Diagnostics system — terminal-friendly by design

- Runtime model (`Abstractions.Games.Diagnostics/`): `Diagnostic` record (source+number id, Title, Severity Suggestion/Warning/Critical, Summary/Details **message templates**, DataReferences) formatted via pluggable `IDiagnosticWriter` with **`DiagnosticWriterMode.PlainText | Markdown`**.
- `IDiagnosticManager.GetLoadoutDiagnostics(LoadoutId) : IObservable<Diagnostic[]>` + severity counts; impl `DataModel/Diagnostics/DiagnosticManager.cs` — 250 ms-debounced reaction to loadout revisions; builds sync tree; runs all `ILoadoutDiagnosticEmitter`s in parallel; RefCount-evicted.
- Source generator (`App.Generators.Diagnostics/`): Roslyn `IIncrementalGenerator` parsing `DiagnosticTemplateBuilder` fluent chains (`[DiagnosticTemplate]` statics) → emits typed `CreateXyz(...)` factories + message-data structs. Wired as analyzer per game module (e.g. `Games.CreationEngine.csproj:7`). Sample: `App.Generators.Diagnostics.Sample/ExampleDiagnostics.cs`.
- **UI coupling: none** — TUI subscribes to `IDiagnosticManager`, formats PlainText/Markdown.

## 6. File hashes & login-free local game-version recognition

- Abstractions (`Abstractions.Games.FileHashes/`): `IFileHashesService` — `GetFileHashesDb()`, `CheckForUpdate()`, `GetKnownVanityVersions`, `GetGameFiles((store, locatorIds))`, `TryGetVanityVersion`, `SuggestVersionData`; **fork write side**: `AddLocalSteamVersionAsync(appId, depotId, manifestId, versionName, gameId, os, verifiedFiles)`, `TryGetLocalSteamManifestStatus`. Models: HashRelation, PathHashRelation, VersionDefinition, SteamManifest, GogBuild/Depot/Manifest, EGSBuild. `ILocalGameVersionRecognizer` + `RecognizeGameVersionJob` (rides the job monitor).
- Service (`Games.FileHashes/FileHashesService.cs`): shipped hash DB opened **read-only** MnemonicDB/RocksDb (`OpenDb :87-113`); updates from GitHub `Jeagermeister/game-hashes` unless `EnableRemoteUpdates == false` → embedded snapshot `Assets/game_hashes_db.zip` (`:231-268`). **Fork adds a writable `local-overlay` DB** (`EnsureOverlayOpen :129-164`) unioned into reads (`ReadDbs :172-178`) — documented hazard: SQL queries must union both DB names or the synchronizer resolves zero game files and could delete an install. Verbs: `game-hashes-db build|update`. Emitters: NoWayToSourceFilesOnDisk, UndeployableLoadoutDueToMissingGameFiles.
- **Login-free recognition pipeline (`Networking.Steam/Local/`, entirely headless):**
  1. `SteamLocator` captures `<SteamRoot>/depotcache`.
  2. `LocalManifestReader.cs` — finds `<depotId>_<manifestId>.manifest`, parses with SteamKit2 `DepotManifest.LoadFromFile` (plaintext filenames in depotcache).
  3. `LocalFileHasher.cs` — hashes every installed file (xxHash3+SHA1, 1 MiB buffer, ≤8 concurrent), verifies SHA1 vs manifest; only matched files count as vanilla.
  4. `LocalGameVersionRecognizer.cs` — pass 1 skips recorded depots, pass 2 hashes+records per depot with byte-weighted progress; writes `VersionDefinition` only after full success (cancel-safe/resumable `:120-218`); `RecognizeInBackground` dedupes per install path via job monitor.
  5. Entry points: CLI verbs `steam recognize-game --app <id>` / `steam local-index` (`Networking.Steam/CLI/Verbs.cs:33-163`) and the GUI ApplyControl button. **Already CLI-first — zero changes needed for TUI.**

## Cross-cutting takeaways

1. Two Avalonia assemblies carry **all** installer UI (`Games.FOMOD.UI`, `Games.AdvancedInstaller.UI`); both hang off tiny seams (`IGuidedInstaller`, `IAdvancedInstallerHandler`). Swap point: `App/Services.cs:80-82`.
2. Everything game-related flows through DI + MnemonicDB transactions + the job system — hostable without Avalonia.
3. `tests/Games/Apocrypha.Games.TestFramework/AIsolatedGameTest.cs` is a working template for a TUI host's DI composition (`AddGames + AddGameServices + AddFomod + NullGuidedInstaller`).
