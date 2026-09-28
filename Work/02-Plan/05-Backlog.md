# Plan 05 — Working Backlog (task-level)

> Checkbox-format working list. File paths cite the *Apocrypha* repo (`/home/sirjeager/Source/Apocrypha`) for Phases 0; TUI repo paths for Phases 1+. Keep this file updated as work proceeds — it is the living task list; [`03-Roadmap-and-Phases.md`](03-Roadmap-and-Phases.md) holds the gates/milestones.

## Phase 0 — Decouple & Extract (Apocrypha repo, branch e.g. `tui-decoupling`)

### 0.1–0.4 Dependency leak cuts
- [ ] 0.1 Relocate `Language.Downloads_UnknownDownload` (used at `src/Apocrypha.Library/DownloadsService.cs:9,281,285`) into a non-UI resource or constant; remove `App.UI` ref from `src/Apocrypha.Library/Apocrypha.Library.csproj:8`.
- [ ] 0.2 Move `SectionDescriptor` (and needed icon abstraction or drop `IconFunc`) from `Apocrypha.UI.Sdk/Settings/` into `Apocrypha.Sdk/Settings/`; update `src/Apocrypha.Backend/ServiceExtensions.cs:110-140`; remove `UI.Sdk` ref from `Apocrypha.Backend.csproj:7`. Keep GUI settings page working (it consumes the same descriptor).
- [ ] 0.3 Remove unused `UI.Sdk` ref: `src/Apocrypha.Games.RedEngine/Apocrypha.Games.RedEngine.csproj:12`.
- [ ] 0.4 Move `AddDiagnosticWriter` (`src/Apocrypha.App.UI/DiagnosticSystem/`) to `Abstractions.Games.Diagnostics` or DataModel; update `tests/Games/Apocrypha.Games.TestFramework/ALoadoutDiagnosticEmitterTest.cs:8`; remove `App.UI` ref from `Apocrypha.Games.TestFramework.csproj:9`.
- [ ] 0.4b (optional hygiene) Remove dead `IDownloadProtocolHandler` (`src/Apocrypha.App.Cli/Types/`), the `WithProgress<T>(token, fn)` stub (`Abstractions.Cli/RendererExtensions.cs:144-148`), unused `isUserLogged` (`NxmIpcProtocolHandler.cs:70`).
- [ ] Gate grep: no `Apocrypha.*` (non-UI) csproj references any `*.UI*` project.

### 0.5 Mod-update workflow extraction (largest item — do first among extractions)
- [ ] 0.5a Write characterization tests against current behavior via `LibraryViewModel` internals or thin seams (use offline fakes: `IModUpdateService`, `ILibraryService`, `NexusModsLibrary`; networked paths rely on the nightly lane).
- [ ] 0.5b Create `src/Apocrypha.Workflows/` (new headless project, refs Abstractions + DataModel only) with `IModUpdateWorkflow`: `UpdateSelectedAsync(items, opts{KeepOld, MultiCollectionPolicy})`, `UpdateAllAsync(loadout/game scope)`, `RetryFailedAsync`, hide/show-update filter ops (rules from `LibraryViewModel.cs:482-856,902-964,1120-1216`).
- [ ] 0.5c Move `ProcessDownloadsInParallel` (semaphore + `TemporaryFileManager` usage, `:702`) and `RemoveOldLibraryItemsIfNotInReadOnlyCollections` (`:1216`) into the service.
- [ ] 0.5d Refactor `LibraryViewModel` to call the workflow; dialogs remain in the VM (policy callbacks injected: service returns "needs decision" results, VM/TUI resolves via prompt).
- [ ] 0.5e Collection-link→revision→nxm handoff (`:346-399`) + mod.io link/key flow (`:275-336`) → `ILinkImportWorkflow` (same project).

### 0.6 Loadout-item workflow
- [ ] Extract `HandleToggleItemEnabledState` (`LoadoutViewModel.cs:737-812`), `HandleUninstallItem` (`:890-913`), `HandleMoveToCollection` gating, and `CollectionLeftMenuItemViewModel` disabled-tx writes → `ILoadoutItemWorkflow`.
- [ ] Move `RequiredDependencyEnabler.cs` (pure BFS) to `Abstractions.NexusModsLibrary` or Workflows; add unit tests.

### 0.7 Game-management workflow
- [ ] Extract `MyGamesViewModel` ManageGame / `GetExternalChangesItems` / `CleanGameFolder` / `RemoveGame` (`:132,259,272,326,360`) → `IGameManagementWorkflow`; keep the 3-way dialog in the presentation layer via a decision-callback.

### 0.8 Collection workflow
- [ ] Extract publish/visibility/draft-upload/upload-publish/rename/`UpdateCollectionInfo` (`LoadoutViewModel.cs:165,247-308,387-408,915-927`) → `ICollectionWorkflow` (wraps `CollectionCreator`).
- [ ] Extract `CollectionDeleteHelpers` can-delete rules → workflow; leave page-replacement in GUI.

### 0.9 Remaining relocations
- [ ] `LibraryItemDeleteWarningDetector`, `LibraryDuplicateFinder`, `LibraryItemRemover` (`App.UI/Pages/Library/`) → `ILibraryMaintenance`.
- [ ] `FileConflictsViewModel` query/resolution half (`:197-462`) → `IConflictQueries` (keep DuckDB SQL).
- [ ] `LoadoutItemGroupHelpers` (raw tx file/folder removal) → workflow.
- [ ] Shared visible-loadouts query (dedupe 5 copies: Spine/MyGames/MyLoadouts/DownloadsLeftMenu/HomeDashboard) → one extension method.
- [ ] Data providers (`App.UI/Services.cs:307-324` registrations + `Pages/*DataProvider.cs`) → `ILibraryDataQueries` (return plain row models, not `CompositeItemModel`).
- [ ] `ExperimentalSettings` (`App.UI/Settings/`) → Sdk or Backend (it gates headless behavior).
- [ ] `TextEditorPageViewModel.SaveCommand` logic (`:85-113`) → `IFileEditWorkflow`; `ManualDownloadRequiredOverlay.CommandAddFile` verify/rollback (`:82-119`) → collection workflow.
- [ ] 0.10 Tag `tui-seed-v0`; write handoff note `docs/TUI-SEED.md`.

## Phase 1 — Seed & Strip (Apocrypha.TUI repo)

- [ ] 1.1 `git clone ../Apocrypha Apocrypha.TUI && cd Apocrypha.TUI && git remote rename origin upstream && git remote add origin <new> && git checkout -b main tui-seed-v0`; commit the `Work/` folder.
- [ ] 1.2 Strip commit:
  - delete `src/{Apocrypha.App.UI, Apocrypha.UI, Apocrypha.UI.Sdk, Apocrypha.Themes.NexusFluentDark, Apocrypha.Games.FOMOD.UI, Apocrypha.Games.AdvancedInstaller.UI}`
  - delete `tests/{Apocrypha.UI.Tests, Games/Apocrypha.Games.AdvancedInstaller.UI.Tests}`
  - rework `src/Apocrypha.App` → keep as thin shared host lib OR fold into new `src/Apocrypha.Tui` (repurposed from empty `Apocrypha.Cli` slot; rename in sln)
  - prune `Directory.Packages.props`: Avalonia.*, TreeDataGrid, SkiaSharp, LiveCharts, Markdown.Avalonia, ReactiveUI.Fody, Projektanker.* (keep Spectre, MemoryPack, System.CommandLine)
  - remove GUI-only settings/registrations; keep `SingleProcess`, `ProxyConsole`, `App.Cli` untouched
- [ ] 1.3 Host: `Apocrypha.Tui/Program.cs` per Plan 02 §2 (copy semantics from `Apocrypha.App/Program.cs:43-133`); `Composition/AddTuiApp.cs`; friendly `SingleProcessLockException` handling (R5); **host-composition smoke test** (full resolve + migrations on in-memory DB; TypeFinder-completeness analog).
- [ ] 1.4 Terminal.Gui spike: pin exact v2.x version in `Directory.Packages.props`; `Shell/{ScreenStack, CommandBar, StatusLine, DialogService, OverlayHost}`; fake-driver test harness; validate: TableView w/ 10k rows, TreeView, Wizard, MessageBox, file dialog. **Spike gate → confirm D2 or trigger fallback (R3).**
- [ ] 1.5 CI: adapt `.gitea/workflows/ci.yaml` paths + guards; GitHub release workflow (PupNet) dry-run; README badge cleanup.

## Phase 2 — Shell & Core Loop

- [ ] 2.1 `Screens/Home` (recent games + activity; reuse HomeDashboard queries via `ILibraryDataQueries`).
- [ ] 2.2 `Screens/Games` + manage/remove/external-changes prompts (`IGameManagementWorkflow`); supported-games browse (search over `IEnumerable<IGameData>`).
- [ ] 2.3 `Screens/Loadouts` + create/clone/delete (`ILoadoutManager`, `CreateLoadoutJob` progress).
- [ ] 2.4 Apply footer widget: `ISynchronizerService.Synchronize` + `SynchronizeLoadoutJob.StatusMessage`; `ExecutableInUseException` dialog; `GetApplyDiffTree` preview; Launch via `IToolManager.RunTool(IRunGameTool)` + running-state poll (mirror `GameRunningTracker`); recognize-version via `ILocalGameVersionRecognizer.RecognizeInBackground` + job progress.
- [ ] 2.5 Jobs panel (`IJobMonitor.GetObservableChangeSet`), status line (login state, aggregate download %, `HttpTrafficMonitor` budget), message log screen (`IEventBus` `CliMessages`/`OAuthMessages` + NLog warnings).
- [ ] 2.6 `Screens/LoadoutMods` (list + toggle/uninstall/move via `ILoadoutItemWorkflow`; collection-required locks).
- [ ] G2 scripted demo + fake-driver tests for navigation/apply/launch.

## Phase 3 — Library & Install

- [ ] 3.1 `Screens/Library` over `ILibraryDataQueries` (TableView columns: name/version/size/downloaded/installed-in/collections; search filter; "Install to:" collection selector via `LoadoutQueries2.MutableCollections`).
- [ ] 3.2 Install → `ILoadoutManager.InstallItem` (installer choice when multiple; surface `NotSupported(reason)` incl. advanced-installer gap message).
- [ ] 3.3 `Seams/TuiGuidedInstaller` + `Screens/GuidedInstaller` (step render per contract table in Analysis 04 §3.3; validator reuse; Percent bar; Cancel/Back/Next keys; `OptionImage` → text fallback note). Test with `tests/Games/Apocrypha.Games.FOMOD.Tests/TestCases/` fixtures via fake driver.
- [ ] 3.4 Add-from-disk path prompt → `ILibraryService.AddLocalFile`; add-from-link (Nexus collection URL via `CollectionUrlParser`; mod.io via `ModIoUrls.TryParseModUrl` + key check → `modio set-api-key` equivalent settings write).
- [ ] 3.5 `Screens/GroupFiles` (tree; delete via workflow; `open-in-$EDITOR`: extract from FileStore → edit → `IFileEditWorkflow.Save`).

## Phase 4 — Downloads, Collections, Links, Auth

- [ ] 4.1 `Screens/Downloads` (`IDownloadsService.AllDownloads` → table w/ progress bars; pause/resume/cancel row + bulk; per-game filter).
- [ ] 4.2 `Seams/TuiLoginFlow`: overlay w/ URL (open via `IOSInterop.OpenUri` + copy + paste-callback input → `OAuth.AddUrl` / `protocol-invoke -u`); 3-min timeout countdown; `OAuthMessages.SessionExpired` re-prompt; API-key entry (writes same settings as `nexus-api-key` verb); GOG (`IClient.AuthUrl`) same shape; Steam QR = surface existing `steam login` verb output. **Test both desktop and SSH-paste paths (R11).**
- [ ] 4.3 `Screens/CollectionInstall` (required/optional tabs; per-item Download/Install/Manual; bulk download-required w/ premium check via `ILoginManager.EnsureLoggedIn`; live status from `CollectionDownloader.GetStatusObservable` + `DownloadedItemCountObservable`; manual-download overlay: expected MD5/size, browser open, path prompt, `AddLocalFile` verify, mismatch cleanup; markdown install-instructions → plain text render).
- [ ] 4.4 `Screens/CollectionDetail` (metadata, enable/uninstall, update-to-revision check via `GetLastPublishedRevisionNumber`, make-editable-copy via `ICollectionWorkflow`).
- [ ] 4.5 Protocol E2E: TUI registers `UriSchemeRegistration` on boot (unchanged service); verify browser→desktop-entry→client→TUI-main→EventBus status for `nxm://` mod + collection + `ror2mm://`; self-test screen for `nxm://protocol-test` (replaces GUI dev page).

## Phase 5 — Parity Features

- [ ] 5.1 Updates screen/actions via `IModUpdateWorkflow` (selected/all/keep-old/hide-show/retry-failed; premium upsell = informational prompt).
- [ ] 5.2 `Screens/SortOrder` (varieties from `game.SortOrderManager`; move up/down/top/bottom/page + multi-select → `MoveItemDelta`/`MoveItems`; direction toggle) and `Screens/Conflicts` (`IConflictQueries`; resolve winner/loser keys; per-path report view).
- [ ] 5.3 `Screens/Diagnostics` (severity filter toggles; `DiagnosticManager.GetLoadoutDiagnostics` observable; PlainText writer details).
- [ ] 5.4 `Screens/Settings` (enumerate `ISettingsManager.Configs` w/ `ContainerOptions`; 3 widgets; restart-required markers; sections from `Sdk/Settings/Sections.cs`).
- [ ] 5.5 `Screens/Revisions` (`UndoService.RevisionsFor` table + `RevertTo` confirm).
- [ ] 5.6 `Screens/Diff` polish (`FileDiffTree` render + refresh); self-update check (GitHub releases; skip-version setting; open-in-browser).
- [ ] G5 parity checklist sign-off (walk Analysis 03 §a/§b item by item: ✅ / deferred-by-D7 / dropped-by-D7).

## Phase 6 — Hardening & Release

- [ ] 6.1 Perf baseline: timing harness (loadout switch, apply, install+extract, library ingest) over a real-size datastore (mirror CODE_REVIEW_TODO item 27 guidance); compare vs GUI build; fix regressions.
- [ ] 6.2 Fake-driver integration tests: navigation matrix, dialog primitive, FOMOD wizard happy/abandon paths, downloads table ops.
- [ ] 6.3 Startup hardening: cold-start timing budget; 100× boot/quit loop; sync-file stale-entry + heartbeat-kill scenarios; `as-main` verb while TUI is Main.
- [ ] 6.4 Packaging: PupNet AppImage+zip (`INSTALLATION_METHOD_*`), desktop entry + icon install under AppImage, protocol registration verification on clean VM, coexistence test with GUI install (R4), self-contained single-file publish check.
- [ ] 6.5 Docs: README (features, keyboard map, install), MIGRATING-FROM-GUI.md, CONTRIBUTING (inherited + TUI notes), CHANGELOG.
- [ ] 6.6 Release v0.1.0-alpha (draft → publish); announce/discord hooks inherited from release workflow.

## Standing engineering rules (all phases)

1. Screens call services; **no TxFunc/domain logic in `Apocrypha.Tui`** (CI grep gate, mirrors 0.9 spirit).
2. Every extraction lands with tests *before* the old code is deleted.
3. Schema fingerprint + "tests actually ran" CI guards are never disabled.
4. `RequiresNetworking` traffic stays out of PR CI (nightly lane only).
5. Decisions that deviate from this plan get appended to `01-Strategy-and-Decisions.md` (ADR-style) — no silent drift.
