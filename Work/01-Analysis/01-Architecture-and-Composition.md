# Analysis 01 — Architecture & Composition

> **Status (2026-09-27, Go-rewrite revision):** this analysis of the C# reference implementation is the **functional specification** for the pure-Go rewrite — see [`../02-Plan/01-Strategy-and-Decisions.md`](../02-Plan/01-Strategy-and-Decisions.md). C# code is not reused; its documented behavior is.

> Source: [Apocrypha](https://github.com/Jeagermeister/Apocrypha). Paths are relative to that repo root unless absolute.
> Focus: solution structure, dependency graph, startup flow, DI, data model, headless-hosting verdict.

## 1. Project inventory by layer

- **Composition root / exe (1):** `src/Apocrypha.App` — the only executable (`OutputType=WinExe`, `AssemblyName=Apocrypha`). Hosts `Program.Main`, DI root (`Services.AddApp`), Avalonia bootstrap (`Startup.cs`, `App.axaml.cs`), NLog wiring, two local verbs (`Commandline/StatusVerbs.cs`, `CleanupVerbs.cs`).
- **UI layer (6):** `App.UI` (the GUI: MainWindow, Workspace/Panel/Page system, overlays, spine/topbar/left menus, settings pages, SkiaSharp image pipelines, localization, **and stranded data providers** — see §7), `UI.Sdk` (MVVM primitives: `AViewModel`, `R3Window`, dispatcher helpers, icons, settings-section descriptors), `UI` (empty shell), `Themes.NexusFluentDark`, `Games.FOMOD.UI`, `Games.AdvancedInstaller.UI`.
- **CLI / interprocess (5):** `App.Cli` (protocol verbs, `nxm://` + `ror2mm://` IPC handlers, option parsers, URI-scheme registration), `SingleProcess` (SyncFile discovery, TCP CliServer/CliClient, System.CommandLine glue), `ProxyConsole` (Spectre renderer + MemoryPack wire protocol), `Abstractions.Cli` (renderer-agnostic table/progress helpers), `Cli` (**empty shell — zero .cs files, in solution, references only Sdk**; the scaffolded slot for a future console host).
- **Core kernel & services (5):** `Sdk` (shared kernel, ~170 files, **zero project references, no Avalonia**), `Backend` (game locators/registry, JobMonitor, file extractor, OS interop, process runner, settings manager), `DataModel` (MnemonicDB wiring, NxFileStore, LoadoutManager, SynchronizerService, ToolManager, DiagnosticManager, GC runner, UndoService, SQL/HyperDuck queries, loadout CLI verbs), `DataModel.SchemaVersions` (migration engine), `Library` + `Collections`.
- **Abstractions (23):** `Abstractions.{Games, Games.Diagnostics, Games.FileHashes, Loadouts, Loadouts.Synchronizers, Library, Library.Installers, Collections, Downloads, HttpDownloads, NexusWebApi, NexusModsLibrary, ModSources, ModIo, Thunderstore, Steam, GOG, EpicGameStore, GuidedInstallers, Serialization, Logging, GC, Cli}` — contracts + MnemonicDB entity definitions, no implementations.
- **Game modules (11):** `Games.{Generic, FOMOD, BepInEx, CreationEngine, Larian, RedEngine, StardewValley, StardewValley.SMAPI, MountAndBlade2Bannerlord, FileHashes, AdvancedInstaller}`.
- **Networking (9):** `Networking.{NexusWebApi, HttpDownloader, ModUpdates, GitHub, Steam, GOG, EpicGameStore, Thunderstore, ModIo}`.
- **Infra (5):** `App.GarbageCollection{,.Nx,.DataModel}` (archive GC), `App.Generators.Diagnostics{,.Sample}` (Roslyn source generator for diagnostics).

## 2. Dependency graph (major layers)

```
                                ┌────────────────────────────┐
                                │       Apocrypha.App (exe)  │
                                └──────┬──────────┬──────────┘
         ┌───────────────┬─────────────┼──────────┼───────────────┬──────────────┐
         ▼               ▼             ▼          ▼               ▼              ▼
   App.UI (GUI)      Backend      DataModel   SingleProcess   Games.* (all)  Networking.* (all)
         │            │    │          │            │               │              │
         │            │    └─►UI.Sdk⚠ │            ├─►App.Cli      │              │
         ├─►UI.Sdk    │               ├─►SchemaVersions            │              │
         ├─►App.Cli   ▼               ├─►GC.DataModel─►GC.Nx─►GC   │              │
         ├─►Collections  Sdk ◄────────┴────────────────────────────┴──────────────┘
         └─►Networking.*                       (Sdk = root; zero refs; no Avalonia)
   Library ──► Abstractions.*, Games.AdvancedInstaller, Networking.*, App.UI ⚠ (1 string)
   Collections ──► Abstractions.{Collections,Games(.FileHashes),Library}, Games.FOMOD ⚠, Networking.NexusWebApi
   Abstractions.Loadouts.Synchronizers ──► {Collections, Games.FileHashes, GC, Loadouts}
```

**Architectural smells relevant to the rework (all confirmed with file cites):**
- `Library → App.UI` (`src/Apocrypha.Library/Apocrypha.Library.csproj:8`) solely for `Language.Downloads_UnknownDownload` (`DownloadsService.cs:9,281,285`).
- `Backend → UI.Sdk` (`Apocrypha.Backend.csproj:7`) solely for `SectionDescriptor`/`IconValues` in `AddSettingsManager()` (`ServiceExtensions.cs:20-21,110-140`).
- `Games.RedEngine → UI.Sdk` (`.csproj:12`) — **zero code usage**; stale.
- `Abstractions.Collections → Games.FOMOD` (`.csproj:12`) — abstraction depending on implementation.

## 3. Apocrypha.Sdk — the shared kernel

Pure abstractions + value types + MnemonicDB entity definitions + DI helpers; referenced by everything, references nothing. Packages: MnemonicDB.Abstractions+SourceGenerator, NexusMods.Paths, R3, DynamicData, MemoryPack, Polly, CliWrap, xxHash3 — **no Avalonia**. Key contents:

- **App identity/config:** `ApplicationConstants.cs`, `ApplicationIdentity.cs` (`DataDirectoryName="Apocrypha"`, AppId `io.github.jeagermeister.apocrypha`), `LegacyDataMigration.cs` (one-time rebrand dir move), `LoggingSettings.cs`, `EnvironmentVariables.cs`.
- **Core MnemonicDB models:** `Loadouts/Models/Loadout.cs`, `Library/Models/*` (LibraryItem/File/Archive/ArchiveFileEntry, DownloadedFile, LocalFile, ManuallyCreatedArchive), `Games/Models/GameInstallMetadata.cs`, `Resources/DB/PersistedDbResource.cs`.
- **Games:** `Games/GameInstallation.cs`, `GamePath.cs`, `IGameData.cs`, `IGameRegistry.cs`, `Games/Locators/*`.
- **FileStore:** `FileStore/IFileStore.cs`, `IReadOnlyStreamSource.cs`, `IStreamSourceDispatcher.cs`; `IO/*` stream factories (HTTP/native/memory/embedded, `ChunkedStream`).
- **Jobs:** `Jobs/IJobMonitor.cs`, `IJobDefinition.cs`, `IJob.cs`, `JobId`, `JobStatus`, `Percent` — the async work-tracking system every long op rides on.
- **Settings:** `Settings/ISettingsManager.cs`, `ISettings.cs`, sections, storage backends, `AddSettings<T>` extensions.
- **ProxyConsole (CLI framework):** `[Verb]/[Option]/[Injected]` attributes, `VerbDefinition`/`ModuleDefinition`, `IRenderer`/`IRenderable` (Text, Table, progress-task renderables), `IOptionParser`, `AddVerb(() => Method)` DI registration.
- **Misc:** EventBus, FileExtractor contracts, Hashes (xxHash3/MD5/SHA1/CRC32), Nexus API value types, `IOSInterop`, `IProcessRunner`, resource-loader pipeline (Polly + caching), threading helpers.

## 4. Startup flow (`src/Apocrypha.App/Program.cs`)

1. Windows console attach (`ConsoleHelper.EnsureConsole`, `:43-44`); main-thread marker (`:46`).
2. **Rebrand data migration** before any data-dir access: `LegacyDataMigration.Run` (`:51`).
3. **Settings bootstrap host** (throwaway DI host: FileSystem + SettingsManager + Json backend) reads logging/experimental/game-locator settings (`:56-62`, `BuildSettingsHost :290-310`).
4. **Startup mode** (`StartupMode.Parse`, `:64`; `StartupMode.cs:32-70`): no args → main+UI; `as-main` → **main, CLI only, no UI**; `as-main-ui` → main+UI+CLI; anything else (incl. a bare `nxm://…` arg) → slim client.
5. Stale-process cleanup: `heartbeat` verb against registered main, kill process tree after 6 s (`:76,185-229`).
6. `BuildHost` → `services.AddApp(startupMode, …).Validate()` + NLog config (`:318-344`, `:346-405`); hosted services start concurrently (`App/Services.cs:50-57`).
7. **DB migrations (main only, before any UI):** `MigrationService.MigrateAll()` or `InitialSetup()` (`:81-128`). ⚠ A TUI host must replicate this exact step.
8. `CliServer.StartCliServerAsync()` (`:131-133`) — TCP listener; PID+port published to SyncFile.
9. Dispatch (`:150-170`): main+UI → optional verbs then `Startup.Main(services, [])` (Avalonia); main CLI-only → `RunCliTaskAsMain` with `new SpectreRenderer(AnsiConsole.Console)` (`:281-288`) then exit — **an existing headless main-process mode**; client → `RunCliTaskRemotely` (`:231-276`; auto-spawns main if absent, polls ≤60 s).
10. Avalonia bootstrap (`Startup.cs:34-57,86-122`): `App` resolved from DI, R3+ReactiveUI integration, DI view locator, classic desktop lifetime. Shutdown tied to `MainThreadData.GlobalShutdownToken`; `host.StopAsync()` with 15 s hard-exit fallback (`:177-182`).

## 5. DI composition (`src/Apocrypha.App/Services.cs` — `AddApp`, `:43-130`)

Two branches:
- **Main process (`:59-111`)** — ordered chain: `AddEpicGameStore`, `AddDataModel`, `AddLibrary`, `AddLibraryModels`, `AddJobMonitor`, `AddNexusModsCollections`, settings, `AddDefaultRenderers/Parsers`, `CommandLineConfigurator`, `AddCLI`, **`AddUI`⚠**, `AddSettingsManager`, **`AddSingleton<App>`⚠**, **`AddGuidedInstallerUi`⚠**, `AddAdvancedInstaller(Ui)`⚠, `AddFileExtractors`, `AddSerializationAbstractions`, `AddSupportedGames` (`:132-141` — all game modules), `AddOSInterop`, `AddRuntimeDependencies`, `AddGames`, `AddGameServices`, `AddGenericGameSupport`, `AddLoadoutAbstractions`, `AddFomod`, `AddNexusWebApi`, `AddHttpDownloader`, `AddFileSystem`, CLI verbs, `AddThunderstore`, `AddModIo`, `AddGOG`, `AddFileHashes`, `AddGitHubApi`, `AddSingleProcess(Mode.Main)`, `AddGameLocators`. **The 4 ⚠ calls are the only GUI registrations** — a TUI host clones this list minus those (plus its own frontend registrations).
- **Slim client (`:112-127`)** — FileSystem, OSInterop, runtime deps, renderers, settings, serialization, `AddSingleProcess(Mode.Client)`. Proves the root is already split by need.

Conventions: each project ships `Services.cs` with `AddX()`; MnemonicDB models via source-generated `AddXModel()`; `AddAllSingleton<TService,TImpl>` (`Sdk/Extensions/ServiceCollection.cs:49-59`); `AddSettings<T>`/`AddStorageBackend<T>`; verbs via `AddVerb(() => Method)` expression trees; debug-only duplicate-registration guard `.Validate()`.

## 6. Data model & persistence (MnemonicDB)

- **Stack:** NexusMods.MnemonicDB 0.28.2 + SourceGenerator on RocksDB; HyperDuck SQL-over-datoms (`.sql` files compiled as AdditionalFiles, e.g. `Abstractions.Loadouts/LoadoutQueries.sql`).
- **Wiring** (`src/Apocrypha.DataModel/Services.cs:40-121`): `IConnection` over RocksDB backend (or `DatomStoreSettings.InMemory` for tests/designer); `IFileStore` = `NxFileStore` (dedup content store packing ≤512 files per `.nx` archive, keyed by xxHash3, `DataModel/NxFileStore.cs:29-65,172-242`); stream dispatch over NxFileStore + GameFileStreamSource.
- **Entities:** `Loadout` (Name/ShortName/LocatorIds/GameVersion/Installation/Revision/LoadoutKind/LastAppliedDateTime — `Sdk/Loadouts/Models/Loadout.cs:16-68`); item tree `LoadoutItem → LoadoutItemGroup → {CollectionGroup, LoadoutGameFilesGroup, LoadoutOverridesGroup}` + `LoadoutFile` (Hash/Size), `LoadoutItemWithTargetPath`, `LibraryLinkedLoadoutItem`, `DeletedFile`, `DiskStateEntry`, `LoadoutSnapshot`, `SortOrder`, `GameBackedUpFile` (`Abstractions.Loadouts/Models/`); Library models in `Sdk/Library/Models/`; collection models in `Abstractions.Collections/`.
- **On disk (Linux):** DB `$XDG_DATA_HOME/Apocrypha/DataModel/MnemonicDB.rocksdb`; archives `…/DataModel/Archives/*.nx`; settings JSON `$XDG_DATA_HOME/Apocrypha/Configs/<TypeFullName>.json` (some settings persist into MnemonicDB via `MnemonicDBStorageBackend`); sync file `$XDG_RUNTIME_DIR/Apocrypha-sync_file.sync` (`DataModelSettings.cs:59-71,100-109`; `SingleProcess/CliSettings.cs:33-46`).
- **Migrations:** `MigrationService` (`DataModel.SchemaVersions/MigrationService.cs`) reads a singleton `SchemaVersion` entity; `_0001`…`_0010` registered in `Services.cs:15-26`; scanning vs transactional migrations; per-migration log + version bump. Executed before UI start (`Program.cs:117-127`).

## 7. Headless-hosting verdict

**LOW difficulty — the codebase is effectively designed for it.** Evidence:
1. `as-main` headless mode already ships (`StartupMode.cs:50-55`, `Program.cs:154-164`).
2. Tests compose the core with zero UI (`tests/Games/Apocrypha.Games.TestFramework/DependencyInjectionHelper.cs:49-106`).
3. No dispatcher anywhere in core: every `Dispatcher.UIThread`/`AvaloniaScheduler` hit lives in UI projects (`UI.Sdk/Extensions/DispatcherHelper.cs`, `App.UI/WorkspaceSystem/...`, `App.UI/Windows/WindowManager.cs`, `Games.FOMOD.UI/GuidedInstallerUi.cs:134-137`, `Games.AdvancedInstaller.UI/AdvancedManualInstallerUI.cs:125`).
4. No tray icon (grep `TrayIcon` = 0 hits).
5. CLI verbs are renderer-abstracted (`Sdk/ProxyConsole/IRenderer.cs`); Spectre is one pluggable backend.
6. All long-running work is observable headlessly via `IJobMonitor`.

**GUI-coupled pieces a TUI host must handle:**
| Coupling | Where | Mitigation |
|---|---|---|
| `AddUI`, `AddSingleton<App>`, `AddGuidedInstallerUi`, `AddAdvancedInstallerUi` registered unconditionally in main mode | `App/Services.cs:77-82` | TUI host = `AddApp` minus these 4 calls |
| `Library → App.UI` (1 resx string) | `Library.csproj:8` | Move/hardcode the string |
| `Backend → UI.Sdk` (settings icons/sections) | `Backend.csproj:7` | Move `SectionDescriptor` to Sdk or drop `IconFunc` |
| `RedEngine → UI.Sdk` | `.csproj:12` | Delete (unused) |
| `IGuidedInstaller` only impl is Avalonia | `Games.FOMOD.UI/Services.cs:12` | Terminal `IGuidedInstaller` (contract is pure data) |
| Login overlay UX | `App.UI/Overlays/Login/` | Core auth headless (`ILoginManager`, `OAuth`); TUI prints URL / accepts pasted callback; API-key path exists |
| Error overlay feed (NLog `ObservableLoggingTarget`) | `App/Program.cs:324,332-333` | Optional; TUI re-targets to message log |
| **Headless-useful logic stranded inside App.UI**: `ILibraryDataProvider`/`ILoadoutDataProvider`/`IDownloadsDataProvider`/`ILoadOrderDataProvider` impls, `CollectionDataProvider` | `App.UI/Services.cs:307-324` | Relocate providers to a non-UI project (they consume MnemonicDB, not controls) |

**Cheapest viable host recipe:** new console exe replicating `Program.Main`'s non-UI steps (LegacyDataMigration → settings bootstrap → `AddApp`-equivalent minus 4 UI calls → `MigrationService` → `CliServer`) — per `Program.cs:43-133`.
