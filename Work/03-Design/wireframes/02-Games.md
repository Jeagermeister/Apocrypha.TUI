# 02 — Games — Apocrypha.TUI Wireframe

> Screen `scr1` · Production: backlog 2.4 · package `internal/ui/screens/games` (Plan 02 §4)
> Spec: Analysis 03 §a (My Games page — detected installs, Manage/View/Remove) · §b3 (manage flow) · §b4 (unmanage flow) · Plan 02 §4 (Games row → detect, loadout, sync) · Decisions: D-UI-1, D-UI-2, D-UI-3, D-UI-4, D-UI-8, D-UI-13

## Purpose
Detected-games grid: every located installation — managed or not — with store, loadout count, status (`● managed` ok-colored / `detected` warn-colored) and install path; the entry point for managing (adopting) and unmanaging games.
C# parity analog: My Games page (`Pages/MyGames/MyGamesViewModel.cs` — `IGameRegistry.LocateGameInstallations()` filtered by supported-game settings, Manage/View/Remove per game, Analysis 03 §a).

## Entry points
- Sidebar MENU → Games (D-UI-5) · palette ctrl+P → "Go to Games".
- The unmanage confirm returns the stack here (`gotoRoot(scrGames)` on confirm).
- enter on a managed row drills into doc 03 (Game Loadouts); the palette also offers per-game "Open <game> — loadouts" items.

## Reference frame — shape C hybrid · standard · dark · 118×30
```text
Apocrypha   Games                                                                                   3 games · 24 items
──────────────────────────────────────────────────────────────────────────────────────────────────────────────────────
╭────────────────────────────╮  Games                                                         4 detected · 3 managed  
│ MENU                       │                                                                                        
│ ▸ Home                     │    NAME        STORE   LOADOUTS  STATUS        PATH                                    
│   Games                    │  ▸ Skyrim Sp…  steam   3         ● managed     ~/.local/share/Steam/steamapps/common/  
│   Library                  │    Fallout 4   steam   2         ● managed     ~/.local/share/Steam/steamapps/common/  
│   Downloads                │    Lethal Co…  steam   1         ● managed     ~/.local/share/Steam/steamapps/common/  
│ GAMES                      │    Baldur's …  steam   —         detected      ~/.local/share/Steam/steamapps/common/  
│   Skyrim Special Editi… ●  │                                                                                        
│     Vanilla+            ✓  │                                                                                        
│     Modded Madness         │                                                                                        
│     Testing                │                                                                                        
│   Fallout 4             ●  │                                                                                        
│   Lethal Company        ●  │                                                                                        
│ SYSTEM                     │                                                                                        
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
 enter open/manage · x unmanage · esc back                                          F1 help · ctrl+P palette · q quit 
```

## Keys
| Key | Action |
|---|---|
| ↑ ↓ · pgup pgdn · home end | move/page the grid (hjkl silent, D-UI-1) |
| enter | managed row → open Loadouts screen (doc 03); detected-only row → **Manage dialog** ("Creates an initial loadout and indexes the game folder." + path; Cancel/Manage, default Manage) |
| x | managed row → **Unmanage dialog** (danger-styled button; "Game files on disk are NOT touched; library archives are kept."; default Cancel); unmanaged row → warn toast `! <game> is not managed` |
| esc | back / focus sidebar when visible — advertised as `esc back` in the reference frame; no-op at root with no sidebar |
| tab · ctrl+B | sidebar ↔ content focus · manual sidebar collapse (D-UI-5) |
| click · click again · wheel | select row · open (= enter) · scroll (D-UI-1) |
| F1 or ? · ctrl+P · ctrl+J · ctrl+L · q | help · palette · jobs · message log · quit (D-UI-8/D-UI-11) |

Dialog keys (both dialogs use the D-UI-2 primitive): tab cycles buttons · ←→/↑↓ choose · enter confirms · esc cancels.

## States
- **empty**: no detected installs → `(nothing here yet)`. Production detection is the `internal/games/detect` Steam vdf/acf scan (backlog 1.1; C# `IGameRegistry.LocateGameInstallations()`), so an empty grid reads as "no supported games found".
- **narrow (D-UI-13)**: fixed columns (STORE 6 · LOADOUTS 8 · STATUS 12 · PATH 44) survive; the NAME flex column ellipsizes (`Skyrim Sp…`) and PATH hard-cuts at body width already in the reference frame — the sidebar leaves only ~84 content cols (D-UI-5); cmd-bar and status degrade per D-UI-8/D-UI-3; no line ever wraps (D-UI-4 safety net).
- **error**: `x` on an unmanaged row → warn toast; unmanage requires the destructive confirm (danger button, default Cancel); manage/indexing failures surface as toast + jobs panel (ctrl+J) — the mockup confirms instantly with `✓ Managed … — indexing game files (mockup)`.

## Production notes
- Plan 02 §4 map: Games (detect/manage/remove; external-changes prompt) · phase 2 · services: **detect** (`internal/games/detect`), **loadout** (`domain/loadout` create), **sync** (index / unmanage analog).
- Manage in production = create-loadout job with progress + the **external-changes 3-way prompt** (Cancel/Keep/Clean — Analysis 03 §b3, `ShowCleanGameFolderDialog :326`, `CleanGameFolder :360`); the mockup's single confirm omits the 3-way branch — backlog 2.4 adds it. The review UI for such changes is the External changes screen (F3 from doc 03, own wireframe doc).
- Unmanage confirm gains stats in production (library files/size + collections counts — Analysis 03 §b4, `RemoveAllLoadoutsCommand :132`, `RemoveGame :259`); the mockup shows only the loadout count. Confirm drops the game's loadouts + sidebar subtree and rebuilds the sidebar.
- Mockup fakes: the detection list (four canned games, no re-scan) and instant state flips. The C# searchable ~200-supported-games picker is not modeled — v0.1 detects installed supported games only (Plan 02 §6 drops wave-2 games).
