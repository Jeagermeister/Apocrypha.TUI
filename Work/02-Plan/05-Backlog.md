# Plan 05 — Working Backlog (Go Rewrite)

> Living task list. "Spec:" cites the C# reference in `/home/sirjeager/Source/Apocrypha` (via the analysis docs) that defines the behavior to port. Checkboxes are the source of truth for progress; gates/milestones live in [`03-Roadmap-and-Phases.md`](03-Roadmap-and-Phases.md).

## Phase 0 — Foundations

- [x] 0.0 Repo scaffolding: `go.mod` (module `github.com/Jeagermeister/Apocrypha.TUI`, Go 1.27.1, CGO off), `cmd/apocrypha-tui/`, `internal/` tree per Plan 02 §1, **Makefile** (deviation → D14), `.editorconfig`, GPL-3.0 headers + NOTICE.md provenance + LICENSE. *(commit 51a3900)*
- [x] 0.0b CI: `.gitea/workflows/ci.yaml` — build, `go vet`, gofmt-check, `go test -json` + individual-test-count guard ("tests actually ran"), `-race` lane, golangci-lint best-effort until installed on the runner. GoReleaser dry-run moved to 2.7 (packaging phase — nothing to release yet). **Unverified on the runner until first push.** *(commit 51a3900)*
- [x] 0.1 `internal/config`: XDG paths (absolute-only env rule — the MyGamesOrFallback lesson; runtime-dir fallback chain), TOML settings (data_dir override, max_parallel_downloads [1,16], log_level, use_system_extractor, register_protocol_handlers) with typed Parse/Validation errors, atomic save (temp+rename, 0600), slog file logging via OpenLog. 13 tests. *(commit 8160f02)*
- [x] 0.2 `internal/store/db`: modernc sqlite, per-connection DSN pragmas (WAL, synchronous=NORMAL, busy_timeout=5000, foreign_keys), embedded **hand-rolled migration runner** (deviation → D15), schema-fingerprint golden test (`GOLDEN_UPDATE=1` to regenerate). 0001_initial.sql = revisions + journal + cas_refs. 6 tests. *(commit 8160f02)*
- [x] 0.3 `internal/store/journal`: Revise/Mutate + Codec (before/after JSON images), ListRevisions, Head, Diff(from,to] windows, Revert = inverse-apply inside a NEW revision (linear history; revert-of-revert works; revert-to-head is a no-op without empty-revision noise). 15 tests incl. rollback, interleaved entities, 10-way concurrency. *(commit 8160f02)*
- [x] 0.4 `internal/store/cas`: sha256+zstd blobs at `blobs/<h0:2>/<h2:4>/<h>`, durable ingest (fsync → rename → dir-fsync), dedup, atomic ExportTo, Verify (recompute-through-decompress), refs (AddRef rejects dangling; idempotent), GC: min-age grace + double refcount check (TOCTOU) + stale-tmp sweep + shard pruning. 11 tests incl. 8-way concurrent same-content ingest + corruption detection. *(commit 8160f02)*
- [x] 0.5 `internal/jobs`: Monitor/Handle/RunContext per D12 — Created/Running/Paused/Completed/Cancelled/Failed, cooperative pause (WaitIfPaused), cancel precedence over failure, panic→Failed, multi-subscriber events (64-slot buffers, progress drop under pressure, terminal events guaranteed via oldest-eviction, channel close after terminal), ReportBytes with ~2 s trailing rate window, groups, Wait ctx governs the wait only. Percent scale [0,1] per Percent.cs. 17 tests, race-clean. *(commit 8160f02)*
- [ ] 0.6 `internal/extract`: `Sniff(header) → format` (spec: `SignatureChecker`); readers: stdlib zip/tar+gz, `bodgit/sevenzip`, `rardecode`; unified `fs.FS` façade; nested-archive recursion policy (spec: `AddLibraryFileJob.AnalyzeFile :81-123` — recurse .7z/.rar/.zip/.dat); temp-dir manager under `$XDG_STATE_HOME/apocrypha-tui/temp` (spec: `IFileExtractorSettings.cs:30-46` rationale — not /tmp); `7zz` fallback path (bundled binary resolution + `UseSystemExtractor` setting); **CI gate: extract the harvested `TestCasesPacked` corpus byte-identically**.
- [x] 0.7 Harvest commit (provenance-tagged per R12; catalogue in `LICENSES/HARVESTED.md`). *(commit 6f0b2ad)*
  - `testdata/fomod/` ← `TestCases{,Packed}/` (4 projects + 16 packed `.fomod`: zip/7z/rar nesting, 5 broken-project negatives)
  - `testdata/sync-scenarios/` ← 7 synchronizer `*.verified.md` snapshots (scenario catalog for 1.4)
  - `testdata/steam/` ← real dev-machine capture: `libraryfolders.vdf` (2 libraries), 2 appmanifests, 824 KB depot manifest (self-consistent with appmanifest_1070560) + 135 B header-only stub; large manifests stay live-test-only via `APOCRYPHA_TEST_STEAM_ROOT`
  - `assets/graphql/` ← 5 Nexus GraphQL documents (genqlient input)
  - `assets/bepinex/` ← ecosystem-schema.json + bepinex-nexus-ids.json
  - `assets/bethesda/stop-patterns.md` ← full StopPatternInstaller spec incl. root-prefix algorithm, MyGamesOrFallback, and a flagged reference-implementation regex quirk (port intent, not the bug)
  - `assets/bethesda/dogfood-corpus.md` ← 23 real Nexus mods from the C# installer theories with edge-case notes (R2 mitigation list)
  - `LICENSES/HARVESTED.md` + NOTICE.md — provenance + future-harvest catalogue (protos, reg fixtures, resolver scenarios, sanitizer vectors, FOMOD goldens)
- [ ] **G0 gate review**

## Phase 1 — Synchronizer & Detection (test-first)

- [ ] 1.1 `internal/games/detect`: VDF key-value parser (hand-rolled, fixture-tested); `libraryfolders.vdf` → library roots; `appmanifest_<appid>.acf` → installed games (StateFlags FullyInstalled filter — spec: `SteamLocator.cs:52-59`); Proton prefix = `steamapps/compatdata/<appid>/pfx`; depotcache root capture; `platform/linux`: `steam://run/<appid>//<args>/` launch via xdg-open + wait-for-`reaper` (spec: `RunGameTool.cs:64-78,172-204`); direct-launch + preloader-chain tracking (spec: `:88-130`).
- [ ] 1.2 `internal/sync/indexer`: parallel walk (bounded), sha256+size+mtime → `disk_state`; per-game skip patterns (saves/ini — spec: game modules' `IsIgnoredBackupPath`); incremental re-index by mtime+size; record GB/s perf note (feeds D6 hash decision).
- [ ] 1.3 `internal/sync/rules`: `Signature` bitset + `Action` set + `classify()` pure func — **port the full `Rules/ActionMapping.cs` table**; exhaustive table-driven tests (every reachable signature).
- [ ] 1.4 `internal/sync/scenarios_test.go` (write BEFORE 1.5): temp-dir game fixtures per harvested catalog — external-changes ingest; user-edit preservation; interrupted-switch recovery (kill marker); case-variant conflicts; A→B swap (no vanilla round-trip); reset-to-vanilla; vanished-files guard (mass-delete refusal); exe-in-use typed error; deleted-file reification.
- [ ] 1.5 `internal/sync/executor`: desired-state builder (winning files per priority, intrinsic files hook, reified deletes, hashdb game files hook); actions in canonical order; journal tx wrapping; `switch_in_progress` marker set→cleared atomically; backup-before-delete → CAS; post-commit: empty-dir cleanup + coalesced GC (2-min); diff-preview API (`LoadoutToDiskDiff` → FileDiffTree analog).
- [ ] 1.6 `internal/domain/loadout`: CRUD (create = default group + game-files group + overrides group — spec: `LoadoutManager.cs:116-128`), clone (entity remap!), delete (+GC mode), activate/deactivate; items/groups/files repos on journal; enable/disable rules incl. collection-required lock + disabled-parent rule (spec: `HandleToggleItemEnabledState :737-812`); uninstall/move-to-collection; conflict priorities (winner/loser) + `ResolveFileConflicts` semantics; cobra debug verbs (`loadout list/sync/revert/revisions`, `game list/manage`, `status`) — these double as the headless G1 harness.
- [ ] 1.7 Launch integration: `IToolManager` analog = sync → run → re-sync/ingest external changes (spec: `DataModel/ToolManager.cs`).
- [ ] **G1 gate: scripted headless walkthrough on a real Steam game (record the session in docs/ as the keystone artifact)**

## Phase 2 — TUI Shell & MVP (v0.1.0)

- [ ] 2.0 **Design review (owner gate — requested 2026-09-28):** walk the owner through design & look of every page/menu before implementation — shell chrome (status line, command bar, palette), per-screen wireframes (`Work/03-Design/`), keymap sheet, theme/density direction. Deliverables: wireframe doc per screen + an interactive Bubble Tea mockup shell with fake data (cheap once 2.2 primitives exist — can be built first as the review medium). Owner sign-off gates 2.2/2.4.
- [ ] 2.1 Spike (D4 gate): `ui/widgets/table` virtualized (windowed render over paged queries, 10k rows, sorting/filtering/selection); tree widget; record decision (Bubble Tea stay vs tview fallback) in D4.
- [ ] 2.2 `ui/shell`: router/screen-stack model, keymap registry, command bar (F-keys), `Ctrl+P` palette (fuzzy over screens+actions), `Ctrl+L` message log (in-app event bus: Go channel hub — CliMessages/OAuthMessages analog), status line (login, active jobs, rate budget), **dialog primitive** `Prompt(spec)→(button,input)` + **overlay primitive** (spec: Analysis 03 §b20 — the only two modal shapes needed); teatest harness.
- [ ] 2.3 `ui/widgets/jobs`: monitor→tea.Msg bridge (goroutine pump), progress panel (multi-row: name/percent/rate/ETA), inline bar component; pause/resume/cancel keys.
- [ ] 2.4 Screens: Home (recent+activity queries), Games (detected grid; manage → create-loadout job w/ progress; external-changes 3-way prompt; remove/unmanage confirm w/ stats), Loadouts (cards→list; create/clone/delete), LoadoutMods (toggle/uninstall/move), Apply footer (Apply w/ phase status, diff preview screen, Launch w/ running state, recognize placeholder→5.5).
- [ ] 2.5 Library v1 + `domain/library`: add-from-path (file prompt widget) → ingest job (extract→CAS→archive entries, spec `AddLibraryFileJob`) → installer chain (`Installer` iface: `Success|NotSupported(reason)`, sub-tx semantics — spec `InstallLoadoutItemJob.ExecuteInstallersAsync :104-149`) → **Generic pattern-match installer** (spec: `GenericPatternMatchInstaller` + `InstallFolderTarget`); library table screen (name/version/size/installed-in/actions, search filter); delete w/ in-use warning (port `LibraryItemDeleteWarningDetector` semantics).
- [ ] 2.6 Single instance: flock lockfile + `$XDG_RUNTIME_DIR/apocrypha.sock`; second-instance argv/URL forward + ack + exit; friendly "already running" error paths.
- [ ] 2.7 Packaging v0.1: GoReleaser tar.gz + checksums; `.desktop` file + icons (no auto-registration yet — explicit `associate-nxm` verb, spec: `ProtocolVerbs.cs:24`); tag **v0.1.0**.
- [ ] **G2 demo script recorded**

## Phase 3 — Nexus & Downloads

- [ ] 3.1 `sources/nexus/auth`: PKCE (S256, base64-UUID verifier), authorize URL build (client `nma`, scope `openid profile email`, `users.nexusmods.com/oauth/authorize`), state match, token exchange `{OAuthUrl}/token`, 3-min window; JWT-ish token store (Q4: keyring-or-SQLite); refresh under mutex w/ double-check + rotate; session-expired → event bus (spec: Analysis 05 §1.1 line-cites); env overrides (`NMA_*` analog); API-key mode (`NEXUS_API_KEY` env + setting).
- [ ] 3.2 UI: login overlay (URL display, `xdg-open` attempt, copy, **paste-callback input** → same code path as socket handoff, SSH-tested); session-expired re-prompt; logout.
- [ ] 3.3 `sources/protocol`: NXM URL parser (types: oauth-callback, gog-auth, mod, collection, protocol-test — spec: `NXMUrl.cs:19-116`); router → handlers; xdg registration w/ guards (installed-path check replaces apphost check; wrapper-script escaping hack ported; `update-desktop-database` + `xdg-settings` calls; remove stale entries) (spec: `LinuxInterop.Protocol.cs:17-236`); socket handoff wired to router.
- [ ] 3.4 `sources/nexus/client`: REST v1 (validate, userinfo, download links premium/free NXMKey+expiry, collection links, `updated.json`) + genqlient codegen from harvested `.graphql`; AUP headers; rate-budget parse (`x-rl-*`) → status line + warn thresholds (spec: `ResponseMetadata.cs:50-87`, `HttpTrafficMonitor` semantics); mod-page/file metadata tables + upsert (GetOrAddModPage semantics).
- [ ] 3.5 `internal/download`: HEAD probe (Content-Length/ETag/Accept-Ranges), GET w/ Range+If-Range, 200-after-partial reset, short-body reject, Polly-style retry ×3 exp-backoff+jitter; pause/resume persisted state; traffic monitor counters; Downloads screen (rows: name/game/size/progress/rate/status; row+bulk pause/resume/cancel; per-game filter; completed view — spec: `DownloadInfo` field-for-field).
- [ ] 3.6 NXM mod download flow: dedupe check, managed-game requirement, temp dest → ingest → library (spec: `NxmIpcProtocolHandler.HandleModUrl :152-208`); Library v2 columns (source metadata, update badges via `updated.json` cache-diff — port `PerFeedCacheUpdater` semantics + fuzzy version match).
- [ ] 3.7 Mod-update workflow: check-updates (cooldown 30 s), update selected/all, keep-old option, replace-linked-in-all-loadouts semantics, old-item cleanup vs read-only collections, retry-failed prompt, hide/show-updates filter (spec: Analysis 03 flow 11 + `LibraryViewModel` cites — the extracted-workflow spec).
- [ ] **G3: browser one-click → resumable download → install → apply**

## Phase 4 — FOMOD & Bethesda

- [ ] 4.1 `games/fomod/sanitize` + tests FIRST: destination sanitizer (strip roots, `..`, dot/space segments) w/ ported theory vectors (spec: `FomodXmlInstaller.cs:219-245` + tests); archive-prefix resolution + path normalization (`FixScript`/`FixPath` semantics).
- [ ] 4.2 `games/fomod/engine`: `ModuleConfig.xml` + `config.xml` parse (encoding/xml, lenient mode); step/group/option model matching `GuidedInstallationStep` contract shape (group types Any/AtLeastOne/AtMostOne/ExactlyOne; option types Available/Required/PreSelected/Disabled); conditional flags (`flagDependency`/`flagValue`, plugin checks via injected reader), priority sorting, image refs captured-but-unused; instruction generation → copy list; golden tests vs harvested fixtures (generate expected outputs by running the C# test suite once — record procedure in testdata/README).
- [ ] 4.3 UI: FOMOD wizard overlay (step header + progress, group widgets per type, Required locked, description/hover text panes, Back/Next/Cancel, validation via ported `ValidateStepSelections`); **preset/defaults mode** (recorded choices JSON — collections dependency; spec: `PresetGuidedInstaller` incl. `ApplyDefaultsAndRepair`).
- [ ] 4.4 `games/bethesda`: TES4/HEDR parser + MAST masters + light-plugin (ESL-flag) detection — fixtures from real mods, cross-validate vs Mutagen output (procedure doc); game defs SkyrimSE/FO4 (locations, primary files, known-DLC lists — spec: `Games.CreationEngine`); stop-pattern installer config (harvested); plugins.txt + DLC list intrinsic files (deterministic ordering — spec: CODE_REVIEW_FIXES note); SKSE/F4SE-aware launch; My-Games-or-fallback Linux path handling (spec: `KnownPaths.cs:15-44`).
- [ ] 4.5 Diagnostics: template registry (id/severity/summary/details w/ typed placeholders — spec: generator-emitted shapes); emitters: missing-master, engine-limits (MaxGeneralArchives etc.), save-breaking-change; PlainText renderer; Diagnostics screen (severity filters, detail view).
- [ ] 4.6 Sort order: plugin variety (curated + rule-based subset), move up/down/top/bottom/page + multi-select, direction toggle, winner display; conflicts screen (per-path winners/losers from priority groups, resolve actions); persistence in `sort_orders`.
- [ ] **G4: real Skyrim SE modlist walkthrough recorded**

## Phase 5 — Thunderstore/BepInEx & Parity

- [ ] 5.1 `sources/thunderstore`: API client (per-package + bulk index, 10-min cache), `ror2mm://` parser/handler (settings-gated, in-flight dedupe, 8-wide parallel), dependency resolver **with the 12 ported scenarios** (floor semantics, >15-pkg index switch, 512 cap), download job subclass semantics (job-is-transfer), library metadata.
- [ ] 5.2 `games/bepinex`: schema loader (harvested JSON → game registry entries + nexus-id map), `BepInExPackInstaller` + plugin router per `installRules` (spec: `InstallRuleRouter`), loader-pack routing, winhttp `user.reg` patcher (pure transform + backup + atomic write; fixtures ported), protontricks detection (native/flatpak) + command wrapping (spec: `GameToolRunner.cs:46-52`), launch tool; game-art: skip (text names; optional remote-icon cache later).
- [ ] 5.3 `sources/modio`: api-key setting + first-use prompt, slug→id, `X-Modio-Platform: windows` quirk, expiring-URL re-resolution at download time, optional MD5 verify, URL-paste import.
- [ ] 5.4 Parity closeout: Revisions screen (list/diff/revert UI over journal), Settings screen (data-driven 3-widget editor + restart flags), diff-preview screen polish, self-update checker (GitHub releases, installation-method asset match, skip-version), welcome/first-run note, `uninstall-app` verb analog (data-dir removal w/ confirm).
- [ ] 5.5 `platform/linux/depotcache`: vendored SteamKit `DepotManifest` protos → protoc-gen-go; manifest discovery by id in depotcache (plaintext-filename assumption + fallback scan — spec: `LocalManifestReader.cs:9-21`); local file hasher (sha1 verify vs manifest, bounded parallel); recognizer job (byte-weighted progress, per-depot skip-if-recorded, cancel-safe/resumable, writes `hashdb` + version name — spec: `LocalGameVersionRecognizer.cs:120-218`); footer button + `recognize-game` verb; **hashdb feeds sync desired-state game files** (vanilla protection live).
- [ ] **G5: parity checklist sign-off (walk Analysis 03 §a/§b item-by-item)**

## Phase 6 — Collections

- [ ] 6.1 `domain/collection`: `collection.json` DTOs (CollectionRoot/Mod/ModSource/Choices/GamebryoPluginRules/UpdatePolicy — spec: `Abstractions.Collections/Json/`), manifest download via GraphQL revision queries, revision metadata tables, `GetOrAddRevision` semantics.
- [ ] 6.2 Download orchestration: required/optional item sets, status model (NotDownloaded/Bundled/InLibrary/Installed) + live observable analog (channel feed), premium path (download-link API) vs non-premium (browser open + tracking), external HEAD-validated vs ManualOnly, **manual-download overlay** (expected MD5/size/instructions, path prompt, verify-on-import, mismatch cleanup), parallelism setting.
- [ ] 6.3 Install orchestration: create disabled group → per-item installs (bundled: extract-from-manifest-archive; replicated: MD5→hash map; standard: installer chain; FOMOD: recorded `Choices` → preset mode) → plugin-state whitelist → load-order seeding → apply-download-rules → enable iff all-required; crash-stranded group sweep on start; BsDiff-patch support: **defer** (rare; document).
- [ ] 6.4 UI: collection install wizard screen (tabs, per-item + bulk actions, live statuses, instructions plaintext render), detail screen (metadata, enable/uninstall, update-to-revision check, make-editable-copy), library "add collection from link" (URL parse → latest published revision → handoff), collection groups in LoadoutMods (read-only locks).
- [ ] **G6: one-click collection end-to-end recorded**

## Phase 7 — Hardening & v1.0.0

- [ ] 7.1 Perf harness: scripted timings (index 50 GB install, apply 300-mod loadout, A→B switch, 2 GB collection install, library ingest) on real data; budgets set + recorded; sha256-vs-xxhash decision finalized (D6).
- [ ] 7.2 Robustness matrix: 100× boot/quit; kill -9 during {index, apply, ingest, GC, collection-install} × recovery assertions; socket races (two links at once); lockfile stale-PID handling.
- [ ] 7.3 Packaging: AppImage recipe (appimagetool; libfuse2 doc note), .deb (nfpm), desktop-entry + icon install verified on clean VM (Fedora + Ubuntu + Arch images), **coexistence test with the C# Apocrypha installed** (scheme-ownership prompt/self-test), GoReleaser publish flow + GitHub release workflow.
- [ ] 7.4 Docs: README (features, install, keyboard map), MIGRATING-FROM-APOCRYPHA.md (what carries over: nothing data-wise; games re-manage in minutes), ARCHITECTURE.md (from Plan 02, updated), CONTRIBUTING.md, CHANGELOG.md from v0.1.
- [ ] 7.5 Self-update check live; version reporting (`--version`, status screen).
- [ ] 7.6 **v1.0.0** tag + release.

## Standing engineering rules

1. **Spec-cite everything**: every ported behavior carries a comment `// spec: <path>:<lines> (Analysis NN §M)` back to the C# reference.
2. **Tests land with features, never after** (R11); golden files for all parsers; `-race` on sync/jobs/download.
3. `internal/ui` is the only package importing Bubble Tea (import-boundary lint in CI).
4. No destructive disk op without a CAS backup or explicit user confirm (R1).
5. Deviations from the plan get appended to `01-Strategy-and-Decisions.md` as new D-records — no silent drift.
6. Dogfood: author's primary game installs run on the Go app from M2 (C# app kept as fallback until v1.0).
