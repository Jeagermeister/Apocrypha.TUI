# 13 — Rules (Load Order + File Conflicts) — Apocrypha.TUI Wireframe

> Screen `scrRules` · Production: backlog 2.4 · package `internal/ui/screens/rules` (Plan 02 §4)
> Spec: Analysis 03 §b13 (`LoadOrderViewModel`, `FileConflictsViewModel`) + §a Loadout Rules sub-tab (p40) · Plan 02 §4 "Sort order / Conflicts (move keys → resolver calls)" phase 5 · Decisions: D-UI-1, D-UI-2, D-UI-13 · frozen against mockup `5b957ed`

## Purpose
One screen, two sub-tabs: **Load order** — the loadout's plugin list, reorderable with `[`/`]`;
**File conflicts** — per-path winner resolution, `w` rotates the winner, Enter opens the report.
C# parity: Loadout page Rules sub-tab hosting `SortingSelectionViewModel` → `LoadOrderViewModel`s
+ `FileConflictsViewModel` (p40); drag-drop dropped → move keys (§e — `MoveItems`/`MoveItemDelta`).

## Entry points
- **F3 on Mods** (`screenKey` case `f3`; the same F3 = External changes on Game — doc 15).
- Palette **"Rules — load order & file conflicts"** (context-gated on a loadout).
- `←→` switches sub-tabs in-screen (same binding as the Library Mods|Collections strip).

## Reference frame — shape C hybrid · standard · dark · 118×30
Load order tab (`rulesTab` 0, default): `#` (1-based, dim, right, 4) · PLUGIN (flex) · KIND (5) ·
FROM MOD (28); underlined active sub-tab with counts (`subTabs`); no column-header row.
```text
Apocrypha   Skyrim SE  ›  Vanilla+  ›  Rules                                                        3 games · 24 items
──────────────────────────────────────────────────────────────────────────────────────────────────────────────────────
╭────────────────────────────╮  Rules — Vanilla+                                                                      
│ MENU                       │     Load order (10)  File conflicts (4)  · ←→ tab                                      
│ ▸ Home                     │                                                                                        
│   Games                    │  ▸ 1     Skyrim.esm                               esm    (game)                        
│   Library                  │    2     Update.esm                               esm    (game)                        
│   Downloads                │    3     Dawnguard.esm                            esm    (game)                        
│ GAMES                      │    4     HearthFires.esm                          esm    (game)                        
│   Skyrim Special Editi… ●  │    5     Dragonborn.esm                           esm    (game)                        
│     Vanilla+            ✓  │    6     Unofficial Skyrim Special Edition Patc…  esp    USSEP                         
│     Modded Madness         │    7     SkyUI.esp                                esp    SkyUI                         
│     Testing                │    8     SMIM-SE-MergedAll.esp                    esp    Static Mesh Improvement Mod   
│   Fallout 4             ●  │    9     A Quality World Map.esp                  esp    A Quality World Map           
│   Lethal Company        ●  │    10    iCAI_overrides.esp                       esp    Immersive Citizens            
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
 ⇣ 1 active · 45% · 3.2 MB/s │ Vanilla+ · 1 pending change │ ⚡ Jaeger (premium)           C hybrid · standard · dark 
 ←→ tab · [ ] move plugin · esc back                                                F1 help · ctrl+P palette · q quit 
```

### File conflicts tab (`rulesTab` 1, `→`)
```text
Apocrypha   Skyrim SE  ›  Vanilla+  ›  Rules                                                        3 games · 24 items
──────────────────────────────────────────────────────────────────────────────────────────────────────────────────────
╭────────────────────────────╮  Rules — Vanilla+                                                                      
│ MENU                       │     Load order (10)  File conflicts (4)  · ←→ tab                                      
│ ▸ Home                     │                                                                                        
│   Games                    │  ▸ Data/textures/worldspace/map.dds                Static Mesh Improvement M…  1       
│   Library                  │    Data/meshes/clutter/steelhelmet.nif             Static Mesh Improvement M…  3       
│   Downloads                │    Data/interface/inventory.swf                    SkyUI                       1       
│ GAMES                      │    Data/scripts/frostfall.pex                      Frostfall                   12      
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
 ⇣ 1 active · 45% · 3.2 MB/s │ Vanilla+ · 1 pending change │ ⚡ Jaeger (premium)           C hybrid · standard · dark 
 ←→ tab · enter conflict report · w cycle winner · esc back                         F1 help · ctrl+P palette · q quit 
```
PATH (flex) · WINS (26, ok — `c.mods[0]`: **first entry of the priority list wins**) · FILES (6, right).

### Minimum size — 80×24 floor (D-UI-13)
```text
Apocrypha   Skyrim SE  ›  Vanilla+  ›  Rules                  3 games · 24 items
────────────────────────────────────────────────────────────────────────────────
  Rules — Vanilla+                                                              
     Load order (10)  File conflicts (4)  · ←→ tab                              
                                                                                
  ▸ 1     Skyrim.esm                       esm    (game)                        
    2     Update.esm                       esm    (game)                        
    3     Dawnguard.esm                    esm    (game)                        
    4     HearthFires.esm                  esm    (game)                        
    5     Dragonborn.esm                   esm    (game)                        
    6     Unofficial Skyrim Special Edit…  esp    USSEP                         
    7     SkyUI.esp                        esp    SkyUI                         
    8     SMIM-SE-MergedAll.esp            esp    Static Mesh Improvement Mod   
    9     A Quality World Map.esp          esp    A Quality World Map           
    10    iCAI_overrides.esp               esp    Immersive Citizens            
                                                                                
                                                                                
                                                                                
                                                                                
                                                                                
                                                                                
                                                                                
 ⇣ 1 active · 45% · 3.2 MB/s                         C hybrid · standard · dark 
 ←→ tab · [ ] move plugin · esc back          F1 help · ctrl+P palette · q quit 
```
Sidebar auto-collapses (<110); PLUGIN ellipsizes; status drops loadout+login and rate budget (D-UI-3); hints still fit.

### Conflict report dialog (Enter on the conflicts tab — `conflictDialog`)
```text
Apocrypha   Skyrim SE  ›  Vanilla+  ›  Rules                                                        3 games · 24 items
──────────────────────────────────────────────────────────────────────────────────────────────────────────────────────
╭────────────────────────────╮  Rules — Vanilla+                                                                      
│ MENU                       │     Load order (10)  File conflicts (4)  · ←→ tab                                      
│ ▸ Home                     │                                                                                        
│   Games                    │  ▸ Data/textures/worldspace/map.dds                Static Mesh Improvement M…  1       
│   Library                ╭──────────────────────────────────────────────────────────────╮sh Improvement M…  3       
│   Downloads              │                                                              │                   1       
│ GAMES                    │  File conflict                                               │                   12      
│   Skyrim Special Editi… ●│                                                              │                           
│     Vanilla+            ✓│    Data/textures/worldspace/map.dds                          │                           
│     Modded Madness       │                                                              │                           
│     Testing              │    1. Static Mesh Improvement Mod  ← WINS                    │                           
│   Fallout 4             ●│    2. A Quality World Map                                    │                           
│   Lethal Company        ●│                                                              │                           
│ SYSTEM                   │    1 file(s) affected · w cycles the winner                  │                           
│   Settings               │    Loser copies stay in the CAS — nothing is deleted.        │                           
│                          │                                                              │                           
│                          │                                                   [ Close ]  │                           
│                          │                                                              │                           
│                          │  tab move · enter confirm · esc cancel                       │                           
│                          │                                                              │                           
│                          ╰──────────────────────────────────────────────────────────────╯                           
│                            │                                                                                        
│                            │                                                                                        
│                            │                                                                                        
│                            │                                                                                        
╰────────────────────────────╯                                                                                        
 ⇣ 1 active · 45% · 3.2 MB/s │ Vanilla+ · 1 pending change │ ⚡ Jaeger (premium)           C hybrid · standard · dark 
 ←→ tab · enter conflict report · w cycle winner · esc back                         F1 help · ctrl+P palette · q quit 
```
Numbered priority list, `← WINS` on #1, affected count, CAS guarantee; Close only. C# markdown report (§b13) → plaintext (§e).

## Keys
| Key | Action |
|---|---|
| `←` `→` | switch sub-tab (Load order | File conflicts); cursor resets to 0 |
| `[` `]` | Load order only: move the selected plugin up/down — neighbor swap, **cursor follows** (`moveLoadOrder`; no-op at the ends; real: `MoveItems`/`MoveItemDelta`, §b13) |
| `w` | Conflicts only: rotate the priority list left — the next mod becomes winner (`cycleConflictWinner`; needs ≥2 mods; toast `⇅ <mod> now wins <path>`; real: `ILoadoutManager.ResolveFileConflicts`, §b13) |
| `enter` | Conflicts: conflict-report dialog; Load order: no-op |
| `↑ ↓` (+ silent `j k`, D-UI-1) | move cursor within the active tab |
| `pgup` `pgdn` · `home` `end` | page (h−10) · first / last row |
| `esc` | back to Mods |
| click · click again · wheel | select · open report · scroll |
| dialog + globals | docs 18 / 00 (`q` trapped while the dialog is open) |

## States
- **empty**: no plugins / no conflicts → `(nothing here yet)`; sub-tab counts read `(0)`.
- **narrow (D-UI-13)**: the frozen 80×24 frame above is the contract — flex column ellipsizes,
  fixed columns hold, sub-tab strip truncates as an options row (left-first).
- **error**: reorder and winner-rotation are journal transactions in production — a resolver
  failure surfaces as toast/dialog and the list reverts; the in-memory mockup cannot fail here.

## Production notes
- Phase-5 services per Plan 02 §4: **bethesda sort** (`internal/games/bethesda`, Plan 02 §1) and
  **conflict priorities** (sync `desired()`: "later-installed group wins; explicit priorities from
  conflict resolution", Plan 02 §3). Positions persist in `sort_orders(loadout_id, variety,
  position_json)` (Plan 02 §2); a `w` rotation writes explicit priorities.
- **Loser copies stay in the CAS — nothing is deleted** (dialog body; refcount GC, `store/cas`).
- Mockup fakes one flat 10-plugin list (`fakeLoadOrder`) and 4 conflict paths (`fakeConflicts`);
  C# win/lose counts come from queries over `PriorityGroups`/`ConflictingPaths` (§b13 `:397-431`).
- C# exposes per-variety sort orders (`ISortOrderVariety`) + direction toggle (§b13); the mockup
  models the single Bethesda variety — a variety selector is post-v0.1 if more varieties ship.
- Cross-refs: doc 04 Mods (F3 origin) · doc 12 (winners decide `~` node content) · doc 18 (dialog).
