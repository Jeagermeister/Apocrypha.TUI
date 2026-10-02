# 03 — Game Loadouts — Apocrypha.TUI Wireframe

> Screen `scr2` · Production: backlog 2.4 · package `internal/ui/screens/loadouts` (Plan 02 §4)
> Spec: Analysis 03 §a (My Loadouts page; Spine per-game button + flyout) · §b5 (create/clone/delete) · §b17 (applied badge / sync state) · Plan 02 §4 (Loadouts row → loadout, jobs) · Decisions: D-UI-1, D-UI-2, D-UI-5, D-UI-8, D-UI-12, D-UI-13

## Purpose
Per-game overview: identity block (store · appid, install path, Proton prefix), the applied-loadout line (`● Vanilla+ applied · rev 42 · 2 minutes ago`, or `last sync: never`), and the LOADOUTS grid — mods/enabled counts, pending badge `(N⚠)`, applied status, last-applied.
C# parity analog: My Loadouts page (per-game loadout cards: visit/clone/delete, mod count, created/last-applied, "applied" badge — Analysis 03 §a) fused with the Spine per-managed-game button + loadout flyout ("New loadout" → `CreateNewLoadoutCommand`; `LoadoutBadge` sync state, §b17); cards → list per Plan 02 §4.

## Entry points
- enter on a managed game in doc 02 (Games) · enter on a Home jump-back-in row (doc 01) · enter/click on a sidebar game name (expands its loadout children, D-UI-5).
- Palette → "Open <game> — loadouts"; the context-gated palette items ("Review external changes", "Health check (diagnostics)") route through this screen's stack context.
- Drill-down parent: enter on a loadout → doc 04 (Mods); breadcrumb reads `<game short> › Loadouts`.

## Reference frame — shape C hybrid · standard · dark · 118×30
```text
Apocrypha   Skyrim SE  ›  Loadouts                                                                  3 games · 24 items
──────────────────────────────────────────────────────────────────────────────────────────────────────────────────────
╭────────────────────────────╮  Skyrim Special Edition                                          steam · appid 489830  
│ MENU                       │                                                                                        
│ ▸ Home                     │    ~/.local/share/Steam/steamapps/common/Skyrim Special Edition                        
│   Games                    │    proton: ~/.local/share/Steam/steamapps/compatdata/489830/pfx                        
│   Library                  │    ● Vanilla+ applied · rev 42 · 2 minutes ago                                         
│   Downloads                │                                                                                        
│ GAMES                      │  LOADOUTS (3)                                                                          
│   Skyrim Special Editi… ●  │    NAME                                 MODS   ENABLED  STATUS       LAST APPLIED      
│     Vanilla+            ✓  │  ▸ Vanilla+ (1⚠)                       8      7         ● applied    2 minutes ago     
│     Modded Madness         │    Modded Madness (1⚠)                 14     11        —            3 days ago        
│     Testing                │    Testing                             3      3         —            never             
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
 enter open loadout · F2 new loadout · F3 external · F5 diagnostics · x unmanage ·  F1 help · ctrl+P palette · q quit 
```

## Keys
| Key | Action |
|---|---|
| ↑ ↓ · pgup pgdn · home end | move/page the loadout grid (hjkl silent, D-UI-1) |
| enter | open Mods screen for the selected loadout (doc 04) |
| F2 | **New loadout dialog** — Name input focused first (enter leaves the field, second enter confirms; tab jumps to buttons); Cancel/Create, default Create; empty name → warn toast `! Loadout name empty — nothing created` |
| F3 | push External changes screen (doc 15) — files touched outside Apocrypha (`i` ingest-all / `x` keep-all confirm dialogs there) |
| F5 | push Diagnostics (entry point per D-UI-12) — advertised in the cmd-bar hints (`F5 diagnostics`) |
| x | open the **Unmanage dialog** for the current game (`xAction` case `scrGame`, mockup fix `5b957ed`) — same danger-confirm as doc 02: "Game files on disk are NOT touched; library archives are kept."; no-op if the game is not managed |
| esc | back to doc 02; at root (sidebar entry): focus sidebar when visible |
| tab · ctrl+B · mouse · globals | sidebar focus · collapse · select/open/wheel · F1/ctrl+P/ctrl+J/ctrl+L/q (D-UI-8/11) |

## States
- **empty**: zero loadouts → `LOADOUTS (0)` + `(nothing here yet)`; an unmanaged game reached via a stale stack entry → fallback body `not managed` (`viewGame` guard).
- **narrow (D-UI-13)**: path/proton lines ellipsize to body width (`truncPad`); NAME flex shrinks while MODS/ENABLED/STATUS/LAST APPLIED keep their fixed widths; the reference frame keeps the sidebar (≥110 cols, D-UI-5) yet still truncates the left cmd-bar hints (the trailing `esc back` is cut — contextual yields before global); below 110 cols the sidebar hides and the frame becomes stack chrome; no line wraps (D-UI-4).
- **error**: pending changes → `(N⚠)` badge on the row + warn loadout segment in the status line (`Vanilla+ · 1 pending change`, D-UI-3); empty-name create → warn toast, nothing created; sync-blocking conditions surface via the diagnostics screen and the apply dialog (doc 04, Plan 02 §3 guards).

## Production notes
- Plan 02 §4 map: Loadouts (create/clone/delete) · phase 2 · services: **loadout** + **jobs**. Create = default group + game-files group + overrides group (backlog 1.6, spec `LoadoutManager.cs:116-128`) run as a job with progress; the mockup appends an instant row seeded with three canned mods — production starts empty and installs from the Library (the dialog copy already says so).
- Applied badge + rev come from `installations.last_synced_loadout_id/last_synced_rev` (Plan 02 §2); the `(N⚠)` pending count = desired-vs-applied diff through sync — replacing the mockup's per-mod `enabled != base` fake.
- Not mocked: **clone/delete** (C# card actions — Analysis 03 §a My Loadouts, §b5; listed in the Plan 02 §4 row) — 2.4 adds them with a destructive confirm per D-UI-2 (delete GC mode per backlog 1.6). The formerly dead `x unmanage` hint is now bound on this screen (mockup fix `5b957ed`): it opens the same unmanage dialog as doc 02.
- Cross-refs: doc 04 (Mods) for per-loadout work; External changes (F3) → doc 15, Diagnostics (F5) → doc 11.
