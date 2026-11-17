# Bannerlord mod list (2026-11-16)

This is the working mod list for Mount & Blade II: Bannerlord on the Steam
install on this machine. It covers the mod set, the load order and the
settings to review in the Mod Configuration Menu. The set mixes Nexus Mods
files with Steam Workshop items.

## Nexus Mods set

| Module directory | Mod | Version |
|---|---|---|
| `Bannerlord.Harmony` | Harmony | v2.4.2.225 |
| `Bannerlord.ButterLib` | ButterLib | v2.11.0 |
| `Bannerlord.UIExtenderEx` | UIExtenderEx | v2.13.2 |
| `Bannerlord.MBOptionScreen` | Mod Configuration Menu v5 | v5.12.1 |
| `ArenaOverhaul` | Arena Overhaul | v1.5.9 |
| `GarrisonDrills` | Garrison Drills | v1.2.0 |
| `IndustrialRevolution` | Industrial Revolution | v1.1.2 |
| `DynaCulture` | DynaCulture | v1.7.2 |
| `VillageFarming` | Village Farming | v1.0.3 |
| `BetterBanditsPlus` | Better Bandits Plus | v5.8.0 |
| `WPS_AttributePerLevel` | [WPS] Attribute Per Level | v1.0.2 |

Versions come from each `SubModule.xml`. Two download names disagree with
their manifest. VillageFarming shows 1.0.5 in the file name but 1.0.3 in
the manifest. Dynaculture shows 1.7.3 in the file name but 1.7.2 in the
manifest. The manifests give these Nexus mod ids: Harmony 2006, ButterLib
2018, UIExtenderEx 2102 and Arena Overhaul 3477.

## Steam Workshop set

| Item | Note |
|---|---|
| Harmony | Same module id as the Nexus Harmony |
| Ben's Armory | |
| Ottoman Empire Weaponry | |
| KoH Armoury | |
| Age of Woe | Needs the War Sails DLC |

Do not enable the Workshop "Harmony" together with the Nexus Harmony. Two
modules with one id conflict at load time. Keep the Workshop copy disabled.

## Load order

Enable the mods in the launcher in this order. The frameworks come first,
because the gameplay mods depend on them.

1. `Bannerlord.Harmony`. It has no dependencies.
2. `Bannerlord.ButterLib`. It needs Harmony.
3. `Bannerlord.UIExtenderEx`. It needs Harmony.
4. `Bannerlord.MBOptionScreen`. It needs Harmony, ButterLib and UIExtenderEx.
5. `ArenaOverhaul`. It needs all four frameworks.
6. `GarrisonDrills`. It needs Mod Configuration Menu.
7. `IndustrialRevolution`. It needs Harmony and Mod Configuration Menu.
8. `DynaCulture`. It needs Harmony.
9. `VillageFarming`. It needs Harmony.
10. `BetterBanditsPlus`. It has no dependencies.
11. `WPS_AttributePerLevel`. It has no dependencies.

Apocrypha enforces this order at the game start. It pins the sorted
module list through the game's `_MODULES_` argument. The game then loads
the modules in this order, even when the launcher shows another one.
Its diagnostics also flag a missing dependency, a dependency that is too
old and an incompatible pair. They also flag one module id that both a
Workshop item and a Nexus mod provide.

## Settings to review in MCM

Open `Options` then `Mod Options` in game. No settings file exists yet, so
both mods run on their defaults today.

Garrison Drills (7 settings):

| Setting | Default | Effect |
|---|---|---|
| Enabled | on | Adds "Train troops" to town and castle menus |
| Gold Cost Multiplier | 1.0 | Scales the gold fee per soldier per pulse |
| XP Multiplier | 1.0 | Scales the XP per soldier per pulse |
| Drill Player Party | on | Drills the troops in your party |
| Also Drill Local Garrison | off | Drills the garrison in your own fief |
| Min Troop Tier | 0 | Drills only troops at this tier and above |
| Max Troop Tier | 10 | Drills only troops at this tier and below |

The drill levels cost 5, 20 and 40 gold per soldier for 10, 30 and 50 XP
every 6 hours. Drills stop when you run out of gold.

Arena Overhaul (key settings, defaults from the mod):

| Setting | Default |
|---|---|
| Team Practice mode | on |
| Parry Practice and Team Practice fees | 200 each |
| Weapon pick fee | 10 per weapon tier |
| Expansive Practice participants | 90 |
| AI teams (Arena Practice / Team Practice) | 0 / 4 |
| XP rate (Arena / Expansive / Team) | 16.5% / 33.3% / 33.3% |
| Last fighter standing (Arena / Expansive) | 250 / 500 |
| Last team standing | 1000 |
| Expansive champion prize mode | Additive |
| Tournament prize scaling with renown | on |
| Max wager per round | 500 |
| Practice equipment | Practice Clothes |

## Install state

The 11 Nexus mods are installed in the game's `Modules` directory. They were
copied there on 2026-11-16 from the Vortex staging directory at
`~/.config/@vortex/main/mountandblade2bannerlord/mods`. An older copy of the
game on the external drive at `/mnt/17b46faa-…/SteamLibrary` holds a
different mod set and is not in use.

Do not run Steam's "Verify integrity" on Bannerlord. It deletes the mod
files from `Modules`, because Steam did not install them.

## What was not checked

- The game was not started, so the load order and the MCM settings are not
  confirmed in game yet.
- The exact game version is unknown. The mod files target game 1.3.15 to
  1.4.6.
- Save compatibility was not checked. The current saves predate the mods.
