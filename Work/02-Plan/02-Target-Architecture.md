# Plan 02 — Target Architecture (TUI repo)

## 1. Solution layout after the strip + new projects

```
Apocrypha.TUI/  (seeded from Apocrypha history; Avalonia removed)
├── src/
│   ├── Apocrypha.Tui/                    ← NEW exe (repurpose the empty Apocrypha.Cli slot)
│   │   ├── Program.cs                    (Main-process host: see §2)
│   │   ├── Composition/                  (AddTuiApp = AddApp minus GUI, plus TUI services)
│   │   ├── Shell/                        (screen stack, navigation, command bar, status line,
│   │   │                                  dialog + overlay primitives, theme/keybindings)
│   │   ├── Screens/                      (one folder per screen, §4)
│   │   ├── Widgets/                      (table/tree adapters over CompositeItemModel, progress
│   │   │                                  panel bound to IJobMonitor/IDownloadsService, wizards)
│   │   ├── Seams/                        (TuiGuidedInstaller, TuiLoginFlow, TuiAdvancedInstallerHandler*)
│   │   └── EventBus/                     (CliMessages/OAuthMessages subscriptions → status/toast log)
│   ├── Apocrypha.Workflows/              ← NEW headless services extracted from GUI ViewModels (Phase 0)
│   │   ├── IModUpdateWorkflow.cs         (from LibraryViewModel update engine)
│   │   ├── IGameManagementWorkflow.cs    (manage/external-changes/clean/remove, from MyGamesViewModel)
│   │   ├── ICollectionWorkflow.cs        (publish/visibility/revision upload, from LoadoutViewModel)
│   │   ├── ILibraryMaintenance.cs        (delete-safety, duplicates, item removal)
│   │   ├── ILoadoutItemWorkflow.cs       (toggle rules, uninstall, move-to-collection, dependency auto-enable)
│   │   ├── IConflictQueries.cs           (file-conflict/load-order queries + resolution helpers)
│   │   ├── ILibraryDataQueries.cs        (relocated data providers, UI-model-free)
│   │   └── IFileEditWorkflow.cs          (text-editor save: hash + BackupFiles + tx)
│   ├── Apocrypha.Sdk/ …                  (unchanged)
│   ├── Apocrypha.Abstractions.*/ …       (unchanged)
│   ├── Apocrypha.Backend/                (minus UI.Sdk ref: SectionDescriptor moves to Sdk)
│   ├── Apocrypha.DataModel{,.SchemaVersions}/ (unchanged)
│   ├── Apocrypha.Library/                (minus App.UI ref: resx string relocated)
│   ├── Apocrypha.Collections/ …          (unchanged)
│   ├── Apocrypha.Games.*/                (all unchanged; FOMOD.UI & AdvancedInstaller.UI DELETED;
│   │                                      RedEngine stale UI.Sdk ref deleted)
│   ├── Apocrypha.Networking.*/           (unchanged)
│   ├── Apocrypha.App.Cli/                (unchanged — protocol handlers, parsers, verbs)
│   ├── Apocrypha.SingleProcess/          (unchanged — SyncFile, CliServer/Client, configurator)
│   ├── Apocrypha.ProxyConsole/           (unchanged — Spectre one-shot rendering)
│   ├── Apocrypha.Abstractions.Cli/       (unchanged; delete dead WithProgress stub)
│   └── Apocrypha.App.GarbageCollection*/ (unchanged)
├── tests/   (all headless suites inherited; UI.Tests & *.UI.Tests removed; NEW: Apocrypha.Tui.Tests,
│             Apocrypha.Workflows.Tests, host-composition smoke tests)
├── benchmarks/ (inherited; NEW: real-datastore timing harness — perf baseline)
└── docs/, .gitea/, .github/  (inherited; CI adapted to the reduced solution)
```

\* deferred post-v0.1 per D7.

## 2. Composition root & startup (`Apocrypha.Tui/Program.cs`)

Replicates `Apocrypha.App/Program.cs:43-133` non-UI steps exactly, then runs the TUI loop:

1. `LegacyDataMigration.Run(...)` (rebrand dir migration — keep; shares data dir with GUI).
2. Settings bootstrap host (FileSystem + SettingsManager + Json backend) → read logging/experimental/game-locator settings.
3. `StartupMode.Parse(args)`:
   - no args → **Main + TUI**;
   - `as-main <verb…>` → Main, run verb headlessly via `SpectreRenderer`, exit (identical to today);
   - single URI arg / any verb args w/o `as-main` → slim client (identical to today: proxy to Main, auto-spawn Main if absent);
   - new: `--tui-client` escape hatch not needed — Main+TUI covers interactive use.
4. Stale-main heartbeat cleanup (unchanged helper).
5. `BuildHost`: `AddTuiApp()` = today's main-process chain **minus** `AddUI`, `AddSingleton<App>`, `AddGuidedInstallerUi`, `AddAdvancedInstallerUi`, **plus**: `AddWorkflows()`, `AddTuiShell()`, `AddTuiGuidedInstaller()`, `AddTuiLoginFlow()`, NLog config (file + console-when-not-TUI; `ObservableLoggingTarget` → TUI message log instead of error modal).
6. `MigrationService.MigrateAll()/InitialSetup()` **before** any screen (unchanged ordering constraint).
7. `CliServer.StartCliServerAsync()` (unchanged — second-process verbs & protocol links now execute against the TUI main).
8. Run Terminal.Gui application loop on the main thread; shutdown via the same `GlobalShutdownToken` pattern; `host.StopAsync()` with hard-exit fallback.

**Key invariant:** steps 1–7 are copied semantics, not reimagined — the GUI's Program.cs is the specification (Analysis 01 §4). The TUI loop replaces only step 9 (Avalonia bootstrap).

## 3. Shell design (Terminal.Gui layer, kept thin)

- **Screen stack + back navigation** replaces Workspace/Panel/Tab. A `Screen` = a Terminal.Gui root view + a view-model-ish presenter class that subscribes to services (DynamicData/R3 pipelines reused verbatim; `.OnUI()` hops become TUI-refresh scheduling on the Terminal.Gui main loop).
- **Two modal primitives** (per Analysis 03 §b item 20 — everything funnels through these):
  - `Task<DialogResult> PromptAsync(DialogSpec)` — buttons (+input field), maps `DialogButtonDefinition` semantics (Accept/Reject/Destructive/Primary).
  - `Task<T> OverlayAsync<T>(overlaySpec)` — blocking full-screen overlay (login URL display, manual download, confirmations with detail tables).
- **Global chrome:** command bar (F-keys: Help, Settings, Messages, Quit…), status line (login state, active jobs summary, rate-limit budget from `HttpTrafficMonitor`), message log screen fed by `IEventBus` (`CliMessages`, `OAuthMessages`) + NLog warnings/errors — replaces toasts.
- **Navigation contexts:** Home (games/loadouts), Loadout (library, mods, collections, diagnostics, apply/launch footer), Downloads — mirroring the GUI's three left menus as a context-sensitive side list or command palette (`Ctrl+P`-style fuzzy finder over screens+actions, cheap to build on Terminal.Gui and a genuine TUI UX win).
- **Data grid strategy:** wrap `CompositeItemModel<TKey>` component dictionaries (Analysis 03 §c) into Terminal.Gui `TableView` rows: components → columns (Name/Version/Size/Date/status glyphs ✓/✗/⚠), message subjects → row actions. This preserves the GUI's provider/column architecture and keeps the extracted query services UI-model-free.
- **Progress:** a dockable jobs panel bound to `IJobMonitor.GetObservableChangeSet<T>()` + `IDownloadsService.AllDownloads` (`DownloadInfo` is literally a row model). Inline `ProgressBar`s on screens for foreground operations; pause/resume/cancel keys mapped to `IJobMonitor` ops.
- **Toolkit isolation:** all Terminal.Gui types stay behind `Shell/` + `Widgets/` interfaces (`IScreenHost`, `IDialogService`, `ITableView<T>`, `IProgressSink`). Screens/presenters never import Terminal.Gui directly. This contains v2 API churn (Risk R3) and keeps presenters unit-testable.

## 4. Screen map (19 GUI pages → TUI screens)

| GUI page | TUI screen | Phase | Notes |
|---|---|---|---|
| My Games | `GamesScreen` | 2 | detected installs grid; Manage/Remove via `IGameManagementWorkflow`; supported-games browse list |
| My Loadouts | `LoadoutsScreen` | 2 | per-game sections; create/clone/delete; "applied" badge |
| (Apply control) | persistent footer on Loadout screens | 2 | Apply (Synchronize) + status + Launch + Recognize-version; diff-preview shortcut |
| Loadout (mods) | `LoadoutModsScreen` | 2/3 | items table, enable/disable toggles via `ILoadoutItemWorkflow`, uninstall, move-to-collection |
| Library | `LibraryScreen` | 3 | mods tab via `ILibraryDataQueries`; search/filter; install actions; add-from-path/link prompts |
| (FOMOD wizard) | `GuidedInstallerScreen` (overlay) | 3 | `TuiGuidedInstaller : IGuidedInstaller` — Terminal.Gui Wizard or list+radio/checkbox per step |
| Collection Download | `CollectionInstallScreen` | 4 | required/optional tabs, per-item + bulk actions, live status via `CollectionDownloadStatus` observables, manual-download overlay |
| Collection (read-only) | `CollectionDetailScreen` | 4 | metadata + enable/uninstall/update-revision; "make editable copy" |
| Downloads | `DownloadsScreen` | 4 | `DownloadInfo` table + bulk controls |
| Diagnostics list/details | `DiagnosticsScreen` | 5 | severity filter keys; PlainText `IDiagnosticWriter` render |
| Apply Diff | `DiffScreen` | 5 | `FileDiffTree` render |
| Sorting: load order + conflicts | `SortOrderScreen`, `ConflictsScreen` | 5 | move up/down keys → `MoveItemDelta`/`ResolveFileConflicts` |
| Loadout Group Files / External Changes | `GroupFilesScreen` | 5 | tree + open-in-$EDITOR + delete via `IFileEditWorkflow`/`ILoadoutItemWorkflow` |
| Text Editor | (defer: `$EDITOR` round-trip) | 5/defer | extract → edit → re-ingest via existing save service |
| Settings | `SettingsScreen` | 5 | data-driven from `ISettingsManager.Configs` metadata; 3 widget types |
| Home Dashboard | `HomeScreen` (simple) | 2 | recent games + activity list (same queries), optional |
| Changelog | (drop; `--changelog` verb optional) | — | |
| New Tab | (n/a — command palette) | — | |
| Dev ×3 | (drop; keep dev verbs) | — | |

## 5. The three seams (new code, small surface)

1. **`TuiGuidedInstaller : IGuidedInstaller`** (`Abstractions.GuidedInstallers` contract is pure data — Analysis 04 §3.3): per step render Name + groups; radio for ExactlyOne/AtMostOne, checkbox for Any/AtLeastOne; Required locked-checked, Disabled greyed; validation via `GuidedInstallationStepValidator` (reused pure functions); Back/Next/Cancel keys → `UserChoice`; `Percent` → progress bar; `OptionImage` ignored v0.1 (show HoverText/Description instead). Registered in place of `AddGuidedInstallerUi()`. **~150–300 lines.**
2. **`TuiLoginFlow`**: wraps `ILoginManager`/`IOAuthJob.LoginUriSubject` — overlay shows the authorize URL (clickable where supported + copyable), attempts `IOSInterop.OpenUri`, and offers "paste callback URL" input feeding `OAuth.AddUrl`/`protocol-invoke` for headless/SSH sessions; 3-min timeout surfaced; session-expired EventBus message re-opens the flow; API-key path via existing `nexus-api-key` verb/settings. GOG identical shape (`IClient.AuthUrl`); Steam QR already ASCII.
3. **`TuiAdvancedInstallerHandler : IAdvancedInstallerHandler`** (deferred): two-pane tree mapping (archive entries ↔ suggested game locations from the existing suggestion logic), producing `DeploymentData`. Until built, `AdvancedManualInstaller` returns `NotSupported` and the TUI shows the reason string.

## 6. Non-goals / explicit boundaries

- No changes to MnemonicDB models or schema (D5). No core algorithm rewrites (synchronizer, GC, installers stay byte-identical).
- No extension of the TCP render-proxy protocol (D3-B makes it unnecessary; one-shot verb proxying stays as-is).
- No System.CommandLine upgrade during this rework (beta4 pin stays; isolated to `SingleProcess`).
- Windows/macOS support: out of scope (Linux-first parity with upstream).
