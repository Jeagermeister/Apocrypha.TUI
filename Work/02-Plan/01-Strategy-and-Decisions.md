# Plan 01 — Strategy & Decision Records (Go Rewrite)

> **Revision 2 (2026-09-27):** supersedes the C#-rehost plan. User decisions: **pure Go rewrite (Option B)** and **clean break on user data** (no compatibility with existing Apocrypha datastores). The analysis package ([`../01-Analysis/`](../01-Analysis/)) is repositioned as the **functional specification**: the C# implementation at [Apocrypha](https://github.com/Jeagermeister/Apocrypha) is the reference against which the Go port is validated.

## Overall strategy: **Port the behavior, not the code. Spec-driven, vertical-slice-first.**

The C# app embodies ~3 years of edge-case knowledge (synchronizer rules, Proton handling, FOMOD quirks, store integrations, security sanitizers). A rewrite that ignores it will rediscover every bug the hard way. So:

1. **The analysis docs are the spec.** Every Go subsystem cites its C# reference (file:line) for behavior, constants, and edge cases.
2. **Reusable non-code assets are harvested directly** (see §"Harvest list" below) — GraphQL query documents, FOMOD fixtures, ecosystem schema JSON, regex stop-patterns, verified scenario snapshots.
3. **Vertical slice first:** a daily-drivable MVP (detect game → loadout → install local mod → apply → launch) before breadth (sources, FOMOD, collections).
4. **Test-first for the dangerous parts:** the synchronizer rule table and the FOMOD sanitizer get their scenario suites ported *before* the implementations.
5. **Ship continuously:** every phase ends in a tagged, usable release.

**Honest scale:** this is a 6–12 month solo project to a strong v0.1 (with agent assistance), vs ~3 months for the rejected hybrid. The clean break buys major simplifications: no MnemonicDB/RocksDB reimplementation, no Nx archive format, no datom-level `AsOf()` semantics — we design a Go-native store instead.

---

## Harvest list — C# assets reused as data/spec (not code)

| Asset | C# location | Go use |
|---|---|---|
| GraphQL query/mutation documents | `src/Apocrypha.Networking.NexusWebApi/GraphQL/*.graphql` | Feed to `genqlient` — same Nexus schema, near-verbatim reuse |
| FOMOD test fixtures (real installer projects, packed) | `tests/Games/Apocrypha.Games.FOMOD.Tests/TestCases{,Packed}/` | Golden tests for the Go FOMOD engine |
| Path-traversal sanitizer + theory cases | `src/Apocrypha.Games.FOMOD/FomodXmlInstaller.cs:219-245` + `FomodXmlInstallerTests.cs` | Security spec — port test vectors verbatim |
| BepInEx ecosystem schema + Nexus id mapping | `src/Apocrypha.Games.BepInEx/Assets/{ecosystem-schema.json,bepinex-nexus-ids.json}` | Data-driven game family — consumed as-is (r2modman schema) |
| Sync scenario snapshots (external changes, user-edit preservation, interrupted switch, case-variant conflicts…) | `tests/Apocrypha.DataModel.Synchronizer.Tests/*.verified.md` | Scenario catalog for Go golden tests |
| Signature→Actions rule table | `src/Apocrypha.Abstractions.Loadouts.Synchronizers/Rules/{Signature,Actions,ActionMapping}.cs` | The synchronizer spec — port the table exhaustively |
| Stop-pattern regexes & engine-file lists (Bethesda) | e.g. `src/Apocrypha.Games.CreationEngine/Fallout4/Fallout4.cs:83-92`, `SkyrimSE.cs` | Installer config data |
| winhttp user.reg patch semantics + tests | `src/Apocrypha.Games.BepInEx/WinhttpRegPatcher.cs` + BepInEx tests | Spec + fixtures |
| Thunderstore dependency-resolver semantics + 12 test scenarios | `src/Apocrypha.Networking.Thunderstore/ThunderstoreDependencyResolver.cs` + tests | Spec (floor semantics, 15-pkg index threshold, 512 cap) |
| OAuth constants & flows (client `nma`, redirect `nxm://oauth/callback`, PKCE, 3-min timeout, refresh rotation) | Analysis 05 §1.1 cites | Protocol spec |
| Linux platform behaviors (xdg registration guards, wrapper-script hack, protontricks wrapping, `steam://run` launch + reaper wait, depotcache manifest parsing) | Analysis 05 §6, Analysis 04 §4 | Platform spec |
| Game hash feed concept (`Jeagermeister/game-hashes`) | `Games.FileHashes` | Deferred — Go app builds hashes locally from depotcache (login-free path) first |

---

## Decision records

### D1 — Pure Go rewrite, clean data break *(user decision)*
No C# runtime, no daemon, no data compatibility with existing Apocrypha installs. Consequences accepted: multi-month horizon, no inherited test net (mitigated by spec-driven porting of scenarios), existing users migrate by re-managing games (loadouts are re-creatable; the game folders themselves are untouched by the switch).

### D2 — License: GPL-3.0-only
The Go app is a port developed with full access to GPL-3.0 source — treat it as a derivative work. Keep the lineage clean: GPL-3.0-only, retain the Apocrypha/Nexus Mods App provenance notices, BSD/MIT Go dependencies are compatible.

### D3 — Toolchain: current stable Go (≥1.26), `CGO_ENABLED=0`
Pure-Go dependencies only → static single binary, trivial cross-builds, no libc coupling (matters for AppImage portability). Linting: `golangci-lint`; logging: `log/slog`; errors: wrapped with `%w`, no panics across package boundaries.

### D4 — TUI: Bubble Tea v2 (Charm stack)
`charm.land/bubbletea/v2` (v2.0 stable Feb 2026, MIT, Elm architecture) + Bubbles v2 + Lip Gloss v2. Verified current. Rationale: strongest ecosystem, declarative-views model fits screen-stack navigation, production-proven at scale (Crush etc.).
- ⚠ Known gap: no first-class virtualized data-table for 10k-row libraries → **Phase 2 spike**: custom viewport-virtualized table widget (rows from a paged query). Fallback: `tview` (widget-style) if Elm friction proves too high — decided at the spike gate, not later.
- Screens never import `tea` directly below the `internal/ui` boundary: presenters expose plain state + intent funcs; the `tea.Model` layer is thin. This keeps domain logic testable without a terminal (fake-driver tests via `teatest`).
- ✅ **2.1 spike result (2026-10-17) — STAY with Bubble Tea v2; the tview fallback is not needed.** `internal/ui/widgets/{table,tree}` implemented and headless-tested (`go test ./internal/ui/...`, no TTY; both honour the frame contract — exactly `h` rows × ≤ `w` cells, D-UI-4). The table is virtualized over a **paged `Source`** (`Count` + windowed `Page`) and prefetches a 3×-viewport buffer so SQLite `OFFSET` stays amortized (≈one query per viewport of scrolling) instead of O(n²) per-keystroke. Measured (i7-14700KF, 28 threads): rendering a 40-row viewport of a **10,000-row** table = **87 µs/op** (250 allocs); a scroll step inside the buffer = **32 ns/op, 1 alloc**; a **10,000-node** tree renders its viewport in **8.4 µs**. The Elm-model friction D4 warned about did not materialize — the widgets are small, terminal-free-testable, and fast. `internal/ui` is the sole importer of `charm.land/*` (go.mod now carries Bubble Tea v2 + Lip Gloss v2 + `x/ansi` as direct deps).

### D5 — Datastore: SQLite (modernc.org/sqlite), WAL, journal-based revisions
Clean break ⇒ design the store we want:
- **Current-state tables** (games, installations, loadouts, groups, items, files, library, collections, disk_state, sort_orders, tokens, settings) + **append-only `journal`** (revision_id, seq, op=put/del, entity, field-deltas as JSON).
- The C# value proposition survives: every mutation is a revision → `revisions`, `diff`, `revert` implemented as journal queries/inverse-application; "applied state" bookkeeping mirrors `GameInstallMetadata` (LastSyncedLoadout/rev, SwitchInProgress marker for crash recovery).
- No datom store, no `AsOf(TxId)` generality — journal replay covers the undo/diff features users actually see (Analysis 03: revisions list + revert + apply-diff).
- Migrations: `golang-migrate`; schema fingerprint test (dump `sqlite_master` → golden file) echoing the C# failsafe discipline.
- Location: `$XDG_DATA_HOME/apocrypha-tui/`.

### D6 — File store: per-file CAS (sha256 + zstd), refcount GC — Nx format dropped
- `blobs/<h0:h2>/<h2:h4>/<sha256>` zstd frames (`klauspost/compress`); ingest = extract-from-archive → hash → write blob (dedup across mods falls out naturally).
- Game-file backups (sync safety) go into the same CAS — replaces `GameBackedUpFile`/Nx repacking with **far simpler GC**: refcount table in SQLite, mark-and-sweep deletes unreferenced blobs; no archive repacking problem at all (the C# Nx packfile design created its whole GC subsystem; per-file blobs delete trivially).
- Hash choice: sha256 everywhere (CAS identity + disk-state index; SHA-NI makes multi-GB/s realistic). Perf gate in Phase 8; fallback plan: xxhash64 (`cespare/xxhash`) for the disk-state index if large-install indexing benchmarks poorly (C# used xxHash3 for exactly this reason).
  - **Perf note recorded (Phase 1.2, 2026-10-02, dev machine 28 cores):** real game dir (Factorio, 19,736 files / 4.84 GB): cold index 1.28 s = **3.77 GB/s** hashed; warm incremental (size+mtime reuse) 50 ms, 0 files re-hashed; synthetic benchmark 14.6 GB/s cold. **sha256 confirmed for disk-state; the xxhash64 fallback is not needed** (Phase 8 perf gate re-checks under load with zstd ingest in the loop).

### D7 — Archives: pure-Go readers + bundled `7zz` fallback
`archive/zip` + `archive/tar` (stdlib), **`bodgit/sevenzip` v1.6.4** (pure Go, LZMA/LZMA2/BCJ/PPMD/Zstd, `fs.FS`, verified current), **`rardecode`** (RAR5 read). Signature-based format sniffing (port `SignatureChecker` semantics). Edge cases (exotic codecs, encrypted headers) → bundled `7zz` binary (LGPL, same strategy as the C# app shipping native 7z) or system `7z` via `NEXUSMODS_APP_USE_SYSTEM_EXTRACTOR`-style setting. Nested-archive recursion per `AddLibraryFileJob` spec (Analysis 02 §2).

### D8 — Synchronizer: port the rule table, test-first
The 3-way merge (disk / previously-applied / desired-loadout → signature bitmask → actions) is the app's safety core and its best-tested component (A−). Port strategy:
1. **First** translate the `Rules/{Signature,Actions,ActionMapping}` table exhaustively into Go types + a pure-function `classify(...)` with table-driven tests covering every signature combination.
2. **Then** port the scenario suite from the `.verified.md` catalogs: external changes ingest, user-edit preservation, interrupted-switch recovery, case-variant path conflicts, vanished-game-files guard, loadout A→B swap without vanilla round-trip.
3. Executor: journal transaction + disk ops, crash-recovery marker, atomic commit of applied-state, empty-dir cleanup, coalesced GC trigger.
4. Non-negotiables carried over: backup-before-delete via CAS, mass-delete failsafe, executable-in-use detection.

### D9 — Game support in waves (scope discipline)
- **Wave 1 (v0.x):** Generic (pattern-match installer), **Bethesda** (Skyrim SE / Fallout 4: FOMOD, ESP/ESM/ESL header + masters parsing for diagnostics & load order, plugins.txt, script-extender launch), **BepInEx/Thunderstore family** (data-driven from harvested schema; winhttp reg patch; protontricks launch). Covers the largest Linux-modding surface with the least per-game code.
- **Wave 2 (post-v0.1, per demand):** Stardew/SMAPI (headless SMAPI install logic is well-specified in Analysis 04), Cyberpunk (REDmod deploy via proton prefix), BG3 (pak parsing + mod.io), Bannerlord (LauncherManager semantics).
- Bethesda plugin parsing scope: **TES4 header + MAST master list + light-plugin flags only** (no record-level editing — Mutagen is not needed for what the app does with plugins: missing-master diagnostics, save-breaking-change detection, sorting).

### D10 — Mod sources & platform
- **Nexus:** OAuth2 PKCE with the same fixed constants (client `nma`, redirect `nxm://oauth/callback`, 3-min window — Analysis 05 §1.1); tokens in SQLite (⚠ consider `zalando/go-keyring` upgrade — the C# TODO item 2 wanted this); REST v1 + GraphQL via `genqlient` over harvested `.graphql` docs; `Application-Name/Version` headers per AUP; rate-limit budget headers → status line; `updated.json` mod-update feed.
- **Thunderstore:** anonymous REST; port dependency resolver semantics + its 12 scenarios; `ror2mm://` handler.
- **mod.io:** api_key REST; `X-Modio-Platform` header quirk; expiring-URL re-resolution at download time (Analysis 05 §3.1).
- **Steam (local-first, no SteamKit equivalent):** parse `libraryfolders.vdf` + `appmanifest_*.acf` (small VDF parser); Proton prefix detection; **depotcache manifest parsing via vendored SteamKit protobuf definitions** (MIT — protoc-gen-go) for login-free vanilla-file recognition + local hash DB (the fork's flagship feature — `Local/` pipeline in Analysis 04 §6). QR login / CDN indexing: **dropped** (no Go SteamKit); remote hash-DB feed: deferred (open question Q3).
- **GOG/EGS:** deferred (Heroic/lgd detection post-v0.1); Wine-prefix wrapping concept retained for later.
- **Launching:** `steam://run/<appid>//<args>/` + wait-for-reaper pattern; `heroic://` later; direct process + preloader-chain tracking per `RunGameTool` spec.

### D11 — Process model: single binary, flock + Unix-socket handoff
No daemon. Single instance via `flock` on a lockfile; protocol links (`apocrypha <url>` from xdg) connect to `$XDG_RUNTIME_DIR/apocrypha.sock` and hand the URL to the running TUI (one JSON message, ack, exit) — if no socket, become the instance and process directly. This replaces the whole SyncFile/TCP-render-proxy machinery (Analysis 06) with ~100 lines. xdg registration ports the C# guards (desktop entry + `xdg-settings set-default-url-scheme-handler`, skip-when-not-packaged logic adapted to: only register when running from an installed path/AppImage, never from `go run`). **Coexistence:** distinct AppId (`io.github.jeagermeister.apocrypha-tui`) so the C# app and Go app can both be installed; whichever ran last owns the scheme (documented).

### D12 — Concurrency: goroutines + context, small jobs package
`internal/core/jobs`: `Monitor.Submit(ctx, JobDef) → *Job` with state machine (running/paused/cancelled/completed/failed), progress/rate channels, pause/resume for downloads (Range/If-Range resume per `HttpDownloadJob` spec), cancellation via context. The TUI bridges job events into `tea.Msg`s. Download service mirrors `IDownloadsService` semantics (active/completed views, per-game filtering, bulk pause/resume/cancel — Analysis 02 §3).

### D13 — Packaging & CI
GoReleaser: static linux/amd64 (+arm64 if free) tar.gz, `.deb` (nfpm), **AppImage** (appimagetool recipe, mirroring the C# distribution story); `.desktop` + icon install; self-update check against GitHub releases (port `UpdateChecker` semantics: installation-method-aware asset match). CI on the existing self-hosted Gitea: build, vet, golangci-lint, `go test ./...` (+ `-race` for sync/jobs packages), golden-file guards, "tests actually ran" discipline inherited from the C# CI culture.

---

## Open questions

- **Q1 — Naming:** binary/repo identity — `apocrypha` (clean break) vs `apocrypha-tui` (coexistence clarity)? Affects desktop entry, socket name, data dir. (Lean: `apocrypha-tui` while the C# app lives, revisit at sunset.)
- **Q2 — Wave 2 priority:** Stardew vs Cyberpunk vs BG3 first post-v0.1? (Decide by user demand at v0.1.)
- **Q3 — Hash-DB feed:** keep publishing a shared game-hashes feed (now needing a Go-native format), or go purely local (depotcache recognition per machine)? Local-only for v0.1.
- **Q4 — Token storage:** SQLite (parity with C#) vs OS keyring via go-keyring from day one? (Lean: keyring with SQLite fallback.)
- **Q5 — Advanced manual installer:** the C# two-pane mapping UX has no v0.x slot; unmatched archives get a clear "no installer matched" + browse-archive-extract-to-folder escape hatch. Acceptable? (Recommend yes for v0.1.)

---

## Implementation deviations (recorded per standing rule 5)

### D14 — Makefile instead of Taskfile *(2026-09-28, Phase 0)*
The plan specified a Taskfile; `task` is not installed on the dev box and `make` is. A Makefile provides the same targets (`build/test/race/vet/lint/tidy/cover`) with zero extra tooling. CI calls `go` directly and is unaffected. Revisit only if task-specific features (checksums, watches) become wanted.

### D15 — Hand-rolled migration runner instead of golang-migrate *(2026-09-28, Phase 0.2)*
D5 picked `golang-migrate`; its sqlite drivers are CGO-bound (mattn), which violates the `CGO_ENABLED=0` invariant (D3). The replacement is ~80 lines: embedded numbered `.sql` files, `schema_migrations` bookkeeping, one transaction per migration, forward-only. D5's *intent* — versioned, embedded migrations + schema-fingerprint drift guard — is fully preserved. Same reasoning will apply to any future "use library X" pick whose Go implementation drags in CGO.

### D16 — CLI surface, binary name, and overrides absorption *(2026-10-03, Phase 1.6, owner-approved)*
- **Binary = `apocrypha`** (`cmd/apocrypha`; no-args boots the TUI once Phase 2 lands). Refines Plan 02 §2's `cmd/apocrypha-tui` tree line.
- **Noun-verb cobra tree**: `apocrypha game list|manage|unmanage`, `apocrypha loadout list|create|clone|delete|sync|switch|reset|revert|revisions`, `apocrypha status` (Phase 0 verb stays), `launch` arrives with 1.7. Loadouts are addressed by **id or name unique within the installation** (ambiguous name → error listing candidates).
- **Global `--json`** on every verb: stable machine-readable output — the **G1 gate scripts assert on JSON, never prose**.
- **Overrides absorption (full C# fidelity)**: `sync_overrides` (migration 0003, executor-owned) is dissolved when the loadout domain lands — ingested external changes become real Overrides-group items/files, reified deletes become `deleted_files` rows; the executor writes through a small `OverrideStore` interface implemented by the domain repository; migration 0005 drops the table. Pre-release with zero production data — now is the free moment to reshape.
- **sync_state refinement**: the GameInstallMetadata sync markers (last_synced_loadout_id/tx, last_scanned_tx, switch_in_progress_loadout_id) live in their own `sync_state` table (migration 0003) instead of as `installations` columns (Plan 02 §2 sketch) — per-apply hot writes never touch the identity row; `installations` keeps identity + locator data only.

### D17 — Game-support pivot to owner-selected targets *(2026-10-03, Phase 1.6, owner-directed)*
Owner criterion: Bethesda games (D9's wave 1) ship **built-in mod management** (Creation Club / launcher support) — Apocrypha's value is highest where an external manager *is* the modding infrastructure. Roadmap focus moves to four owner-selected games, now in the registry: **Cyberpunk 2077** (1091500 / nexus 3333, RedEngine, generic module; future: REDmod load-order variety + `archive/pc/mod` convention), **No Man's Sky** (275850 / 1634, generic; future: post-5.50 `GAMEDATA/MODS` loose-file convention — the root `MODS/` and `PCBANKS/MODS/` folders are deprecated silent-failure traps), **Mount & Blade II: Bannerlord** (261550 / 3174, generic; upstream reference: NexusMods.App dev docs `0004-MountAndBlade2Bannerlord`; its launcher's basic built-in mod ordering is an owner-accepted partial exception), **Subnautica** (264710 / 1155, **bepinex** module — confirmed member of the r2mm ecosystem schema, so the Phase-3 data-driven BepInEx pipeline + `ror2mm://` handoff cover it automatically).
- Bethesda entries **stay registered** (module code, indexer rules, tests and scenario fixtures are built around them; managing them remains harmless) but no longer drive priorities.
- Nexus ids verified against nexusmods.com tile URLs; PrimaryFile paths are best-known values flagged for verification against a real install (the exe-in-use probe tolerates absence).
- **G1 consequence**: none of the four was installed at decision time. **Resolved same day: owner is installing Subnautica + No Man's Sky + Bannerlord** — Subnautica is the primary gate target (native-Linux lane), NMS/Bannerlord cover the Proton-prefix lane. 1.7 (launch integration) is game-agnostic and proceeded in parallel.

### D18 — Concurrency & lifecycle hardening (Phase 1.8) *(2026-10-17, review-driven)*
The independent review (triage in `Work/06-Review-Triage-2026-10-17.md`) found the C# per-synchronizer `ScopedAsyncLock` was never ported, while the TUI could dispatch a second apply with no busy state. Both halves are now fixed: `app.Services` serializes Sync/Switch/Reset/Diff/ShouldSync/Install/GC per installation (and reverts globally), and the TUI root refuses a second mutating action with a toast. Quit now cancels the action context and waits for in-flight actions before the datastore closes; a launch in flight is cancelled (its post-play ingest is skipped, which is logged rather than silently lost). The executor is cached per installation so its coalescing GC runner actually coalesces. Cross-process serialization remains 2.6 (flock).

### D19 — Override records are mutually exclusive per path *(2026-10-17, review P1-4)*
`JournalPut` now retracts the opposite kind in the same revision (file ⇄ reified delete) instead of allowing both to coexist and comparing row ids from two independent AUTOINCREMENT sequences. This matches the C# reify-retraction shape and removes the "stale delete wins forever" failure. `CreatedRev` is now documented as a monotonic tiebreak, not a journal revision.

### D20 — Executable-in-use probe scans /proc/<pid>/maps *(2026-10-17, review P1-5)*
`ETXTBSY` is invisible for Wine/Proton, which mmap Windows PEs with `PROT_EXEC` rather than `execve`: the old O_WRONLY probe reported "not in use" for a running game on the only lane G1 and the beta target use. The Linux implementation now also matches the resolved executable path against every readable `/proc/<pid>/maps`. `EACCES` is explicitly **not** "in use" (read-only mount / 0555 / foreign owner must not block every sync). A live Proton assertion remains required before the guard is considered verified end-to-end.

### D21 — Apply is confirmed again *(2026-10-17, review P2-19)*
The shipped slice fired the apply immediately; doc 18 specifies `Cancel · Show diff · Apply` with Cancel as the default. The confirm is restored (and doubles as the natural seam for the busy guard). Other slice keymap deviations from the frozen wireframes (letter keys vs F2/F9/F10, Game-screen `x` = delete) remain a pending owner decision — they need either implementation or a design-log amendment.

### D22 — G1 launch evidence must show a real tracked session *(2026-10-17, review P1-6)*
`launch --json` gains `launch_wait_ms` (wall time in the launch call); the G1 live step now requires `>= 60000`. The three original G1 sessions recorded 30.6 s / 19.1 s / ~5 s launch steps (back-to-back within three minutes), which cannot be real play sessions; their launch halves are superseded. **Re-verified 2026-10-17 on No Man's Sky:** the hardened gate (rebuild + provenance + binary sha256) recorded **50/50 assertions, 13 steps, 166 s, with a 152 s tracked launch** — `docs/g1-session-20261017-204150-275850.md`. The sync half (44 assertions/session) still stands. `abandon()` now logs an untracked launch instead of failing silently. Reaper PID / a `tracked` boolean in the JSON remain a follow-up (the ≥60 s wait is the load-bearing evidence).

### D23 — Revert is a GLOBAL journal verb, with explicit confirmation *(2026-10-17, owner decision)*
The journal is one linear history; a per-loadout revert silently rewound every other loadout. Owner chose: **global semantics + an explicit surface**. `loadout revert` is removed; `apocrypha journal revert <rev>` performs the global inverse-apply, rolls back applied-state snapshots for every managed installation, and **never touches the disk**. It refuses without `--yes`, whose help text states that ALL loadouts are rewound. Callers converge with `loadout sync` / `loadout reset`. G1's revert step now uses the new verb.

### D24 — Manage auto-adopts the baseline in both frontends *(2026-10-17, owner decision)*
The TUI used to create the first loadout without syncing while the CLI auto-synced (adopting the game-folder baseline). Both now use `loadout.Manager.CreateLoadout` (initial-sync rule): `enter`/`m` on a detected game opens the doc-02 Manage dialog, and confirming indexes the folder and applies the initial loadout. One post-condition, one first-run experience.

### D25 — Doc-18 dialogs implemented; letter-key map blessed *(2026-10-17, owner decision)*
Implemented the doc-18 dialog set: Manage confirm (default Manage, path + "Creates an initial loadout and indexes the game folder."), apply confirm (Cancel · Show diff · Apply), unmanage confirm, and the empty-name warn ("Loadout name empty — nothing created"). `x` on the Game screen is now **unmanage** per docs 03/18; delete-loadout moved to `delete`/`D`. The letter-first map is recorded as **D-UI-15** in the design log, with F2/F9/F10 retained as additive aliases. Both the dialogs and the amendment, per owner.

### D26 — Applied rollback is wipe-and-reconverge *(2026-10-17, owner decision)*
`CommitSync` re-stamps every applied row with the current revision, so a revert to any past revision drops the whole applied snapshot. Owner chose to **document and pin** this rather than make it surgical for v0.1: the doc comment on `RollbackAppliedAfter` states the semantics and `TestRollbackAppliedAfter` asserts the full wipe (n == 2) and the empty post-rollback state. Nothing is deleted from disk by the rollback; the next scan+apply re-converges.

### D27 — Jobs bridge: context reporter, phase progress, cooperative pause *(2026-10-17, Phase 2.3)*
Every mutating TUI action now runs as a `jobs.Monitor` job instead of a bare goroutine: the root submits a `jobs.Def`, pumps events as `jobEventMsg`, and cancels live jobs before waiting on shutdown (the P1-10 lifecycle). The ctrl+J panel is pure presentation over `shell.JobView` (kind · name · bar · % · rate · ETA · state; `space` pause/resume, `x` cancel). Domain code discovers the job via a **context reporter** (`jobs.WithReporter/Report/WaitIfPaused`) rather than a new UI-facing method on every service: the executor reports phases and pauses at checkpoints **outside** the SQLite write transaction (pausing while holding the writer would block every other writer). `jobs.Def.Kind` and `Event.Done/Total` were added for the panel/ETA. Terminal jobs leave the panel (toast + message log); parallel jobs (downloads) can bypass the TUI's single-mutating-action guard when Phase 3 lands.

### D28 — Single instance: flock + Unix socket *(2026-10-17, Phase 2.6)*
Implementing D11: the interactive TUI is the instance. `instance.Acquire` takes a non-blocking `flock` on `$XDG_RUNTIME_DIR/apocrypha/instance.lock` (per-uid temp fallback, 0700), starts `apocrypha.sock` (0600), and feeds one-JSON-message handoffs (args + PID + cwd) into the TUI through `Options.Protocol`; the forwarder waits for an ack. A stale socket is removed only after the lock is owned, so a crashed process cannot wedge the next start. `apocrypha` acquires before opening the datastore: a second TUI prints "already running"; `apocrypha nxm://…|ror2mm://…` forwards and exits; a link with no running instance and no TTY errors with guidance (Phase 3's xdg registration may launch a terminal instead). Headless `APOCRYPHA_TUI_DUMP` deliberately bypasses the singleton. The socket is the transport only — NXM parsing/download remains Phase 3.

### D29 — Library v1: streamed ingest, savepoint installer chain, warning-gated delete *(2026-10-18, Phase 2.5)*

**Model.** Migration 0007 adds `library_items` + `library_files` (the C# LibraryItem/LibraryFile/LibraryArchive/LibraryArchiveFileEntry hierarchy flattened into explicit rows). The top-level file is `parent_id IS NULL`; archive entries carry their containing archive in `parent_id`; nested archives are file rows with `is_archive=1` and their own children. `path` is always item-root-relative, so `Tree` can synthesize the directory nodes the generic installer matches on. Library rows are **not journaled** — the journal is loadout history (D5); library deletion is a content-cache operation, while the linked loadout-group removals it triggers *are* journaled.

**Ingest (better than the reference where it matters).**
- `AddFromPath` streams each archive entry directly into CAS and never extracts the top archive to scratch. C# `AddLibraryFileJob` extracts the whole archive to a temporary directory first (`AnalyzeFile` → `ExtractAllAsync`); we skip that copy/IO pass.
- Archive detection stays content-based (`extract.Sniff`), never extension-based (already the C# `CheckIfArchiveAsync` rule).
- CAS deduplicates identical content; C# calls `BackupFiles(..., deduplicate:false)`. Only known nested-archive extensions (`.zip/.7z/.rar/.7zip/.dat`) are expanded, at depth ≤3; a mislabeled nested file is corrected back to `is_archive=0` after a failed content sniff.
- Top-level name defaults to the file name with a recognized archive suffix trimmed (`SkyUI.zip` → `SkyUI`), a display improvement over the raw C# file name. `--name`/`--version` override.
- MD5 is deliberately not stored (D6 pins sha256 only).

**Installer chain.** `internal/installer` ports `ILibraryItemInstaller` / `InstallLoadoutItemJob.ExecuteInstallersAsync` with the same sub-transaction contract, implemented as SQLite SAVEPOINTs inside one journal revision: a NotSupported candidate rolls its optimistic group/items/files back and the next candidate runs. The first Success wins and its group carries `library_item_id` (the LibraryLinkedLoadoutItem link). `Generic` is `GenericPatternMatchInstaller` + `InstallFolderTarget`; unlike C#, `KnownSourceFolderNames` matches normalized **path suffixes**, so wrapper folders (`MyMod/Data`) and multi-segment destinations (`GAMEDATA/MODS`, `archive/pc/mod`, `BepInEx/plugins`) resolve. Registry targets are declarative and empty for games that still need a game-specific installer (Bannerlord returns "no installer supports this item").

**Delete safety.** `LibraryItemDeleteWarningDetector` semantics: local/unknown items are non-permanent (fixing the reference bug where `IsNonPermanent = !IsRedownloadable` ran only inside the redownloadable branch and was therefore always false), manually added items are flagged, and linked loadouts are listed with the "only loadout for this game" fact. Deletion removes the linked loadout groups first (journaled, priority-rebalanced), then library rows + CAS pins, then runs an immediate GC. `--yes` / the TUI delete dialog is the confirmation gate.

**Surfaces.** CLI `apocrypha library add|list|show|install|delete` (stable `--json`), TUI Library screen (`a` add-from-path, `/` live filter, `i` installed-only, `enter` install into the loadout context, `delete`/`D` warning-gated delete), palette "Go to Library", Home `l`. The TUI install context is the most recently opened loadout, else the first active/first loadout; empty → the wireframe's "No loadout context" warning. Installs mutate the loadout model only; apply follows the normal footer/`loadout sync` path.

**Known gaps (deliberate).** FOMOD/advanced installers are later phases; v1's Generic target covers archives already rooted at the game's mod folder or a known subfolder. Deleting multiple items is not one atomic SQLite transaction across the per-group journal revisions (each removal is independently revertable); the CAS GC after delete is best-effort and returns an error if it fails. Nested-archive expansion still uses one scratch file per nested archive (the top-level stream avoids scratch entirely).

### D30 — Packaging v0.1: GoReleaser artifacts + explicit protocol association *(2026-10-18, Phase 2.7)*

**Artifacts.** `.goreleaser.yaml` (v2.18.3) builds linux/amd64 + linux/arm64 with `CGO_ENABLED=0`, `-trimpath`, stripped symbols, commit-timestamp binary/package mtimes, and release provenance (`-X main.version={{ .Version }}`, empty `sourceDir`/`installPrefix`). It emits:
- `apocrypha_<version>_linux_<arch>.tar.gz` containing the binary, `apocrypha-launch`, `install.sh`, the desktop entry, the full hicolor icon tree, and legal docs;
- `checksums.txt` (sha256);
- `.deb`, `.rpm`, and Arch `.pkg.tar.zst` via nfpm, with `/usr/bin` binaries, `/usr/share/applications`, `/usr/share/icons/hicolor`, and desktop-cache postinstall/postremove hooks.

`make release-check|snapshot|release` wrap `goreleaser check` / `release --snapshot --clean` / `release --clean`; GoReleaser is deliberately **not** a `go.mod` dependency (pinned tool install documented in the Makefile). Snapshot verification produced all 8 artifacts (~6 MB each); the archive installed into an isolated prefix and `apocrypha version` reported a release build; the `.deb` data/control/script payloads were inspected. AppImage / one-file installer remains **7.3**.

**Install path.** `scripts/install-release.sh` (shipped as `install.sh`) installs the archive to `~/.local` by default (`PREFIX=` override, `sudo -E` for `/usr`), copies the hicolor tree, refreshes desktop/icon caches best-effort, and prints the PATH/association hints. It is a dependency-free mirror of `make install`, so the user never needs the checkout.

**Protocol association.** The desktop entry now declares `MimeType=x-scheme-handler/nxm;x-scheme-handler/ror2mm;` and `Exec=apocrypha-launch %u` (the launcher forwards `"$@"`; the TUI's single-instance socket carries the link). `associate-nxm` / `associate-ror2mm` are **explicit** verbs (reference `ProtocolVerbs.cs:24`) that call `xdg-settings set default-url-scheme-handler <scheme> apocrypha.desktop`; installing never changes the user's defaults. A test seam (`associateRunner`) covers argv/error paths, and a live isolated-XDG smoke resolved both schemes to `apocrypha.desktop`. The full registration guards (installed-path check, stale-entry cleanup, wrapper-script escaping, MIME cache handling) remain **3.3**; this slice intentionally keeps the explicit verb thin.

**Release provenance.** Release builds embed an empty `sourceDir`, so `apocrypha update` refuses to git-pull and `version` prints "packaged release (download-based self-update lands in 7.5)" instead of claiming a checkout. **v0.1.0** is tagged on `main` commit `4c25f87` and published with all 8 artifacts + checksums; the first publish attempt failed on the missing Gitea API target and the tag was moved once before any release existed. The downloaded archive was checksum-verified and installed successfully.

### D31 — Nexus OAuth: PKCE + SQLite session + rotating refresh *(2026-10-18, Phase 3.1)*

**Protocol.** `internal/sources/nexus/auth` ports Analysis 05 §1.1's OAuthJob/OAuth/JWTToken/OAuth2MessageFactory/ApiKeyMessageFactory: client `nma`, redirect `nxm://oauth/callback`, scope `openid profile email`, `users.nexusmods.com/oauth/authorize`, and the reference's exact PKCE shape — a **base64(UUIDv4 string) verifier**, S256 challenge (base64url, unpadded), UUID state. The callback is an `nxm://` protocol invocation, not a localhost listener. The CLI accepts a pasted callback URL with a 3-minute window (or `--callback` for scripts/SSH); 3.2's overlay and 3.3's socket handoff reuse the same `ValidateCallback`/`Login` seam. There is no device-code flow.

**Session store.** Migration 0008 adds singleton `nexus_tokens` (access, token type, refresh, scope, expiry, created) and `nexus_api_key` rows. Q4 chose **SQLite, not the OS keyring** — the reference persists JWTToken in MnemonicDB, the app already owns the encrypted-at-rest-by-permissions datastore (0700 dir), and keyring availability is a Linux-desktop variable the TUI should not depend on. Auth rows are infrastructure state, not journaled: secrets do not belong in revertable loadout history, and the CLI never prints a token.

**Refresh correctness (improvement over a naive port).** `Manager.AccessToken` refreshes inside a 5-minute skew under a mutex, re-reads the row after acquiring it (double-check), and performs **one** network refresh for N concurrent expiries — refresh tokens rotate single-use, so parallel refreshes would otherwise invalidate each other and force-logout mid-download (the reference's OAuth2MessageFactory comment/code). The replacement refresh token is persisted; when the server omits it, the old one is kept. Refresh 400/401/403 and `invalid_grant` are `ErrSessionExpired`: the row is cleared and `OnSessionExpired` fires **once** (TUI wires it to the shell bus in 3.2; CLI leaves it nil). 5xx/transient failures keep the session so a network blip does not log the user out.

**API-key mode.** Stored key first, then `NEXUS_API_KEY` (reference ApiKeyMessageFactory precedence). `AuthHeader` returns `apikey` when configured, otherwise `Authorization: Bearer <access>`. 3.4 will consume this for both REST and GraphQL. `Status` is token-free and distinguishes stored vs environment keys.

**Surfaces.** `nexus login` (browser URL + paste prompt; `--callback`, `--no-browser`, `--timeout`), `nexus status`, `nexus logout`, `nexus api-key set|clear`. Endpoint overrides are `NMA_NEXUS_MODS_BASE_DOMAIN` / `_USERS_SUBDOMAIN` / `_API_SUBDOMAIN` (reference parity) plus `NMA_NEXUS_MODS_OAUTH_URL` for tests/private deployments. Tests cover the PKCE vector, callback/state, exchange/refresh/rotation/4xx, the 16-goroutine one-refresh invariant, session-expired-once + clear, API-key precedence, store round-trip, and an end-to-end piped interactive CLI login against an httptest OAuth server. Production Nexus was not exercised (no real code exchange).

### D32 — Login overlay = pure view over the 3.1 auth seam *(2026-10-18, Phase 3.2)*

**Shape.** `internal/ui/shell.LoginOverlay` implements wireframe 17's `start | paste | apikey | success` states with inline errors. It is deliberately a **pure view**: it emits `LoginIntentMsg` values (`open URL`, `copy`, `submit callback`, `submit API key`, `cancel`, `close`, `logout`) and the TUI root executes them through `Actions`/`srv.NexusAuth`. Network exchanges and `xdg-open`/clipboard writes run as `tea.Cmd`s, never on the event loop. Start shows the authorize URL with a live 3-minute countdown, `o` opens it, `c` copies it, and the full URL is logged to ctrl+L (a new `log` event kind appends without replacing the toast). Paste prefills `nxm://oauth/callback?`, accepts bracketed paste by **replacing** the prefill, pre-validates `code=`, and submits through the exact same `Flow.ValidateCallback` + `Manager.Login` path the 3.3 socket handoff will use. The API-key state masks input and enforces the ≥8-char floor. Success closes with a token-free confirmation; API-key mode says it takes precedence.

**Session-expired re-prompt.** `runTUI` installs `NexusAuth.OnSessionExpired` to push one non-blocking signal into a channel; the root's `waitForAuthExpired` re-arms and opens the overlay with an inline "session expired — log in again". This keeps the manager's job goroutine away from the UI event loop and preserves the 3.1 one-shot notification semantics.

**Status + commands.** The D-UI-3 login segment is derived from `Snapshot.NexusAuth` (`⚡ not logged in` / `⚡ Nexus` / `⚡ session expired` / `⚡ API key`) and refreshes on every snapshot. Palette entries **Nexus: Log in…** and **Nexus: Log out** make both reachable from every screen. Logout clears the OAuth token (API keys are independent) and reloads the snapshot.

**Tests/visibility.** Overlay tests cover every intent/state, bracketed-paste replacement, validation, keyboard selection, and success closure; root tests cover an end-to-end fake login (paste → exchange → success → close), session-expired re-prompt, and status segments. `APOCRYPHA_TUI_DUMP_SCREEN=login` renders the overlay headlessly. The username/premium display and rate-budget line from the wireframe's success state wait for the 3.4 API client.

### D33 — NXM protocol: parser + router + hardened xdg registration *(2026-10-18, Phase 3.3)*

**Parser.** `internal/sources/protocol` ports NXMUrl.cs: exact `nxm` scheme/host families (`oauth`, `gog-auth`, `protocol-test`, and game-domain `mods/{mod}/files/{file}` / `collections/{slug}/revisions/{rev}`), query fields (`key`, `expires`, `user_id`, `code`, `state`, `id`), numeric validation, and expiry conversion. It accepts any game domain (the site's domain set is open); malformed schemes/paths/IDs are `ErrInvalidURL`. `protocol-test` IDs are accepted as strings rather than requiring a GUID — the site only needs the round-trip.

**Router.** The single-instance socket already carried raw args to `Root.protocolMsg`; that handler now parses and dispatches every link. OAuth callbacks are accepted **only** when a login flow is pending and its state matches, then they run the exact `Flow.ValidateCallback` + `Manager.Login` path as the paste overlay (the callback works identically whether pasted, forwarded by a second process, or delivered as the TUI's initial args). `protocol-test` proves registration, mod/collection links are acknowledged until 3.4/Phase 4, and GOG auth is explicitly unsupported.

**Registration.** `protocol.Register` implements the LinuxInterop.Protocol guards: an installed-path check rejects ephemeral `go run`/`/tmp` builds (the apphost guard translated); the installed desktop entry must declare `MimeType=x-scheme-handler/<scheme>`; a wrapper script is installed when the Exec path needs desktop escaping **or the Exec token is quoted** (xdg-utils' first-word parser also chokes on quotes); a system entry is copied to `$XDG_DATA_HOME/applications` when rewritten; `update-desktop-database` runs (best-effort), `xdg-settings` sets the default (hard failure), and `xdg-mime query` verifies it (hard failure on mismatch). `associate-nxm`/`associate-ror2mm` use this instead of the thin 2.7 xdg-settings call. The desktop entry already carries both `MimeType` values and `Exec=… %u`.

**Tests/smoke.** Parser vectors (all five families + rejects), registration wrapper/guard/MimeType/missing-entry with a fake runner, root routing tests (OAuth state match/mismatch, protocol-test, mod, collection), CLI association tests, and a live isolated-XDG registration smoke (`xdg-mime` returned `apocrypha.desktop`; second-process handoff returned “handed off”). Known gaps: `ror2mm` parsing/handling is Thunderstore Phase 5; GOG auth remains unsupported; mod/collection payloads wait for 3.4/Phase 4; registration stays explicit (no install-time default hijack).

### D34 — Nexus REST client: two download lanes + cached metadata; GraphQL deferred *(2026-10-18, Phase 3.4)*

**REST core.** `internal/sources/nexus/client` ports NexusApiClient's REST surface needed by the beta: `/users/validate.json`, `/oauth/userinfo`, `/games/{domain}/mods/{id}.json`, `/files/{file}.json`, `updated.json?period=1d|1w|1m`, and `download_link.json`. Every request carries the AUP headers `Application-Name: Apocrypha` / `Application-Version` plus the 3.1 auth header (`apikey` or Bearer). Non-2xx responses are typed `*APIError`; 429 wraps `ErrRateLimited`.

**Tier routing (owner requirement).** `ResolveDownloadLinks` chooses the **free/NXM lane** whenever the browser handoff supplied a `key` (+ optional `expires`), and only otherwise tries the premium lane. A 401/403 on the no-key lane becomes `ErrPremiumRequired` (preserving the API error) so 3.6 can request an NXM handoff rather than failing; both lanes return the same `[]DownloadLink`, and `FirstDownloadURL` implements the reference's first-CDN rule. This is the mandatory NMS free-account path and makes premium a faster lane, not a second implementation.

**Budget/observability.** `ParseMetadata` maps `x-rl-daily-*`, `x-rl-hourly-*` and `x-runtime` (missing remaining values are -1, not 0, so an absent header cannot fake a depleted budget). `Traffic` counts low-cardinality endpoints (numeric/hash/GUID placeholders), fires `OnLowBudget` once per drop below 25 and `OnRateLimited` once per 429 storm, and exposes `Snapshot`; the TUI adds the `rl <remaining>/<limit>` D-UI-3 segment when a snapshot has seen headers.

**Metadata cache.** Migration 0009 adds `nexus_mods`/`nexus_files` (domain-keyed, `fetched_at`). `Store.GetOrAddMod`/`GetOrAddFile` return a fresh cache row within the caller's TTL, otherwise fetch once and upsert (GetOrAddModPage semantics); `maxAge <= 0` forces a fetch. Rows are a remote cache, never journaled. CLI `nexus validate` verifies the current key and prints name/tier/budget.

**Deferred (3.4b with Phase 4 collections).** GraphQL v2 queries + genqlient codegen from the harvested `.graphql` and collection revision download links. The free-account NMS beta does not need GraphQL; adding codegen now would create an unused generated surface before the collection models exist. 3.5's download engine and 3.6's NXM flow consume the REST client as-is.

### D35 — Download engine: resumable Range transfer + crash sidecar; Downloads screen *(2026-10-18, Phase 3.5)*

**Transfer.** `internal/download` ports HttpDownloadJob's contract: HEAD pre-flight (Content-Length, ETag, Accept-Ranges), GET with `Range`/`If-Range` when resuming, a 200-after-partial **reset** (truncate/seek 0, never append a full body after a stale prefix), and **short-body rejection** (a final position that disagrees with the advertised Content-Length resets progress and retries). Retries are bounded exponential backoff + jitter (4 attempts, 3 s base; tests shorten it), and ctx/job pause checkpoints run before every read. The engine reports bytes/rate through `jobs.ReportBytes`.

**Improvement over the reference.** The C# state object lives only in the job; a killed process loses it. Go writes a small `<dest>.apocrypha-download.json` sidecar (URL, ETag, total, offset, range support) at ~1 s/8 MB boundaries, and `loadState` refuses a sidecar for another URL or a missing/short file. On a resume the destination is truncated to the advertised total when it is longer, so a stale tail cannot corrupt the result. A 206/416 path handles the already-complete case.

**Manager/UI.** `download.Manager` owns a job monitor, tracks `DownloadInfo`-shaped rows, retains completed rows after the monitor drops the handles, coalesces change signals, and exposes per-row and bulk game-scoped pause/resume/cancel. `Close` cancels and waits (bounded) before shutdown. The Downloads screen implements wireframe 09 (12-cell bar, size/rate/state, row controls, game filter, empty state); the D-UI-3 status segment shows `⇣ N active · % · rate`; Home `d` and the palette command reach it. Tests cover the full transfer, range resume, 200 reset, short-body retry, manager completion retention, screen controls/filter, and root navigation/status.

**Known gap.** Downloads use the manager's own `jobs.Monitor`; the ctrl+J panel currently tracks model actions submitted by the TUI root. Unifying the two (or adding a manager event sink to the root's monitor) belongs with 3.6's download workflow, where download jobs and install jobs become one graph.

### D36 — NXM mod flow: dedupe → managed game → download → library source metadata *(2026-10-18, Phase 3.6)*

**Flow.** `Services.StartNXMModDownload` ports `NxmIpcProtocolHandler.HandleModUrl`: require login/API key; dedupe by `(domain, mod, file)` in `library_items`; require a managed installation for the NXM game domain with at least one loadout; resolve `download_link.json` through `ResolveDownloadLinks` (the browser NXM `key`/`expires` select the free lane; a non-premium no-key attempt returns `ErrPremiumRequired` with "use Mod Manager Download" guidance); fetch/cached mod+file metadata; start a 3.5 resumable job to `$XDG_STATE_HOME/downloads/<domain>/<mod>-<file>.part`; and on completion ingest the file into the library, stamping source game/mod/file/page URL and the site's updated timestamp, then remove the temp file. The job is one graph: transfer progress and ingest share the same job, and `CleanupOnFailure` removes partials.

**Library v2.** Migration 0010 adds `source_game`, `source_mod_id`, `source_file_id`, `source_page_url`, `source_updated_at`, `update_available`, `update_checked_at` to `library_items` (local rows keep defaults). `FindNexus` is the dedupe key; `SetUpdateAvailable` stores the badge. `RefreshLibraryUpdates` calls `updated.json` once per domain represented in the library and compares the stored source timestamp to `latest_mod_activity` (the practical PerFeedCacheUpdater slice; fuzzy-version comparison is deferred until the update workflow needs it). CLI `library check-updates`, palette **Library: Check for updates**, and `↑` badges in the library table.

**TUI.** A mod `nxm://` link starts the download immediately when authenticated; otherwise it is queued behind the login overlay and starts after a successful login (cancel clears it). When the manager reports a completed transfer, the root reloads the snapshot so the new library item and badge state appear without a manual refresh.

**Deliberate non-goal.** The reference's `HandleModUrl` downloads into the library and leaves install/apply to the user; 3.6 keeps that behavior. The G3 beta still exercises download → install → apply, with the last two as normal Library/Mods actions. No production Nexus/free-account run has been performed yet.

### D37 — Mod-update core: newest file → replace in all loadouts (keep-old optional) *(2026-10-18, Phase 3.7 core)*

**Workflow.** `client.ModFiles` exposes `/mods/{mod}/files.json`; `Services.UpdateLibraryItem` picks the newest uploaded file, reuses an existing library item for that exact file when present, otherwise resolves/downloads it through the 3.5 engine and ingests with the 3.6 source metadata. It then replaces the item in every linked loadout by **installing the replacement first** and removing the old groups afterwards (data-safe ordering; the reference removes first). `--keep-old` / the “Update & keep old” dialog retains the previous library item and its blobs; otherwise the old item is deleted and its CAS pins released.

**Tiers.** Premium/API-key sessions use the no-key download link. Free accounts cannot mint an API download link without a browser handoff: the command returns explicit “use Mod Manager Download” guidance rather than silently failing. The browser-NXM update handoff is still open (the beta only requires fresh installs).

**Surfaces.** CLI `library update <id> [--keep-old]`; TUI Library `u` opens Cancel / Update / Update & keep old; the 3.6 `↑` badges and palette update check drive it. The dialog and action run as a job, with the 3.5 reporter/pause path.

**Remaining 3.7 polish.** Bulk update-all/selected, the reference's 30 s update-check cooldown, retry-failed prompt, hide/show-updates filter, read-only collection cleanup (Phase 4), and the free-account NXM update handoff. No production Nexus update run has been performed. *2026-11-09: bulk/cooldown/hidden badges landed — see **D44**; the NXM handoff and collection cleanup remain open.*

**NMS installer note (superseded by D38).** The first live handoff (Better Rewards, mod 1460) downloaded and ingested correctly. The old `.pak`-only target was wrong for current NMS; see **D38** for the loose-file installer and the successful apply.


### D38 — NMS 5.50+ loose-file installer (replace the obsolete .pak assumption) *(2026-10-18)*

**Correction from live use.** No Man's Sky 5.50+ loads mod data as loose **`.MBIN`/`.EXML`** files under `GAMEDATA/MODS`; `.pak` repacking is largely obsolete, and mods such as Better Rewards ship an archive tree (`BetterRewardsCombined/METADATA/.../*.EXML`, `GLOBALS/*.EXML`) plus AMUMSS `.lua`/readme material. The previous NMS target (`known ext .pak`) was therefore wrong and refused real current mods.

**Installer.** `InstallTarget` gained a **`WholeArchive`** mode: install the archive's full relative tree under `Destination`, with `KnownValidFileExtensions` as an include filter and the existing discard lists applied. The NMS target is now:
- destination `GAMEDATA/MODS`
- whole archive, include `.EXML`, `.MBIN`, `.MXML`
- discard `__MACOSX`, `.lua`, `.txt`, `.md`, images, `.pak`

This preserves `BetterRewardsCombined/...` exactly under `GAMEDATA/MODS`, matching the NMS loose-file layout. Other games' pattern-match targets are unchanged. Mods that only ship AMUMSS `.lua` sources (no EXML/MBIN) still need external AMUMSS compilation; the library keeps the original archive for that future tool.

**Filtering (superseded by D45).** The include-filter behavior described here was replaced on 2026-11-14: whole-archive installs are deny-list (asset mods install whole) and `.pak` refuses explicitly. See **D45**.

**Live verification.** Better Rewards 7.06 installed and `loadout sync 1` extracted exactly three files:
`GAMEDATA/MODS/BetterRewardsCombined/{GLOBALS/GCGAMEPLAYGLOBALS.GLOBAL.EXML, METADATA/REALITY/TABLES/EXPEDITIONREWARDTABLE.EXML, .../REWARDTABLE.EXML}`.
The completion toast and specific installer-refusal reason remain in place. Tests cover the NMS tree preservation/filtering.

**FOMOD safety (same live session).** A FOMOD archive (e.g. Faster Scanning, which ships four mutually exclusive EXML variants) must **never** fall through to whole-archive copying: that would deploy all variants at once. `Generic.Execute` now detects `fomod/ModuleConfig.xml` and returns `NotSupported("FOMOD installer required …")`; the journal sub-transaction rolls back. The FOMOD wizard remains Phase 4, so such mods stay in the library uninstalled until then.

### D39 — Owner-directed design enhancement v2 *(2026-10-18)*

**Request.** The owner asked for a complete visual/design pass: more colors,
non-generic text with deliberate CAPS/lowercase rules, borders, and different
layouts — not another palette-only tweak. Tracked as **backlog 2.8** with a
dedicated design doc (`Work/03-Design/21-Design-Enhancement.md`) and a
cross-cutting big-item entry.

**Approach.** Treat the look as a token-based design system, not per-screen
literals: semantic surface/text/border/type/progress roles in `internal/ui/theme`
(all still mapped through the full-bleed paint pass), border styles
(rounded/heavy/ascii/none), a casing policy encoded in helpers, and screen
templates (dashboard, table/list, list+detail, wizard, shape-C sidebar). The
owner signs off on three mockup directions before broad implementation.

**Constraints.** Preserve the D-UI-4 frame contract, keyboard map and information
architecture; no color-only state; `NO_COLOR`/16-color fallbacks; goldens at
80×24, 118×30, 140×32. Land after the live beta blockers (free-account lane,
FOMOD wizard, P1-5) and before the v1.0 packaging/hardening pass; it is large
enough for its own multi-PR series.

**2.8.0 delivered 2026-10-18:** three directions with palette tokens, casing,
border language, Home/Library mockups at 118×30 and a colored HTML preview:
A **Control Room**, B **Mod Console**, C **Editorial Terminal**. **Owner selected
B — Mod Console** (2026-10-18). Implementation proceeds from B's
violet/magenta/cyan/lime palette, double-line shell, cards/top tabs and label
chips, with the reduced-chrome fallback for narrow widths/`NO_COLOR`.


### D40 — Design direction B (Mod Console) selected *(2026-10-18)*

Owner reviewed the three 2.8.0 directions and chose **B — Mod Console**: the
violet/magenta/cyan/lime palette, double-line shell, card dashboard, top tab
strip, UPPERCASE heading/label chips, and accent-bar selection. Implement from
this direction in 2.8.1 onward; carry B's documented reduced-chrome fallback for
narrow widths and `NO_COLOR`/16-color terminals. The other directions remain in
the design doc as reference, not commitments.

### D41 — Nexus-only online source scope *(2026-10-19)*

**Decision.** Nexus Mods is the only online mod *source* for now. The
Thunderstore integration (5.1, including the `ror2mm://` handler and dependency
resolver) and the mod.io integration (5.3) are **deferred, not deleted**: their
backlog/roadmap rows stay recorded with the original scope so a future
re-scoping starts from the harvested specs. Local archive import stays
first-class, and BepInEx *game support* (5.2) is unaffected — it is loader
routing, not a source adapter.

**Why.** Focus the beta and the v1.0 surface on one well-exercised online lane
(Nexus: OAuth/API-key, NXM handoff, premium/free download links, update badges)
instead of maintaining three half-validated source integrations. The owner
will revisit other sources after the Nexus path and the local flow are locked
down.

**Doc effects.** README no longer advertises Thunderstore/mod.io as shipped or
planned near-term; roadmap 5.1/5.3 and 7.6 record the deferral; the target
architecture sketch keeps the adapters with a scope note. Protocol
`associate-ror2mm` remains callable but is no longer part of the quick-start
story.

### D42 — BepInEx registry from the harvested schema; no protontricks wrapping *(2026-10-19)*

**Decision.** The BepInEx family registry is generated from the C# app's
vendored ecosystem schema (`ecosystem-schema.json`, schema 0.3.0) by
`scripts/harvest-bepinex-schema.py`, filtered exactly like
`EcosystemSchemaParser.Parse` (packageLoader=bepinex, visible game instances,
supported tracking methods, Steam app ids, unique ids) and committed as
`internal/domain/game/ecosystem_games.json`. 210 games land; rows whose Steam
app ids are already served by the hand-written registry (Subnautica et al.) are
excluded, and a test rejects duplicate app ids across the combined registry.
Nexus numeric ids come from the generated mapping; human domains are resolved
through the vendored Nexus games catalog so `nxm://<domain>/…` links can route.

**Install rules.** `installer.BepInExPlugin` consumes the schema's per-game
rules rather than a single flat plugin target. This keeps the common
Thunderstore package shapes working: a wrapper folder is stripped once,
`plugins/` maps to the default route, explicit `BepInEx/...` trees stay rooted,
`config`/`patchers`/`monomod` route under BepInEx, `.mm.dll` matches before
`.dll` by longest suffix, and documentation/Thunderstore metadata are dropped.
Loader packs still belong to `BepInExLoader`.

**protontricks.** `platform/linux.FindProtontricks` detects native and Flatpak
installs and Diagnostics reports the result, but the app deliberately does not
wrap protontricks: the only Proton mutation it needs today (BepInEx's winhttp
DLL override) is a direct, backed-up `user.reg` patch, which is safer than
shelling out to winetricks. Wrapping stays available if a future game-tool flow
actually needs winetricks components.

**Out of scope.** The schema's non-BepInEx loader families (MelonLoader,
Shimloader, GDWeave, …) are not imported; the BepInEx filter is intentional.

### D43 — FOMOD preset-choice persistence *(2026-10-19)*

**Model.** A preset is the C# collection `Choices` shape — a name-based tree of
steps → groups → selected option names (with the recorded index for duplicate
names), not the engine's boolean index selection. One format therefore serves
manual reinstalls and Phase 6 collections. `PresetFromSelection` records every
step/group (empty choice lists included) so replay can distinguish "chosen none"
from "the preset predates this group".

**Scope and storage.** Migration 0011 stores one preset per
`(library item, loadout)` plus a `NULL`-loadout library default. Per-loadout rows
let the same archive be installed as different variants in two loadouts; a new
loadout falls back to the default when one exists. Choices are install
configuration, not game content, so they are **not journaled** — the files they
produce already are. The 3.7 update copies presets from the old library item to
its replacement before reinstalling, or the update would lose them.

**Replay.** Matching is name-first (case-insensitive fallback), then the recorded
step position when the name changed (reported as a remap), then the recorded
option index/occurrence for duplicate names. The result is repaired to a valid
selection: Required always included; ExactlyOne/AtMostOne trimmed to the first
selection; ExactlyOne/AtLeastOne filled from PreSelected/first usable. An empty
preset means model defaults. Every missing/remapped/repaired item is reported,
never silently applied to the wrong variant.

**Flow.** A successful wizard install saves the choice set. The wizard prefills
from it and shows the restore/repair notice (`d` resets to defaults). Reinstall
and update replay the preset non-interactively; a FOMOD **without** a recorded
preset is still refused on reinstall rather than guessing defaults. Collections
will use the same ApplyPreset path in preset mode (6.3) with the manifest's
choices authoritative.

### D44 — 3.7 update polish: bulk update, cooldown, hidden badges *(2026-11-09, Phase 3.7)*

**Bulk update.** `Services.UpdateLibraryItems` updates items sequentially and
collects per-item failures instead of aborting the run; `UpdateVisibleLibraryItems`
is Update All over items whose badge is visible. The C# flow downloads in
parallel (`SemaphoreSlim(MaxParallelDownloads)`). Sequencing is deliberate for
now: every update is also an install plus a loadout replacement (serialized by
the per-installation lock anyway), and the retry prompt needs deterministic
per-item outcomes. CLI `library update <id>… | --all` prints a summary and
exits non-zero after failures. TUI Library: `space` marks rows, `U` updates
marked rows (or every visible update when none are marked), the palette offers
"Library: Update all…", and failures open a retry dialog that reruns only the
failed items.

**Cooldown.** `RefreshLibraryUpdates` is serialized and throttled to one check
per 30 s **per process** (`*UpdateCheckCooldownError`); a failed check does not
start the cooldown. The scope is deliberate: a CLI invocation is already an
explicit user action, and a new process must not inherit a stale on-disk
timestamp.

**Hidden badges.** Migration 0012 adds `library_items.update_hidden` —
presentation state, deliberately not journaled. Hiding keeps
`update_available`/`update_checked_at`, so showing the badge again needs no
network check. `Item.UpdateVisible()` is the single display predicate (table,
detail pane, Home card, CLI `↑`), `library hide-update|show-update` and the
Library `h` key toggle it, and Update All skips hidden items while an explicit
mark still updates one.

**Still open.** Read-only collection cleanup (needs Phase 6 collections) and
the free-account NXM update handoff (needs a live free account — the same
blocker as G3).

### D45 — Whole-archive installs are deny-list; obsolete formats refuse explicitly *(2026-11-14, Phase 3)*

**Correction from live triage (backlog 3.8).** Triaging three real custom-ship
mods showed D38's include filter half-installs asset mods: Ships of Moar (1064)
would install 2.5 MB of 736 `.MBIN` while silently dropping 966 `.dds` +
240 `.pc` (1.15 GB), leaving scene/material MBINs referencing geometry that
never lands. `.pak`-only legacy mods (gShip 1891, gFreighter 2200 — both stale
since before the 2025 Worlds update dropped `.pak`) were refused correctly but
with a generic reason.

**Decision.** (1) `WholeArchive` installation is **deny-list**: everything
outside `FileExtensionsToDiscard`/`SubPathsToDiscard` ships, so asset mods
install whole; `KnownValidFileExtensions` is documentation for whole-archive
targets (still used by `findMatch` for pattern targets). `filterIncludes` is
removed. (2) `InstallTarget.ObsoleteFileExtensions` (ext → explanation) marks
formats that make an archive un-installable: those files never install and
their presence refuses the **whole** item — never half-install — with the
explanation in the reason. (3) Every refusal names dropped extensions with file
counts and sizes; install failures reach the UI event feed / CLI stderr **and**
the log (PR #39 rule). NMS rule: `.pak` moves from the silent discard list to
`ObsoleteFileExtensions` ("obsolete pre-5.50 format … rebuilt from source
(AMUMSS + current MBINCompiler) as loose .MBIN/.EXML").

**Live verification (2026-11-14, build 26540391).** Ships of Moar installed
**1942/1942** files into a cloned throwaway loadout (diff: 1942 Added, exact);
gShip/gFreighter refused live with byte counts and the rebuild note (screen +
log); revert restored the game folder **byte-identically** (4948 MODS hashes +
5 settings files verified against a pre-test snapshot). Tier-3 outcome for
SOM: the game boots and loads the mod's loose data (the crash dump carries
`SHUTTLE_PROC.SCENE.MBIN` with the mod's own node names `_SUBWING1_L1`/
`_SUBWING2_L2`) but crashes in the scene/material graph — SOM's compiled MBINs
are dated 2024-05/07 and drift from build 26540391 (the triage's format-drift
risk). Mod verdict 1064: 🟡 → 🔴 until the author rebuilds.

**Open empirical question (3.8(a) → 3.9) — RESOLVED, see addendum.** Whether
5.50+ loads loose non-data assets (`.dds`/`.pc`) from `GAMEDATA/MODS` is not
conclusively proven by this run (the crash is consistent with both answers; no
load-miss errors appear in `FullLog.txt` or the dump; the community knowledge
base says loose assets load). The code is correct under either answer —
deny-list never half-installs — so no change hinges on it; a minimal
known-good asset probe is recorded in backlog 3.9.

**Addendum (2026-11-15) — (a) is YES.** The 3.9 probe ran on build 26540391:
three solid-red loose `.dds` overrides (DXT1/DXT5/uncompressed — format-diverse
on purpose) at vanilla paths documented by current Nexus mods (2894, 4392,
4449: `TEXTURES/UI/FRONTEND/BACKGROUNDS/{STARTBG,SELECTMULTI,OPTIONSBG}.DDS`),
deployed under `GAMEDATA/MODS` through the normal install+sync flow. The game
rendered **red UI backgrounds and tinted menu compositing** — the engine loads
and renders loose non-data assets from `GAMEDATA/MODS`. The deny-list design is
confirmed: asset mods must install whole. Probe reverted byte-identically
(4948 MODS hashes verified against the pre-probe snapshot).

### D46 — Game-written files survive switches ("game wins"); launch tracks the exe, not the reaper *(2026-11-15)*

**Live incident (2026-11-14) and a corrected diagnosis.** Two sync reports
looked wrong: an A→B switch reported `deleted: 5` (game-written
`Binaries/SETTINGS/*.MXML`, `GAMEDATA/FullLog.txt`) and the switch back
reported `extracted: 2` — stale model copies over the game's fresh writes (the
owner's graphics settings visibly regressed). The first diagnosis ("`loadout
clone` drops ingested overrides") was **wrong**: `TestCloneCarriesOverrides`
proves the clone carries the Overrides group and reified deletes — the
settings were ingested into A *after* the clone ran, in the outgoing pre-sync
whose report the switch path silently discarded.

**Decision.** (1) **Game-written state wins on switches.** Each game declares
`GameWrittenPaths` (NMS: `Binaries/SETTINGS`, `GAMEDATA/FullLog.txt`); on a
switch, drifted game-written files are adopted into the target
(`IngestFromDisk` — "point the loadout at the disk file's hash") — never
deleted, never overwritten with stale copies. (2) **Arbitrary external files
keep the C# session-isolation semantics** (T/GeneralLoadoutManagementTests.cs
:291 `SwappingLoadoutsDoesNotLeakFiles` — the verified golden is unchanged);
a reified delete remains the user's explicit choice. This is a deliberate,
owner-approved deviation from the C# switch semantics, scoped to declared
game-written paths. (3) **No invisible work:** the outgoing pre-sync's
counters and warnings merge into the switch report.

**Third find — launch tracking.** The "0 ingested" post-run reports were not
an ingest bug: the Steam **reaper wait returns while the game keeps running**
(revision timestamps: the "post-run ingest" ran 3.4 s into a minutes-long
boot, the game's own startup writes landed 3 s later and were absorbed by the
next manual sync as `ingested: 2`; the SOM session's cycle was 52.6 s).
`launch` now tracks the game's exe through the P1-5 in-use probe
(`exeWatcher`) around the run — sampling during the session (a clean reaper
track costs nothing), surviving the boot race via a 30 s grace window — and
the post-run ingest runs after the REAL exit.

**Verification.** Both live failure shapes repro'd as red tests first (switch
deletes external state; stale copy clobbers fresh writes), then green with the
adoption asserted in the target's model; a report-visibility test; watcher
boot-race / clean-exit / never-started tests; the verified loadout-swap golden
unchanged. Full suite + golangci-lint green.

### D47 — Batch 4.4 port deviations: hardened stop regexes; plugins.txt learns only foreign files *(2026-11-15, Phase 4)*

**Context.** Batch 4.4 (TES4 parser, load-order sort, game defs,
stop-pattern installer, plugins.txt/DLCList intrinsics) ports
`Apocrypha.Games.CreationEngine`. Two spots must deviate from the reference
to be correct or honest on Linux. Standing rule 5 requires the record.

**Deviation 1 — stop-pattern regexes.** The C# builds the plugin-extension
stop pattern as `\\{ext}$` (StopPatternInstaller.cs:122-149): the stray
escape compiles to a literal backslash alternative and also matches names
like "awesm". The port uses `\\.ext$` uniformly, like the archive branch.
The port is strictly narrower. The C# behavior is a bug, not a contract.

**Deviation 2 — plugins.txt foreign-edit detection.** The C# detects an
edited plugins.txt by hash-comparing against recorded state and routes it to
`AdaptLoadout` (PluginsFile.cs:126-160, review finding B-1). Wave 1 records
no per-file intrinsic state and the sync engine is single-root, so the
writers live in the app layer (Services post-sync step). The port recognises
its own output by the `# Generated by Apocrypha` header and never learns
from it. A foreign file (hand-edited, pre-management, or a tool's output) is
learned RAW into `sort_orders` (variety "plugins") and the file comes back
master-corrected. A hand edit that keeps the header is rewritten without
being learned — the one behavioral gap vs the C# hash-compare routing.

**Verified.** The sort semantics tests, the C# golden install shapes, the
ParseOrder grammar tests, and end-to-end sync tests (learn-raw /
rewrite-corrected / no-clobber) pin both behaviors. Full suite +
golangci-lint green.

### D48 — Script-extender and platform integrations stay out of scope for now *(2026-11-15)*

**Decision.** The owner wants the large core items first. SKSE/F4SE-aware
launch (batch 4.4's last story) is **deferred** to backlog 4.4b, not
deleted. mod.io and Thunderstore stay deferred per **D41**. Nexus Mods
remains the only online source. Local archive import stays first-class.

**Rationale.** The remaining large items (4.5 diagnostics, 4.6 sort order +
conflicts, G4, collections, hardening/v1.0.0) serve every game module.
Script-extender launch and extra store integrations serve one ecosystem
each. The deferred items keep their backlog entries with the original scope.

### D49 — Diagnostic port: runtime template shapes, deterministic emission, visible parse failures *(2026-11-15, Phase 4)*

**Context.** Backlog 4.5 ports the C# diagnostics ("generator-emitted
shapes"). The reference builds templates at COMPILE time (a Roslyn source
generator turns `[DiagnosticTemplate]` fields into `Create*` factories and
message-data structs). Go needs no generator, so the same contract is data +
functions in `internal/diagnosis/template.go`. Four deviations from the
reference record here (standing rule 5).

**Deviation 1 — deterministic emission.** The C# emitters enumerate
dictionaries in insertion order. The port sorts diagnostics by plugin name,
so the same loadout always produces the same report.

**Deviation 2 — the unclosed-brace quirk is not replicated.** The generated
C# `Format` loop writes the text before an unclosed `{` twice (the loop's
tail branch re-writes the whole span). No template hits this. The port keeps
one copy: an unclosed brace and its remainder stay literal text.

**Deviation 3 — parse failures are visible.** The C# master check skips a
plugin whose header fails to parse, silently. The house rule is that a
failure is never invisible: the port adds an info entry ("Plugin header
unreadable") and logs the skip. The check itself still skips the plugin.

**Deviation 4 — the archive-limit emitter is wired.** The C#
`EngineLimitsEmitter` exists but no game registers it (dead code). The
backlog asks for engine-limits diagnostics, so the port registers it in
`Services.diagnoseGame`. Its semantics (plugin-owned archive counting,
Buffout 4 mitigation) are ported as written.

**Verified.** The placeholder engine pins the generated `Format` semantics;
harness-format goldens pin the four templates; a cross-check script compared
all eight transcribed literals against `Diagnostics.cs` (8/8 byte-accurate
modulo trailing spaces, which the port normalizes); emitter semantics tests
and Services wiring tests cover the three emitters. Full suite +
golangci-lint green.
