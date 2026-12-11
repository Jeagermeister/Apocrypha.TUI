# Analysis 07 — Tests, Benchmarks, Docs, CI/CD & Build Infra

> **Status (2026-09-27, Go-rewrite revision):** the C# suites are **not inherited** — this document now defines (a) the scenario catalogs to port as Go golden tests (synchronizer, FOMOD, resolver, reg-patch), (b) the CI disciplines to re-earn (schema fingerprints, "tests actually ran" guards, network-lane separation), and (c) the known gaps NOT to repeat (no perf baseline, stubbed hash service).

> Source: [Apocrypha](https://github.com/Jeagermeister/Apocrypha). Paths relative to repo root.

## 1. Tests

36 csproj under `tests/` (34 runnable assemblies + 2 shared harnesses). Harnesses: `tests/Games/Apocrypha.Games.TestFramework/` and `tests/Apocrypha.StandardGameLocators.TestHelpers/` (`StubbedGame`, `StubbedGameInstaller`, `UniversalStubbedGameLocator`, `StubbedFileHasherService`).

### Core headless coverage (the safety net that matters)
| Project | Covers |
|---|---|
| `tests/Apocrypha.DataModel.Tests/` | LoadoutManager (incl. move-items), sorting, file store, library service, archive manager, offline collection status, undo/restore points (`Undo/RestorePointTests.cs`), synchronizer rules (`SynchronizerRuleTests.cs`), sort-order reconcile batching, `AArchivedDatabaseTest.cs` (recorded real datastore w/ installed collection) |
| `tests/Apocrypha.DataModel.Synchronizer.Tests/` | **3-way merge end-to-end**: general loadout management (incl. CopyLoadout_CopiesLoadOrder, SwappingLoadoutsDoesNotLeakFiles, CanResetToGameOriginalState), file management, mod management, **ExternalChanges**, **UserEditPreservation**, **InterruptedSwitchRecovery**, case-variant path conflicts, CaseCanonicalizer, date comparison, unit tests — all with Verify `.verified.md` disk-state snapshots |
| `tests/Apocrypha.DataModel.SchemaVersions.Tests/` | **Schema fingerprint guard** (`SchemaFailsafes.cs` → `Schema.verified.md`), legacy-DB migrations against 7 recorded RocksDB snapshots, `_0010` target-path repair, per-migration tests |
| `tests/Apocrypha.Backend.Tests/` (**TUnit**) | Job framework (state transitions, pause/resume, cancellation, monitor tracking, progress), extraction (7-Zip, managed zip, paths), process-log retention |
| `tests/Apocrypha.Sdk.Tests/` (**TUnit**) | Hashes, chunked streams, cached HTTP stream factory, LRU cache, legacy data migration |
| `tests/Apocrypha.Library.Tests/` | DownloadsService job lifetime |
| GC tests ×3 | Archive GC, Nx repacker, datastore Nx finder |
| `tests/Apocrypha.Collections.Tests/` | **Network-only** (`RequiresNetworking` trait); offline collection coverage lives in DataModel.Tests instead |
| `tests/Apocrypha.Jobs.Tests/` | **Empty shell** — csproj only |

### Networking tests (6 + GitHub)
Thunderstore dependency-resolver suite (12 scenarios asserting API call counts — offline); NexusWebApi URL/UID parsers offline, client/library/update-service tests `RequiresNetworking=True` (nightly-only); HttpDownloader now hermetic on `LocalHttpServer`; Steam local manifest reader/hasher offline; ModIo/ModUpdates DTO+URL+feed-cache offline; GitHubApi network-only.

### Game module tests (9 projects under `tests/Games/`)
CreationEngine (installer + sort-order + plugins-ingest; some network-only), RedEngine (REDmod, deploy tool, case-fold, sort-order conflicts, synchronizer/diagnostics), StardewValley (synchronizer + SMAPI emitters), Larian (pak parsing, modsettings, installer), BepInEx (install-rule router, ecosystem schema, **winhttp reg patcher**, RoR2/Subnautica installers), FOMOD (`FomodXmlInstallerTests` incl. path-traversal sanitizer theory, `PresetGuidedInstallerTests`, real FOMOD projects in `TestCases/`+`TestCasesPacked/`), Generic (INI), AdvancedInstaller (+ `.UI.Tests` sibling).

### App-level
- `tests/Apocrypha.CLI.Tests/` — `StartupModeTests.cs` (as-main/as-main-ui/CLI parsing theory); `VerbTests/AVerbTest.cs` runs verbs through `CommandLineConfigurator` into a `LoggingRenderer`, then renders via **Spectre.Console.Testing `TestConsole`** and Verify-snapshots the text (`:54-87`); `ExtractArchive`, `ProtocolInvocationTests` (nxm/ror2mm handoff). **The closest existing pattern to TUI testing — directly reusable.**
- `tests/Apocrypha.UI.Tests/` — runs the **real Avalonia app headless** (`Framework/AvaloniaApp.cs:44-49` `UseHeadless` on a UI thread; `Startup.cs` boots full `AddApp` with `ShowUI=false` + stubbed Cyberpunk locator); `AUiTest.cs` provides Eventually/OnUi/Click (ButtonAutomationPeer). Contents: workspace-grid math, TreeDataGrid filters/generators, overlays, image loader, update checker, ModSourceTests, LibraryDuplicateFinderTests, **TypeFinderCompletenessTests**, **WindowManagerCommitDeadlockTests**. **All dies with the GUI — and it is the only suite exercising the whole `AddApp` DI composition** (the TUI needs an equivalent host-composition smoke test).
- `tests/Apocrypha.CrossPlatform.Tests/` — Linux protocol registration, xdg dependency checks, protontricks.
- Plus ProxyConsole.Tests, Generators.Diagnostics.Tests, Abstractions.{Installers,GuidedInstallers}.Tests.

### Frameworks — mixed (matters for CI)
Most suites **xUnit 2.9.3** + FluentAssertions 7.2.0 + NSubstitute + AutoFixture + Verify + **Xunit.DependencyInjection** (each project has a `Startup.cs` composing DI), wired globally in `tests/Directory.Build.props:8-37`. Two newer suites are **TUnit 0.86.5** (Microsoft.Testing.Platform): Backend.Tests, Sdk.Tests — they do **not** emit `.trx`; CI has a dedicated guard (`.gitea/workflows/ci.yaml:92-113`). Traffic separation: `[Trait("RequiresNetworking","True")]` + `FlakeyTest` filtered out of PR CI.

### How the game test framework works (headless game tests)
`tests/Games/Apocrypha.Games.TestFramework/`:
- `DependencyInjectionHelper.cs:49-106` — `AddDefaultServicesForTesting()` composes a fully headless stack (real `AddDataModel/AddLibrary/AddNexusWebApi(true)/AddHttpDownloader/AddFileExtractors/AddJobMonitor`) with **in-memory MnemonicDB** (`UseInMemoryDataModel=true :76`), GUID-suffixed paths, MockDelegates for FOMOD, and by default a **stubbed `IFileHashesService`** (`:89-100` — the real service is never exercised in tests; finding `tb8`).
- `AIsolatedGameTest.cs` — workhorse base: private `IHost` (`:91`), `CreateLoadout()`, `AddEmptyGroup()/AddFile()/AddModAsync()` (synthetic mod files, content=path, xxHash3, backed into Nx store `:220-339`), `CreateTestArchive()` (zips on the fly), Enable/DisableItem, Synchronizer access, `LogDiskState()` (disk states + loadout tables for Verify `:487-550`), `VerifyTable()`. **Game installs faked** via `UniversalStubbedGameLocator` (temp folder materialized as game dir with caller-supplied vanilla files).
- `AGameTest.cs` (shared-container variant), `ACyberpunkIsolatedGameTest.cs` (per-game specialization), `ALibraryArchiveInstallerTests.cs` (installer-test base: zip synthetics → real `ILibraryArchiveInstaller` in a tx → datom-level Verify snapshots).
- ⚠ **GUI coupling caveat:** framework csproj references `src/Apocrypha.App.UI` (`.csproj:9`), used **only** by `ALoadoutDiagnosticEmitterTest.cs` (`using Apocrypha.App.UI.DiagnosticSystem;` for `AddDiagnosticWriter()`). Single App.UI dependency in the otherwise-headless harness — must relocate/sever.

### How much core logic runs without the GUI? **Almost all of it.**
Every assembly except UI.Tests (+2 `*.UI.Tests`) is headless: in-memory MnemonicDB, stubbed locators, temp filesystems, LocalHttpServer. Synchronizer, loadout management, all installers, sorting, GC, undo, schema migrations, offline networking — covered by tests that survive GUI removal unchanged.

## 2. Benchmarks

`benchmarks/Apocrypha.Benchmarks/` — BenchmarkDotNet 0.15.2, interactive console runner (`Program.cs` enumerates `IBenchmark`s). Five benchmarks: DelegateAllocationCost, EnumerateFiles (carries dead upstream artifact: hardcoded Windows path, `tb10`), HighPerformanceLogging, SignatureChecking, Sorting (100–10,000 rule items). Plus an unused `Loadouts/Harness/DummyFileStore.cs`. **Authoritative assessment (repo's own `docs/CODE_REVIEW_TODO.md` item 27): none touch a loadout, archive, or synchronizer — no performance baseline exists** for the operations users wait on; recommends a timing harness over a real datastore instead of synthetic benchmarks.

## 3. Docs — 5 files, all high-value

1. **`docs/ENGINEERING-NOTES.md`** (124 lines) — onboarding/constraints: stack, build/run/test commands, **CI topology** (self-hosted Gitea since 2026-07-30; GitHub = push-mirror + releases only; Gitea also reads `.github/workflows` — deleted-not-disabled), Linux-only CI rationale, test-traffic filter, CI gotchas (post-merge push runs, Tailscale exit-node trap), mixed xUnit/TUnit warning, branch protection, outside-contribution replay procedure, **hard constraints** (MnemonicDB schema stability guarded by fingerprint test; XDG test isolation; stale sync-file hang), release process.
2. **`docs/CODE_REVIEW.md`** (~660 lines) — full-repo audit (14 subsystems, 177+ findings, 139 verified, 99 confirmed): subsystem scorecard (Synchronizer A−, Tests/benchmarks C+, Load order C+, Mod-source extensibility C), synchronizer hot-path architecture (§4), three load-ordering systems (§6), mod-source silo analysis + `IModSource` proposal (§5, since implemented), Tier 0–5 roadmap, findings appendix with file:line. **The single best architecture map in the repo.**
3. **`docs/CODE_REVIEW_VERIFICATION.md`** — refutation pass: verdicts for 37 findings (36 confirmed/1 refuted) + ~33 follow-ups incl. the (since-fixed) FOMOD arbitrary-file-write.
4. **`docs/CODE_REVIEW_FIXES.md`** — Tier 0/1 fix record with per-fix verification + guarding test names.
5. **`docs/CODE_REVIEW_TODO.md`** (459 lines) — living deferred-work list: nightly-lane decision (1), keyring (2), loadout-switch crash recovery (4), plugins.txt ingest (5), collection atomicity (6), casing-split fixes (9), event-sourced history retention (22), **no perf baseline (27)**, **startup blocking-chain analysis (28)**, **UI subscription-disposal audit (29)**. Items 24/28/29 inventory exactly what App.UI does at startup and what leaks — directly relevant to the strip.

Also: `CONTRIBUTING.md` (7 lines; stale re: Windows CI), `CHANGELOG.md` (v0.3.0/v0.4.0), `README.md` (dead CI badge line 8). **No dedicated architecture/data-model doc set** — institutional knowledge lives in CODE_REVIEW*.md. The upstream docs submodule referenced by README:63 doesn't exist (no `.gitmodules`).

## 4. CI/CD

**Gitea (authoritative)** — `.gitea/workflows/`:
- `ci.yaml` — single `ubuntu-latest` job on self-hosted act_runner; push/PR to `linux-fork` (paths src/tests/props/sln) + dispatch. Checkout **with submodules + git-lfs** (lfs = vendored game-hashes DB `:54-57`), .NET 9, build, `dotnet test --filter "RequiresNetworking!=True&FlakeyTest!=True" --blame-hang-timeout 20m --logger trx` (`:81-86`). ⚠ `VSTEST_TESTHOST_SHUTDOWN_TIMEOUT: "60000"` quoting trap (`:74-80` — unquoted once produced green run with zero tests) + **"Verify tests actually ran" guard** (`:100-113`, fails if trx or TUnit logs missing). AppImage packaging excluded from PR CI.
- `nightly-networking.yaml` — ~40 RequiresNetworking tests; cron 22:30 UTC + dispatch; needs `NEXUS_API_KEY` secret (hard-fails without `:61-64`); excludes the 3 collection-install suites (their harnesses register real desktop protocol handlers — CI-hostile `:9-16`); 30-min blame-hang; silent-skip guard.

**GitHub (mirror + releases)** — `.github/workflows/`:
- `release.yaml` — dispatch w/ version input (draft+prerelease default); normalizes tag/SHA; calls `build-linux-pupnet.yaml`; creates Release via `softprops/action-gh-release@v2`; optional Discord/Slack jobs.
- `build-linux-pupnet.yaml` — reusable 2-job builder (zip + AppImage): submodules+lfs, .NET 9, **clone+pack+install PupNet-Deploy pinned to commit `dabed0cc…`** (built outside repo — central package management breaks it `:93-102`), `pupnet -y -v <ver> -k zip|AppImage -p DefineConstants=INSTALLATION_METHOD_ARCHIVE|INSTALLATION_METHOD_APPIMAGE`; AppImage job installs `libfuse2` (`:157-159`); artifacts from `Deploy/OUT/`.
- `build-windows-pupnet.yaml` — kept but unreferenced (Windows out of CI/releases per ENGINEERING-NOTES:28-32).
- `update-release-file.yaml` — on release published/deleted: `scripts/python/releases-to-appstream.py` regenerates AppStream metadata + opens PR.
- `dependabot.yml`, `scripts/reformat-missing-game.js`.

**Platform targeting: Linux x64 only** (AppImage + zip).

## 5. Build infra

- `global.json` — SDK 9.0.100, rollForward latestFeature.
- `Directory.Build.props` — net9.0, ImplicitUsings, Nullable, AllowUnsafeBlocks, **central package management**, IsPackable=false, deterministic CI builds, NoWarn list, global JetBrains.Annotations. Build-flag constants: `NEXUSMODS_APP_USE_SYSTEM_EXTRACTOR`, `INSTALLATION_METHOD_*` (pupnet-consumed `:18-30`).
- `Directory.Build.targets` — strips the Weave analyzer transitively dragged in by MnemonicDB.SourceGenerator (crashes compiles otherwise).
- `src/Directory.Build.props` — WarningsAsErrors=Nullable + SourceLink. `tests/Directory.Build.props` — shared test stack injection.
- `NuGet.Build.props` — pack metadata (GPL-3.0-only, icon, snupkg).
- **`Directory.Packages.props` key versions:** Avalonia **11.3.5** (`:71-78` incl. Headless), TreeDataGrid 11.1.1, SkiaSharp 3.119.0, ReactiveUI 20.1.63, R3 1.3.0; MnemonicDB/.Abstractions/.SourceGenerator **0.28.2** (`:23-24,152`), NexusMods.Paths 0.20.0, NexusMods.Archives.Nx 0.6.4; **Spectre.Console 0.51.1 + Testing** (`:47,64`); **System.CommandLine 2.0.0-beta4.22272.1** (`:90-91`); xunit 2.9.3, **TUnit 0.86.5**, Verify 31.4.1, FluentAssertions 7.2.0 (pinned pre-license-change `:114`), NSubstitute 5.3.0, BenchmarkDotNet 0.15.2; SteamKit2 3.3.1, Mutagen.Bethesda 0.51.3, FomodInstaller.*, Polly 8.6.3, GameFinder 4.9.0, StrawberryShake 15.1.10.
- Solution: 101 projects (`Apocrypha.sln`).

## 6. Verdict — safety net for a GUI-stripping refactor

**Strong for the core, thin exactly where the fork's own docs say so — and unusually well-documented about its gaps.**

**Well covered:** synchronizer/loadouts (A−, real 3-way merge headless w/ Verify disk snapshots); data-model stability (fingerprint guard + 7 legacy DBs — critical since MnemonicDB identities persist); installers/FOMOD (real test cases, preset guided installer, BepInEx routing, REDmod, BG3 pak); jobs/extraction/hashing (TUnit); offline networking (URL parsers, DTOs, Thunderstore resolver w/ API-call-count assertions, hermetic download-resume); CLI behavior (`AVerbTest` + Spectre TestConsole snapshot pattern — **directly reusable for TUI**).

**Weak/untested:** real `FileHashesService` stubbed out of every test (`tb8`); end-to-end collection install has no offline coverage (network-only + excluded from nightly); ~40 RequiresNetworking tests non-blocking nightly only; synchronizer anti-data-loss guards' unreachable branches; **no performance baseline** (item 27); startup path/process arbitration largely untested (`sd1`–`sd9`) — and the TUI becomes a *new* startup path.

**Refactor-specific hazards:**
1. `Games.TestFramework.csproj:9` → `App.UI` (only for `ALoadoutDiagnosticEmitterTest`) — sever or relocate `AddDiagnosticWriter`.
2. `Apocrypha.Library` → `App.UI` project reference (`DownloadsService.cs` resx string; TODO item 17) — cut before deleting GUI.
3. `Apocrypha.UI.Tests` is the only suite exercising the whole `AddApp` composition — replace with a new host-composition smoke test when the GUI goes.
4. Serialized page identifiers (`[JsonName("NexusMods.App.UI...")]`) persisted in user datastores (CODE_REVIEW §3) — stripping GUI models can orphan saved window layouts (harmless but note; fingerprint test covers model changes, JsonName layout data is separate).
5. CI silent-skip guards mean deleting test projects or switching frameworks fails loudly — plan trx/TUnit log expectations when restructuring.
