# Apocrypha → Go TUI Rewrite: Executive Summary

**Date:** 2026-09-27 (Revision 2 — supersedes the C#-rehost plan of the same date)
**Reference implementation:** `/home/sirjeager/Source/Apocrypha` (.NET 9 / Avalonia, branch `linux-fork`)
**Target:** `/home/sirjeager/Source/Apocrypha.TUI` — a **pure Go** terminal mod manager, GPL-3.0-only
**Method:** 7 parallel deep-dive analyses of the C# repo (in [`01-Analysis/`](01-Analysis/)), ecosystem verification (Sep 2026), then a full plan rewrite around the user's two decisions:

> **Decision 1 (D1):** Pure Go rewrite — no C# runtime, no hybrid daemon.
> **Decision 2:** Clean break on data — no compatibility with existing Apocrypha datastores (no MnemonicDB/RocksDB or Nx-archive reimplementation).

## What the C# analysis gives us

The seven analysis documents are repositioned as the **functional specification** for the Go port. They document, with file:line evidence: the event-sourced loadout model and 3-way-merge synchronizer (rules table, guards, crash recovery), the library/install/sync pipeline, the job/progress system, collections orchestration, every mod-source protocol (Nexus OAuth PKCE constants, GraphQL documents, Thunderstore resolver semantics, mod.io quirks), all game-module behaviors (FOMOD engine contract, Bethesda/BepInEx/SMAPI specifics, Proton/winhttp handling), the complete GUI feature surface (19 pages, 20 interactive flows, settings inventory — the parity checklist), and the Linux platform work (xdg registration guards, single-instance, depotcache recognition).

**Reusable non-code assets harvested directly** (Plan 01 "Harvest list"): GraphQL query documents, FOMOD test fixtures (real installer projects), BepInEx ecosystem-schema JSON, Bethesda stop-pattern regexes, winhttp reg-patch fixtures, synchronizer scenario catalog, sanitizer test vectors, Thunderstore resolver scenarios.

## What the clean break buys and costs

**Buys:** freedom to design a Go-native store (SQLite + append-only journal for revisions — keeping the git-like loadout value proposition without datom-store complexity); per-file CAS blobs instead of Nx packfiles (which deletes the entire archive-repacking GC problem); a ~100-line flock+unix-socket single-instance model replacing the SyncFile/TCP-render-proxy machinery; no schema-migration compatibility burden.

**Costs (stated plainly):** the C# test safety net is not inherited — it must be re-earned by porting scenarios test-first; ~3 years of edge-case knowledge must be ported deliberately (spec-cited) rather than absorbed by reuse; the horizon is **6–12 months to v1.0** (vs ~3 months for the rejected hybrid), with a demoable MVP (v0.1: manage games, local-mod installs, apply, launch) at roughly week 8–12.

## Verified Go ecosystem (Sep 2026)

| Need | Choice | Status |
|---|---|---|
| TUI | **Bubble Tea v2** (`charm.land/bubbletea/v2` v2.0.x, MIT) + Bubbles/Lip Gloss v2 | Stable since Feb 2026; virtualized data-table is custom work (Phase 2 spike gate, tview fallback) |
| Storage | SQLite via `modernc.org/sqlite` (pure Go, CGO off) + `golang-migrate` | Mature |
| Archives | stdlib zip/tar + `bodgit/sevenzip` v1.6.4 (LZMA2/BCJ/PPMD/Zstd, fs.FS) + `rardecode` (RAR5) + bundled `7zz` fallback | Pure-Go 7z now viable; fallback covers edge cases |
| Compression | `klauspost/compress` (zstd) | Standard |
| GraphQL | `genqlient` over harvested `.graphql` docs | Standard |
| Steam manifests | vendored SteamKit protobuf defs → `protoc-gen-go` (local depotcache recognition; **no SteamKit-Go** — QR login/CDN indexing dropped) | Feasible, fixture-tested |
| CLI verbs | `cobra` (doubles as headless debug/test harness) | Standard |
| Packaging | GoReleaser + nfpm (.deb) + appimagetool (AppImage) | Mirrors existing distribution story |

## Architecture in one paragraph

Single static Go binary (`CGO_ENABLED=0`). SQLite (WAL) holds current state + an append-only journal giving revisions/diff/revert; a sha256+zstd per-file CAS backs all mod content and game-file backups with trivial refcount GC. A pure-function rule table (ported exhaustively from the C# `ActionMapping`) drives the 3-way-merge synchronizer, guarded by backup-before-delete, a vanished-files failsafe, crash-recovery markers, and a scenario suite ported before the executor. Game modules (Wave 1: Generic, Bethesda/Skyrim+FO4 with a from-scratch FOMOD engine and TES4-header parser, BepInEx/Thunderstore family from harvested schema data) register installers/synchronizers/diagnostics behind small interfaces. Mod sources (Nexus OAuth+REST+GraphQL, Thunderstore, mod.io) and protocol links (`nxm://`, `ror2mm://` via guarded xdg registration + unix-socket handoff) port behavior 1:1 from the spec. Everything long-running rides a small jobs package (goroutines + context, pause/resume for downloads) surfaced in the TUI's progress panel. All Bubble Tea code lives below `internal/ui`; screens are thin presenters over domain services; two modal primitives (prompt, overlay) cover every interactive flow.

## Phase plan (details: [`02-Plan/03-Roadmap-and-Phases.md`](02-Plan/03-Roadmap-and-Phases.md))

| Phase | Name | Headline exit criterion |
|---|---|---|
| 0 | Foundations | Store/CAS/journal/jobs/extract green in CI; C# fixtures harvested |
| 1 | Synchronizer & Detection (**keystone**) | Headless G1: manage→loadout→apply→revert on a real Steam game; full scenario suite; kill -9 recovery |
| 2 | TUI Shell & MVP → **v0.1.0** | Daily-driver loop: games, loadouts, local-mod installs, apply, launch |
| 3 | Nexus & Downloads | Browser one-click → resumable download → install → apply; OAuth incl. SSH paste-path |
| 4 | FOMOD & Bethesda | Real Skyrim SE modlist: wizard installs, plugin order, missing-master diagnostics, SKSE launch |
| 5 | Thunderstore/BepInEx & parity | ror2mm one-click; winhttp patching; local vanilla recognition; parity checklist signed |
| 6 | Collections | One-click collection → wizard → apply → launch |
| 7 | Hardening → **v1.0.0** | Perf baseline, recovery matrix, AppImage/deb on clean VMs, docs |

**Post-v1.0 (explicit):** Wave-2 games (Stardew/SMAPI, Cyberpunk/REDmod, BG3, Bannerlord), GOG/Heroic + wine-prefix wrapping, advanced manual installer, collection publishing, remote hash-DB feed, terminal images, localization, Windows.

## Top risks (full register: [`02-Plan/04-Risks.md`](02-Plan/04-Risks.md))

1. **R1 Synchronizer data-loss risk** — a fresh implementation of the app's file-deleting core. Mitigation is structural: scenarios ported *before* the executor, exhaustive rule-table tests, CAS backup before every destructive op, ported mass-delete failsafe, headless keystone gate (G1) before any UI touches sync, author dogfoods from M2 with the C# app as fallback.
2. **R2 FOMOD fidelity** without the community C# library — mitigated by harvested real-world fixtures, golden outputs captured from the C# suite, sanitizer vectors ported test-first, 20-mod dogfood list.
3. **R9/R11 Effort & discipline** — vertical-slice sequencing makes M2 demoable early; tests land with features (CI from commit one); coverage ratchet.
4. **R6 Bubble Tea v2 data-table gap** — hard spike gate at 2.1 with recorded fallback.
5. **R12/R13 GPL lineage & protocol-handler coexistence** — GPL-3.0-only with NOTICES for harvested assets; distinct AppId + explicit registration + self-test screen.

## Open questions (Plan 01)

Q1 binary/AppId naming (`apocrypha-tui` lean) · Q2 Wave-2 game priority · Q3 local-only vs shared hash-DB feed · Q4 keyring-vs-SQLite tokens · Q5 advanced-installer deferral acceptance.

---

*Revision 1 (C# re-host strategy) is preserved in git history — its analysis of reuse potential remains accurate for the reference implementation and informed the spec-citations throughout the plan.*
