# internal/installer — install chain notes

`ChainForGame` (`installer.go`) builds the chain in order: `Fomod` (only when the caller
has a wizard selection or preset) → `BepInExLoader` → `BepInExPlugin` (BepInEx-family
games) → `Generic` pattern-match fallback. Each attempt runs in its own SAVEPOINT; an
installer that returns `NotSupported` is rolled back and the next one is tried, so the
first to succeed wins.

## FOMOD

- An archive with `fomod/ModuleConfig.xml` must **never** fall through to `Generic`
  (it refuses with `NotSupported`): it holds mutually exclusive variants, and installing
  the whole tree is wrong. Keep that refusal in any new installer path.
- Parsing and evaluation live in `internal/games/fomod` (UTF-16 ModuleConfig, flags,
  conditional installs, presets).
- Presets are stored per (library item, loadout) with a NULL-loadout library default
  (`internal/store/fomodchoices`, migration 0011, D43). Reinstall/update replay them in
  `internal/app/services.go`. A FOMOD with no recorded preset stays **refused** on
  reinstall — never fall back to the module's defaults.

## BepInEx

- Loader packs — `winhttp.dll` + `doorstop_config.ini` at the archive root and
  `BepInEx/core/BepInEx.Preloader.dll` — install at the **game root** (`bepinex.go`).
- Ordinary plugins route under `BepInEx/plugins`; trees that already carry
  `BepInEx/config/…`, `BepInEx/plugins/…` keep their paths (`bepinex_plugins.go`).
  Per-game rules come from the harvested 210-game registry (D42).
- Under Proton the prefix needs `"winhttp"="native,builtin"` in `user.reg`
  (`internal/platform/linux/wine.go`, `EnsureWinhttpOverride`) or the loader never runs.
