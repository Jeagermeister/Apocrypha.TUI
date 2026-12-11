# Analysis 02 — Headless Core (the functionality the TUI drives)

> **Status (2026-09-27, Go-rewrite revision):** this is the **behavioral spec for the Go core** (store/sync/library/downloads/collections/jobs) — the synchronizer rules table and guards documented here are ported exhaustively (Plan D8). C# code is not reused.

> Source: [Apocrypha](https://github.com/Jeagermeister/Apocrypha). Paths relative to repo root.
> Focus: loadouts/synchronizer, library & install pipeline, downloads, collections, GC, jobs — and their UI-independence.

## Layer map (where business logic lives)

| Layer | Projects | Role |
|---|---|---|
| Primitives | `src/Apocrypha.Sdk` | Jobs system, ProxyConsole renderer abstractions, file store, hashes, core entities |
| Contracts | `src/Apocrypha.Abstractions.*` | Interfaces + MnemonicDB models |
| Platform impl | `src/Apocrypha.Backend` | JobMonitor, game locators/registry, 7-Zip extractor, OS interop, process runner, settings |
| Data/core impl | `src/Apocrypha.DataModel` | MnemonicDB host, `LoadoutManager`, `SynchronizerService`, `NxFileStore`, GC runner, `UndoService`, CLI verbs |
| Features | `Library`, `Collections`, `Networking.*`, `Games.*` | Ingest, downloads, collection install, mod sources, per-game installers/synchronizers |
| Hosts | `App` (GUI), `App.Cli`, `ProxyConsole` | Composition root; verbs; Spectre renderer |

**Proof of headless-drivability:** `Program.cs:150-165,281-288` supports `ShowUI == false` — full app (migrations, DB, jobs, verbs) without ever building the Avalonia `App`.

## 1. Loadouts

### Model
- `Loadout` entity — `Sdk/Loadouts/Models/Loadout.cs`: Name, ShortName, LocatorIds (game-version identity), GameVersion, Installation→`GameInstallMetadata`, Revision (increments per change), LoadoutKind (Default/Deleted/VanillaState), LastAppliedDateTime. `ReadOnly.IsVisible()`.
- Item tree (`Abstractions.Loadouts/Models/`): `LoadoutItem` (Name, `Disabled` marker, Loadout, optional Parent) → `LoadoutItemGroup` → `LoadoutItemWithTargetPath` (TargetPath GamePath) → `LoadoutFile` (Hash/Size — content-addressed; no disk path until sync). Also `DeletedFile` (reified deletion), `CollectionGroup` (`IsReadOnly`), `LibraryLinkedLoadoutItem`, `LoadoutOverridesGroup`, `LoadoutGameFilesGroup`, `SortOrder`, `LoadoutSnapshot` (undo markers), `DiskStateEntry`, `GameBackedUpFile` (GC root).
- Applied-state bookkeeping on `GameInstallMetadata` (`Sdk/Games/Models/`): `LastSyncedLoadout`, `LastSyncedLoadoutTransaction`, `LastScannedDiskStateTransaction`, `InitialDiskStateTransaction`, `SwitchInProgressLoadout` (crash-recovery marker).
- Undo/revisions: `DataModel/Undo/UndoService.cs` — `RevisionsFor(loadout)` (SQL), `RevertTo(revision)`; headless verbs `loadout revisions` / `loadout revert` (`DataModel/CommandLine/Verbs/LoadoutManagementVerbs.cs:316-350`).
- Reactive queries: `LoadoutObservables.cs` — `LoadoutQueries2.RevisionsWithChildUpdates(conn, loadoutId) : IObservable<Loadout.ReadOnly>` (HyperDuck SQL over datoms); `CollectionGroupLoaderExtensions.MutableCollections`.

### Synchronizer (3-way merge against disk)
- Contract: `Abstractions.Loadouts.Synchronizers/ILoadoutSynchronizer.cs` — BuildSyncTree, MergeStates, ProcessSyncTree, RunActions, Synchronize, GetDiskStateForGame, ShouldSynchronize, LoadoutToDiskDiff, ReindexState, ResetToOriginalGameState.
- Impl: `ALoadoutSynchronizer.cs` (~1,630 lines; `DefaultSynchronizer.cs` is the concrete subclass most games use). Merged sources per path (`SyncTreeNode.cs`): **Disk(current)** (re-indexed via `IGameLocationsService.IndexGame` → `DiskStateEntry`; merge-join read-back, `:361-413`), **Previous** (`AsOf(LastSyncedTx)`), **Loadout(desired)** (`synchronizer.WinningFiles` SQL + game files from `IFileHashesService` + intrinsic files + deleted-file suppression; `BuildSyncTree :222-355`).
- Rules engine: `ProcessSyncTree (:442-462)` computes a `Signature` bitmask (`Rules/Signature.cs`) → `Actions` (`Rules/Actions.cs`: BackupFile, IngestFromDisk, AdaptLoadout, AddReifiedDelete, DeleteFromDisk, ExtractToDisk, WriteIntrinsic, WarnOfConflict, WarnOfUnableToExtract) via exhaustive `Rules/ActionMapping.cs`.
- Execution: `RunActions (:465-567)` — one MnemonicDB transaction, phase strings to `SynchronizeLoadoutJob` (R3 `BindableReactiveProperty<string> StatusMessage`); `ActionExtractToDisk (:855-939)` materializes from `IFileStore.ExtractFiles` with `(current,max)` progress; commit records LastSynced tx ids + LastAppliedDateTime, retracts `SwitchInProgressLoadout` atomically, cleans empty dirs, then coalesced archive GC (2-min).
- `Synchronize (:1122-1163)` adds: interrupted-switch recovery, locator-id update, true A→B diff when swapping loadouts (sync outgoing → activate incoming), `GuardAgainstVanishedGameFiles` mass-delete failsafe, overrides reprocessing.
- Diff preview without applying: `LoadoutToDiskDiff` → `FileDiffTree` (`Abstractions.Loadouts/Files/Diff/`), surfaced via `ISynchronizerService.GetApplyDiffTree`.

### Public APIs a host calls
- **`ISynchronizerService`** (`Abstractions.Loadouts/ISynchronizerService.cs`; impl `DataModel/Synchronizer/SynchronizerService.cs`): `Synchronize(LoadoutId)` (the Apply button; throws `ExecutableInUseException`), `UnManage(installation, runGc, cleanGameFolder)`, `GetApplyDiffTree`, `TryGetLastAppliedLoadout`, observables `LastAppliedRevisionFor`, `StatusForGame : IObservable<GameSynchronizerState>` (Idle/Busy), `StatusForLoadout : IObservable<LoadoutSynchronizerState>` (Pending/OtherLoadoutSynced/NeedsSync/Current — throttled diffing, impl `:225-285`).
- **`ILoadoutManager`** (`Abstractions.Loadouts.Synchronizers/ILoadoutManager.cs`; impl `DataModel/LoadoutManager.cs` + `.Queries.cs` + `.TxFuncs.cs`): ManageInstallation, CreateLoadout(job), CopyLoadout, DeleteLoadout(…, GcRunMode), ActivateLoadout, DeactivateCurrentLoadout, GetCurrentlyActiveLoadout, UnManage(job), **InstallItem(libraryItem, loadout, parent, installer)**(job), InstallItemWrapper, RemoveItems, MoveItems, RemoveCollection, CloneCollection, ApplyCollectionDownloadRules, ReplaceItems, ResolveFileConflicts / WinAllFileConflicts / LoseAllFileConflicts (conflict model: `Synchronizers/Conflicts/{ConflictPriority,LoadoutItemGroupPriority}.cs`).
- Jobs (`Abstractions.Loadouts.Synchronizers/Jobs/`): `CreateLoadoutJob`, `SynchronizeLoadoutJob`, `UnmanageGameJob`, `ProcessLoadoutChangesJob`, `IInstallLoadoutItemJob`.
- Tools/launch: `ITool`, `IToolManager` (RunTool is a job); impl `DataModel/ToolManager.cs` — RunTool = synchronize → run → re-synchronize/ingest; process launch via `IProcessRunner` (`Sdk/Process/`; impl `Backend/Process/Runner.cs`).
- Sorting: `ISorter`/`ISortRule` (`Abstractions.Loadouts/Sorting/`; impl `DataModel/Sorting/Sorter.cs`); per-game load orders via `IGame.SortOrderManager`.
- **Existing headless verbs (direct TUI call-site templates):** `DataModel/CommandLine/Verbs/LoadoutManagementVerbs.cs` — `loadouts manage|list|delete-orphaned`, `loadout synchronize|install|reindex|version set|backup-game-files|group list|group items delete|revisions|revert`; also `ToolVerbs.cs`, `ImportExport.cs` (`datamodel export`).

### Progress/cancellation
`Synchronize` reports coarse phase text via `SynchronizeLoadoutJob.SetStatus`; extraction reports `(current,max)`. Cancellation via job system (`IJobMonitor.Cancel`, `JobCancellationToken`); sync's inner file ops mostly use `CancellationToken.None` (`ALoadoutSynchronizer.cs:885`) — sync cancellation granularity is coarse.

**UI-coupling verdict: clean.** Zero `using Avalonia` in Abstractions.Loadouts(.Synchronizers) or DataModel. Reactive deps are console-friendly (R3, System.Reactive, ReactiveUI POCOs, DynamicData). Verified by `tests/Apocrypha.DataModel.Synchronizer.Tests` + `tests/Apocrypha.DataModel.Tests` (headless).

## 2. Library & install pipeline

Archive → game folder happens in **three phases**; files touch disk only at sync:

1. **Ingest** — `Library/AddLibraryFileJob.cs` (created by `AddDownloadJob` or `AddLocalFileJob`): hash (xxHash3+MD5 via `MultiHasherBuilder`), create `LibraryFile`/`LibraryItem` in caller's tx (`:147-162`); archive detection via `IFileExtractor.CanExtract` (impl `Backend/FileExtractor/FileExtractor.cs`, extractors `SevenZipExtractor` + `ManagedZipExtractor`, chosen by header `SignatureChecker`); extract to temp, recurse into nested archives, create `LibraryArchive` + `LibraryArchiveFileEntry` per contained file (`AnalyzeFile :81-123`); back every leaf into the Nx store (`IFileStore.BackupFiles`; impl `DataModel/NxFileStore.cs`).
2. **Install** — `ILoadoutManager.InstallItem(...)` → `DataModel/InstallLoadoutItemJob.cs`: iterate `IGame.LibraryItemInstallers`, each in a **sub-transaction** (`ExecuteInstallersAsync :104-149`); first `Success` wins, `NotSupported(reason)` continues; on success stamps `LibraryLinkedLoadoutItem` + conflict-priority bookkeeping (`LoadoutManager.cs:424-438`). Fallback `AdvancedManualInstaller` returns `NotSupported` when no UI handler registered (`Games.AdvancedInstaller/AdvancedManualInstaller.cs:22,43`) — headless fails loudly for unmatched archives.
3. **Deploy** — synchronizer `Actions.ExtractToDisk` pulls each `LoadoutFile.Hash` from `IFileStore` to the game folder. **An install is a pure DB transaction until Apply.**

Installer contracts: `Abstractions.Library.Installers/{ILibraryItemInstaller, ILibraryFileInstaller, ILibraryArchiveInstaller, InstallerResult(Success|NotSupported), A*Installer}`. Workhorse: `Games.Generic/Installers/GenericPatternMatchInstaller.cs` (matches archive tree against `InstallFolderTarget`s from `Sdk/Games/InstallFolderTarget.cs`, emits `LoadoutFile` entities). FOMOD: `Games.FOMOD/FomodXmlInstaller.cs`.

**`ILibraryService`** (`Abstractions.Library/ILibraryService.cs`; impl `Library/LibraryService.cs`): `AddDownload(IJobTask<IDownloadJob, AbsolutePath>)`, `AddLocalFile(path)`, `AddLibraryFile(tx, path)`, `LoadoutsWithLibraryItem(s)` / `CollectionsWithLibraryItem(s)` (back-refs), `RemoveLibraryItems(items, GcRunMode)`, `ReplaceLinkedItemsInAllLoadouts` (mod-update swap, with `IgnoreReadOnlyCollections` option).

Interactive installs: `IGuidedInstaller` (`Abstractions.GuidedInstallers/IGuidedInstaller.cs`) is a clean, UI-agnostic interface — see Analysis 04 §3.3. Non-interactive impls already exist (`NullGuidedInstaller`, `Games.FOMOD/CoreDelegates/PresetGuidedInstaller.cs`).

**UI-coupling verdict: near-clean.** One trivial cut: `Library.csproj:8 → App.UI` for `Language.Downloads_UnknownDownload` (`DownloadsService.cs:9,281,285`).

## 3. Downloads

- Contracts: `Abstractions.Downloads/IDownloadJob.cs` (`IJobDefinition<AbsolutePath>`, Destination, AddMetadata), `ILibraryDownloadJob.cs` (DisplayName, GameId, DownloadPageUri, InnerJob — wrapper jobs expose the inner HTTP job), `Abstractions.HttpDownloads/IHttpDownloadJob.cs` (Uri).
- HTTP transfer: `Networking.HttpDownloader/HttpDownloadJob.cs` — `SupportsPausing => true`; HEAD pre-flight (Content-Length/ETag/Accept-Ranges, `FetchMetadata :297-316`); resume via `Range`/`If-Range` (`:249-295`); state persists across pause (`HttpDownloadState :359-368`); corruption guards (200-after-partial reset `:182-200`; short-body rejection `:220-238`); Polly retry ×3 exp-backoff+jitter (`:318-339`). No intra-file chunking (serial per file); parallelism is across jobs at call sites.
- Chaining: sources create jobs (e.g. `NexusModsLibrary.CreateDownloadJob :182-228` wraps `HttpDownloadJob` in `NexusModsDownloadJob`), then `ILibraryService.AddDownload(job)` awaits + ingests in one job graph (`Library/AddDownloadJob.cs`).
- Shared HttpClient (`Networking.HttpDownloader/Services.cs`): `HttpTrafficMonitorHandler` → resilience → `SocketsHttpHandler` w/ auto-decompression; `HttpTrafficMonitor.cs` = per-endpoint counters + Nexus rate-limit budget warnings (useful for a TUI status line).

**Progress APIs (TUI progress bars):**
- Per-job: `IJob.ObservableStatus/ObservableProgress/ObservableRateOfProgress` (`Sdk/Jobs/IJob.cs`); `Percent` validated [0,1]; `StreamProgressWrapper` (1-s sampled bytes+speed); extra state via `IJob.GetJobStateData<IHttpDownloadState>()` (ContentLength, TotalBytesDownloaded as INPC, `HttpDownloadJob.cs:346-357`).
- **Aggregated (recommended):** `IDownloadsService` (`Abstractions.Downloads/IDownloadsService.cs`) — `ActiveDownloads`/`CompletedDownloads`/`AllDownloads`/`GetDownloadsForGame` as `IObservable<IChangeSet<DownloadInfo, DownloadId>>` (DynamicData); `Pause/Resume/CancelDownload`, `PauseAll(ForGame)/ResumeAll(ForGame)/CancelRange`; `ResolveLibraryFile(downloadInfo)`.
- `DownloadInfo` (`Abstractions.Downloads/DownloadInfo.cs`): R3 bindable props for Name, GameId, FileSize, Progress, DownloadedBytes, TransferRate, Status, DownloadPageUri, CompletedAt, FileMetadataId — **literally a progress-row model**.
- Impl: `Library/DownloadsService.cs` mirrors `_jobMonitor.GetObservableChangeSet<ILibraryDownloadJob>()` into a SourceCache; keeps completed downloads (JobMonitor removes finished jobs).
- Aggregates: `IDownloadsServiceExtensions.cs` — `AverageProgressPercent()`, `HasActiveDownloads()`, `FailedDownloads()`, etc.

Cancellation/pause: `JobStatus` (Created/Running/Paused/Completed/Cancelled/Failed); `IJobMonitor.Cancel/Pause/Resume` by JobId/IJobTask/group/all; pause is real (`IJobDefinition.SupportsPausing`; non-pausable converts Pause→Cancel).

**UI-coupling verdict: clean, TUI-ideal.** (Same 1-string blemish via DownloadsService.)

## 4. Collections

- A `CollectionGroup` (`Abstractions.Loadouts/Models/CollectionGroup.cs`) is a folder-like grouping inside a loadout ("My Mods" created at loadout creation — `LoadoutManager.cs:116-128`; `IsReadOnly` marks Nexus-sourced).
- Nexus collections modeled in `Abstractions.Collections/`: `NexusCollectionLoadoutGroup` (refs CollectionMetadata + RevisionMetadata), `NexusCollectionItemLoadoutGroup` (per-mod: Download, IsRequired), Bundled/Replicated variants, `ManagedCollectionLoadoutGroup` (user-authored), `DirectDownloadLibraryFile`, manifest DTOs in `Json/` (CollectionRoot, Mod, ModSource, Choices[fomod], GamebryoPluginRules, UpdatePolicy), `ICollectionLoadOrderSeeder`.
- **Install flow (all `src/Apocrypha.Collections/`):**
  1. `CollectionDownloader.GetOrAddRevision(slug, rev, ct)` (`:73-91`) — downloads manifest via library pipeline, parses `CollectionRevisionMetadata`.
  2. `DownloadItems(revision, Required|Optional, db, ct)` (`:260-277`) → `DownloadCollectionJob` (bounded `Parallel.ForAsync`, `MaxParallelDownloads` from `DownloadSettings` via settings). Per item: Nexus (premium → `CreateDownloadJob`+`AddDownload`; non-premium → `IOSInterop.OpenUri` browser) (`:183-199`); External (HEAD-validated or `ManualOnly`) (`:145-178`); planning aid `GetMissingDownloadLinks (:299-318)`.
  3. Status: `CollectionDownloadStatus` (NotDownloaded|Bundled|InLibrary|Installed, `:839-976`) with static + **reactive** `GetStatusObservable` (ObserveDatoms + DynamicData — live per-item checkmarks for a TUI); `IsFullyDownloaded/Installed`, `DownloadedItemCountObservable`.
  4. Install: `InstallCollectionJob.Create(...)` — creates disabled group, sweeps crash-stranded groups, parallel per-mod installs (`InstallCollectionDownloadJob`: bundled files, replicated MD5→hash mapping, **FOMOD via non-interactive `PresetGuidedInstaller`** `:206-241`, `FallbackCollectionDownloadInstaller` drops unmatched files into fallback dir — Vortex-like, no UI), curated plugin enable-state (`CollectionPluginWhitelist`), load-order seeding, `ApplyCollectionDownloadRules`; enables group iff all required items installed; BsDiff binary patching re-archived into file store.
  5. Apply: normal `Synchronize`.
- Authoring/publishing: `CollectionCreator.cs` (`MakeEditableLocalCollection`, upload helpers).
- **Existing headless CLI:** `Collections/Verbs.cs` — `install-collection -l <loadout> -s <slug> -r <revision>` (full flow incl. premium/non-premium), `collection-repair-plugin-state`, `collection-seed-load-order`, `library-extract-file`, `loadout-group-delete`, `loadout-group-set-enabled`. **Proves the entire flow already runs headless.**

**UI-coupling verdict: clean.** Only GUI-adjacent touchpoint is `IOSInterop.OpenUri` for non-premium downloads (headless impls in `Backend/OS/`).

## 5. Garbage collection

Mark-and-sweep over the Nx archive store:
1. Scan archives: `App.GarbageCollection.DataModel/DataStoreNxArchiveFinder.cs` (enumerate `*.nx`, parse headers, register hashes).
2. Mark live: `DataStoreReferenceMarker.cs` — roots = every `LoadoutFile` in every valid loadout (orphaned-loadout files kept + warning suggesting `loadouts delete-orphaned`), every `LibraryArchiveFileEntry`, every `GameBackedUpFile`.
3. Sweep/repack: `App.GarbageCollection/ArchiveGarbageCollector.cs` (`CollectGarbage(IProgress<double>, RepackDelegate)` + `Utilities/ProgressSlicer.cs`) → `App.GarbageCollection.Nx/NxRepacker.cs`; TOCTOU re-check vs fresh DB snapshot before deleting; `store.ReloadCaches()` (`RunGarbageCollector.cs:25-74`). Runs under the file-store write lock.

Entry points: `IGarbageCollectorRunner` (`Abstractions.GC/`): `Run/RunAsync/RunCoalescedAsync(minInterval)/RunWithMode(GarbageCollectorRunMode)` (DoNotRun | RunSynchronously | RunAsyncInBackground | RunAsynchronously); impl `DataModel/GarbageCollectorRunner.cs`. Auto-triggers: after every sync (2-min coalesce, `ALoadoutSynchronizer.cs:58,558-563`); DeleteLoadout/UnManage/RemoveLibraryItems accept a run mode.

**UI-coupling verdict: clean.** Progress is plain `IProgress<double>` — currently discarded (`RunGarbageCollector.cs:37`); a TUI can substitute trivially.

## 6. Cross-cutting: the job system is the TUI's progress backbone

- Contracts: `Sdk/Jobs/{IJobMonitor, IJob, IJobContext, IJobDefinition, IJobGroup, JobTask, JobId, JobStatus, JobCancellationToken, Percent, IPublicJobStateData, StreamProgressWrapper}.cs`.
- Impl: `Backend/Jobs/{JobMonitor, JobContext, JobTask, JobGroup, JobGroupCreator}.cs`. `JobMonitor` = DynamicData `SourceCache<IJob, JobId>` → `Jobs` collection + `GetObservableChangeSet<TJobDefinition>()` typed feeds; `Begin(...)` → awaitable `IJobTask<TJob,TResult>`.
- Consumption patterns: global feed (`IJobMonitor.Jobs` / typed changesets — exactly what `DownloadsService` does); per-call (`await jobTask` + subscribe observables; `jobTask.Job.Id` → Cancel/Pause/Resume); pause/resume first-class.
- Reactive stacks in core: System.Reactive, R3, DynamicData, ReactiveUI POCOs — none require Avalonia.

## 7. Avalonia audit per project

| Project | Avalonia? | Notes |
|---|---|---|
| Abstractions.Loadouts(.Synchronizers) | none | R3/DynamicData only |
| Abstractions.Library(.Installers), Library | none in code; ⚠ csproj ref App.UI | 1 string — trivially removable |
| Abstractions.Downloads/.HttpDownloads, HttpDownloader | none | ReactiveUI POCO only |
| Abstractions.Collections, Collections | none | |
| GarbageCollection{,.DataModel,.Nx}, Abstractions.GC | none | |
| DataModel | none | |
| Backend | none in code; ⚠ csproj ref UI.Sdk | settings-section icons only |
| Sdk | none | |
| Games.Generic/FOMOD/AdvancedInstaller (headless halves) | none | UI in separate `.UI` projects; graceful degradation |

## Bottom line

1. **No logic extraction from the GUI is needed for the core flows** — the GUI is thin over `ILoadoutManager`, `ISynchronizerService`, `ILibraryService`, `IDownloadsService`, `CollectionDownloader`/`InstallCollectionJob`, `IGarbageCollectorRunner`, `IToolManager`, `UndoService`, `IGameRegistry`. Existing verbs are working reference call-sites for every flow.
2. **Progress/cancellation are first-class and Rx-shaped** — one uniform job system covers downloads, installs, syncs, loadout creation, unmanage, tools. `DownloadInfo` and the synchronizer-state observables map 1:1 to TUI widgets.
3. **Three couplings to cut/replace:** (a) Library→App.UI string; (b) Backend→UI.Sdk icons; (c) terminal `IGuidedInstaller` (+ optional `IAdvancedInstallerHandler`).
4. The workflow logic that *does* need extraction is concentrated in a handful of ViewModels — see Analysis 03 §d.
