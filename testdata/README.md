# testdata/ — Harvested Fixtures

All fixtures here are **harvested data** (not C# source) with provenance recorded in
`../LICENSES/HARVESTED.md`. They back golden-file tests; regenerate only by re-harvest.

## Inventory

| Path | Provenance | Used by |
|---|---|---|
| `fomod/testcases/` | Apocrypha `tests/Games/Apocrypha.Games.FOMOD.Tests/TestCases/` (4 unpacked FOMOD projects: SimpleInstaller, ComplexInstaller, WithImages, WithMissingImage) | Phase 4.2 FOMOD engine golden tests |
| `fomod/packed/` | Apocrypha `…/TestCasesPacked/` (16 `.fomod` archives: zip-, 7z-, rar-packed; 5 deliberately-broken projects; 1 non-FOMOD; nested-archive cases) | Phase 0.6 extract corpus gate + Phase 4.2 engine tests |
| `sync-scenarios/*.verified.md` | Apocrypha `tests/Apocrypha.DataModel.Synchronizer.Tests/` snapshot outputs (external changes, file management, reset-to-original, deleted-files-stay-deleted, swapping-loadouts-no-leak, add/disable mods, case-variant conflicts…) | Phase 1.4 scenario suite — these snapshots are the **scenario catalog**; each is translated into a Go golden test before the executor exists |
| `steam/libraryfolders.vdf` | Captured 2026-09-28 from the dev machine (`~/.local/share/Steam`) | Phase 1.1 VDF parser fixture (two libraries, 19 apps) |
| `steam/appmanifest_1070560.acf`, `appmanifest_228980.acf` | Same capture | Phase 1.1 ACF parser fixtures (InstalledDepots shape) |
| `steam/depotcache/1070561_4956520704156364317.manifest` | Same capture; matches appmanifest_1070560's InstalledDepots entry (self-consistent pair), 824 KB, real file entries | Phase 5.5 depot-manifest protobuf parser fixture |
| `steam/depotcache/530760_7737702241375883740.manifest` | Same capture; 135-byte header-only stub | Phase 5.5 edge case: empty manifest |

## Live-environment tests (not fixtures)

The dev machine has a full Steam install (`~/.local/share/Steam` + `/var/tmp/SteamLibrary`
with Skyrim SE-era depots ~10 MB manifests, and a Proton prefix at
`steamapps/compatdata/526870/`). Large-manifest and live-recognition tests run only when
`APOCRYPHA_TEST_STEAM_ROOT` is set (mirrors the reference repo's `RequiresNetworking`
lane-separation discipline: off by default in CI, on locally).

## Notes

- `.fomod` files are plain archives (zip/7z/rar) by convention — sniffing, not extension,
  decides the reader (Phase 0.6 `Sniff`).
- `fomod/packed/Broken-*` fixtures must produce *typed, user-presentable* engine errors,
  not panics (Phase 4.2 negative tests).
- Fixture privacy: steam captures contain local filesystem paths of the dev machine only
  (no account identifiers; `LastOwner` is 0 in appmanifests).
