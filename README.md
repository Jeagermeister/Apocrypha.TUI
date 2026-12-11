# Apocrypha.TUI

A **pure-Go, terminal-native mod manager** — a clean-break rewrite of [Apocrypha](https://github.com/Jeagermeister/Apocrypha) (Linux-first, .NET/Avalonia) built on Bubble Tea v2, carrying over its defining ideas: git-like loadouts with revisions/diff/revert, a 3-way-merge synchronizer that never blind-overwrites your game folder, content-addressed file storage, and first-class **Nexus Mods** integration with Proton-aware launching. Thunderstore and mod.io source integrations are deferred for now (D41); local archives remain importable.

**Status: Phase 2 (TUI shell) in progress — Phase 1 (headless core) complete, with the synchronizer keystone proven live on real games. G1 fully passed 2026-10-17: the launch half was re-verified on No Man's Sky with an instrumented **152 s tracked session** — see [`docs/g1-session-20261017-204150-275850.md`](docs/g1-session-20261017-204150-275850.md).** Design gate 2.0 closed 2026-10-02 (interactive mockup + 20 frozen wireframe docs under [`Work/03-Design/`](Work/03-Design/)). Shipped so far, on top of the Phase 0 foundations (`config`, `store/db` SQLite+WAL migrations with fingerprint guard, `store/journal` revisions/diff/revert, `store/cas` sha256+zstd blobs with refcount GC, `jobs`, `extract` golden-gated against the harvested corpus): **1.1** `games/detect` (Steam VDF/ACF parsing, Proton prefixes, depotcache) + `platform/linux` (steam:// launch, reaper-wait) — live-verified against 19 real installs; **1.2** `sync/indexer` (parallel sha256 walk, incremental by size+mtime — 3.77 GB/s cold on a real 4.8 GB game dir, 50 ms warm); **1.3** `sync/rules` (the full 206-row C# ActionMapping table, mechanically transcribed with a ported generator proving fidelity); **1.4+1.5** `sync/executor` + a 15-scenario golden suite (3-way merge, swap fast-path without vanilla round-trip, crash-marker recovery, reified deletes, case canonicalization, backup caps with delete-downgrade, vanished-files and exe-in-use failsafes); **1.6** the loadout domain + the `apocrypha` CLI (`game list`/`manage`, `loadout create/clone/sync/switch/reset/revert/revisions/diff`, `launch`, global `--json` contract); **1.7** launch integration (`steam://run` + reaper-tracked exit, post-run ingest) — its baseline-adoption first-sync path fixed in **1.7d** so the report carries the real cold index. Everything race-clean. **Phase 2 so far: the TUI shell (`ui/shell`, theme, virtualized table/tree), the 2.8 design enhancement (Direction B default, seven palettes, shape-C rail, truecolor/ANSI-256/ANSI-16/NO_COLOR fallbacks, frozen 80/118/140 goldens), the FOMOD engine + wizard (UTF-16 ModuleConfig, folder/file instructions, defaults/conditional flags, persisted preset choices replayed on reinstall/update, real Faster Scanning config parsed), the Home → Games → Game → Mods → Apply → Library screens, the Revisions screen (journal list/diff/revert, F4 from Mods) and the Settings screen (data-driven editor with live look switching), the palette's pending-apply diff preview, the F5 health-check diagnostics screen (storage, CAS, journal, Proton/BepInEx, Nexus and handler checks), a schema-driven registry of **210 BepInEx games** harvested from the ecosystem schema with per-game plugin install rules, the first-run welcome note, the release-feed update checker (`update --check`, skip-version) and `uninstall`, the jobs bridge (ctrl+J), single-instance flock+socket handoff, desktop/icon integration, `apocrypha version`/`update --check`, and an independent review (triage in `Work/06-Review-Triage-2026-10-17.md`). Library v1 is live: `apocrypha library add/list/show/install/delete`, streamed CAS ingest, and the generic pattern-match installer. **v0.1.0 is tagged and released** (GoReleaser tar.gz + sha256 checksums + `.deb`/`.rpm`/Arch packages, explicit `associate-nxm`/`associate-ror2mm`). Phase 3 has started: Nexus OAuth2/PKCE, the rotating SQLite session store, API-key mode, the TUI login overlay (URL/open/copy, paste callback, session-expired re-prompt, logout), the NXM parser/router with hardened xdg registration + single-instance handoff, and the Nexus REST client (both premium and free-NXM download lanes, cached metadata, rate-budget display), the resumable download engine + Downloads screen, and the NXM mod download→library flow (both tiers, source metadata, update badges), plus the premium/API-key mod-update workflow (replace-in-all-loadouts, keep-old) are in place; the **premium NMS browser handoff → download → install → apply → launch** path is live-verified (mod warning observed); P1-5's Proton exe-in-use probe is live-verified (2026-10-19); the **free-account NXM lane** still needs a live free-tier account (the owner's session is premium).** The plan of record lives under [`Work/`](Work/); the keystone gate artifact is [`docs/g1-session-20261017-123528-264710.md`](docs/g1-session-20261017-123528-264710.md).

- **Language/runtime:** Go (≥1.27.1, `CGO_ENABLED=0`, single static binary), Linux-first
- **Data:** clean break — own SQLite+journal store and CAS file store; no compatibility with existing Apocrypha datastores
- **License:** GPL-3.0-only (developed as a spec-driven port of the GPL Apocrypha codebase; provenance retained)

## Quick start (development)

```sh
make build            # -> bin/apocrypha
make install          # binary + `apocrypha-launch` + .desktop entry + hicolor icons
make update           # git pull --ff-only + rebuild + reinstall
make uninstall        # remove all of it
apocrypha             # launch the interactive TUI (in a terminal)
apocrypha status      # run from anywhere once ~/.local/bin is on PATH
apocrypha version     # version, Go/platform, source checkout, install prefix
apocrypha update      # same as `make update`, from the installed command
apocrypha update --check   # up to date, or N commits behind upstream
make ci               # every CI gate, same order and linter pin as CI
make hooks            # once per clone: enable the repo's git hooks
make snapshot         # GoReleaser: dist/ tar.gz + checksums + .deb/.rpm/Arch
```

`apocrypha update` re-runs `git pull --ff-only` + `make install` from the checkout the build came from (the path is embedded at build time), so you can update an installed dev build **without uninstalling**. Packaged/archive builds check the project release feed instead and report the matching asset for this install (`.deb`/`.rpm`/Arch/tar.gz by distro and arch):

```sh
apocrypha update --check        # public GitHub feed; APOCRYPHA_RELEASE_TOKEN is optional
apocrypha update --skip v0.2.0   # silence one tag
apocrypha update --unskip        # restore reminders
```

In-place download/replace for packaged builds lands in **7.5**. `apocrypha uninstall [--yes] [--keep-config]` removes the app's data (datastore, CAS blobs, archives), and by default also config/logs/caches — game folders and the binary itself are never touched. It refuses to delete a directory that does not contain an Apocrypha datastore.

### Themes and terminal color

The look is configurable in `~/.config/apocrypha-tui/config.toml`:

```toml
palette = "mod console"   # dark|mod console|dracula|nord|tokyo night|monokai|light
density = "standard"      # compact|standard|heavy
border_style = "heavy"    # rounded|heavy|ascii|none
layout_shape = "B"        # A|B|C (C adds the sidebar rail at >=110 columns)
```

`NO_COLOR=1` disables color while keeping borders, CAPS and selection. Color is
auto-detected from `COLORTERM`/`TERM`; set `APOCRYPHA_COLOR=truecolor|ansi256|ansi16|none`
to override a misreporting terminal. `apocrypha status` prints the resolved
profile and look.

## Install a release build

Each release publishes a static binary archive for **linux/amd64** and **linux/arm64**, sha256 checksums, and native packages. The archive layout mirrors a package install; no root is needed for the default per-user prefix:

```sh
tar -xzf apocrypha_0.1.0_linux_amd64.tar.gz
cd apocrypha_0.1.0_linux_amd64
./install.sh                     # ~/.local/bin, desktop entry, hicolor icons
# PREFIX=/usr sudo -E ./install.sh   # system-wide alternative

# or use the native package:
sudo apt install ./apocrypha_0.1.0_linux_amd64.deb
sudo dnf install ./apocrypha_0.1.0_linux_amd64.rpm
sudo pacman -U ./apocrypha_0.1.0_linux_amd64.pkg.tar.zst

apocrypha associate-nxm          # explicit: make nxm:// links open Apocrypha
# Thunderstore ror2mm delegation is deferred with its source integration (D41)
```

Protocol association is always **explicit** — installing the app never silently changes your default handlers. The full xdg registration guards live in `apocrypha associate-nxm`.

### Firefox note

Chrome/Chromium hand `nxm://` to `xdg-open` directly. Native **Firefox** additionally gates external schemes through `network.protocol-handler.*` preferences and may show an “open with” chooser on first use. After `apocrypha associate-nxm`, run:

```sh
scripts/setup-firefox-nxm.sh   # from the checkout; idempotent
```

and restart Firefox. The script adds a marked block to the default profile’s `user.js`:

```js
user_pref("network.protocol-handler.external.nxm", true);
user_pref("network.protocol-handler.expose.nxm", true);
user_pref("network.protocol-handler.warn-external.nxm", false);
```

Flatpak/Snap Firefox builds may need the same prefs inside their sandboxed profile and host portal access.

`make install` also registers a freedesktop desktop entry (`apocrypha.desktop`) and the **hicolor icon set (16–512 px + `@2` HiDPI)**, so Apocrypha appears in the **GNOME / KDE / XFCE** launcher and dock with its own icon. The entry runs `apocrypha-launch`, which opens a terminal with the window class/app-id `Apocrypha` (matching the entry's `StartupWMClass`), so the dock groups the window under Apocrypha instead of the terminal emulator. The bare entry starts the interactive TUI.

The end goal remains a real **installable app** — packaged artifacts (AppImage / `.deb`) with the same desktop entry and protocol-handler registration, installable in one command — tracked in plan tasks **2.7** and **7.3**. The point is that you never fish around in the repo or run `go run ./...` to start it.

## Work package

| Document | Contents |
|---|---|
| [`Work/00-Executive-Summary.md`](Work/00-Executive-Summary.md) | The whole story in one page: decisions, verified Go ecosystem, architecture, phases, top risks |
| **Analysis — functional specification** (deep-dives of the C# reference implementation, file-path-cited) | |
| [`Work/01-Analysis/01-Architecture-and-Composition.md`](Work/01-Analysis/01-Architecture-and-Composition.md) | Reference architecture: solution layers, startup flow, DI, event-sourced data model |
| [`Work/01-Analysis/02-Headless-Core.md`](Work/01-Analysis/02-Headless-Core.md) | Loadouts/synchronizer rules, library & install pipeline, downloads, collections, GC, jobs — the behavioral spec for the Go core |
| [`Work/01-Analysis/03-GUI-Feature-Inventory.md`](Work/01-Analysis/03-GUI-Feature-Inventory.md) | Feature parity checklist: 19 pages, 20 interactive flows, settings inventory, drop/defer/keep lists |
| [`Work/01-Analysis/04-Game-Modules-and-Installers.md`](Work/01-Analysis/04-Game-Modules-and-Installers.md) | Game module system, FOMOD contract & engine internals, Bethesda/BepInEx/SMAPI specifics, detection/launch/Proton |
| [`Work/01-Analysis/05-Networking-and-Platform.md`](Work/01-Analysis/05-Networking-and-Platform.md) | Nexus OAuth/API protocol constants, Thunderstore resolver semantics, mod.io quirks, Steam/GOG, Linux platform behaviors (xdg, depotcache recognition) |
| [`Work/01-Analysis/06-CLI-and-IPC.md`](Work/01-Analysis/06-CLI-and-IPC.md) | Reference CLI verb inventory & single-instance design (superseded in Go by flock+unix-socket; verbs live on as behavior spec) |
| [`Work/01-Analysis/07-Testing-and-CI.md`](Work/01-Analysis/07-Testing-and-CI.md) | The reference test culture to re-earn: scenario snapshots, schema guards, CI disciplines, known gaps |
| **Plan — the action plan** | |
| [`Work/02-Plan/01-Strategy-and-Decisions.md`](Work/02-Plan/01-Strategy-and-Decisions.md) | Decision records D1–D13 (pure Go, GPL, Bubble Tea v2, SQLite+journal, CAS, archives, sync port strategy, game waves, sources, process model, packaging) + asset harvest list |
| [`Work/02-Plan/02-Target-Architecture.md`](Work/02-Plan/02-Target-Architecture.md) | Go repo layout, data model sketch, synchronizer design, screen map, protocol/single-instance design |
| [`Work/02-Plan/03-Roadmap-and-Phases.md`](Work/02-Plan/03-Roadmap-and-Phases.md) | Phases 0–7 with gates G0–G6 and milestones (v0.1 MVP → v1.0) |
| [`Work/02-Plan/04-Risks.md`](Work/02-Plan/04-Risks.md) | Risk register R1–R14 with mitigations |
| [`Work/02-Plan/05-Backlog.md`](Work/02-Plan/05-Backlog.md) | Task-level working backlog with spec citations (living document) |

## Approach in one line

**Port the behavior, not the code** — every Go subsystem is built spec-first against the file-path-cited analysis of the C# reference, with test fixtures and protocol documents harvested directly from it, and the dangerous parts (synchronizer, FOMOD) covered by scenario suites ported *before* their implementations.

## Lineage & license

GPL-3.0-only. Spec-driven port of [Apocrypha](https://github.com/Jeagermeister/Apocrypha), itself a hard fork of the archived [Nexus Mods App](https://github.com/Nexus-Mods/NexusMods.App). Not affiliated with or endorsed by Nexus Mods / Black Tree Gaming Ltd.
