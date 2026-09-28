# Apocrypha → TUI Rework: Executive Summary

**Date:** 2026-09-27
**Source repo:** `/home/sirjeager/Source/Apocrypha` (branch `linux-fork`)
**Target repo:** `/home/sirjeager/Source/Apocrypha.TUI` (this repo — currently contains the analysis & plan; code arrives in Phase 1)
**Method:** 7 parallel deep-dive analyses (architecture, headless core, GUI surface, game modules, networking/platform, CLI/IPC, tests/CI) — full reports in [`01-Analysis/`](01-Analysis/).

---

## What Apocrypha is

A Linux-first, GPL-3.0 mod manager (.NET 9, Avalonia 11.3.5) — a hard fork of the archived Nexus Mods App. 101 solution projects; ~2,000 C# files. Headline capabilities:

- **Git-like loadouts** on an event-sourced datastore (MnemonicDB/RocksDB) with a 3-way-merge synchronizer against the game folder.
- **Content-addressed Nx file store** for all mod files and game backups.
- **Mod sources:** Nexus Mods (OAuth, collections, `nxm://`), Thunderstore (`ror2mm://`, ~200 BepInEx-family games), mod.io, local files.
- **Games:** hand-tuned modules for Stardew Valley (SMAPI), Cyberpunk 2077 (REDmod), BG3, Skyrim SE/Fallout 4, Bannerlord, plus the data-driven BepInEx family.
- **Linux-first platform work:** Proton prefix handling (`winhttp.dll` user.reg patching, protontricks), xdg protocol registration, login-free local game-version recognition via Steam depot manifests.

## The single most important finding

**The GUI is a thin presentation layer over an already-headless core.** The application *already* runs without Avalonia:

- `apocrypha as-main <verb>` boots the full main-process service graph (DB migrations, jobs, all game/networking modules) headlessly — `src/Apocrypha.App/Program.cs:150-164`.
- ~40 user-facing CLI verbs already exist (loadout create/sync/revert, collection install, nexus login, thunderstore download, steam recognize-game, …), all rendering through an abstract `IRenderer` with a Spectre.Console backend.
- The entire test suite except one project runs headless, including end-to-end synchronizer tests with disk-state snapshots.

**This is not a rewrite. It is a re-host.** Estimated reuse of existing code: **~85–90%**. The work is: (1) cut a handful of GUI leaks, (2) extract business logic that leaked *into* ViewModels, (3) build a new TUI host + screens, (4) implement 3 small interaction seams.

## Recommended approach (decisions detailed in [`02-Plan/01-Strategy-and-Decisions.md`](02-Plan/01-Strategy-and-Decisions.md))

| Decision | Recommendation |
|---|---|
| **Repo strategy** | Seed `Apocrypha.TUI` from the Apocrypha git history (preserving provenance), strip Avalonia projects, keep `upstream` remote for cherry-picking core fixes. |
| **TUI stack** | **Terminal.Gui v2** (stable, MIT, active; tables/trees/wizards/dialogs/file-browsers built in) for the interactive shell + **Spectre.Console** (already a dependency, v0.51.1) retained for one-shot verb output. The two are complementary by design. |
| **Hosting model** | TUI runs **in-process as the Main process** (replacing Avalonia as the single-instance main), keeping the existing SyncFile discovery + loopback-TCP transport so `nxm://`/`ror2mm://` links and one-shot verbs from a second process keep working unchanged. The existing render-proxy protocol is output-only and unsuitable for interactive UI — do not build the TUI on top of it. |
| **Core reuse** | Consume services via DI exactly as the GUI does: `ILoadoutManager`, `ISynchronizerService`, `ILibraryService`, `IDownloadsService`, `CollectionDownloader`, `IToolManager`, `IJobMonitor`, `IGameRegistry`. No core rewrites. |
| **Data compatibility** | Same MnemonicDB datastore & schema. Schema-fingerprint tests stay as hard gates. Existing user data (loadouts, library, tokens) works unmodified. |
| **Interactive seams** | Implement `IGuidedInstaller` (FOMOD terminal wizard — pure-data contract, maps 1:1), terminal login flow (print URL / accept pasted callback — hooks already exist: `IOAuthJob.LoginUriSubject`), and later `IAdvancedInstallerHandler` (deferred; headless fallback returns `NotSupported` gracefully). |

## Pre-work required in the current Apocrypha repo (Phase 0)

Four compile-time leaks from core → GUI must be cut (each is a ≤1-day fix, all test-guarded):

1. `src/Apocrypha.Library` → `App.UI` (one localized string, `DownloadsService.cs:9,281,285`)
2. `src/Apocrypha.Backend` → `UI.Sdk` (settings-section icons, `ServiceExtensions.cs:110-140`)
3. `src/Apocrypha.Games.RedEngine` → `UI.Sdk` (stale, zero code usage — delete ref)
4. `tests/Games/Apocrypha.Games.TestFramework` → `App.UI` (diagnostic-writer helper — relocate)

Plus **business-logic extraction** from ViewModels into headless services (the real work of Phase 0): the mod-update engine (`LibraryViewModel.cs`, 1,461 lines), collection publish/toggle/uninstall logic (`LoadoutViewModel.cs`, 939 lines), game manage/clean/remove flow (`MyGamesViewModel.cs`), dependency auto-enable (`RequiredDependencyEnabler.cs`), conflict queries (`FileConflictsViewModel.cs`), delete-safety analysis (`LibraryItemDeleteWarningDetector.cs`, `LibraryDuplicateFinder.cs`). Full ranked list: [`01-Analysis/03-GUI-Feature-Inventory.md` §d](01-Analysis/03-GUI-Feature-Inventory.md).

## Phase plan (details in [`02-Plan/03-Roadmap-and-Phases.md`](02-Plan/03-Roadmap-and-Phases.md))

| Phase | Name | Exit criterion (headline) |
|---|---|---|
| 0 | Decouple & Extract (in Apocrypha repo) | Core solution builds & all headless tests pass with **zero** references to any `*.UI` project |
| 1 | Seed & Strip (new repo) | `Apocrypha.TUI` boots headless host: migrations run, games detected, existing verbs execute through Spectre renderer |
| 2 | Shell & Core Loop | TUI: navigate games → create loadout → apply → launch game, with live job progress |
| 3 | Library & Install | Browse library, install mods incl. **terminal FOMOD wizard**, advanced-install stub |
| 4 | Downloads, Collections & Links | Download manager (pause/resume/cancel), collection install wizard, `nxm://`/`ror2mm://` end-to-end, OAuth login in terminal |
| 5 | Parity Features | Mod updates, load order & file-conflict resolution, diagnostics, settings, text editor |
| 6 | Hardening & Release | Perf baseline, integration tests, AppImage packaging, docs, v0.1 release |

## Top risks (full register in [`02-Plan/04-Risks.md`](02-Plan/04-Risks.md))

1. **MnemonicDB schema stability** — persisted identities + fingerprint tests; any model rename is a migration. Mitigation: never touch models; extraction work only adds services.
2. **Update-flow complexity** — the leaked `LibraryViewModel` update engine is the single hardest extraction (premium/free branching, parallel downloads, multi-collection semantics). Mitigation: extract behind `IModUpdateWorkflow` with characterization tests *before* stripping GUI.
3. **Terminal.Gui v2 API churn** — v2.0 released recently; pin exact version, wrap behind thin app-shell abstractions.
4. **Loss of `Apocrypha.UI.Tests` composition coverage** — the GUI test suite incidentally validates the whole DI graph. Mitigation: new host-composition smoke test in Phase 1.
5. **No performance baseline exists** (repo's own audit, item 27) — big loadout sync/switch perf is unmeasured. Mitigation: timing harness in Phase 6 before release.

## What the TUI deliberately drops

Workspace/panel/tab grid, all image pipelines & artwork, themes/animations, drag-drop (→ move up/down keys), markdown rendering (→ plain text with light ANSI), toast system (→ status line + message log), dev/debug pages. Functional equivalents retained: modal prompts, blocking overlays, severity badges, progress bars, search/filter, settings editor. Full candy-vs-function split: [`01-Analysis/03-GUI-Feature-Inventory.md` §e](01-Analysis/03-GUI-Feature-Inventory.md).

---

*Prepared from 7 subsystem analyses with file-path-level evidence. Every claim in the analysis docs cites its source file.*
