# Analysis 03 — GUI Feature Inventory (the TUI requirements checklist)

> **Status (2026-09-27, Go-rewrite revision):** this document is the **feature-parity checklist** for the Go TUI (gate G5 walks it item-by-item). §d (leaked business logic) now reads as "domain logic the Go app puts in services from day one". C# code is not reused.

> Source: [Apocrypha](https://github.com/Jeagermeister/Apocrypha). Paths relative to repo root.
> This document is the definitive feature surface the TUI must cover (or consciously drop).

## Architecture in one paragraph

Single-window Avalonia shell (`App.UI/Windows/MainWindow.axaml`: Spine 72px | LeftMenu 232px | Workspace, TopBar, overlay border) built on a **Workspace System**: `WorkspaceController` (`App.UI/WorkspaceSystem/WorkspaceController/WorkspaceController.cs`) manages N workspaces (contexts: Home / Loadout / Downloads / Empty), each holding a grid of Panels → Tabs → Pages, created by **19 registered `IPageFactory` singletons** (`App.UI/Services.cs:260-280`). Window/panel/tab state serializes into MnemonicDB (`WorkspaceSystem/DataStore/WindowData.cs`, `Windows/WindowManager.cs`). **TUI translation: collapse workspace/panel/tab into "current screen + back stack", but keep the page/context concept** — deep links (`nxm://`) and event-bus messages open pages by `PageData{FactoryId, Context}`.

A headless CLI already exists and is first-class (see Analysis 06). **No tray icon anywhere** (grep = 0 hits).

## (a) Navigation / feature tree

### Spine (icon rail) — `App.UI/Controls/Spine/SpineViewModel.cs`
| Item | Behavior |
|---|---|
| Home | Home Dashboard page (`NavigateToHome :332`) |
| Add (+) | My Games page (`NavigateToMyGames :373`) |
| Downloads | Downloads workspace + aggregate % / speed badge (`SpineDownloadButtonViewModel` observing `IJobMonitor.ObserveActiveJobs<IHttpDownloadJob>()`) |
| Per-managed-game buttons | Open most-recent loadout's workspace; flyout lists loadouts + "New loadout" (`CreateNewLoadoutCommand` → `ILoadoutManager.CreateLoadout`); "applied" badge via `ISynchronizerService` (`LoadoutBadgeViewModel`) |

### TopBar — `App.UI/Controls/TopBar/TopBarViewModel.cs`
Workspace title/subtitle; Nexus login/logout (`ILoginManager.LoginAsync/Logout`) + avatar/premium display; menu: Settings, Changelog, View app logs (`IOSInterop.OpenFileInDirectory`), Welcome overlay, Open GitHub, New Tab, Nexus profile/account URLs (`NexusModsUrlBuilder`); add-panel dropdown.

### Left menus
- **Home** (`LeftMenu/Home/HomeLeftMenuViewModel.cs`): My Games; My Loadouts.
- **Loadout** (`LeftMenu/Loadout/LoadoutLeftMenuViewModel.cs`): Library (with new-downloads badge); Loadout ("Installed mods (N)"); New Collection; per-collection items (enable/disable toggle + Delete/Uninstall context menu; read-only Nexus collections open `CollectionLoadoutPage`, editable open scoped `LoadoutPage`); downloaded-not-installed revisions → `CollectionDownloadPage`; Diagnostics/Health Check (severity counts from `IDiagnosticManager.CountDiagnostics` gated by `DiagnosticSettings.MinimumSeverity`); External Changes (when overrides group exists); **Apply control footer** (`LeftMenu/Items/ApplyControl/ApplyControlViewModel.cs`: APPLY → `ISynchronizerService.Synchronize`, progress from `SynchronizeLoadoutJob.StatusMessage`; "Show changes" → ApplyDiffPage; version-unknown recognizer button → `ILocalGameVersionRecognizer.RecognizeInBackground`; LAUNCH → `IToolManager.RunTool(IRunGameTool)`, label flips to RUNNING via `GameRunningTracker`).
- **Downloads** (`LeftMenu/Downloads/DownloadsLeftMenuViewModel.cs`): All Downloads + per-game entries → downloads page.

### The 19 pages
| Page | Path | Function / key services |
|---|---|---|
| New Tab | `WorkspaceSystem/NewTabPage/` | Lists openable pages per factory `PageDiscoveryDetails` |
| Home Dashboard | `Pages/HomeDashboard/` | "Jump back in" tiles + 20-item activity feed derived from MnemonicDB |
| My Games | `Pages/MyGames/MyGamesViewModel.cs` | Detected installs (`IGameRegistry.LocateGameInstallations()` filtered by `ExperimentalSettings.SupportedGames/EnableAllGames`); Manage/View/Remove per game; searchable ~200 supported games |
| My Loadouts | `Pages/MyLoadouts/` | Per-game loadout cards (visit/clone/delete, mod count, created/last-applied, "applied" badge) + create card |
| **Library** | `Pages/LibraryPage/LibraryViewModel.cs` (**1,461 lines**) | Mods tab: tree grid merged from 6 providers (Nexus/Thunderstore/ModIo/LocalFile/ManuallyCreated/Bundled — `Services.cs:307-322`); columns Name/Version/Size/Downloaded/Installed/Collections/Actions; row actions Install, Advanced Install, Update (+keep-old), changelog, mod page, hide/show updates, delete; toolbar search, install/update/remove selection, "Install to:" collection selector (`LoadoutQueries2.MutableCollections`), Add menu (from drive / from Nexus / Thunderstore / mod.io / collection link / mod.io link), Refresh updates (`IModUpdateService.CheckAndUpdateModPages`), Remove duplicates (`LibraryDuplicateFinder`), Update All (premium-gated). Collections tab: downloaded revision cards (`CollectionCardViewModel`), browse-Nexus, add-from-link |
| Loadout | `Pages/LoadoutPage/LoadoutViewModel.cs` (**939 lines**) | Mods sub-tab: items grid, enable/disable toggles (locked for collection-required), context: view files, mod page, uninstall, move-to-collection; toolbar: view library/files, remove. **Rules sub-tab**: `SortingSelectionViewModel` hosting `LoadOrderViewModel`s + `FileConflictsViewModel`. Collection-scoped: rename, share/publish, upload draft/publish revision, visibility, revision URL, delete |
| Collection (read-only) | `Pages/LoadoutPage/CollectionLoadoutViewModel.cs` | Nexus collection detail (endorsements/downloads/rating/size), enable/disable whole, uninstall, view page, optional mods, update to newer revision, **"Make local editable copy"** (`CollectionCreator.MakeEditableLocalCollection`) |
| Collection Download | `Pages/CollectionDownload/CollectionDownloadViewModel.cs` | Install wizard (see flow 8) |
| Diagnostics list/details | `Pages/Diagnostics/` | Severity filter chips, counts, entries; details render markdown via `IDiagnosticWriter` formatters (`App.UI/DiagnosticSystem/`) |
| Apply Diff | `Pages/Diff/ApplyDiff/` | File-tree preview of pending sync changes (`DiffTreeViewModel` + `ISynchronizerService`), Refresh |
| Loadout Group Files | `Pages/LoadoutGroupFilesPage/` | File tree of a mod group / External Changes; open editor, delete file/folder (`LoadoutItemGroupHelpers` raw tx deletes) |
| Text Editor | `Pages/TextEdit/TextEditorPageViewModel.cs` | AvaloniaEdit over FileStore content; save = re-hash + `IFileStore.BackupFiles` + tx update (`:85-113`) |
| Downloads | `Pages/Downloads/DownloadsPageViewModel.cs` | Tree grid of `IDownloadsService` rows; per-row pause/resume/cancel; toolbar bulk ops; empty state |
| Settings | `Pages/Settings/SettingsPageViewModel.cs` | See settings inventory below |
| Changelog | `Pages/Changelog/` | Fetches CHANGELOG.md from GitHub raw, version dropdown, markdown render |
| Dev ×3 | `Pages/{DebugControls, ObservableInfo, ProtocolRegistration}/` | Test exception/toast; R3 leak tracker w/ chart; `nxm://protocol-test` self-test |

## (b) Interactive flows the TUI must reimplement

1. **Nexus login/OAuth** — `TopBarViewModel.LoginCommand` → `ILoginManager.LoginAsync()`; `IOAuthJob` appears in `IJobMonitor`; `Overlays/Login/NexusLoginOverlayService.cs` (hosted service) shows the login URI from `oAuthJob.LoginUriSubject`. CLI equivalents exist (`nexus-login`, `nexus-api-key` verbs). Session-expired toast (`MainWindowViewModel.cs:208-226` on `OAuthMessages.SessionExpired`). **TUI: print URL, wait for callback job — clean seam.**
2. **Welcome/first-run overlay** — `Overlays/Welcome/WelcomeOverlayViewModel.cs` (gated by `WelcomeSettings.HasShownWelcomeMessage`).
3. **Add (manage) a game** — `MyGamesViewModel.AddGameHandler (:272)`: `ILoadoutManager.CreateLoadout(installation)` (as `CreateLoadoutJob`); external-changes detection → 3-way dialog (Cancel/Keep/Clean — `ShowCleanGameFolderDialog :326`); on Clean: tx deletes + `game.Synchronizer.Synchronize` (`CleanGameFolder :360`); navigate to Library. ⚠ Dialog + tx logic lives in the VM — must extract.
4. **Remove game (unmanage)** — `MyGamesViewModel.RemoveAllLoadoutsCommand (:132)`: counts library files/size + collections, `RemoveGameOverlay` (also delete downloads?), then `ISynchronizerService.UnManage` + optional `ILibraryService.RemoveLibraryItems` + `CollectionDownloader.DeleteCollection` (`RemoveGame :259`).
5. **Create/clone/delete loadout** — `GameLoadoutsSectionEntryViewModel` (create), `LoadoutCardViewModel` (delete/copy), spine flyout (`SpineViewModel :284`).
6. **Install a mod (incl. FOMOD wizard)** — `LibraryViewModel.InstallItems` → `ILoadoutManager.InstallItem(item, loadout, parent, installer)` (`:1050`). FOMOD goes through `IGuidedInstaller`; GUI impl `Games.FOMOD.UI/GuidedInstallerUi.cs` (own window, TCS per step, close=cancel). Headless impls exist (`NullGuidedInstaller`, `PresetGuidedInstaller`). **TUI: console step-walker — cleanest seam in the codebase.**
7. **Advanced (manual) installer** — keyed service `"AdvancedManualInstaller_Direct"`; GUI handler `Games.AdvancedInstaller.UI/AdvancedManualInstallerUI.cs`: modal, left archive tree / right deployment-target tree with **suggested locations**, mapping preview, create-folder, Install/Cancel, UnsupportedModPage. Produces `DeploymentData.CreateLoadoutItems(...)`. Has `Headless` flag → `NotSupported` when no UI. **TUI: rebuild as two-pane mapping flow or defer (headless degrades gracefully).**
8. **Collection install wizard** — `CollectionDownloadViewModel`: required/optional tabs, per-item Install/Download(Nexus|External)/**Manual-download overlay**, bulk download-required (premium-gated via `loginManager.EnsureLoggedIn` + premium dialog), install-required → `InstallCollectionJob.Create`; progress from `CollectionDownloader.DownloadedItemCountObservable`; update check via `NexusModsLibrary.GetLastPublishedRevisionNumber`; markdown install instructions parsed from collection.json (`:436-467`); delete revision; view on Nexus. **Manual-download overlay** (`ManualDownloadRequiredOverlay.cs`): shows expected MD5/size/instructions, opens browser, file picker, hash-verifies via `ILibraryService.AddLocalFile`, deletes on mismatch.
9. **Collection/nxm deep links** — `LibraryViewModel.AddCollectionFromLinkCommand (:346)`: `CollectionUrlParser` → GraphQL revision resolve → `IIpcProtocolHandler` for `nxm` (`App.Cli/Types/IpcHandlers/NxmIpcProtocolHandler.cs`); same handler serves OS protocol invocations (+ `ror2mm://`). Results as toasts driven by `CliMessages.CollectionAddStarted/Succeeded/Failed` on `IEventBus` (`MainWindowViewModel :142-206`). **TUI subscribes to the same event bus.**
10. **mod.io from link + API-key prompt** — `LibraryViewModel (:275)`: URL parse, first-use key dialog → `ModIoSettings.ApiKey`, `IModIoLibrary.ResolveLatestFile` + `CreateDownloadJob` + `AddDownload`, duplicate detection.
11. **Mod update flow** — worst-concentrated flow (§d item 1): Update Selected / Update-and-keep-old / Update All with premium/free branching (`:482-856, 1120-1206`), parallel download (`SemaphoreSlim(DownloadSettings.MaxParallelDownloads)`, `ProcessDownloadsInParallel :702`), `ReplaceLinkedItemsInAllLoadouts`, multi-collection confirm dialogs, retry-failed dialog, keep-or-delete-failed-installs dialog, cleanup of old items not in read-only collections (`:1216`), per-mod hide/show updates via `IModUpdateFilterService` (`:902`), premium upsell dialog.
12. **Apply + launch** — `ApplyControlViewModel.Apply` → `Synchronize(loadoutId)`; `ExecutableInUseException` → messagebox; ApplyDiff preview page; `LaunchButtonViewModel` → `IToolManager.RunTool`; running-state via `GameRunningTracker`. CLI equivalent: `loadout synchronize` verb.
13. **Conflicts & load order** — `Pages/Sorting/FileConflicts/FileConflictsViewModel.cs`: win/lose counts from DuckDB queries over `synchronizer.PriorityGroups`/`ConflictingPaths` (`:397-431`), move up/down + drag-drop → `ILoadoutManager.ResolveFileConflicts(winnerIds, loserId)` / `LoseAllFileConflicts`; per-path conflict report dialog (markdown). `Pages/Sorting/LoadOrder/LoadOrderViewModel.cs`: per-variety sort orders (`ISortOrderVariety` from `game.SortOrderManager`), move up/down/drag-drop → `MoveItems/MoveItemDelta`, direction toggle.
14. **Collection publishing** — `LoadoutViewModel.CommandShareCollection (:165)`: visibility dialog → `CollectionCreator.CreateCollection` → success dialog → open page; draft upload / upload+publish (`:247-308`); `ChangeCollectionStatus`; copy URL to clipboard (`IAvaloniaInterop.SetClipboardTextAsync`).
15. **Delete library items** — `Pages/Library/LibraryItemRemover.cs` + `LibraryItemDeleteWarningDetector` + `Overlays/LibraryDeleteConfirmation/` (shows using loadouts) → `RemoveLibraryItems`. Duplicates: `LibraryDuplicateFinder`.
16. **File pickers** (3 uses): Library "Add from drive" (`:1085`, `IStorageProvider.OpenFilePickerAsync`, zip/7z/rar filter → `AddLocalFile`); manual-download overlay; settings storage-location picker (`Controls/Settings/.../SettingPathsViewModel.cs`). **TUI: plain path prompts.**
17. **Progress surfaces**: spine download button (aggregate % + MB/s), ApplyControl status text, LoadoutBadge sync state, in-page job progress via `IJobMonitor`. Toasts: `Notifications/WindowNotificationService.cs` (bottom-center, max 4, 5 s; **toast buttons accepted by the interface but unimplemented** — line 51 TODO).
18. **App self-update** — `Overlays/Updater/UpdateChecker.cs` + `UpdaterViewModel.CreateIfNeeded` (GitHub releases via `Networking.GitHub`), enqueued at startup (`MainWindowViewModel :99-114`), "skip version" in `UpdaterSettings`, opens release in browser.
19. **Unhandled-exception modal** — `MainWindowViewModel.ConnectErrors (:358)`: `IObservableExceptionSource` (NLog target `App/ObservableLoggingTarget.cs`) → MessageBox when `LoggingSettings.ShowExceptions`.
20. **Dialog system** — `Dialog/DialogFactory.cs` (`CreateStandardDialog`: title/text/markdown/heading/icon/input-label/input-text + `DialogButtonDefinition[]` w/ Accept/Reject/Destructive/Primary styling) via `IWindowManager.ShowDialog` → `StandardDialogResult{ButtonId, InputText}`; blocking flows via `Overlays/OverlayController.cs` (`EnqueueAndWait`). **A TUI needs exactly two primitives: modal prompt-with-buttons(+input) and blocking overlay.**

## (c) UI infrastructure patterns

- **Reactive stack is hybrid, migrating ReactiveUI → R3**: `UI.Sdk/AViewModel.cs` = ReactiveUI `ReactiveObject` + activator; `[Reactive]` via ReactiveUI.Fody; commands mixed ReactiveUI/R3; `BindableReactiveProperty` (R3) for page state; `ObservableCollections.R3` bridges.
- **DynamicData everywhere** (SourceCache/SourceList, `ObserveAll(conn)` MnemonicDB changesets, Transform/Filter/Group/SortAndBind, `.OnUI()` hops). **A TUI can keep the same pipelines** — `.OnUI()` becomes no-op/terminal-refresh tick.
- `src/Apocrypha.UI` is an **empty husk** (csproj only). Nothing to port.
- `UI.Sdk` holds: `AViewModel<TInterface>`, view-locator contracts, **Settings UI SDK** (`Settings/SectionDescriptor.cs`, `APropertyValueContainer<T,TOptions>` w/ HasChanged/Update/ResetToPrevious; containers: Boolean, SingleValueMultipleChoice, ConfigurablePaths), `DialogButtonDefinition` + enums, icon abstraction (`Icons/IconValue(s).cs` — MaterialDesign via Projektanker), `DispatcherHelper`.
- **TreeDataGrid component system** (`App.UI/Controls/TreeDataGrid/`): `CompositeItemModel<TKey>` = dictionary of typed components (Name/String/Size/Date/Version/Image/Value/action components); `TreeDataGridAdapter<TModel,TKey>` base (roots observable, selection, hierarchical/flat toggle, drag-drop subjects, column creation, message routing via `MessageSubject` OneOf records); sort state persists in settings. **TUI analog: same component model can back table widgets; drop cell templates, keep components/columns/selection/messages 1:1.**
- View location & DI (`InjectedViewLocator`, `AddViewModel/AddView`), Fody weaving, ~30 `*DesignViewModel.cs` — GUI-only.
- **Image pipelines** (`App.UI/ImagePipelines.cs`): keyed `IResourceLoader<EntityId|Uri|Hash, Bitmap>` singletons (collection art, avatars, thumbnails, installer images, markdown images) w/ fallbacks + Skia resize. **Drop entirely** (optionally kitty/sixel later).
- **Markdown rendering** (`Controls/MarkdownRenderer/`) used by diagnostics details, changelog, collection instructions, dialogs, conflict reports. TUI: markdown→ANSI or plain-text fallback.
- **Event bus** (`App.UI/EventBus.cs`, `IEventBus` from Sdk): CLI↔GUI messaging (`CliMessages.*`, `OAuthMessages.*`) — **reusable as-is**.

## (d) Leaked business logic — extraction hot spots (ranked)

1. **`Pages/LibraryPage/LibraryViewModel.cs` (1,461 lines)** — the entire mod-update orchestration: premium/free branching, newest→current mapping, parallel download loop w/ semaphore + `TemporaryFileManager`, `ReplaceLinkedItemsInAllLoadouts`, old-item cleanup vs read-only collections, retry/keep-delete failure semantics, hide/show-update filter rules (incl. "all versions hidden" `:902-964`), collection-link→revision→nxm handoff (`:346-399`), mod.io link+key flow (`:275-336`), duplicate removal, file-picker import. **→ extract `IModUpdateWorkflow` + friends.**
2. **`Pages/LoadoutPage/LoadoutViewModel.cs` (939 lines)** — collection publish/visibility/revision-upload orchestration; `HandleToggleItemEnabledState` (static, `:737-812`: enable/disable rules incl. collection-required locks, disabled-parent rule, tx writing `LoadoutItem.Disabled`); `HandleUninstallItem` (recursive tx deletes `:890-913`); `HandleMoveToCollection` (movable-item gating via `NexusCollectionItemLoadoutGroup.IsRequired`); rename writing Nexus API + DB (`:387-408`); `UpdateCollectionInfo` GraphQL round-trip (`:915-927`).
3. **`Pages/LoadoutPage/RequiredDependencyEnabler.cs`** — pure BFS over `NexusModsModRequirement` graph to auto-enable required mods. Zero UI deps → move to Loadouts/Sdk.
4. **`Pages/MyGames/MyGamesViewModel.cs`** — ManageGame / external-change detection (`GetExternalChangesItems` over `LoadoutOverridesGroup`) / `CleanGameFolder` (tx + Synchronize) / `RemoveGame`. All service-shaped.
5. **`Pages/Sorting/FileConflicts/FileConflictsViewModel.cs` (adapter half `:197-462`)** — DuckDB SQL over PriorityGroups/ConflictingPaths, winner/loser computation, move bookkeeping.
6. **`Pages/Library/{LibraryItemDeleteWarningDetector, LibraryDuplicateFinder, LibraryItemRemover}.cs`** — deletion-safety analysis + duplicate detection in the UI project.
7. **`Pages/LoadoutGroupFilesPage/LoadoutItemGroupHelpers.cs`** — file/folder removal via raw tx (its own header says "lifted out… ready for reintegration").
8. **`Helpers/CollectionDeleteHelpers.cs`** — can-delete rules (last-editable-collection guard) mixed with delete + page replacement; rules half is domain logic.
9. **`Controls/Spine/SpineViewModel.cs`** — loadout-visibility/orphan rules **duplicated across Spine, MyGames, MyLoadouts, DownloadsLeftMenu, HomeDashboard** (5 copies of `.Filter(l => l.IsVisible() && gameRegistry.TryGetGameInstallation(...))`) → extract shared query.
10. **`LeftMenu/Loadout/LoadoutLeftMenuViewModel.cs`** — new-library-item badge counting, collection/revision merging; `LeftMenu/Items/CollectionLeftMenuItemViewModel.cs` writes `LoadoutItem.Disabled` tx directly.
11. **`Pages/TextEdit/TextEditorPageViewModel.cs` SaveCommand (`:85-113`)** — hash + FileStore backup + tx inline.
12. **`Pages/CollectionDownload/ManualDownloadRequiredOverlay.cs` CommandAddFile (`:82-119`)** — hash verification + tx rollback inline.

Also: `Pages/ILibraryDataProvider.cs` helpers (`:142-301`) encode update-visibility/hide semantics + install-state derivation; the 6 data providers (`Pages/{NexusMods,Thunderstore,ModIo,LocalFile,ManuallyCreatedArchive,Bundled}DataProvider.cs`, `CollectionDataProvider.cs`) build `CompositeItemModel`s straight from MnemonicDB — reuse only if the TUI adopts the component model, else re-host the query logic.

## (e) Visual candy (drop) vs function (keep)

**Drop:** workspace/panel/tab grid + popout + window-state persistence; all image pipelines/bitmaps/artwork; theme project + designers; animations/spinners/skeletons; Home Dashboard as designed (optional simple "recent games" list); Changelog page (optional); dev pages; toast styling (→ status line + message log; buttons were never implemented anyway); markdown-rendered dialogs (→ plain text); drag-drop (→ move up/down keys — `MoveItemDelta`/`MoveItems` APIs exist); clipboard copy (optional); dev-build banner.

**Keep functional equivalents:** modal prompt/dialog primitive; blocking-overlay primitive (login URL, manual download, delete confirmations); diagnostics severity badges (text); progress reporting (`IJobMonitor`); search/filter on Library & My Games; settings editor over `ISettingsManager.Configs`.

## Settings inventory (for the TUI settings screen)

Fully data-driven: `SettingsPageViewModel` enumerates `ISettingsManager.Configs` properties having `ContainerOptions`, grouped by `Sdk/Settings/Sections.cs` (**General, Advanced, DeveloperTools, Experimental, GameSpecific**). Only 3 container types → 3 TUI widgets: toggle (Boolean), combo (SingleValueMultipleChoice), path picker (ConfigurablePaths). Save/cancel semantics: `HasChanged` → `Update` / `ResetToPrevious`.

| Setting | Section | File |
|---|---|---|
| Language (8 cultures, restart) | General | `App.UI/Settings/LanguageSettings.cs` |
| Storage Location (archive paths, restart) | General | `DataModel/DataModelSettings.cs:38-53` |
| Max Parallel Downloads (1..max(cpu,16)) | General | `Collections/DownloadSettings.cs` |
| Health Check sensitivity | General | `Abstractions.Games.Diagnostics/DiagnosticSettings.cs` |
| Minimum logging level (restart) | General | `Sdk/LoggingSettings.cs:70-89` |
| Bring window to front | General | `App.UI/Settings/BehaviorSettings.cs` (GUI-only — drop) |
| Log to console (restart) | DeveloperTools | `Sdk/LoggingSettings.cs:90-100` |
| Show exception modal (restart) | DeveloperTools | `Sdk/LoggingSettings.cs:101-111` |
| Start CLI Backend | DeveloperTools | `SingleProcess/CliSettings.cs` |
| Enable unsupported games (restart) | Experimental | `App.UI/Settings/ExperimentalSettings.cs` ⚠ lives in UI project — relocate |
| Enable Xbox Game Pass (restart) | Experimental | `Backend/Games/Locators/GameLocatorSettings.cs` |
| Enable Thunderstore (restart) | Experimental | `Abstractions.Thunderstore/ThunderstoreSettings.cs` |
| Enable mod.io (restart) | Experimental | `Abstractions.ModIo/ModIoSettings.cs` |
| Full game backup ×4 games | Experimental | per-game settings files |

Non-surfaced but behaviorally needed: `AlertSettings` (dismissed banners), `UpdaterSettings.VersionToSkip`, `WelcomeSettings`, `TextEditorSettings`, `TreeDataGridSortingStateSettings`, `FileExtractorSettings`, `FileHashesServiceSettings`, `BannerlordSettings.BetaSorting`.

## Bottom line for the TUI

- Reimplement **19 pages as screens** (13 user-facing + 3 dev + New Tab + Settings), **3 left menus** as context-sensitive command lists, spine as game/workspace switcher, topbar as global command bar.
- Reimplement **2 modal primitives** (dialog-with-buttons+input; blocking overlay) — everything routes through them.
- Reuse: `IJobMonitor`, `IEventBus`, `ILoginManager`/OAuth job, `IGuidedInstaller` seam, `ILoadoutManager`/`ILibraryService`/`ISynchronizerService`/`CollectionDownloader`/`CollectionCreator`/`IModUpdateService`, settings metadata model.
- **Extract before porting** (§d items 1–12).
