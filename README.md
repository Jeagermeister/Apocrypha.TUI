# Apocrypha.TUI

Terminal-native re-host of [Apocrypha](https://github.com/Jeagermeister/Apocrypha) — the Linux-first mod manager — stripping the Avalonia GUI in favor of a fast, keyboard-driven TUI built on the existing headless core (MnemonicDB event-sourced loadouts, 3-way-merge synchronizer, Nx content store, Nexus/Thunderstore/mod.io integrations).

**Status: planning complete, implementation not started.** This repository currently contains the analysis and plan of record under [`Work/`](Work/); source code arrives with Phase 1 (repo seeded from Apocrypha history with GUI projects stripped — see the plan).

## Work package

| Document | Contents |
|---|---|
| [`Work/00-Executive-Summary.md`](Work/00-Executive-Summary.md) | The whole story in one page: findings, recommended approach, phases, top risks |
| **Analysis** (evidence base, file-path-cited) | |
| [`Work/01-Analysis/01-Architecture-and-Composition.md`](Work/01-Analysis/01-Architecture-and-Composition.md) | Solution layers, dependency graph, startup flow, DI, MnemonicDB data model, headless-hosting verdict |
| [`Work/01-Analysis/02-Headless-Core.md`](Work/01-Analysis/02-Headless-Core.md) | Loadouts/synchronizer, library & install pipeline, downloads, collections, GC, jobs system |
| [`Work/01-Analysis/03-GUI-Feature-Inventory.md`](Work/01-Analysis/03-GUI-Feature-Inventory.md) | The TUI requirements checklist: 19 pages, 20 interactive flows, settings inventory, leaked-business-logic hot spots, drop/keep lists |
| [`Work/01-Analysis/04-Game-Modules-and-Installers.md`](Work/01-Analysis/04-Game-Modules-and-Installers.md) | Game module system, per-module reuse verdicts, FOMOD deep-dive, detection/launch/Proton |
| [`Work/01-Analysis/05-Networking-and-Platform.md`](Work/01-Analysis/05-Networking-and-Platform.md) | Nexus OAuth & APIs, Thunderstore, mod.io, Steam/GOG/EGS, downloads transport, Linux platform specifics |
| [`Work/01-Analysis/06-CLI-and-IPC.md`](Work/01-Analysis/06-CLI-and-IPC.md) | Existing verb system (~40 verbs), protocol handlers, single-instance architecture, reuse verdict |
| [`Work/01-Analysis/07-Testing-and-CI.md`](Work/01-Analysis/07-Testing-and-CI.md) | Test safety net, benchmarks, docs assets, CI/CD, build infra, refactor hazards |
| **Plan** (the action plan) | |
| [`Work/02-Plan/01-Strategy-and-Decisions.md`](Work/02-Plan/01-Strategy-and-Decisions.md) | Decision records D1–D9 (repo strategy, Terminal.Gui v2 + Spectre stack, in-process Main hosting, data compatibility, parity scope, testing, packaging) |
| [`Work/02-Plan/02-Target-Architecture.md`](Work/02-Plan/02-Target-Architecture.md) | Target solution layout, composition root, shell design, screen map, the three interaction seams |
| [`Work/02-Plan/03-Roadmap-and-Phases.md`](Work/02-Plan/03-Roadmap-and-Phases.md) | Phases 0–6 with gates G0–G5 and milestones M0–M6 |
| [`Work/02-Plan/04-Risks.md`](Work/02-Plan/04-Risks.md) | Risk register R1–R17 with mitigations |
| [`Work/02-Plan/05-Backlog.md`](Work/02-Plan/05-Backlog.md) | Task-level working backlog (living document) |

## Headline conclusion of the analysis

The Apocrypha core is **already headless** — an `as-main` startup mode runs the full service graph without Avalonia, ~40 CLI verbs already exercise every major flow through an abstract renderer, and the headless test suite (including end-to-end synchronizer tests) is strong. The rework is a **re-host, not a rewrite**: cut four small dependency leaks, extract business logic that leaked into ViewModels into headless services, then build a Terminal.Gui v2 shell that consumes the same DI services the GUI consumed. Estimated reuse: ~85–90% of existing code.

## Lineage & license

GPL-3.0-only. Seeded from the Apocrypha repository (itself a hard fork of the archived Nexus Mods App). Not affiliated with or endorsed by Nexus Mods / Black Tree Gaming Ltd.
