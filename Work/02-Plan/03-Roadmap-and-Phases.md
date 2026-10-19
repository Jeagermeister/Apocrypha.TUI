# Plan 03 — Roadmap & Phases (Go Rewrite)

> Sequencing principle: **vertical slice first** — a daily-drivable MVP before breadth. The two highest-risk components (synchronizer, FOMOD engine) get test-first treatment with scenarios harvested from the C# suite. Every phase ends in a tagged, usable build. Estimates assume one experienced developer + agent assistance; treat as relative sizing.

## Phase 0 — Foundations — ~2–3 weeks

Repo scaffolding (`cmd/`, `internal/` per Plan 02 §1), Taskfile, CI (Gitea: build/vet/lint/test/-race + golden guards + "tests actually ran" discipline), GoReleaser skeleton, GPL/provenance headers.

| # | Work item | Exit criterion |
|---|---|---|
| 0.1 | `internal/config` (XDG TOML), `log/slog` wiring, data dir layout | Settings load/save; paths per XDG |
| 0.2 | `internal/store/db`: SQLite+WAL, migrations, **schema-fingerprint golden test** | Migrate up/down on fresh + fixture DBs |
| 0.3 | `internal/store/journal`: revisions append/query/inverse-apply + unit tests | Put/del round-trips; revert works on synthetic data |
| 0.4 | `internal/store/cas`: ingest (hash+zstd), extract, refcount GC | Dedup verified; GC deletes only unreferenced blobs |
| 0.5 | `internal/jobs`: Monitor, state machine, progress channels, pause/resume/cancel | Table-driven state tests + race-clean |
| 0.6 | `internal/extract`: sniffing + zip/7z/rar readers, nested recursion, temp-dir manager ($XDG_STATE_HOME) | Extracts the C# `TestCasesPacked` fixtures byte-identically (harvested) |
| 0.7 | **Harvest commit**: copy fixtures into `testdata/` (FOMOD TestCases{,Packed}, verified.md scenario catalog as docs, stop-pattern lists, ecosystem-schema JSON, .graphql docs, sanitizer test vectors) with provenance notes | `testdata/` populated; LICENSES/NOTICES updated |

**Gate G0:** `go test ./... -race` green in CI; binary boots, opens store, prints version.

## Phase 1 — Synchronizer & Game Detection (the heart, test-first) — ~4–6 weeks

| # | Work item | Exit criterion |
|---|---|---|
| 1.1 | `domain/game` types + `games/detect`: Steam `libraryfolders.vdf`/`appmanifest.acf` parser, Proton prefix, `steam://` data | Detects real Steam library incl. compatdata; fixture-tested VDF parsing |
| 1.2 | `sync` disk indexer (walk + sha256, skip-lists per game spec) | Indexes a real game dir; perf note recorded (GB/s) for D6 fallback decision |
| 1.3 | **Rule table port**: `classify(disk, prev, desired) → actions`, exhaustive table-driven tests over every Signature bit combination | 100% of ActionMapping rows covered; pure function, no I/O |
| 1.4 | **Scenario suite first** (from harvested catalog): external changes, user-edit preservation, interrupted-switch recovery, case-variant conflicts, loadout swap A→B, reset-to-vanilla, vanished-files guard, exe-in-use | Each scenario is a golden test on a temp game dir |
| 1.5 | Executor + journal tx + crash-recovery marker + commit bookkeeping + empty-dir cleanup + GC trigger | Scenario suite passes end-to-end; kill -9 mid-sync recovers |
| 1.6 | Loadout domain: create/clone/delete, groups, enable/disable rules, winning-files/priority model | Journal-revisioned loadout ops; headless CLI smoke (`apocrypha loadout list` etc. — cobra verbs double as debug surface; binary renamed per D16) |
| 1.7 | `platform/linux` launch: `steam://run` + reaper wait; direct process + preloader-chain tracking | Launches a detected Steam game and tracks exit |

**Gate G1 (headless):** scripted CLI walkthrough on a real game: manage → create loadout → stage a fake mod file into CAS → apply → verify disk → modify external file → re-apply → ingest preserved → revert revision. **This gate is the project's keystone** — everything after is breadth on proven foundations.

## Phase 2 — TUI Shell & Vertical-Slice MVP — ~3–4 weeks

| # | Work item | Exit criterion |
|---|---|---|
| 2.0 | **Design review with owner** (requested 2026-09-28): wireframes for every screen + keymap + theme direction in `Work/03-Design/`, presented as docs and as a navigable mockup shell with fake data | Owner sign-off on design & look **before** 2.2/2.4 implementation starts |
| 2.1 | **Table-widget spike** (D4 gate): virtualized 10k-row table + tree in Bubble Tea v2; decide stay/fallback | Spike decision recorded in D4 |
| 2.2 | `ui/shell`: screen stack/router, command bar, status line, palette, message log, **dialog + overlay primitives** | teatest-driven navigation & modal tests |
| 2.3 | Jobs bridge → progress panel + inline bars | Live progress for sync/index jobs |
| 2.4 | Screens: Home, Games (manage/remove + external-changes prompt), Loadouts, Mods-in-loadout, Apply footer (status/diff-preview/launch/recognize placeholder) | Full daily-driver loop in the TUI |
| 2.5 | Library screen v1 (local files): add-from-path → ingest → pattern-match install (`domain/library` installer chain + Generic module) → appears in loadout | Install a zip mod from disk end-to-end |
| 2.6 | Single-instance flock + unix-socket skeleton (no handlers yet) | Second instance exits cleanly with message |
| 2.7 | v0.1.0 tag (GoReleaser: tar.gz; AppImage recipe drafted) | Installable artifact from CI |
| 2.8 | **Complete design enhancement (v2)**: tokenized color/type/border system, casing policy, panel/border language, Home dashboard, list+detail, wizard, shape-C sidebar | Owner-approved mockups; every screen uses the shared design system; 80/118/140 goldens + fallbacks green. **COMPLETE 2026-10-18:** Direction B (Mod Console) is the default; 2.8.1–2.8.5 are live — all screen/dialog/overlay templates, shape-C rail, seven selectable palettes, truecolor/ANSI-256/ANSI-16/`NO_COLOR` profiles, and frozen 80/118/140 goldens. |

**Gate G2 (demo):** manage Steam game → loadout → install local mod → apply → launch → toggle → re-apply, all keyboard-driven.

## Phase 3 — Nexus Integration & Downloads — ~3–4 weeks

| # | Work item | Exit criterion |
|---|---|---|
| 3.1 | `sources/nexus` OAuth PKCE (constants per spec), token storage (Q4 decision), refresh rotation + session-expired event | Fresh login against real Nexus; expired-session re-prompt |
| 3.2 | Login overlay + paste-callback fallback (SSH path) + API-key path | Login works with and without browser/xdg |
| 3.3 | Protocol pipeline: xdg registration (guarded) + socket handoff + NXM URL parser (mod/collection/oauth/gog/protocol-test types) | Browser one-click `nxm://` mod download lands in the running TUI |
| 3.4 | REST v1 + genqlient GraphQL (harvested docs); download-link resolution (NXMKey/expiry, CDN-first); AUP headers; rate-budget → status line | `httptest`-mocked client tests + one live smoke (nightly-style lane) |
| 3.5 | `internal/download`: HEAD probe, Range/If-Range resume, corruption guards, retry/backoff; Downloads screen (rows, pause/resume/cancel, bulk, per-game filter) | Resume-after-kill verified; UI parity with Analysis 02 §3 behaviors |
| 3.6 | Library screen v2: source metadata columns, install-to-collection target, update-feed (`updated.json`) badges | Library usable for Nexus-sourced items |

**Gate G3:** browser one-click → download (resumable, live progress) → install → apply.

> **Beta acceptance test (owner, 2026-10-17):** first official beta test = **No Man's Sky mods from Nexus on a free account** — the website's "Mod Manager Download" button must hand off to the running TUI via `nxm://` (free users have no direct download link), then download → install → apply. This makes the NXM-key handoff path a hard requirement of G3, not a premium convenience. **Both tiers are in scope:** premium uses the OAuth API-key direct download-link path; free uses the NXM-key handoff; both feed the same download → install → apply pipeline.

## Phase 4 — FOMOD & Bethesda — ~4–6 weeks

| # | Work item | Exit criterion |
|---|---|---|
| 4.1 | **Sanitizer first**: port path-traversal defense + C# theory vectors as tests | **DONE 2026-10-18** — vectors pass |
| 4.2 | `games/fomod` engine: ModuleConfig.xml parse, conditional flags, step/group/option model, copy-instruction generation | **DONE 2026-10-18** — unpacked + packed corpus pass (16 archives) |
| 4.3 | FOMOD wizard overlay (group-type widgets, Required/Disabled semantics, validator, Percent, Back/Next/Cancel) + preset/defaults mode (collections prerequisite) | **DONE 2026-10-18/19** — wizard + persisted presets (4.4 preset work landed with it): replay, repair report, reinstall/update reuse; collections consume the same format |
| 4.4 | `games/bethesda`: TES4 header + MAST masters + light-plugin flags parser (fixture-tested vs real plugins), plugins.txt intrinsic file, stop-pattern installer config (harvested), SKSE/F4SE launch | Skyrim SE & FO4 modules register; plugin parse validated against ≥20 real mods |
| 4.5 | Bethesda diagnostics subset: missing-master, engine-limits, save-breaking-change (template port) | Diagnostics screen shows real findings |
| 4.6 | Plugin load-order screen (move keys, direction, persistence) + File-conflicts screen (winner/loser, priority ops) | Sorting parity for Bethesda games |

**Gate G4:** real Skyrim SE modlist: FOMOD installs with choices, plugin order managed, missing-master diagnostics fire, apply/launch via SKSE.

## Phase 5 — BepInEx & Parity Features — ~3–4 weeks

| # | Work item | Exit criterion |
|---|---|---|
| 5.1 | ~~Thunderstore API + ror2mm handler + dependency resolver~~ **DEFERRED (D41: Nexus-only online source)** | Revisit only if a Thunderstore source is re-scoped |
| 5.2 | `games/bepinex`: ecosystem-schema loader (harvested JSON → ~200 games), pack/plugin install-rule routing, winhttp user.reg patcher (fixtures ported), protontricks detection/wrapping | **DONE 2026-10-19** — 210 BepInEx games from the harvested schema, schema plugin router, live Subnautica load, winhttp patch, protontricks detection (wrapping not needed; D42) |
| 5.3 | ~~mod.io source (api-key, expiring links, MD5 verify)~~ **DEFERRED (D41: Nexus-only online source)** | Revisit only if a mod.io source is re-scoped |
| 5.4 | Diagnostics framework generalization + Revisions screen (list/diff/revert) + Settings screen (3-widget data-driven editor) | Revisions/Settings/welcome/self-update/uninstall/diff-polish/diagnostics landed 2026-10-18/19 |
| 5.5 | Local game-version recognition: depotcache protobuf parsing + local file hashing + hashdb + Recognize job/footer button | Login-free vanilla recognition on a real Steam install (spec: Analysis 04 §6) |

**Gate G5:** parity checklist walk (Analysis 03 §a/§b) — every item ✅ / deferred-by-decision / dropped-by-decision.

## Phase 6 — Collections — ~3–4 weeks

| # | Work item | Exit criterion |
|---|---|---|
| 6.1 | collection.json DTOs + manifest download/parse (GraphQL revision queries) | Manifest ingest golden tests |
| 6.2 | Download orchestration: required/optional, premium/non-premium browser fallback, external + manual-only (MD5/size verify), parallelism setting | Non-premium path opens browser; manual overlay verifies hash |
| 6.3 | Install orchestration: bundled/replicated items, FOMOD via preset choices, plugin-state whitelist, load-order seeding, enable-iff-all-required | Collection installs end-to-end on a test collection |
| 6.4 | Collection screens (install wizard w/ live statuses, detail: enable/uninstall/update-revision/editable-copy) | G6 walkthrough |

**Gate G6:** browser one-click collection → wizard → apply → game launches with the modlist.

## Phase 7 — Hardening & v1.0-shaped release — ~2–3 weeks

| # | Work item | Exit criterion |
|---|---|---|
| 7.1 | **Perf baseline** (C# TODO item 27 discipline): index/apply/switch/install timings on real-size games; sha256-vs-xxhash decision (D6) | Documented baseline; no interactive op > target budgets |
| 7.2 | Startup/robustness: 100× boot-quit loop, kill -9 during sync/apply/GC recovery matrix, socket edge cases | Zero orphaned states |
| 7.3 | Packaging: AppImage (libfuse2 note), .deb, desktop entry + icons + protocol self-test on clean VM; coexistence test with the C# app installed (Q1 naming applied) | Clean-VM install → one-click link → TUI handles it |
| 7.4 | Docs: README, keyboard map, migration notes from the C# app, CONTRIBUTING; CHANGELOG | Docs complete |
| 7.5 | Self-update checker (GitHub releases, skip-version) | Update prompt works |
| 7.6 | **v0.9 → v1.0.0** tag (scope: Waves-1 games, Nexus Mods + local archives, collections) | Release live |

**Post-v1.0 (explicitly out of this roadmap):** Wave-2 games (Stardew/SMAPI, Cyberpunk/REDmod, BG3 paks, Bannerlord), GOG/Heroic + wine-prefix wrapping, advanced manual installer UI, collection publishing, remote hash-DB feed (Q3), kitty/sixel FOMOD images, localization, Windows.

## Milestones

| Milestone | Meaning |
|---|---|
| **M0** (G0) | Foundations green in CI; fixtures harvested |
| **M1** (G1) | **Keystone**: synchronizer proven headlessly on a real game with the full scenario suite |
| **M2** (G2) | v0.1.0: daily-driver loop in the TUI with local mods; **2.8 design enhancement follows the beta** |
| **M3** (G3) | Nexus: one-click download → install → apply |
| **M4** (G4) | Bethesda-grade modding: FOMOD + load order + diagnostics |
| **M5** (G5) | Thunderstore/BepInEx + parity checklist closed |
| **M6** (G6) | Collections end-to-end |
| **M7** | v1.0.0 packaged, hardened, documented |

## Phase dependencies

```
P0 ─► P1 ─► P2(v0.1) ─► P3 ─► P4 ─► P5 ─► P6 ─► P7(v1.0)
           │      ▲
           2.1 spike gates all screens
P5.1/P5.3 (Thunderstore/mod.io) deferred (D41); local archives already cover manual installs
P6 needs P3 (downloads) + P4.3 (FOMOD presets)
```
