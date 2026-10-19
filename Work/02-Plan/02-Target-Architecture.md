# Plan 02 — Target Architecture (Go)

> Module: `github.com/Jeagermeister/Apocrypha.TUI` · Binary: `apocrypha-tui` (Q1 pending) · GPL-3.0-only · Go ≥1.26, `CGO_ENABLED=0`

## 1. Repository layout

```
Apocrypha.TUI/
├── cmd/apocrypha/main.go            # entry (D16): no-args → TUI; <url> → protocol handoff; verbs (status, game, loadout, …)
├── internal/
│   ├── app/                         # composition root: config load, datastore open, migrations,
│   │                                #   service wiring, single-instance (flock + unix socket), xdg registration
│   ├── config/                      # XDG TOML settings (mirrors C# settings inventory, Analysis 03), slog setup
│   ├── jobs/                        # D12: Monitor, Job state machine, progress/rate channels, pause/resume
│   ├── store/
│   │   ├── db/                      # SQLite (modernc), WAL, golang-migrate, schema-fingerprint golden test
│   │   ├── journal/                 # revisions: append-only journal, revert, diff, applied-state bookkeeping
│   │   └── cas/                     # D6: sha256+zstd blobs, ingest, extract-to-path, refcount GC
│   ├── sync/                        # D8: disk indexer, sync tree, rule table (signature→actions),
│   │                                #   executor + crash recovery + guards (vanished-files, exe-in-use)
│   ├── domain/
│   │   ├── game/                    # Game, Installation, Locations, GamePath types (IGameData spec)
│   │   ├── loadout/                 # loadouts, groups, items, files, enable/disable rules, move/uninstall
│   │   ├── library/                 # library items/archives/entries, ingest pipeline (AddLibraryFileJob spec),
│   │   │                            #   installer chain contract (Success/NotSupported), pattern-match installer
│   │   ├── collection/              # collection manifest (collection.json DTOs), download/install orchestration
│   │   └── diagnosis/               # diagnostic templates + emitters (severity, PlainText rendering)
│   ├── games/
│   │   ├── detect/                  # Steam vdf/acf parser, Proton prefix, (later: Heroic/GOG/wine-wrap)
│   │   ├── bethesda/                # SkyrimSE/FO4: TES4 header+MAST parser, plugins.txt, stop-patterns (harvested),
│   │   │                            #   sort order, missing-master/save-break/engine-limits emitters, SKSE/F4SE launch
│   │   ├── fomod/                   # ModuleConfig.xml engine, conditional flags, choice presets, SANITIZER (spec-ported)
│   │   └── bepinex/                 # ecosystem-schema loader (harvested JSON), pack/plugin installers,
│   │                                #   winhttp user.reg patcher, launch wrapper
│   ├── sources/
│   │   ├── nexus/                   # OAuth PKCE ("nma" constants), token store, REST v1 client,
│   │   │                            #   genqlient GraphQL (harvested .graphql), NXM URL parser, download-link
│   │   │                            #   resolution (NXMKey/expiry), collections API, updated.json feed, rate budget
> **Scope note (D41, 2026-10-19):** Nexus Mods is the only online source in
> scope for now; the `thunderstore/` and `modio/` adapters below stay in the
> long-term architecture sketch but are deferred. `local/` (archive import)
> remains first-class.

│   │   ├── thunderstore/            # API client, ror2mm parser, dependency resolver (spec + 12 scenarios)
│   │   ├── modio/                   # api_key client, URL parse, expiring-link re-resolution, MD5 verify
│   │   └── protocol/                # nxm://+ror2mm:// handlers, unix-socket handoff client/server, xdg registration
│   ├── platform/linux/              # xdg-open/portals, steam://run launch + reaper wait, protontricks detection/wrapping,
│   │                                #   depotcache manifest parsing (vendored SteamKit protos), local hash DB + recognizer job
│   ├── extract/                     # D7: sniffing + zip/7z/rar readers, nested recursion, temp-dir manager ($XDG_STATE_HOME)
│   ├── download/                    # HTTP download job: HEAD probe, Range/If-Range resume, ETag guards, retry/backoff,
│   │                                #   traffic monitor (per-endpoint counts, 429/budget warnings)
│   └── ui/                          # ALL Bubble Tea code lives below this boundary
│       ├── shell/                   # screen stack, router, command palette, keymaps, status line, message log,
│       │                            #   dialog + overlay primitives (the 2 modal primitives, Analysis 03 §b20)
│       ├── widgets/                 # virtualized table (spike), tree, progress panel (jobs bridge), wizard (FOMOD),
│       │                            #   form widgets (settings: toggle/combo/path)
│       ├── screens/                 # one package per screen (map in §4)
│       └── theme/                   # Lip Gloss styles, adaptive dark/light
├── testdata/                        # harvested fixtures: fomod/, sync-scenarios/, vdf/, manifests/, reg-patch/
├── docs/  ·  Work/                  # Work/ = this plan package (analysis = spec of record)
├── .goreleaser.yaml · .gitea/workflows/ci.yaml · Taskfile.yml
```

**Boundary rule (CI-enforced via `go vet`/import-lint):** `internal/domain`, `store`, `sync`, `games`, `sources`, `platform` must not import `internal/ui` or `charm.land/*`. Presenters in `ui/screens` consume domain services through interfaces; no SQL and no business rules above the boundary.

## 2. Data model (SQLite sketch)

```sql
games(id, nexus_game_id, display_name, store_json, module)          -- module: generic|bethesda|bepinex|…
installations(id, game_id, store, store_id, path, proton_prefix, locator_json,
              last_synced_loadout_id, last_synced_rev, switch_in_progress)  -- GameInstallMetadata analog
loadouts(id, installation_id, name, short_name, kind, revision, created_at, last_applied_at)
groups(id, loadout_id, parent_id, name, kind /*collection|overrides|gamefiles*/, read_only, disabled,
       library_item_id NULL, collection_meta_json NULL)                    -- CollectionGroup/LoadoutItemGroup analog
items(id, loadout_id, group_id, name, disabled)                           -- LoadoutItem
files(id, item_id, target_path, sha256, size)                             -- LoadoutFile (content-addressed)
deleted_files(id, loadout_id, target_path)                                -- reified deletes
library_items(id, name, version, source /*nexus|thunderstore|modio|local*/, source_meta_json, added_at)
library_archives(id, library_item_id, sha256, size, format)
archive_entries(id, archive_id, path, sha256, size)                       -- CAS blob refs
disk_state(installation_id, path, sha256, size, mtime_ns, scanned_rev)    -- DiskStateEntry analog
sort_orders(id, loadout_id, variety, position_json)                       -- plugin/REDmod order
revisions(id, loadout_id NULL, seq, created_at, label, undo_marker)
journal(revision_id, seq, op /*put|del*/, entity, entity_id, delta_json)  -- D5
cas_refs(sha256, ref_kind /*library|backup|collection*/, ref_id, count)
downloads(id, library_item_id NULL, uri, dest, state, total, done, etag, error)
tokens(service /*nexus|gog*/, access, refresh, expires_at, user_json)     -- or keyring (Q4)
settings(key, value_json)
hashdb(game_id, store_id, depot_id, manifest_id, version_name, path, sha1, size)  -- local recognition results
```

Revision features: `revisions list` = journal group-by; `diff` = delta comparison between applied rev and candidate state; `revert` = inverse-apply journal range inside one transaction + sync. Schema fingerprint golden test guards accidental schema drift (C# discipline, Analysis 07 §1).

## 3. Synchronizer (port of `ALoadoutSynchronizer`, spec: Analysis 02 §1 + Rules/*.cs)

```
indexDisk(installation)            → disk_state rows (sha256, mtime; skip-list: saves, ini per game spec)
previousApplied(installation)      → disk_state as of last_synced_rev (journal replay or snapshot table)
desired(loadout)                   → winning files per path (conflict priority: later-installed group wins;
                                     explicit priorities from conflict resolution), + intrinsic files
                                     (plugins.txt etc.), − reified deletes, + game files from hashdb
classify(disk, prev, desired)/path → Signature bitmask → Action set   ← PURE FUNCTION, exhaustive table tests
execute(actions)                   → journal tx + disk ops in action order:
                                     BackupFile→CAS · IngestFromDisk→overrides group · ExtractToDisk (progress) ·
                                     DeleteFromDisk (only w/ CAS backup) · AddReifiedDelete · AdaptLoadout ·
                                     WriteIntrinsic · WarnOfConflict
commit                             → applied-state bookkeeping, clear switch marker (crash recovery),
                                     empty-dir cleanup, coalesced GC
```
Guards (non-negotiable, from C#): vanished-game-files mass-delete failsafe; executable-in-use → typed error surfaced as dialog; interrupted-switch recovery on boot; loadout A→B swap syncs outgoing then activates incoming (no vanilla round-trip); case-variant path canonicalization (Linux: treat case-sensitively but detect conflicts — scenario ported).

## 4. Screen map (Bubble Tea; parity checklist = Analysis 03)

Shell = screen stack + persistent chrome (status line: login, jobs summary, rate budget; F-key command bar; `Ctrl+P` palette; `Ctrl+L` message log fed by an in-app event bus — CliMessages/OAuthMessages analog).

| Screen | Phase | Domain services consumed |
|---|---|---|
| Home (recent games/activity) | 2 | store queries |
| Games (detect/manage/remove; external-changes prompt) | 2 | detect, loadout, sync |
| Loadouts (create/clone/delete) | 2 | loadout, jobs |
| Loadout footer (Apply/status/Launch/Recognize/Diff) | 2 | sync, platform launch, jobs, hashdb recognizer |
| Mods-in-loadout (toggle/uninstall/move; collection locks) | 2 | loadout rules (spec: `HandleToggleItemEnabledState`) |
| Library (table, search, install actions, add-from-path/link) | 3 | library, sources |
| Downloads (progress rows, pause/resume/cancel, bulk) | 3 | download, jobs |
| FOMOD wizard (overlay) | 4 | games/fomod — radio/checkbox per group-type, Required locked, validator ported, Percent bar, images→text (Q: deferred kitty/sixel) |
| Login overlay (URL + open-browser + paste-callback + API-key; session-expired re-prompt; GOG later) | 3 | sources/nexus OAuth |
| Collection install (required/optional, bulk, manual-download w/ MD5 verify, live statuses) | 6 | collection, download |
| Collection detail (enable/uninstall/update-rev/editable-copy) | 6 | collection |
| Sort order / Conflicts (move keys → resolver calls) | 5 | bethesda sort, conflict priorities |
| Diagnostics (severity filters, plaintext details) | 5 | diagnosis |
| Revisions (list/diff/revert) | 5 | journal |
| Settings (data-driven: toggle/combo/path; restart flags) | 5 | config |
| Messages log | 2 | event bus |

**Two modal primitives** cover every interactive flow (Analysis 03 §b20): `Prompt(spec) → (buttonID, inputText)` and `Overlay(model)` (blocking, hosts login/wizard/manual-download).

## 5. Protocol links & single instance (D11)

```
browser nxm://… → xdg → apocrypha-tui <url>
  second instance: connect $XDG_RUNTIME_DIR/apocrypha.sock → send {type:"url", url} → await ack → exit 0
  no socket: flock lockfile → become instance → handle inline (or start TUI + queue)
running TUI: socket server goroutine → url → protocol.Router (nxm oauth-callback | nxm mod | nxm collection |
  ror2mm | gog-auth | protocol-test) → sources handlers → event bus → status/toast in UI
```
Registration guards ported from `LinuxInterop.Protocol.cs` (Analysis 05 §6): only from installed paths/AppImage; wrapper-script escaping hack kept if xdg-utils bug still bites; self-test URL type retained.

## 6. What is explicitly NOT in the Go app (v0.1)

Daemon/RPC (D1), Nx archives & MnemonicDB (D5/D6), Steam QR login + CDN indexing + GOG/EGS (D10), Wave-2 games (D9), advanced manual installer UI (Q5 — clear NotSupported-style message + extract-to-folder escape hatch), image rendering (FOMOD previews → text; optional kitty/sixel later), workspace/panel grid, Windows support, collection *publishing* (read/install first), localization (English-only v0.1; C# had 8 locales — revisit).

## 7. Key third-party dependencies (pinned; verified Sep 2026)

`charm.land/bubbletea/v2` + bubbles/v2 + lipgloss/v2 · `modernc.org/sqlite` · `golang-migrate` · `klauspost/compress` (zstd) · `bodgit/sevenzip` v1.6.4 · `nwaples/rardecode` (or todyl fork) · `genqlient` (+ `graphql` doc harvest) · `google.golang.org/protobuf` (vendored SteamKit depot-manifest protos) · `zalando/go-keyring` (Q4) · `spf13/cobra` (verbs) · `goreleaser` + `nfpm` + `appimagetool` · `teatest` (UI tests) · `golangci-lint`.
