# G3 beta evidence — premium NXM handoff on No Man's Sky (2026-10-18)

**Status:** PASS for the **premium** lane; the **free-account** acceptance remains
open (the signed-in account is premium). This is the first live
browser → single-instance socket → NXM → download → library → install → apply →
launch → mod-loaded chain.

## Environment

- Host: CachyOS, Linux, Firefox **158.0** (native `/usr/bin/firefox`)
- Apocrypha: `~/.local/bin/apocrypha`, schema **0010**
- Game: **No Man's Sky** (Steam 275850), Proton/Windows depot:
  `/var/tmp/SteamLibrary/steamapps/common/No Man's Sky`
- Installation 1, loadout **1 (Loadout A)**, active
- Nexus account: user **228363060**, **premium** (free lane not exercised)
- xdg handler: `x-scheme-handler/nxm` → `apocrypha.desktop`
- Firefox default profile: `tupl871c.default-release`; `user.js` sets
  `network.protocol-handler.external.nxm=true`,
  `expose.nxm=true`, `warn-external.nxm=false` (native Firefox does not follow
  Chrome's direct xdg-open path)

## Link

- Mod page: `https://www.nexusmods.com/nomanssky/mods/1460` (**Better Rewards**)
- File: **49630**, version **7.06**
- The browser's **Mod Manager Download / Download: Vortex** button produced the
  `nxm://` handoff. (The “Vortex” label is Nexus's generic manager label; the
  link is handled by Apocrypha.)

## Observed chain

1. Firefox handed `nxm://` to `apocrypha-launch`; the running TUI received it
   through the single-instance socket.
2. The premium REST lane resolved `download_link.json`; the 3.5 resumable
   downloader fetched the archive.
3. Ingest produced library item **1**: Better Rewards 7.06, 18,985 bytes,
   archive with `BetterRewardsCombined/…` entries.
4. Library install into Loadout A (group 2) used the corrected NMS loose-file
   installer (D38), not the obsolete `.pak` target.
5. `loadout sync` revision 5 extracted **three** files:
   - `GAMEDATA/MODS/BetterRewardsCombined/GLOBALS/GCGAMEPLAYGLOBALS.GLOBAL.EXML`
   - `GAMEDATA/MODS/BetterRewardsCombined/METADATA/REALITY/TABLES/EXPEDITIONREWARDTABLE.EXML`
   - `GAMEDATA/MODS/BetterRewardsCombined/METADATA/REALITY/TABLES/REWARDTABLE.EXML`
6. `L` in the TUI launched the game through the normal play cycle. The game
   showed its **mod-installed warning**, confirming the loose files were loaded
   (owner-observed).

A later second-terminal sync after the game had exited reported revision 8
(`ingested 1`, `backed_up 1`) — normal post-play ingest, **not** evidence for
P1-5 because `NMS.exe` was no longer running. The same happened after the
multi-mod run (revision 17: `ingested 2`, `backed_up 2`); P1-5 still needs a
check while the game is actually alive.

## Follow-up batch (same session)

Three more NMS loose mods downloaded and applied:

- **JJs Better Ships 5.4** (3 EXML/MBIN under `JJs.Better.Ships.V.5.4/`)
- **Unlockable Expedition Exclusive Techs 7.01** (5 EXML under `Unlockable Expedition Exclusive Techs/`)
- **Faster Scanning 7.0** downloaded but correctly refused: it is a FOMOD with four
  mutually exclusive variants (`fomod/ModuleConfig.xml`); the generic installer
  now refuses FOMOD archives rather than deploying all variants. Phase 4's wizard
  will handle it.

The library holds all four items; three are installed in Loadout A. The owner then
launched NMS with all three and confirmed the mods load (multiple-mod run,
2026-10-18). This is the first multi-mod loose-file beta load.

## Conclusion

The premium end-to-end path works, including the loose-file NMS format. The
remaining G3 acceptance is the **free-account NXM-key lane** (key/`expires`
from the browser handoff) and the still-pending **P1-5** second-terminal
exe-in-use probe while NMS is actually running.
