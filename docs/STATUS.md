# Apocrypha.TUI status

This file tells what works, what is not done and what is deferred. It also lists the evidence from the live tests and the plan documents.

The source of truth is [`Work/02-Plan/05-Backlog.md`](../Work/02-Plan/05-Backlog.md). Read its phase sections, not the summary at the top. If this file and the phase sections do not agree, the phase sections are correct.

## Status by phase

| Phase | State | Notes |
|---|---|---|
| 0 Foundations | Done | Configuration, SQLite migrations with a schema fingerprint guard, journal, CAS, jobs, archive extraction. Gate G0 passed 2026-09-28. |
| 1 Synchronizer and detection | Done | Steam detection, indexer, rules table, executor, loadouts, CLI, game start. Gate G1 passed live 2026-10-17. |
| 1.8 Review hardening | Done | Fixes from an independent review. Triage: [`Work/06-Review-Triage-2026-10-17.md`](../Work/06-Review-Triage-2026-10-17.md). |
| 2 TUI shell and v0.1.0 | Feature-complete | All screens, design enhancement 2.8, packages. The tag `v0.1.0` was made 2026-10-18. The G2 demo script is not recorded. |
| 3 Nexus and downloads | Mostly done | Login, `nxm://` handoff, REST client, downloads, mod updates. Open: the free-account lane (G3) and the collection parts. |
| 4 FOMOD and Bethesda | Partly done | 4.1 to 4.5 done. Open: 4.6 sort order and conflicts, and gate G4. 4.4b is deferred. |
| 5 BepInEx and parity | Partly done | 5.2 BepInEx and 5.4 parity closeout done. Open: 5.5 depot cache and gate G5. 5.1 and 5.3 are deferred. |
| 6 Collections | Not started | Nexus collections and gate G6. |
| 7 Hardening and v1.0.0 | Not started, except 7.7 | 7.7 (game-written files and the reaper bug) is done. Open: 7.1 to 7.6. |

## What works today

The core, Phase 0 and Phase 1:

- `config` and `store/db`: SQLite in WAL mode, migrations and a schema fingerprint guard.
- `store/journal` (revisions, diff, revert) and `store/cas` (sha256 and zstd blobs, reference-count GC).
- `jobs`, and `extract`, which is checked against a golden corpus of harvested archives.
- `games/detect`: Steam VDF and ACF files, Proton prefixes and the depot cache directory. A live check found 19 installs and 8 Proton prefixes.
- `platform/linux`: game start through `steam://run`, and a wait for the Steam `reaper` process to exit.
- `sync/indexer`: a parallel sha256 walk. It hashes a file again only if its size or mtime changed.
- `sync/rules`: the full C# ActionMapping table with 206 rows, transcribed from the C# source. A ported generator proves that the table matches.
- `sync/executor` and a scenario suite with 17 `TestScenario` tests. The scenarios cover the 3-way merge and recovery after a crash. They also cover a loadout swap with no return to the vanilla state. They also cover deletes, case differences, backup caps, files that vanish and a game `.exe` file that is in use.
- The loadout domain and the `apocrypha` CLI: `game`, `loadout`, `library`, `journal`, `launch`, `nexus`, `diagnostics`, `status` and more. The global `--json` flag gives a stable output for scripts.
- The play cycle: sync, then `steam://run`, then a wait for the game to exit. Then an ingest of the files that the game changed.

The TUI, Phase 2 and Phase 5.4:

- The shell, the theme and virtualized table and tree widgets.
- Design enhancement 2.8: Direction B (Mod Console) is the default. It has seven palettes, and layout shapes A and C add a sidebar. Fallbacks for truecolor, ANSI-256, ANSI-16 and `NO_COLOR` exist. Golden frames at 80, 118 and 140 columns pin the look.
- The screens Home, Games, Game, Mods, Apply, Library, Downloads, Revisions, Settings and Diagnostics. The command palette shows a preview of the changes that the next apply makes.
- The FOMOD engine and wizard. It reads UTF-16 `ModuleConfig.xml` files. It saves your choices as presets and uses them again at reinstall and update.
- A registry of 210 BepInEx games from the harvested ecosystem schema, with plugin install rules for each game.
- The first-run welcome note and the jobs panel (ctrl+J).
- One instance at a time, with a lock file and a socket handoff.
- The release-feed update check (`update --check`, `--skip`, `--unskip`) and `uninstall`.
- Library v1: `apocrypha library add/list/show/install/delete`, CAS ingest and the generic pattern-match installer.
- Release packages with GoReleaser: tar.gz archives, sha256 checksums, and `.deb`, `.rpm` and Arch packages. Protocol association is explicit with `associate-nxm`.

Nexus, Phase 3:

- OAuth2 with PKCE, a SQLite session store, API-key mode and a login overlay in the TUI.
- An `nxm://` parser and router with xdg registration and a handoff to the instance that already runs.
- A REST client for the premium and free download lanes, with cached metadata and a display of the rate budget.
- A resumable download engine, a Downloads screen and the flow from an `nxm://` link to the library.
- Mod updates for premium and API-key accounts. They include bulk update, a 30 s cooldown, the choice to keep the old item and hidden badges.

## Live test evidence

| Test | Result | Evidence |
|---|---|---|
| G1 walkthrough, Subnautica | 45/45 assertions, 13 steps | [`docs/g1-session-20261017-123528-264710.md`](g1-session-20261017-123528-264710.md) |
| G1 walkthrough, No Man's Sky | 45/45 assertions | [`docs/g1-session-20261017-123743-275850.md`](g1-session-20261017-123743-275850.md) |
| G1 walkthrough, Mount & Blade II: Bannerlord | 45/45 assertions | [`docs/g1-session-20261017-123810-261550.md`](g1-session-20261017-123810-261550.md) |
| G1 game-start half again, No Man's Sky | 50/50 assertions, 152 s tracked play session | [`docs/g1-session-20261017-204150-275850.md`](g1-session-20261017-204150-275850.md) |
| G3 premium lane, No Man's Sky | Browser link, download, install, apply and game start passed | [`docs/g3-beta-premium-20261018.md`](g3-beta-premium-20261018.md) |
| P1-5 Proton exe-in-use guard, Subnautica | Sync refused while the game ran | [`docs/p1-5-proton-exe-in-use-20261019.md`](p1-5-proton-exe-in-use-20261019.md) |
| BepInEx loader and plugin, Subnautica | The plugin loaded in the game | [`docs/bepinex-subnautica-live-20261018.md`](bepinex-subnautica-live-20261018.md) |

The first three G1 runs had game-start steps that were too short to be real play sessions. The fourth run checked that half again with a stricter gate. [`Work/02-Plan/07-G1-Live-Rerun.md`](../Work/02-Plan/07-G1-Live-Rerun.md) is the runbook. `make g1` runs the walkthrough script, `scripts/g1-walkthrough.sh`.

Measured numbers from the backlog:

- Indexer, Factorio: 19,736 files, 4.84 GB in 1.28 s cold (3.77 GB/s). A warm re-index took 50 ms.
- G1 cold index: 5.1 to 5.8 GB/s on Subnautica, No Man's Sky and Bannerlord.

## Not done

- Free-account Nexus lane (G3). It needs a live free account. The update handoff for free accounts is also open.
- 4.6 plugin sort order and the conflicts screen, and gate G4 (a real Skyrim SE modlist).
- The TES4 parser check against Mutagen. [`docs/tes4-mutagen-cross-validation.md`](tes4-mutagen-cross-validation.md) has the procedure.
- 5.5 depot cache: file recognition from Steam depot manifests, and gate G5.
- Phase 6: Nexus collections, the GraphQL client and the collection download links.
- Phase 7: performance harness, robustness matrix, AppImage and clean-VM packages (7.3) and docs.
- Phase 7 also: the download-based self-update (7.5) and v1.0.0.
- The G2 demo script.

## Deferred

- Thunderstore (5.1), with its `ror2mm://` handler and resolver, and mod.io (5.3). Decision D41 makes Nexus Mods the only online source for now. Local archives stay first-class.
- SKSE and F4SE script-extender start (4.4b). Decision D48 keeps it out of scope for now.

The binary still accepts `ror2mm://` links and has an `associate-ror2mm` command. Thunderstore has no source integration behind them.

## Packages and desktop integration

`make install` installs a freedesktop desktop entry, `apocrypha.desktop`, and the hicolor icon set. The set has sizes from 16 to 512 px and `@2` HiDPI icons. The entry runs `apocrypha-launch`, which opens a terminal with the window class or app id `Apocrypha`. This matches the `StartupWMClass` of the entry, so the dock shows the window under Apocrypha. The entry with no argument starts the TUI.

The goal is an app that a user installs in one command, with no `go run` from a checkout. The `.deb`, `.rpm` and Arch packages and the archive `install.sh` exist. The AppImage and the test on a clean VM are plan task 7.3.

## Plan documents

The plan of record is in [`Work/`](../Work/).

| Document | Contents |
|---|---|
| [`Work/00-Executive-Summary.md`](../Work/00-Executive-Summary.md) | The whole plan on one page: decisions, the Go ecosystem, architecture, phases and top risks |
| [`Work/01-Analysis/01-Architecture-and-Composition.md`](../Work/01-Analysis/01-Architecture-and-Composition.md) | Reference architecture: layers, startup flow, DI, event-sourced data model |
| [`Work/01-Analysis/02-Headless-Core.md`](../Work/01-Analysis/02-Headless-Core.md) | Loadout and synchronizer rules, library and install pipeline, downloads, collections, GC, jobs |
| [`Work/01-Analysis/03-GUI-Feature-Inventory.md`](../Work/01-Analysis/03-GUI-Feature-Inventory.md) | Feature parity checklist: 19 pages, 20 interactive flows, settings, drop, defer and keep lists |
| [`Work/01-Analysis/04-Game-Modules-and-Installers.md`](../Work/01-Analysis/04-Game-Modules-and-Installers.md) | Game modules, the FOMOD contract and engine, Bethesda, BepInEx and SMAPI, detection, Proton |
| [`Work/01-Analysis/05-Networking-and-Platform.md`](../Work/01-Analysis/05-Networking-and-Platform.md) | Nexus OAuth and API, Thunderstore, mod.io, Steam and GOG, Linux platform behavior |
| [`Work/01-Analysis/06-CLI-and-IPC.md`](../Work/01-Analysis/06-CLI-and-IPC.md) | Reference CLI verbs and the single-instance design (Go uses flock and a Unix socket) |
| [`Work/01-Analysis/07-Testing-and-CI.md`](../Work/01-Analysis/07-Testing-and-CI.md) | The reference test culture: scenario snapshots, schema guards, CI rules, known gaps |
| [`Work/02-Plan/01-Strategy-and-Decisions.md`](../Work/02-Plan/01-Strategy-and-Decisions.md) | Decision records D1 to D49 and the asset harvest list |
| [`Work/02-Plan/02-Target-Architecture.md`](../Work/02-Plan/02-Target-Architecture.md) | Go layout, data model, synchronizer design, screen map, protocol and single-instance design |
| [`Work/02-Plan/03-Roadmap-and-Phases.md`](../Work/02-Plan/03-Roadmap-and-Phases.md) | Phases 0 to 7 with gates G0 to G6 and milestones from v0.1 to v1.0 |
| [`Work/02-Plan/04-Risks.md`](../Work/02-Plan/04-Risks.md) | Risk register R1 to R14 with mitigations |
| [`Work/02-Plan/05-Backlog.md`](../Work/02-Plan/05-Backlog.md) | Task backlog with spec citations |
| [`Work/02-Plan/06-Sync-Executor-Port-Notes.md`](../Work/02-Plan/06-Sync-Executor-Port-Notes.md) | Design notes for the port of the sync executor |
| [`Work/03-Design/`](../Work/03-Design/) | Design log, design directions, 19 wireframe documents and an index |

The approach is to port the behavior, not the code. Each Go subsystem starts from the analysis of the C# reference, with test fixtures harvested from it. The scenario suites for the risky parts, the synchronizer and FOMOD, came before their code.
