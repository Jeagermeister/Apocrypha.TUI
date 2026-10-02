# 06 — Library (Mods) — Apocrypha.TUI Wireframe

> Screen `scrLibrary` (libTab 0 · Mods) · Production: backlog 2.4 · package `internal/ui/screens/library` (Plan 02 §4)
> Spec: Analysis 03 §a pages table — Library (p39) · §b6 install flow · Plan 02 §4 "Library" row · Decisions: D-UI-1, D-UI-2, D-UI-8, D-UI-9, D-UI-13 · frozen against mockup `b6dfeb2`

## Purpose
Cross-game table of every library item (nexus / thunderstore / local sources) with combinable cycle-key filters
and the always-visible options line, non-default values accent-highlighted (D-UI-9); Enter opens the mod-detail dialog that routes installs. C# parity: LibraryPage Mods tab (`LibraryViewModel.cs`, 1,461 lines — Analysis 03 §a p39): the 6-provider tree grid becomes a flat table, the toolbar search becomes `/`.

## Entry points
- Sidebar MENU ▸ Library (shapes B/C) — opens on this tab (`libTab 0`); palette: "Go to Library" (ctrl+P)
- `→` switches to the Collections sub-tab (doc 07); Enter on a row opens the detail dialog — FOMOD-flagged mods continue in the FOMOD wizard (doc 17)

## Reference frame — shape C hybrid · standard · dark · 118×30
```text
Apocrypha   Library                                                                                 3 games · 24 items
──────────────────────────────────────────────────────────────────────────────────────────────────────────────────────
╭────────────────────────────╮  Library                                                                     24 items  
│ MENU                       │     Mods  Collections  · ←→ tab   game: All · installed: all · sort: game              
│ ▸ Home                     │                                                                                        
│   Games                    │    NAME                               VERSION         SIZE  SOURCE          INSTALLED  
│   Library                  │  ▸ Unofficial Fallout 4 Patch         2.1.3       18 MB     nexus        1 loadout     
│   Downloads                │    Workshop Framework                 3.2         2 MB      nexus        1 loadout     
│ GAMES                      │    AWKCR                              8.1         25 MB     nexus        —             
│   Skyrim Special Editi… ●  │    F4SE                               0.6.23      1 MB      local        1 loadout     
│     Vanilla+            ✓  │    BepInEx Pack                       5.4.2100    6 MB      thundersto…  1 loadout     
│     Modded Madness         │    LethalLib                          0.14.0      500 KB    thundersto…  1 loadout     
│     Testing                │    TooManyEmotes                      2.1.2       3 MB      thundersto…  1 loadout     
│   Fallout 4             ●  │    BiggerLobby                        1.4.3       200 KB    thundersto…  —             
│   Lethal Company        ●  │    Unofficial Skyrim Special Editio…  4.2.6a      12 MB     nexus        2 loadouts    
│ SYSTEM                     │    SkyUI                              5.2         4 MB      nexus        2 loadouts    
│   Settings                 │    SKSE64                             2.2.6       900 KB    local        2 loadouts    
│                            │    Static Mesh Improvement Mod        3.1         45 MB     nexus        1 loadout     
│                            │    Alternate Start - Live Another L…  4.1.4       1 MB      nexus        1 loadout     
│                            │    Immersive Citizens - AI Overhaul   0.4.2       6 MB      nexus        —             
│                            │    A Quality World Map                8.4         8 MB      nexus        1 loadout     
│                            │    Relationship Dialogue Overhaul     1.2         200 KB    nexus        1 loadout     
│                            │    Cutting Room Floor                 2.0.4       400 KB    nexus        1 loadout     
│                            │    Ordinator - Perks of Skyrim        9.3.1       15 MB     nexus        —             
│                            │    Apocalypse - Magic of Skyrim       9.3         10 MB     nexus        —             
│                            │    Campfire - Complete Camping Syst…  1.9         3 MB      nexus        1 loadout     
│                            │    Frostfall - Hypothermia Camping …  3.3         5 MB      nexus        1 loadout     
╰────────────────────────────╯                                                                                        
 ⇣ 1 active · 45% · 3.2 MB/s │ ⚡ Jaeger (premium)                            rl 180/200 · C hybrid · standard · dark 
 enter details · ←→ mods/collections · g game · i installed · o sort · / filter · e F1 help · ctrl+P palette · q quit 
```
### Wide reference — 140×32 (sidebar + GAME column)
```text
Apocrypha   Library                                                                                                       3 games · 24 items
────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────
╭────────────────────────────╮  Library                                                                                           24 items  
│ MENU                       │     Mods  Collections  · ←→ tab   game: All · installed: all · sort: game                                    
│ ▸ Home                     │                                                                                                              
│   Games                    │    NAME                                      GAME           VERSION         SIZE  SOURCE          INSTALLED  
│   Library                  │  ▸ Unofficial Fallout 4 Patch                Fallout 4      2.1.3       18 MB     nexus        1 loadout     
│   Downloads                │    Workshop Framework                        Fallout 4      3.2         2 MB      nexus        1 loadout     
│ GAMES                      │    AWKCR                                     Fallout 4      8.1         25 MB     nexus        —             
│   Skyrim Special Editi… ●  │    F4SE                                      Fallout 4      0.6.23      1 MB      local        1 loadout     
│     Vanilla+            ✓  │    BepInEx Pack                              Lethal Compa…  5.4.2100    6 MB      thundersto…  1 loadout     
│     Modded Madness         │    LethalLib                                 Lethal Compa…  0.14.0      500 KB    thundersto…  1 loadout     
│     Testing                │    TooManyEmotes                             Lethal Compa…  2.1.2       3 MB      thundersto…  1 loadout     
│   Fallout 4             ●  │    BiggerLobby                               Lethal Compa…  1.4.3       200 KB    thundersto…  —             
│   Lethal Company        ●  │    Unofficial Skyrim Special Edition Patch   Skyrim SE      4.2.6a      12 MB     nexus        2 loadouts    
│ SYSTEM                     │    SkyUI                                     Skyrim SE      5.2         4 MB      nexus        2 loadouts    
│   Settings                 │    SKSE64                                    Skyrim SE      2.2.6       900 KB    local        2 loadouts    
│                            │    Static Mesh Improvement Mod               Skyrim SE      3.1         45 MB     nexus        1 loadout     
│                            │    Alternate Start - Live Another Life       Skyrim SE      4.1.4       1 MB      nexus        1 loadout     
│                            │    Immersive Citizens - AI Overhaul          Skyrim SE      0.4.2       6 MB      nexus        —             
│                            │    A Quality World Map                       Skyrim SE      8.4         8 MB      nexus        1 loadout     
│                            │    Relationship Dialogue Overhaul            Skyrim SE      1.2         200 KB    nexus        1 loadout     
│                            │    Cutting Room Floor                        Skyrim SE      2.0.4       400 KB    nexus        1 loadout     
│                            │    Ordinator - Perks of Skyrim               Skyrim SE      9.3.1       15 MB     nexus        —             
│                            │    Apocalypse - Magic of Skyrim              Skyrim SE      9.3         10 MB     nexus        —             
│                            │    Campfire - Complete Camping System        Skyrim SE      1.9         3 MB      nexus        1 loadout     
│                            │    Frostfall - Hypothermia Camping Survival  Skyrim SE      3.3         5 MB      nexus        1 loadout     
│                            │    Trade and Barter                          Skyrim SE      5.3         300 KB    nexus        —             
│                            │    FNIS Behavior                             Skyrim SE      7.6         2 MB      nexus        1 loadout     
╰────────────────────────────╯                                                                                                              
 ⇣ 1 active · 45% · 3.2 MB/s │ ⚡ Jaeger (premium)                                                  rl 180/200 · C hybrid · standard · dark 
 enter details · ←→ mods/collections · g game · i installed · o sort · / filter · esc back                F1 help · ctrl+P palette · q quit 
```
### Minimum frame — 80×24 (sidebar auto-collapsed · GAME column dropped · D-UI-13)
```text
Apocrypha   Library                                           3 games · 24 items
────────────────────────────────────────────────────────────────────────────────
  Library                                                             24 items  
     Mods  Collections  · ←→ tab   game: All · installed: all · sort: game      
                                                                                
    NAME                       VERSION         SIZE  SOURCE          INSTALLED  
  ▸ Unofficial Fallout 4 Pat…  2.1.3       18 MB     nexus        1 loadout     
    Workshop Framework         3.2         2 MB      nexus        1 loadout     
    AWKCR                      8.1         25 MB     nexus        —             
    F4SE                       0.6.23      1 MB      local        1 loadout     
    BepInEx Pack               5.4.2100    6 MB      thundersto…  1 loadout     
    LethalLib                  0.14.0      500 KB    thundersto…  1 loadout     
    TooManyEmotes              2.1.2       3 MB      thundersto…  1 loadout     
    BiggerLobby                1.4.3       200 KB    thundersto…  —             
    Unofficial Skyrim Specia…  4.2.6a      12 MB     nexus        2 loadouts    
    SkyUI                      5.2         4 MB      nexus        2 loadouts    
    SKSE64                     2.2.6       900 KB    local        2 loadouts    
    Static Mesh Improvement …  3.1         45 MB     nexus        1 loadout     
    Alternate Start - Live A…  4.1.4       1 MB      nexus        1 loadout     
    Immersive Citizens - AI …  0.4.2       6 MB      nexus        —             
    A Quality World Map        8.4         8 MB      nexus        1 loadout     
                                                                                
 ⇣ 1 active · 45% · 3.2 MB/s │ ⚡ Jaeger (premium)   C hybrid · standard · dark 
 enter details · ←→ mods/collections · g game F1 help · ctrl+P palette · q quit 
```
### Mod-detail dialog — Enter on the selected row
```text
Apocrypha   Library                                                                                 3 games · 24 items
──────────────────────────────────────────────────────────────────────────────────────────────────────────────────────
╭────────────────────────────╮  Library                                                                     24 items  
│ MENU                       │     Mods  Collections  · ←→ tab   game: All · installed: all · sort: game              
│ ▸ Home                     │                                                                                        
│   Games                    │    NAME                               VERSION         SIZE  SOURCE          INSTALLED  
│   Library                  │  ▸ Unofficial Fallout 4 Patch         2.1.3       18 MB     nexus        1 loadout     
│   Downloads              ╭──────────────────────────────────────────────────────────────╮nexus        1 loadout     
│ GAMES                    │                                                              │nexus        —             
│   Skyrim Special Editi… ●│  Unofficial Fallout 4 Patch                                  │local        1 loadout     
│     Vanilla+            ✓│                                                              │thundersto…  1 loadout     
│     Modded Madness       │    Fallout 4 · version 2.1.3 · 18 MB · source: nexus         │thundersto…  1 loadout     
│     Testing              │                                                              │thundersto…  1 loadout     
│   Fallout 4             ●│    Comprehensive bugfix compilation for the Commonwealth.    │thundersto…  —             
│   Lethal Company        ●│                                                              │nexus        2 loadouts    
│ SYSTEM                   │    Installed in 1 loadouts                                   │nexus        2 loadouts    
│   Settings               │    Standard archive — installs as-is                         │local        2 loadouts    
│                          │                                                              │nexus        1 loadout     
│                          │                                      [ Close ]  [ Install ]  │nexus        1 loadout     
│                          │                                                              │nexus        —             
│                          │  tab move · enter confirm · esc cancel                       │nexus        1 loadout     
│                          │                                                              │nexus        1 loadout     
│                          ╰──────────────────────────────────────────────────────────────╯nexus        1 loadout     
│                            │    Ordinator - Perks of Skyrim        9.3.1       15 MB     nexus        —             
│                            │    Apocalypse - Magic of Skyrim       9.3         10 MB     nexus        —             
│                            │    Campfire - Complete Camping Syst…  1.9         3 MB      nexus        1 loadout     
│                            │    Frostfall - Hypothermia Camping …  3.3         5 MB      nexus        1 loadout     
╰────────────────────────────╯                                                                                        
 ⇣ 1 active · 45% · 3.2 MB/s │ ⚡ Jaeger (premium)                            rl 180/200 · C hybrid · standard · dark 
 enter details · ←→ mods/collections · g game · i installed · o sort · / filter · e F1 help · ctrl+P palette · q quit 
```

## Keys
| Key | Action |
|---|---|
| ↑ ↓ · pgup pgdn · home end | move · page (height−10) · first/last row — `hjkl` silent aliases (D-UI-1) |
| enter | mod-detail dialog for the selected row (`activate` → `modDetailDialog`) |
| ← → | sub-tab: Mods ↔ Collections (doc 07); resets cursor + scroll |
| g · i · o | cycle options (D-UI-9, combinable; guarded to this sub-tab since `5b957ed`): game All ▸ each library game ▸ All · installed all ▸ installed ▸ not installed · sort game ▸ name ▸ size (biggest first) ▸ source |
| / | free-text filter — lowercased substring match over game+name+version+source, live re-filter per keystroke; enter done · esc clear+exit · backspace deletes; cmd bar reads "type filter · enter done · esc clear" while typing |
| esc · tab · mouse | esc: clear committed filter ▸ else back (pop) ▸ else focus sidebar ("esc back" is advertised whenever the sidebar is visible — truncated to "· e" at 118, D-UI-8); tab / shift+tab: sidebar ↔ content; click select · click-again open · wheel scroll (D-UI-1) |
| detail dialog: tab · ←→ · enter · esc | cycle/choose button · confirm (default = Install) · close. Install: FOMOD-flagged → FOMOD wizard (doc 17); standard → queues install when a loadout context exists, else "! No loadout context" toast |
| F1 / ? · ctrl+P · ctrl+J · ctrl+L · q | global: help · palette · jobs · messages · quit (D-UI-11) |

## States
- **empty**: "(nothing here yet)" (`renderRows`) — also when filters match zero rows; title meta reads "N items", or "N of M items" whenever any filter is active.
- **narrow (D-UI-13)**: sidebar auto-collapses <110 (minimum frame); GAME column drops below 96 **content** cols — absent at 118 hybrid, present at 140 (wide frame); the tabs+options line truncates inside its budget (`libTabsLine` budgets the tab prefix before truncating, `0806a3b`) so it is cleanly cut — never wrapped — even with all filters active; cmd-bar left hints truncate before the global trio (D-UI-8 — visible even at 118: "… / filter · e"); status right segments yield ("rl 180/200" drops first, D-UI-3); below 80×24 the polite too-small message replaces the UI.
- **error**: no error state rendered in the mockup; production surfaces source/update-check failures as toasts + `ctrl+L` message-log entries (event bus, Plan 02 §4); install without loadout context → "! No loadout context — open a loadout first" toast (verified `modDetailDialog`).

## Production notes
- Services per Plan 02 §4 screen map: `library, sources` (phase 3) — rows from library-store queries; version/update state from source clients per item source (nexus / thunderstore / local; modio later). Mockup fakes: static 24-item `fakeLibrary()`, Install = toast, static detail body, precomputed "Installed in N loadouts".
- The ≥96 GAME-column gate applies to the **content box** (terminal width − 30 sidebar − 2×2 padding): 84 cols at 118 → dropped (reference frame); 106 at 140 → shown (wide frame). Production shape C shows GAME only at ≥130 terminal cols with sidebar, or ≥100 with the sidebar collapsed (`ctrl+B` / auto <110). The dialog dump opens the highlighted row's mod since `5b957ed` — frame is self-consistent.
- C# toolbar actions not yet bound (add from drive/link, Update All, item delete — Analysis 03 §b11/§b15/§b16): production adds palette commands + plain path prompts; delete confirms reuse the dialog primitive (D-UI-2).
- Cross-refs: doc 07 (Collections tab) · doc 08 (Collection Detail) · doc 09 (queued installs feed Downloads) · doc 17 (FOMOD wizard).
