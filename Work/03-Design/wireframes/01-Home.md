# 01 — Home — Apocrypha.TUI Wireframe

> Screen `scr0` · Production: backlog 2.4 · package `internal/ui/screens/home` (Plan 02 §4)
> Spec: Analysis 03 §a (Home Dashboard page; Spine → Home) · §e (dashboard reduced to a simple recent-games list) · Plan 02 §4 (Home row → store queries) · Decisions: D-UI-1, D-UI-3, D-UI-4, D-UI-5, D-UI-8, D-UI-11, D-UI-13

## Purpose
Landing screen and stack root: JUMP BACK IN list of the first three managed games (applied loadout + last-applied per game) and a RECENT ACTIVITY feed (severity-colored icon, text, relative age).
C# parity analog: Home Dashboard page (`Pages/HomeDashboard/` — "Jump back in" tiles + 20-item activity feed derived from MnemonicDB, Analysis 03 §a), with the tile design consciously reduced to plain lists per Analysis 03 §e.

## Entry points
- Boot screen — the navigation stack roots at Home (`newModel` seeds `scrHome`); `esc` from any depth unwinds back here.
- Sidebar MENU → Home (visible ≥110 cols, D-UI-5) · palette ctrl+P → "Go to Home".
- Mouse: click a game row selects, click again opens it (D-UI-1).

## Reference frame — shape C hybrid · standard · dark · 118×30
```text
Apocrypha   Home                                                                                    3 games · 24 items
──────────────────────────────────────────────────────────────────────────────────────────────────────────────────────
╭────────────────────────────╮  Home                                              3 games managed · 24 library items  
│ MENU                       │                                                                                        
│ ▸ Home                     │  JUMP BACK IN                                                                          
│   Games                    │  ▸ Skyrim Special Edition                Vanilla+ · applied 2 minutes ago              
│   Library                  │    Fallout 4                             Wasteland Reborn · applied 3 days ago         
│   Downloads                │    Lethal Company                        Modded · applied 1 week ago                   
│ GAMES                      │                                                                                        
│   Skyrim Special Editi… ●  │  RECENT ACTIVITY                                                                       
│     Vanilla+            ✓  │    ✓ Applied Vanilla+ to Skyrim SE (rev 42)                                    2m ago  
│     Modded Madness         │    ✓ Installed SkyUI 5.2 → Vanilla+                                           14m ago  
│     Testing                │    ⇣ Downloaded SKSE64 2.2.6                                                   1h ago  
│   Fallout 4             ●  │    + Managed Fallout 4                                                         3h ago  
│   Lethal Company        ●  │    ! Frostfall.esp missing master Campfire.esm                                 5h ago  
│ SYSTEM                     │    ✓ Applied Wasteland Reborn to Fallout 4 (rev 33)                            3d ago  
│   Settings                 │                                                                                        
│                            │                                                                                        
│                            │                                                                                        
│                            │                                                                                        
│                            │                                                                                        
│                            │                                                                                        
│                            │                                                                                        
│                            │                                                                                        
│                            │                                                                                        
│                            │                                                                                        
│                            │                                                                                        
╰────────────────────────────╯                                                                                        
 ⇣ 1 active · 45% · 3.2 MB/s │ ⚡ Jaeger (premium)                            rl 180/200 · C hybrid · standard · dark 
 enter open game · esc back                                                         F1 help · ctrl+P palette · q quit 
```

### Minimum frame — 80×24 (sidebar auto-collapsed, D-UI-13)
```text
Apocrypha   Home                                              3 games · 24 items
────────────────────────────────────────────────────────────────────────────────
  Home                                      3 games managed · 24 library items  
                                                                                
  JUMP BACK IN                                                                  
  ▸ Skyrim Special Edition        Vanilla+ · applied 2 minutes ago              
    Fallout 4                     Wasteland Reborn · applied 3 days ago         
    Lethal Company                Modded · applied 1 week ago                   
                                                                                
  RECENT ACTIVITY                                                               
    ✓ Applied Vanilla+ to Skyrim SE (rev 42)                            2m ago  
    ✓ Installed SkyUI 5.2 → Vanilla+                                   14m ago  
    ⇣ Downloaded SKSE64 2.2.6                                           1h ago  
    + Managed Fallout 4                                                 3h ago  
    ! Frostfall.esp missing master Campfire.esm                         5h ago  
    ✓ Applied Wasteland Reborn to Fallout 4 (rev 33)                    3d ago  
                                                                                
                                                                                
                                                                                
                                                                                
                                                                                
                                                                                
 ⇣ 1 active · 45% · 3.2 MB/s │ ⚡ Jaeger (premium)   C hybrid · standard · dark 
 enter open game                              F1 help · ctrl+P palette · q quit 
```

## Keys
| Key | Action |
|---|---|
| ↑ ↓ | move in JUMP BACK IN (hjkl bound silently, D-UI-1) |
| pgup pgdn · home end | page · first/last row (`screenKey`) |
| enter | open selected game → Game Loadouts screen (doc 03) |
| esc | at root: focus sidebar when visible — advertised as `esc back` in the reference frame; else no-op (nothing to pop) |
| tab / shift+tab | sidebar ↔ content focus (when sidebar visible, D-UI-5) |
| ctrl+B | collapse/expand sidebar manually (shapes B/C) |
| click · click again · wheel | select row · open · scroll (D-UI-1; ignored while a modal is open) |
| F1 or ? · ctrl+P · ctrl+J · ctrl+L · q | help sheet · palette · jobs panel · message log · quit (D-UI-8/D-UI-11) |
| F6 · F7 · F8 | theme/density/shape cycling — mockup review toggles only (production theme via Settings/palette, D-UI-7) |

## States
- **empty**: no managed games → JUMP BACK IN renders `(nothing here yet)` (`renderRows` fallback); an empty event log leaves RECENT ACTIVITY as a bare section head. Both lists are store queries in production — the empty feed must render, not the fake six rows.
- **narrow (D-UI-13)**: the reference frame shows the persistent sidebar (≥110 cols, D-UI-5): MENU section, GAMES tree with `●` applied-game and `✓` applied-loadout badges, SYSTEM; below 110 cols it auto-collapses to the stack chrome of the 80×24 frame, where the status line drops the `rl 180/200` rate-budget segment first, keeping the look-indicator (D-UI-3: right side yields first); below 80×24 a full-screen "Apocrypha needs at least 80×24" message replaces the UI (D-UI-4).
- **error**: activity icons carry severity (`!` warn-colored, e.g. the missing-master diagnostic row); a toast temporarily replaces the first status segment (toast ▸ jobs priority, D-UI-3) and auto-clears after ~2.6 s.

## Production notes
- Plan 02 §4 map: Home (recent games/activity) · phase 2 · consumes **store queries** only. Jump list = managed games + applied-loadout bookkeeping (`installations.last_synced_loadout_id/last_synced_rev`, Plan 02 §2); activity feed = journal/event-store projection (C#: derived from MnemonicDB).
- Status-line segments wire to real services: jobs = `internal/jobs` monitor via the 2.3 bridge (`⇣ idle` when none active); login = `sources/nexus` auth (3.1–3.2); `rl 180/200` = Nexus `x-rl-*` rate budget (3.4). The look-indicator (`C hybrid · standard · dark`) is mockup-only (D-UI-3); F6/F7/F8 do not ship as F-keys.
- Mockup fakes: all rows and relative times (`fakeGames`/`fakeActivity` in fake.go); the enter-navigation is real (pushes doc 03) and carries over to the production shell router (2.2).
- Cross-refs: enter → doc 03 (Game Loadouts); manage/unmanage live on doc 02 (Games).
