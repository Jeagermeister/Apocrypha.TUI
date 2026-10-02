# 00 — Shell Chrome — Apocrypha.TUI Wireframe

> Production: backlog 2.2 (shell primitives) · `internal/ui/shell` + per-screen packages (Plan 02 §4 tree)
> Spec: Plan 02 §4 — "Shell = screen stack + persistent chrome" · Decisions: D-UI-1…5, 7, 8, 11, 13
> Frozen against mockup commit `b6dfeb2` (Work/03-Design/mockups/apocrypha-shell).

## Anatomy

Every screen renders inside the same chrome (top → bottom):

1. **Top bar** — `Apocrypha · <breadcrumb> … <context summary>`. Breadcrumb = the screen stack
   (`Home ▸ Skyrim Special Edition ▸ Vanilla+ ▸ Mods`); pushed contextual screens (Diagnostics,
   Apply diff, Rules, Files, Collection) extend it; `esc` pops one level.
2. **Content region** — sidebar + screen (shapes B/C) or screen only (shape A). Screens are a
   stack, not a router: exactly one is active; overlays/dialogs compose on top (D-UI-2).
3. **Status line** (D-UI-3) — segment priority left→right: **toast ▸ jobs ▸ loadout ▸ login ▸
   rate budget ▸ look-indicator**. When narrow, right-hand segments yield first; the toast always
   wins. Login segment is stateful: `⚡ Jaeger (premium)` vs warn `⚡ not logged in`.
4. **Command bar** (D-UI-8) — left: contextual `key action · …` hints for the active screen
   (truncated left-first when narrow — at the 118-col reference the Mods screen already sheds its
   last hints, by design); right: the permanent global trio
   `F1 help · ctrl+P palette · q quit` (D-UI-11 discoverability rule).

### Sidebar (shapes B/C)

Sections: **MENU** (Home · Games · Library · Downloads), **GAMES** (tree: game → loadouts,
badges `●` = active game version known, `✓` = applied loadout, pending-change counts),
**SYSTEM** (Settings). Keys: `↑↓` move · `←` collapse · `→` expand · `enter` open ·
`tab` sidebar↔content. New-download badge lands on Library (Analysis 03 LeftMenu parity).

## Shell shapes (D-UI-5 — decided: C hybrid) — mockup F8 cycles

### C — Hybrid (**production default**) — sidebar at ≥110 cols, auto-collapse below, `ctrl+B` manual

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

### C hybrid at the 80×24 floor — sidebar auto-collapsed (D-UI-13)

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

### A — Stack (review baseline; not the production default)

```text
Apocrypha   Home                                                                                    3 games · 24 items
──────────────────────────────────────────────────────────────────────────────────────────────────────────────────────
  Home                                                                            3 games managed · 24 library items  
                                                                                                                      
  JUMP BACK IN                                                                                                        
  ▸ Skyrim Special Edition                                              Vanilla+ · applied 2 minutes ago              
    Fallout 4                                                           Wasteland Reborn · applied 3 days ago         
    Lethal Company                                                      Modded · applied 1 week ago                   
                                                                                                                      
  RECENT ACTIVITY                                                                                                     
    ✓ Applied Vanilla+ to Skyrim SE (rev 42)                                                                  2m ago  
    ✓ Installed SkyUI 5.2 → Vanilla+                                                                         14m ago  
    ⇣ Downloaded SKSE64 2.2.6                                                                                 1h ago  
    + Managed Fallout 4                                                                                       3h ago  
    ! Frostfall.esp missing master Campfire.esm                                                               5h ago  
    ✓ Applied Wasteland Reborn to Fallout 4 (rev 33)                                                          3d ago  
                                                                                                                      
                                                                                                                      
                                                                                                                      
                                                                                                                      
                                                                                                                      
                                                                                                                      
                                                                                                                      
                                                                                                                      
                                                                                                                      
                                                                                                                      
                                                                                                                      
                                                                                                                      
 ⇣ 1 active · 45% · 3.2 MB/s │ ⚡ Jaeger (premium)                             rl 180/200 · A stack · standard · dark 
 enter open game                                                                    F1 help · ctrl+P palette · q quit 
```

### B — Sidebar (always visible; not the production default)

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
 ⇣ 1 active · 45% · 3.2 MB/s │ ⚡ Jaeger (premium)                           rl 180/200 · B sidebar · standard · dark 
 enter open game · esc back                                                         F1 help · ctrl+P palette · q quit 
```

## Density (D-UI-6 — decided: standard; compact/heavy available)

Compact shown (hybrid shape); standard is the default row pitch. Density changes row
height/padding only — never the keymap or information hierarchy.

```text
Apocrypha   Home                                                                                    3 games · 24 items
 MENU                       │ Home                                                 3 games managed · 24 library items 
 ▸ Home                     │ JUMP BACK IN                                                                            
   Games                    │ ▸ Skyrim Special Edition                   Vanilla+ · applied 2 minutes ago             
   Library                  │   Fallout 4                                Wasteland Reborn · applied 3 days ago        
   Downloads                │   Lethal Company                           Modded · applied 1 week ago                  
 GAMES                      │ RECENT ACTIVITY                                                                         
   Skyrim Special Editi… ●  │   ✓ Applied Vanilla+ to Skyrim SE (rev 42)                                       2m ago 
     Vanilla+            ✓  │   ✓ Installed SkyUI 5.2 → Vanilla+                                              14m ago 
     Modded Madness         │   ⇣ Downloaded SKSE64 2.2.6                                                      1h ago 
     Testing                │   + Managed Fallout 4                                                            3h ago 
   Fallout 4             ●  │   ! Frostfall.esp missing master Campfire.esm                                    5h ago 
   Lethal Company        ●  │   ✓ Applied Wasteland Reborn to Fallout 4 (rev 33)                               3d ago 
 SYSTEM                     │                                                                                         
   Settings                 │                                                                                         
                            │                                                                                         
                            │                                                                                         
                            │                                                                                         
                            │                                                                                         
                            │                                                                                         
                            │                                                                                         
                            │                                                                                         
                            │                                                                                         
                            │                                                                                         
                            │                                                                                         
                            │                                                                                         
                            │                                                                                         
                            │                                                                                         
 ⇣ 1 active · 45% · 3.2 MB/s │ ⚡ Jaeger (premium)                             rl 180/200 · C hybrid · compact · dark 
 enter open game · esc back                                                         F1 help · ctrl+P palette · q quit 
```

## Theme (D-UI-7)

Default **dark on terminal ANSI-256 colors** (respects the user's terminal bg — no paint pass).
Bundled full-bleed truecolor palettes: **dracula · nord · tokyo night · monokai · light**.
Production: auto-detect terminal background + config override; Settings screen and palette expose
the choice. Dracula shown (mockup F6 cycles):

```text
Apocrypha   Skyrim SE  ›  Vanilla+  ›  Mods                                                         3 games · 24 items
──────────────────────────────────────────────────────────────────────────────────────────────────────────────────────
╭────────────────────────────╮  Mods                          Vanilla+ · Skyrim Special Edition · 8 mods · 7 enabled  
│ MENU                       │                                                                                        
│ ▸ Home                     │  ▸ [✓]   Unofficial Skyrim Special Edition Patch                         4.2.6a        
│   Games                    │    [✓]   SkyUI                                                           5.2           
│   Library                  │    [ ]   SKSE64                                                          2.2.6         
│   Downloads                │    [✓]   Static Mesh Improvement Mod                                     3.1           
│ GAMES                      │    [✓]   Alternate Start - Live Another Life                             4.1.4         
│   Skyrim Special Editi… ●  │    [✓]   A Quality World Map                                             8.4           
│     Vanilla+            ✓  │    [✓]   Relationship Dialogue Overhaul                                  1.2           
│     Modded Madness         │    [✓]   FNIS Behavior                                                   7.6           
│     Testing                │                                                                                        
│   Fallout 4             ●  │    ⚠ 1 pending change · applied rev 42 (2 minutes ago)                                 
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
 ⇣ 1 active · 45% · 3.2 MB/s │ Vanilla+ · 1 pending change │ ⚡ Jaeger (premium)        C hybrid · standard · dracula 
 space toggle · F9 apply · F10 launch · F4 revisions · F5 diagnostics · F3 rules ·  F1 help · ctrl+P palette · q quit 
```

**Port note for 2.2 (lipgloss v2):** child spans terminate in a full SGR reset (`\x1b[m`), so a
wrapper `Background` does not survive nesting. Full-bleed palettes are implemented as a
frame-composition paint pass (`paintFrame` in the mockup): pad each row to the frame width,
prefix bg + base-fg truecolor sequences, re-apply after every reset; the status row uses an
alt-bg sequence. Covered by TestPaintedPalettes.

## Frame contract (D-UI-4)

- Alternate screen buffer; exactly `h` rows × ≤ `w` cells; **no row ever wraps** (safety-net
  truncation + render-matrix tests enforce it).
- Minimum supported size **80×24**; below it a polite full-screen "terminal too small" message
  replaces the UI.
- Mouse: cell-motion reporting — click rows to select, click sidebar/cmd-bar segments, wheel
  scrolls lists (D-UI-1 mouse-friendly).

## Narrow-width degradation ladder (D-UI-13)

Column gates measure the **content box**, not the terminal: with the sidebar visible (~30 cols)
a 118-col terminal leaves ≈88 content cols, so e.g. the Library GAME column (gate ≥96) needs a
≈126-col terminal in hybrid shape.

| Width (terminal) | Behavior |
|---|---|
| ≥ 110 | Full sidebar (shape C) |
| < 110 | Sidebar auto-collapses (`ctrl+B` to force) |
| content < 96 | Library GAME column drops |
| narrower | Options rows / cmd-bar left hints truncate left-first; contextual hints yield before globals |
| narrower | Status-line right segments yield in D-UI-3 priority order |
| < 80×24 | Hard floor: "terminal too small" message |

## Global keys (D-UI-1 arrow-first, hjkl silent; D-UI-11 discoverability)

| Key | Action |
|---|---|
| `↑ ↓ ← →` (+ silent `h j k l`) | move / navigate |
| `enter` · `esc` | activate · back/close/clear |
| `tab` | sidebar ↔ content (shapes B/C); cycles buttons in dialogs |
| `ctrl+P` | command palette — every action, searchable (incl. Help entry) |
| `ctrl+J` | jobs panel (D-UI-11) |
| `ctrl+L` | message log (Plan 02 §4 event bus) |
| `F1` / `?` | keymap sheet (scrollable, from any screen) |
| `ctrl+B` | toggle sidebar (shape C) |
| `q` | quit (trapped while modals are open — focus trap) |
| `F6` `F7` `F8` | mockup-only look cycling (theme/density/shape); production: config |

## Modal primitives (D-UI-2)

Two primitives host every modal surface: the **dialog** (title/body/buttons, optional input
field) and the **overlay host** (palette, help, wizards, panels). Production 2.2 builds one
OverlayHost + Dialog; wizards are content, not chrome. See docs 16–18.

## Screen map → wireframe docs

| Doc | Screen | `screenID` | Phase (Plan 02 §4) |
|---|---|---|---|
| 01 | Home | `scrHome` | 2 |
| 02 | Games | `scrGames` | 2 |
| 03 | Game (loadouts) | `scrGame` | 2 |
| 04 | Mods | `scrMods` | 2 |
| 05 | Revisions | `scrRevisions` | 5 (journal) |
| 06 | Library — Mods tab | `scrLibrary` | 2/3 |
| 07 | Library — Collections tab | `scrLibrary` (libTab 1) | 6 |
| 08 | Collection detail | `scrCollection` | 6 |
| 09 | Downloads | `scrDownloads` | 2/3 |
| 10 | Settings | `scrSettings` | 2 |
| 11 | Diagnostics | `scrDiagnostics` | 5 |
| 12 | Apply diff | `scrApplyDiff` | 2 |
| 13 | Rules (load order + conflicts) | `scrRules` | 5 |
| 14 | Group files | `scrGroupFiles` | 2/4 |
| 15 | External changes | `scrExternal` | 2 |
| 16 | Global overlays (palette/help/jobs/messages) | overlay host | 2 |
| 17 | Wizards (welcome/login/FOMOD/collection) | overlay host | 2–6 |
| 18 | Dialog primitive + confirm dialogs | dialog | 2 |

Dropped consciously (recorded): built-in text editor → `$EDITOR` handoff (D-UI-10) · changelog
page → browser via palette (D-UI-14) · workspace panel/tab grid → single screen stack (Plan 02 §4).
