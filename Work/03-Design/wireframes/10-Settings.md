# 10 — Settings — Apocrypha.TUI Wireframe

> Screen `scrSettings` · Production: backlog 2.4 · package `internal/ui/screens/settings` (Plan 02 §4)
> **IMPLEMENTED 2026-10-18 (5.4):** data-driven toggle/combo/path rows over the real config inventory (General + Interface) · immediate per-row save + validation · live look apply (palette/density/border/shape) · restart flags · storage-path prompt. Entry: palette "Go to Settings" (sidebar SYSTEM row deferred with the owner's navigation review). Golden-frozen.
> Spec: Analysis 03 §a pages table — Settings (p48) + Settings inventory · §b16 file pickers · Plan 02 §4 "Settings" row · Decisions: D-UI-1, D-UI-6, D-UI-7, D-UI-13 · frozen against mockup `b6dfeb2`

## Purpose
Data-driven settings editor: rows enumerated from the config inventory, grouped in sections, exactly three row kinds — toggle `[✓] on` / `[ ] off`, combo `< value >`, path — 1:1 with the C# container types Boolean / SingleValueMultipleChoice / ConfigurablePaths (Analysis 03 Settings inventory). Enter cycles/edits in place; the Theme row live-applies the six D-UI-7 palettes. C# parity: SettingsPage (`SettingsPageViewModel` — Analysis 03 §a p48).

## Entry points
- Sidebar SYSTEM ▸ Settings (bottom item, shapes B/C); palette: "Go to Settings" (ctrl+P)
- Theme row stays in sync with F6 / palette "Use theme — …" (`syncThemeSetting`)
- First-run welcome tour previews the storage-path + theme steps against the same config values

## Reference frame — shape C hybrid · standard · dark · 118×30
```text
Apocrypha   Settings                                                                                3 games · 24 items
──────────────────────────────────────────────────────────────────────────────────────────────────────────────────────
╭────────────────────────────╮  Settings                                      data-driven · mirrors config inventory  
│ MENU                       │                                                                                        
│ ▸ Home                     │  GENERAL                                                                               
│   Games                    │  ▸ Storage location                  /data/apocrypha       CAS + archives (restart)    
│   Library                  │    Max parallel downloads            < 4 >                                             
│   Downloads                │    Health check sensitivity          < Normal >                                        
│ GAMES                      │    Log level                         < info >              restart                     
│   Skyrim Special Editi… ●  │    Theme                             < dark >              applies immediately         
│     Vanilla+            ✓  │                                                                                        
│     Modded Madness         │  INTERFACE                                                                             
│     Testing                │    Use system 7z extractor           [✓] on                falls back to bundled rea…  
│   Fallout 4             ●  │    Register protocol handlers        [✓] on                nxm:// + ror2mm:// via xdg  
│   Lethal Company        ●  │                                                                                        
│ SYSTEM                     │  EXPERIMENTAL                                                                          
│   Settings                 │    Enable Thunderstore               [ ] off               restart                     
│                            │    Enable mod.io                     [ ] off               restart                     
│                            │                                                                                        
│                            │  ADVANCED                                                                              
│                            │    Show exception dialogs            [✓] on                restart                     
│                            │                                                                                        
│                            │                                                                                        
│                            │                                                                                        
│                            │                                                                                        
│                            │                                                                                        
│                            │                                                                                        
╰────────────────────────────╯                                                                                        
 ⇣ 1 active · 45% · 3.2 MB/s │ ⚡ Jaeger (premium)                            rl 180/200 · C hybrid · standard · dark 
 enter change value · esc back                                                      F1 help · ctrl+P palette · q quit 
```

## Keys
| Key | Action |
|---|---|
| ↑ ↓ · pgup pgdn · home end | move between setting rows — section headers/blank spacers are not selectable (`idxAtY = −1`; `hjkl` silent aliases, D-UI-1) |
| enter | change value (`cycleSetting`): toggle flips on ↔ off · combo steps through its options (wraps) · path → picker (mockup: toast; production: plain path prompt, Analysis 03 §b16); cmd bar reads "enter change value · esc back" |
| enter on Theme row | cycles dark ▸ dracula ▸ nord ▸ tokyo night ▸ monokai ▸ light and applies immediately (`setTheme` — D-UI-7; hint "applies immediately") |
| esc · tab · mouse | esc: back ▸ else focus sidebar (root screen — with the sidebar visible, esc moves focus there); tab: sidebar ↔ content; click select row · click-again = enter · wheel scroll |
| F1 / ? · ctrl+P · ctrl+J · ctrl+L · q | global: help · palette · jobs · messages · quit |
| F6 · F7 · F8 | mockup look review-toggles: cycle theme · style · shape (help sheet "LOOK — REVIEW TOGGLES"); production: theme via this screen + palette (D-UI-7), density stays standard (D-UI-6) |

## States
- **empty**: does not exist — rows always enumerate from config; the shared "(nothing here yet)" is unreachable because `viewSettings` builds rows directly (no `renderRows`).
- **narrow (D-UI-13)**: name (32) + control (20) stay fixed while the hint column absorbs the remaining width and truncates inside the row budget (`hintW = content−58`; off-by-2 fixed in `0806a3b` — hints now ellipsize, e.g. "falls back to bundled rea…"), so rows are exactly content-wide and the bottom row is always the command bar (D-UI-4, regression-guarded by the mockup suite's `assertFrame` cmd-bar check); the selected row's reverse block excludes the hint.
- **error**: none rendered; production: path prompt validates + re-prompts; "(restart)"-hinted rows take effect next launch (parity: restart flags in the Analysis 03 inventory).

## Production notes
- Services per Plan 02 §4: `config` (phase 5) — rows generated from the `internal/config` inventory (XDG TOML), never hand-written per setting; sections/names/kinds/restart-flags/hints all data-driven (parity: Settings inventory table, Analysis 03).
- Mockup fakes: static 10 rows over GENERAL / INTERFACE / EXPERIMENTAL / ADVANCED; path picker = toast. The real inventory adds Language, Xbox Game Pass, full backup, DeveloperTools rows etc. — and `viewSettings` renders inline without scrolling (clipped by `fitLines`): production needs a windowed list (`renderRows` pattern) + scroll indicator once the inventory outgrows the body.
- Apply semantics: the mockup writes through immediately on enter (theme row proves live-apply); C# had save/cancel (`HasChanged` → `Update` / `ResetToPrevious`). Immediate per-row write is the mocked direction — confirm at 2.4; restart-flagged values stay deferred.
- Production rows keep the `rowLine`-style truncation discipline (fixed budget + `ansi.Truncate`, never pad-only overflow) and the render matrix keeps the bottom-row-command-bar guard — frame contract is non-negotiable (D-UI-4). Cross-refs: theme system (D-UI-7 — six bundled palettes + terminal light/dark auto-detect) · welcome tour (storage + theme steps reuse these values).
