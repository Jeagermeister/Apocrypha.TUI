# BepInEx / Subnautica live verification (2026-10-18)

**Status:** PASS — loader injected, game launched, and a plugin loaded.

This closes the Subnautica BepInEx loader/routing failure: the BepInEx pack was
being installed under `BepInEx/plugins`, so `winhttp.dll` and
`doorstop_config.ini` never ran from the game root. The owner then launched
Subnautica with the repaired pack and confirmed the **Map** mod loaded in-game.

## Environment

- Host: CachyOS, Linux
- Game: **Subnautica** (Steam 264710), Proton/Windows depot:
  `/var/tmp/SteamLibrary/steamapps/common/Subnautica`
- Proton prefix: `/var/tmp/SteamLibrary/steamapps/compatdata/264710/pfx`
- Installation **2**, loadout **2 (Loadout A)**, active
- Apocrypha at merge `a3760e9` (schema 0010)
- Relevant library items:
  - **5** — Tobey's BepInEx Pack for Subnautica `5.4.23-pack.3.1.1`
  - **6** — Map `1.5.12`
  - **7** — EasyCraft `1.1.6`

## Failure

The pack was installed with its archive root under the BepInEx plugin target:

```text
BepInEx/plugins/BepInEx/core/BepInEx.Preloader.dll
BepInEx/plugins/winhttp.dll
BepInEx/plugins/doorstop_config.ini
```

Doorstop must sit next to `Subnautica.exe` at the game root. With the loader
nested, the game started normally but no plugins were injected.

## Fix

1. Added a **BepInEx loader installer** that recognizes the pack layout
   (`winhttp.dll` + `doorstop_config.ini` + `BepInEx/core/BepInEx.Preloader.dll`)
   and installs those files at the game root. Ordinary plugin archives continue
   to route to `BepInEx/plugins`.
2. Added `apocrypha library reinstall` to remove the item's old linked group in
   a loadout and run the installer chain again without deleting the library item.
3. Repaired the existing installation:

```sh
apocrypha library reinstall 5 --loadout 2 --apply
# reinstalled library item 5 into loadout 2 (group 11, installer bepinex-loader);
# applied — 38 extracted, 38 deleted, 0 ingested, 0 backed up
```

4. Added a backed-up, atomic Wine `user.reg` patcher for the Proton DLL
   override. A dry-run launch reported:

```text
launch note: enabled winhttp DLL override for BepInEx
```

The override now reads:

```text
"winhttp"="native,builtin"
```

Original prefix registry backup:

```text
/var/tmp/SteamLibrary/steamapps/compatdata/264710/pfx/user.reg.apocrypha.bak
```

## Verified layout

```text
OK   winhttp.dll
OK   doorstop_config.ini
OK   BepInEx/core/BepInEx.Preloader.dll
OK   BepInEx/plugins/EasyCraft.dll
OK   BepInEx/plugins/SubnauticaMap.dll
```

The old nested `BepInEx/plugins/BepInEx/...` loader copy is gone.

## Live result

Owner launched Subnautica through the normal managed launch path after the
repair. The game started, BepInEx ran, and the **Map** mod loaded in-game
(owner-observed). This is the first live BepInEx plugin load for Apocrypha.

## What this proves

- loader-pack routing at the game root
- Doorstop/`winhttp.dll` injection under Proton
- the per-prefix `winhttp=native,builtin` override
- plugin discovery from `BepInEx/plugins`
- the managed launch path after a loadout apply

## Remaining 5.2 work

- ecosystem-schema-driven game registry / Nexus id map
- protontricks detection and command wrapping for prefixes that cannot be
  patched directly
- richer plugin install rules beyond the current `BepInEx/plugins` target
- capture a `BepInEx/LogOutput.log` excerpt as a reusable fixture

## Navigation note

Sidebar/navigation refinements are intentionally **deferred**. The current
shape-C rail and ctrl+B toggle remain the baseline; the owner wants more time
with the app before revisiting navigation structure.
