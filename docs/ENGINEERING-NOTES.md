# Apocrypha.TUI — engineering notes

A pure-Go (`CGO_ENABLED=0`), Linux-first terminal mod manager on Bubble Tea v2 and
Lip Gloss v2: git-like loadouts with journal-backed revisions/diff/revert, a 3-way-merge
synchronizer that never blind-overwrites a game folder, a content-addressed file store,
Nexus Mods + local archives as sources, and Proton-aware launching. Thunderstore and
mod.io are deferred by decision D41 — Nexus is the only online source for now.

Area notes with the contracts and traps of each subsystem: `internal/ui/README.md`,
`internal/store/README.md`, `internal/installer/README.md`, `internal/sync/README.md`.
The change workflow (branch, gates, PR, CI) is in `docs/DEVELOPMENT.md`.

## Where things live

| Path | What |
|---|---|
| `cmd/apocrypha` | Cobra CLI verbs (`game`, `loadout`, `library`, `launch`, `journal`, `nexus`, `diagnostics`, `update`, `uninstall`, …) and TUI boot/headless dump |
| `internal/app` | `Services` composition root, install/reinstall, FOMOD preset replay, diagnostics checks |
| `internal/domain/{game,library,loadout}` | Domain models; `loadout/codec.go` holds the journal codecs |
| `internal/store/*` | SQLite+migrations, journal, CAS, disk/sync state, FOMOD choices |
| `internal/sync/{indexer,rules,executor}` | The synchronizer pipeline |
| `internal/installer`, `internal/games/{detect,fomod}` | Installer chain, FOMOD engine, BepInEx routing, Steam/Proton detection |
| `internal/sources/nexus/{auth,client}`, `internal/sources/protocol` | Nexus OAuth/API key + REST; `nxm://` parsing and xdg registration |
| `internal/download`, `internal/extract`, `internal/jobs` | Download engine, archive extraction (corpus-golden), background jobs |
| `internal/ui/{shell,theme,screens,widgets,tui}` | TUI chrome, design system, screens, table/tree widgets, root model |
| `internal/{config,instance,diagnosis,release,platform/linux}` | Config, single-instance lock/socket, health checks, release feed, Steam/Wine glue |
| `Work/` | Plan of record — see "Before you change behavior" |

## Commands

```sh
make build                 # -> bin/apocrypha (version-stamped)
make test                  # go test -count=1 ./...
make race                  # go test -count=1 -race ./...
make ci                    # every CI gate, same order and linter pin as .gitea/workflows/ci.yaml
make install               # refresh ~/.local/bin/apocrypha after a change you want to try
make hooks                 # once per clone: link the tracked git hooks into .git/hooks
go test ./internal/<pkg> -run TestName -count=1   # one test
```

Headless TUI frame (no TTY):
`APOCRYPHA_TUI_DUMP=1 APOCRYPHA_TUI_DUMP_SCREEN=home APOCRYPHA_TUI_DUMP_WIDTH=118 APOCRYPHA_TUI_DUMP_HEIGHT=30 go run ./cmd/apocrypha`
(screen ids as in `internal/ui/tui/golden_test.go`). CLI health check: `apocrypha diagnostics` (`--json` works on every verb).

Goldens regenerate only on purpose, with `GOLDEN_UPDATE=1` — commands are in the scoped
notes. Never regenerate a golden just to make a failing test pass; explain the diff first.

## Rules

- Work on a branch; never commit to `main` (the pre-commit hook refuses it).
- Run `make ci` before pushing. Never weaken a gate (lint config, test floor, goldens) to get green.
- Never print or commit tokens (`APOCRYPHA_RELEASE_TOKEN`, Nexus keys, the tea login token).

## Before you change behavior

1. Status: `Work/02-Plan/05-Backlog.md` — the phase sections are authoritative; the header
   summary can lag behind merged work.
2. UI work: the wireframe in `Work/03-Design/wireframes/` is the spec.
3. Decisions: `Work/02-Plan/01-Strategy-and-Decisions.md` (D1…). Check before re-deciding;
   a new design decision gets the next D-number in the same `### Dnn — title *(date)*` /
   Decision / Why / Doc effects shape.
4. Plan the tests: most behavior here is pinned by goldens or scenario suites — know which
   ones your change should move.

## Cross-cutting gotchas

- SQLite has one writer (WAL, `internal/store/db`). Don't hold a write transaction across
  network or filesystem work — do the slow part first, then write.
- FOMOD archives must never fall through to the generic installer — they hold mutually
  exclusive variants (see `internal/installer/README.md`).
- The game-exe-in-use guard scans `/proc/*/maps` because Wine/Proton PEs don't trip
  `ETXTBSY` (see `internal/sync/README.md`).
- `update --check` reads the public GitHub release feed. `APOCRYPHA_RELEASE_TOKEN` is optional; it raises the rate limit.

## Forge and CI

Remote is the self-hosted Gitea (`origin`, repo `Jeagermeister/Apocrypha.TUI`); `tea` login
`gitea-opi6`. CI is `.gitea/workflows/ci.yaml` on the self-hosted ARM64 act_runner, on push/PR
to `main`. Opening PRs and reading CI results: `docs/DEVELOPMENT.md`.
