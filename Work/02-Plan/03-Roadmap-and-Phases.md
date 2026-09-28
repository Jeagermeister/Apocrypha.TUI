# Plan 03 — Roadmap & Phases

> Sequencing principle: every phase ends with a **buildable, test-passing, usable** artifact. Riskiest integrations (host boot, FOMOD seam, OAuth) are front-loaded behind the easiest wins. Estimates assume one experienced developer + agent assistance; treat as relative sizing, not commitments.

## Phase 0 — Decouple & Extract *(in the existing Apocrypha repo)* — ~1.5–2 weeks

Goal: the GUI repo reaches a state where **no headless project references any UI project**, and all leaked business logic lives in services — with the GUI refactored to consume them (behavior unchanged, tests green).

| # | Work item | Exit criterion |
|---|---|---|
| 0.1 | Cut `Library → App.UI` (relocate `Language.Downloads_UnknownDownload`) | `Apocrypha.Library.csproj` has no UI ref; tests green |
| 0.2 | Cut `Backend → UI.Sdk` (move `SectionDescriptor` to Sdk; drop/relocate `IconValues` usage in `AddSettingsManager`) | Backend compiles UI-free; settings still render in GUI |
| 0.3 | Delete stale `RedEngine → UI.Sdk` ref | Build green (zero code impact) |
| 0.4 | Relocate `AddDiagnosticWriter` out of App.UI; sever `Games.TestFramework → App.UI` | Game tests run without Avalonia assemblies |
| 0.5 | Extract `IModUpdateWorkflow` from `LibraryViewModel` (the 1,461-line update engine) + **characterization tests first** | GUI update flows call the service; new headless tests cover premium/free branches, keep-old, hide/show rules |
| 0.6 | Extract `ILoadoutItemWorkflow` (toggle rules, uninstall, move-to-collection) + relocate `RequiredDependencyEnforcer` | GUI + collections call service |
| 0.7 | Extract `IGameManagementWorkflow` (manage/external-changes/clean/remove) from `MyGamesViewModel` | GUI calls service |
| 0.8 | Extract `ICollectionWorkflow` (publish/visibility/revision-upload) from `LoadoutViewModel` | GUI calls service |
| 0.9 | Extract library maintenance (delete-safety, duplicates, remover), conflict queries, `LoadoutItemGroupHelpers`, collection delete rules, shared visible-loadouts query; relocate data providers + `ExperimentalSettings` out of App.UI | App.UI contains no TxFunc/domain logic (grep gate in CI) |
| 0.10 | Tag the seed commit; write `docs/TUI-SEED.md` in Apocrypha noting the handoff | Tag `tui-seed-v0` |

**Gate G0:** full headless suite + GUI suite green; `git grep -l "App.UI" src/Apocrypha.{Sdk,Backend,DataModel,Library,Collections,Games.*,Networking.*,Abstractions.*}` returns nothing.

## Phase 1 — Seed & Strip *(new repo)* — ~1 week

| # | Work item | Exit criterion |
|---|---|---|
| 1.1 | Seed repo from `tui-seed-v0` (clone, new origin, keep `upstream` remote); add this `Work/` folder to the repo | History preserved; remotes configured |
| 1.2 | Strip commit: delete UI projects/tests/theme, Avalonia-family package entries, dead code (`IDownloadProtocolHandler`, `WithProgress` stub, `Apocrypha.UI` husk); repurpose `Apocrypha.App.Cli`-adjacent empty `Apocrypha.Cli` slot as `Apocrypha.Tui` exe | Solution builds with zero Avalonia refs (`grep -r Avalonia src/` empty except historical comments) |
| 1.3 | Port composition root: `AddTuiApp` + `Program.cs` per Plan 02 §2 (no screens yet — drops into a placeholder "host ready" screen); **host-composition smoke test** (full DI resolve on in-memory DB + migrations) | `apocrypha-tui` boots, runs migrations, starts CliServer; `as-main <verb>` and second-process verbs + `nxm://` handoff work against the TUI main |
| 1.4 | Terminal.Gui v2 spike: exact-version pin, shell skeleton (screen stack, command bar, status line, dialog/overlay primitives), fake-driver test harness | Spike app navigates 2 dummy screens + modal prompt under test |
| 1.5 | CI: adapt Gitea workflow (trx/TUnit guards intact), GitHub release workflow skeleton, AppImage packaging dry-run | Green CI on the stripped solution |

**Gate G1:** from a machine with an existing Apocrypha install, the TUI exe lists the same games/loadouts via verbs; protocol link from a browser reaches the TUI main.

## Phase 2 — Shell & Core Loop — ~2 weeks

The "daily driver" milestone: manage games and loadouts, apply, launch.

| # | Work item | Exit criterion |
|---|---|---|
| 2.1 | `HomeScreen` (recent games + activity) | Renders from existing queries |
| 2.2 | `GamesScreen` + manage/remove flows via `IGameManagementWorkflow` (incl. external-changes 3-way prompt via dialog primitive) | Detect → Manage → (clean/keep) end-to-end |
| 2.3 | `LoadoutsScreen` + create/clone/delete (job progress shown) | Loadout CRUD w/ `CreateLoadoutJob` progress |
| 2.4 | Apply footer: Synchronize w/ phase status, `ExecutableInUseException` dialog, diff-preview shortcut, **Launch** via `IToolManager` (+ running-state tracking), recognize-version button (job progress) | Full apply→launch loop on a real game (Stardew or Cyberpunk test install) |
| 2.5 | Jobs panel + status line (IJobMonitor feed, rate-limit budget); message log screen (EventBus + NLog) | Live progress for all Phase-2 ops |
| 2.6 | `LoadoutModsScreen` (read-only list + enable/disable/uninstall via `ILoadoutItemWorkflow`) | Toggle rules (collection-required locks etc.) behave identically to GUI |

**Gate G2 (demo-able):** scripted walkthrough on a real Steam game: manage → create loadout → apply → launch → toggle mod → re-apply.

## Phase 3 — Library & Install — ~2 weeks

| # | Work item | Exit criterion |
|---|---|---|
| 3.1 | `LibraryScreen` over `ILibraryDataQueries` (table, search/filter, columns, row actions) | Library renders with install-state column |
| 3.2 | Install actions → `ILoadoutManager.InstallItem` (job progress; NotSupported reasons surfaced) | Generic + pattern-match installs work |
| 3.3 | **`TuiGuidedInstaller`** (FOMOD wizard) + `GuidedInstallerScreen` | Real FOMOD mod installs interactively; PresetGuidedInstaller paths still work for collections |
| 3.4 | Add-from-disk (path prompt → `AddLocalFile`), add-from-link prompts (Nexus/mod.io URL → existing parsers/handlers) | Local archive import + link import |
| 3.5 | `GroupFilesScreen` (view group files; delete via workflow; open-in-`$EDITOR` round-trip using `IFileEditWorkflow`) | External-changes review usable |

**Gate G3:** install a FOMOD mod from the library with choices; verify on-disk result matches GUI behavior (compare sync snapshots).

## Phase 4 — Downloads, Collections, Links, Auth — ~2–3 weeks

| # | Work item | Exit criterion |
|---|---|---|
| 4.1 | `DownloadsScreen` (`DownloadInfo` table; pause/resume/cancel per-row + bulk) | Matches GUI download controls |
| 4.2 | `TuiLoginFlow` (print/copy/open URL, paste-callback fallback, API-key path; session-expired re-prompt; GOG same shape; Steam QR via existing verb) | Fresh login from clean datastore in a plain terminal **and** over SSH (paste path) |
| 4.3 | `CollectionInstallScreen` (required/optional tabs, per-item + bulk download/install, live status observables, premium gating messages, manual-download overlay w/ MD5 verify) | Collection installs end-to-end (premium + non-premium paths) |
| 4.4 | `CollectionDetailScreen` (read-only collections: enable/uninstall/update-revision/make-editable-copy) | Nexus collection lifecycle minus publishing |
| 4.5 | Protocol links end-to-end: browser `nxm://` → desktop entry → client → TUI main → EventBus status; `ror2mm://` likewise | One-click install works with the TUI as registered handler |

**Gate G4:** browser one-click → collection install → apply, entirely in the terminal.

## Phase 5 — Parity Features — ~2–3 weeks

| # | Work item | Exit criterion |
|---|---|---|
| 5.1 | Mod updates via `IModUpdateWorkflow` (update selected/all, keep-old, hide/show, retry-failed prompts, premium upsell messages) | Update flow parity checklist signed off against Analysis 03 flow 11 |
| 5.2 | `SortOrderScreen` + `ConflictsScreen` (move keys, direction toggle, winner/loser display, resolve actions) | Load order + conflicts manageable; drag-drop equivalence via keys |
| 5.3 | `DiagnosticsScreen` (filters, PlainText details) | Diagnostics parity |
| 5.4 | `SettingsScreen` (data-driven 3-widget editor, restart-required flags) | All General/Experimental settings editable |
| 5.5 | Undo/revisions screen (`UndoService`: list revisions, revert) | Revert flow works |
| 5.6 | `DiffScreen` polish; app self-update check (GitHub releases, skip-version) | Parity items closed |

**Gate G5:** feature-parity checklist (derived from Analysis 03 §a–§b) fully ✅/deferred-by-decision.

## Phase 6 — Hardening & Release — ~2 weeks

| # | Work item | Exit criterion |
|---|---|---|
| 6.1 | **Perf baseline harness** (real-datastore timings: loadout switch, apply, install/extract) + fix any regressions found | Baseline documented; no op slower than GUI build |
| 6.2 | TUI integration tests (fake driver): navigation, dialogs, FOMOD wizard, downloads table | Critical screens covered; CI-green |
| 6.3 | Startup-path hardening (the repo's untested area): cold start timing, hung-main kill, sync-file edge cases | Startup suite passes 100× loop |
| 6.4 | Packaging: AppImage + zip via PupNet; desktop entry + protocol registration under AppImage; first-run migration coexistence with GUI install | Installable artifacts; clean-VM test passes |
| 6.5 | Docs: README, user guide (keyboard map), migration notes from GUI; CHANGELOG discipline | Docs complete |
| 6.6 | v0.1.0-alpha release (draft → publish via existing release workflow shape) | Release live |

## Milestone summary

| Milestone | Meaning |
|---|---|
| **M0** (G0) | Apocrypha core fully UI-decoupled; extractions done, GUI intact |
| **M1** (G1) | TUI repo boots the real app headlessly; verbs + links work |
| **M2** (G2) | Daily-driver loop: manage → loadout → apply → launch |
| **M3** (G3) | Mod installation incl. FOMOD wizard |
| **M4** (G4) | Collections + one-click links + terminal auth |
| **M5** (G5) | Feature parity with GUI (minus deferred/dropped per D7) |
| **M6** | v0.1.0-alpha packaged & released |

## Dependency graph of phases

```
P0 ──► P1 ──► P2 ──► P3 ──► P4 ──► P5 ──► P6
              │            ▲
              └── 1.4 spike ┘ (shell primitives must precede all screens)
P4.2 (login) can start right after P1 (needed by Nexus-backed parts of P3/P4)
P5 items are mutually independent — parallelizable
```
