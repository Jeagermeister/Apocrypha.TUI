# Bannerlord mod list (2026-11-16, updated 2026-11-17)

This is the working mod list for Mount & Blade II: Bannerlord on the Steam
install on this machine. It covers the mod set, the load order and the
settings to review in the Mod Configuration Menu. The set mixes Nexus Mods
files with Steam Workshop items.

## Nexus Mods set

| Module directory | Mod | Version |
|---|---|---|
| `Bannerlord.Harmony` | Harmony | v2.4.2.225 |
| `Bannerlord.ButterLib` | ButterLib | v2.12.0 |
| `Bannerlord.UIExtenderEx` | UIExtenderEx | v3.0.3 |
| `Bannerlord.MBOptionScreen` | Mod Configuration Menu v5 | v5.13.1 |
| `ArenaOverhaulRedux` | Arena Overhaul Redux | v1.5.7.0 |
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
2018, UIExtenderEx 2102 and Arena Overhaul Redux 11459.

Redux replaced the old Arena Overhaul (3477). That upload stopped at game
1.2.x builds.

## Steam Workshop set

All Workshop items were unsubscribed on 2026-11-17. The
`workshop/content/261550` directory is empty and the launcher lists only
the Nexus set. The rule below stays for the future.

Do not enable a Workshop copy of a mod next to its Nexus copy. Two modules
with one id conflict at load time. The Workshop "Harmony" caused exactly
this on 2026-11-16.

## Load order

Enable the mods in the launcher in this order. The frameworks come first,
because the gameplay mods depend on them.

1. `Bannerlord.Harmony`. It has no dependencies.
2. `Bannerlord.ButterLib`. It needs Harmony.
3. `Bannerlord.UIExtenderEx`. It needs Harmony.
4. `Bannerlord.MBOptionScreen`. It needs Harmony, ButterLib and UIExtenderEx.
5. `ArenaOverhaulRedux`. It needs Harmony, ButterLib and UIExtenderEx.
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
Workshop item and a Nexus mod provide. They also flag a mod whose
binaries target another game version than the installed one.

## Settings to review in MCM

Open `Options` then `Mod Options` in game.

Values changed on 2026-11-17 (in the settings JSON, not the MCM screen):

- All 19 gold reward values of Arena Overhaul Redux are 25000. These are
  the five valor tiers of each practice mode, each champion prize and the
  tournament gold per round.
- Team tournaments are on. They crashed the old 1.4.5 build on game 1.5.7.
  The Redux 1.5.7 build fixes that.
- Tournament hosting is free. It has no affiliation limit and no per-town
  cooldown. One tournament per town at a time is a mod rule, not a setting.
- New Redux features run on their defaults. Tournament injuries are on.
  The yearly Grand Tournament and kingdom tournaments are on.

Warning: the MCM sliders for these values cap at 2500, and the hosting
gold slider floors at 500. Do not touch those sliders. A save from the
mod options screen can clamp 25000 back to 2500. Change values in the
settings JSON instead:
`Configs/ModSettings/Global/Arena Overhaul Redux/ArenaOverhaulRedux.json`
under the Proton prefix.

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

On 2026-11-17 the framework stack and the arena mod moved to the game
1.5.7 builds. The four old module directories are in
`~/.local/share/apocrypha-backups/bannerlord-20261117-modules`. The Nexus
archives for the new builds are in the Vortex downloads cache.

Do not run Steam's "Verify integrity" on Bannerlord. It deletes the mod
files from `Modules`, because Steam did not install them.

## Run status

Checked in game on 2026-11-17 after the update. Team tournaments work
again. The trade, recruitment and arena screens are stable through long
sessions. Tournament hosting works with free costs.

Note: the UIExtenderEx "Game Prefabs" submodule is disabled since
2026-11-17. Its tutorial screen code crashed the trade screen. Re-enable
it after a UIExtenderEx update that fixes the code generator.

Still not checked:

- The six gameplay mods still target game 1.3.15 to 1.4.6. They can
  misbehave in quiet ways on game 1.5.7. Watch the ones that matter.
- Redux is a new module id (`ArenaOverhaulRedux`). Arena Overhaul state
  in old saves does not carry over.
