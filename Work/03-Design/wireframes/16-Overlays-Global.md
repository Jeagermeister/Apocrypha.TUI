# 16 — Global Overlays — Apocrypha.TUI Wireframe

> Hosted by: **overlay host** — one of the two modal primitives (D-UI-2) · Production: backlog 2.2 (primitive) / 2.4 (wiring) · `internal/ui/shell` (Plan 02 §1 tree — shell owns the overlay host; jobs rows arrive via the `ui/widgets` jobs bridge, task 2.3)
> Spec: Plan 02 §4 — chrome = status line + command bar + `ctrl+P` palette + `ctrl+L` message log fed by an in-app event bus · Analysis 03 §b17 (`IJobMonitor` progress surfaces), §b20 (two primitives suffice), §c (event bus reusable as-is)
> Decisions: D-UI-2 · D-UI-8 (command bar) · D-UI-11 (`ctrl+J` jobs + help discoverability rule) · D-UI-14 (changelog → browser via palette)
> Frozen against mockup `b6dfeb2` (`Work/03-Design/mockups/apocrypha-shell`). Frames: headless `-dump`, hybrid · standard · dark · 118×30 (set-wide capture settings per `README.md`; C-hybrid sidebar visible at ≥110 cols — D-UI-5/D-UI-13). The overlay host composes on top of the full frame.
> **Focus trap (all overlays + dialogs, tested — `TestGlobalOverlayKeys`):** every key routes to the open modal — `q` never quits while one is open (`ctrl+C` always does); mouse clicks/wheel are ignored. `esc` closes with "nothing written" semantics. Only one modal at a time: an acting surface closes before the next opens.

## Command palette — `ctrl+P`

Every action, searchable without memorization (D-UI-11) — also the escape hatch for commands with no keybinding (D-UI-9 rationale). Entry: `ctrl+P` from any screen; the command bar right segment always advertises it (D-UI-8).

### Frame — hybrid · standard · dark · 118×30
```text
Apocrypha   Home                                                                                    3 games · 24 items
──────────────────────────────────────────────────────────────────────────────────────────────────────────────────────
╭────────────────────────────╮  Home                                              3 games managed · 24 library items  
│ MENU                       │                                                                                        
│ ▸ Home                     │  JUMP BACK IN                                                                          
│   Games                    │  ▸ Skyrim Special Edition                Vanilla+ · applied 2 minutes ago              
│   Library                ╭──────────────────────────────────────────────────────────────╮applied 3 days ago         
│   Downloads              │                                                              │week ago                   
│ GAMES                    │  COMMAND PALETTE                                             │                           
│   Skyrim Special Editi… ●│  > █                                                         │                           
│     Vanilla+            ✓│                                                              │                   2m ago  
│     Modded Madness       │    Go to Home                                                │                  14m ago  
│     Testing              │    Go to Games                                               │                   1h ago  
│   Fallout 4             ●│    Go to Library                                             │                   3h ago  
│   Lethal Company        ●│    Go to Downloads                                           │                   5h ago  
│ SYSTEM                   │    Go to Settings                                            │                   3d ago  
│   Settings               │    Open Skyrim Special Edition — loadouts                    │                           
│                          │    Open Fallout 4 — loadouts                                 │                           
│                          │    Open Lethal Company — loadouts                            │                           
│                          │    Help — keyboard & command list (F1)                       │                           
│                          │                                                              │                           
│                          │  type to filter · ↑↓ select · enter run · esc close          │                           
│                          │                                                              │                           
│                          ╰──────────────────────────────────────────────────────────────╯                           
│                            │                                                                                        
│                            │                                                                                        
│                            │                                                                                        
╰────────────────────────────╯                                                                                        
 ⇣ 1 active · 45% · 3.2 MB/s │ ⚡ Jaeger (premium)                            rl 180/200 · C hybrid · standard · dark 
 enter open game · esc back                                                         F1 help · ctrl+P palette · q quit 
```
### Keys
| Key | Action |
|---|---|
| printable chars | append to query — case-insensitive **substring** filter; selection resets to first match |
| `backspace` | delete one rune |
| `↑ ↓` | move selection |
| `enter` | run selected command (palette closes first, then the action fires) |
| `esc` | close |

**Item inventory** (`allPaletteItems`, in render order): Go to Home/Games/Library/Downloads/Settings ▸ `Open <game> — loadouts` per managed game ▸ loadout-context items when a loadout is on the stack (Apply · Launch · Revisions · Rules · Review external changes · Health check (D-UI-12) · Show pending apply diff) ▸ **Help — keyboard & command list (F1)** (D-UI-11) ▸ **Open changelog in browser** (D-UI-14) ▸ Check for mod updates ▸ look cyclers (mockup-only; production: Settings/config) ▸ Log in to Nexus… / Log out ▸ Jobs panel (`ctrl+J`) ▸ Message log (`ctrl+L`) ▸ Install collection from link… (→ doc 17) ▸ Show welcome tour (→ doc 17) ▸ `Use theme — <name>` × 6 palettes (D-UI-7).

**States:** empty query = full list · zero matches renders `(no matches)` and `enter` is a no-op.

**Production notes:** the mockup renders only the first 9 matches and does not scroll the match window (selection below 9 is invisible) — production must window the list around the selection. Matching is substring, not fuzzy-scored. Feed the palette from the same command registry as the keymap/command bar so D-UI-11 holds by construction.

## Help sheet — `F1` / `?`

The full keymap sheet, scrollable (outgrew short terminals in Session 3). Opens from **any screen** via `F1` or `?`, at top (`helpOff` reset on open and on close); the sheet footer points at `ctrl+P` as the searchable full command list — the D-UI-11 discoverability loop.

### Frame — windowed at 118×30 · hybrid · standard · dark
```text
Apocrypha   Home                                                                                    3 games · 24 items
───────────────────────╭──────────────────────────────────────────────────────────────────────╮───────────────────────
╭──────────────────────│                                                                      │ed · 24 library items  
│ MENU                 │  KEYBOARD — APOCRYPHA.TUI DESIGN MOCKUP                              │                       
│ ▸ Home               │                                                                      │                       
│   Games              │  NAVIGATION                                                          │nutes ago              
│   Library            │    ↑ ↓            move selection                                     │ied 3 days ago         
│   Downloads          │    enter          open / activate                                    │ ago                   
│ GAMES                │    esc            back · close · clear filter                        │                       
│   Skyrim Special Edit│    tab            sidebar ↔ content (layouts B/C)                    │                       
│     Vanilla+         │    ← →            switch sub-tab (Library · Rules)                   │               2m ago  
│     Modded Madness   │                                                                      │              14m ago  
│     Testing          │  LISTS & TABLES                                                      │               1h ago  
│   Fallout 4          │    pgup pgdn      page up / down                                     │               3h ago  
│   Lethal Company     │    home end       first / last row                                   │               5h ago  
│ SYSTEM               │    space          toggle mod / pause download                        │               3d ago  
│   Settings           │    /              filter (Library)                                   │                       
│                      │    g              Library: cycle game filter                         │                       
│                      │    i              Library: installed filter · External: ingest all   │                       
│                      │    o              Library: cycle sort order                          │                       
│                      │    s              Diagnostics: cycle severity filter                 │                       
│                      │    [ ]            Rules: move plugin in load order                   │                       
│                      │    w              Rules: cycle conflict winner                       │                       
│                      │                                                                      │                       
│                      │  CONTEXT ACTIONS                                                     │                       
│                      │  esc close · ↑↓ scroll (0 above, 33 below)                           │                       
│                      │                                                                      │                       
╰──────────────────────╰──────────────────────────────────────────────────────────────────────╯                       
 ⇣ 1 active · 45% · 3.2 MB/s │ ⚡ Jaeger (premium)                            rl 180/200 · C hybrid · standard · dark 
 enter open game · esc back                                                         F1 help · ctrl+P palette · q quit 
```
### Keys
| Key | Action |
|---|---|
| `↑ ↓` | scroll one line |
| `pgup` / `pgdn` | scroll ten lines |
| `home` / `end` | top / bottom |
| `esc` | close (resets scroll to top) |
| any other key | also closes (mockup convenience — incl. `q`: closes, never quits) |

**Windowing:** content taller than `h−8` rows renders windowed with the live indicator `esc close · ↑↓ scroll (N above, M below)`; when the sheet fits, the footer reads `esc close · ctrl+P searches every command`.

**Sections** (`helpSections`): NAVIGATION · LISTS & TABLES · CONTEXT ACTIONS · DIALOGS · MOUSE · LOOK — REVIEW TOGGLES (mockup-only F6/F7/F8 + `ctrl+B`) · GLOBAL (`ctrl+P` · `ctrl+J` · `ctrl+L` · `F1`/`?` · `q`).

## Jobs panel — `ctrl+J`

The task-2.3 `IJobMonitor` bridge surface (Plan 02 §4; Analysis 03 §b17): every background job in one place with bar, rate, ETA and state. Entry: `ctrl+J` (binding decided by D-UI-11) or palette "Jobs panel".

### Frame — hybrid · standard · dark · 118×30
```text
Apocrypha   Home                                                                                    3 games · 24 items
──────────────────────────────────────────────────────────────────────────────────────────────────────────────────────
╭────────────────────────────╮  Home                                              3 games managed · 24 library items  
│ MENU                       │                                                                                        
│ ▸ Home                     │  JUMP BACK IN                                                                          
│   Games                    │  ▸ Skyrim Special Edition                Vanilla+ · applied 2 minutes ago              
│   Library                  │    Fallout 4                             Wasteland Reborn · applied 3 days ago         
│   Downloads       ╭────────────────────────────────────────────────────────────────────────────╮o                   
│ GAMES             │                                                                            │                    
│   Skyrim Special E│  Jobs                                                                      │                    
│     Vanilla+      │  2 running · 6 total · IJobMonitor bridge (task 2.3)                       │            2m ago  
│     Modded Madness│                                                                            │           14m ago  
│     Testing       │  ▸ ⇣ Ordinator - Perks …  █████░░░░░  45%     3.2 MB/s   3s     running    │            1h ago  
│   Fallout 4       │    ⇣ Apocalypse - Magic…  ██████░░░░  62%     —          —      paused     │            3h ago  
│   Lethal Company  │    ⇄ Apply Vanilla+ → S…  ████████░░  78%     —          1s     running    │            5h ago  
│ SYSTEM            │    ▦ Index Fallout 4 ga…  ██████████ 100%     —          —      ✓ done     │            3d ago  
│   Settings        │    ⚙ Install SkyUI → Va…  ██████████ 100%     —          —      ✓ done     │                    
│                   │    ✗ Fetch Nexus update…  ░░░░░░░░░░   0%     —          —      failed     │                    
│                   │                                                                            │                    
│                   │  ↑↓ select · space pause/resume · x cancel · enter open Downloads · esc    │                    
│                   │  close                                                                     │                    
│                   │                                                                            │                    
│                   ╰────────────────────────────────────────────────────────────────────────────╯                    
│                            │                                                                                        
│                            │                                                                                        
│                            │                                                                                        
│                            │                                                                                        
╰────────────────────────────╯                                                                                        
 ⇣ 1 active · 45% · 3.2 MB/s │ ⚡ Jaeger (premium)                            rl 180/200 · C hybrid · standard · dark 
 enter open game · esc back                                                         F1 help · ctrl+P palette · q quit 
```
### Keys
| Key | Action |
|---|---|
| `↑ ↓` | select job |
| `space` | pause ⇄ resume selected job (rate/ETA blank to `—` while paused) |
| `x` | cancel — removes the row + toast `! Cancelled <name>` |
| `enter` | close and jump to the Downloads screen |
| `esc` | close |

**Row anatomy:** kind icon + name · progress bar + % · rate · ETA · state. Kind icons: `⇣` download · `⇄` sync/apply · `▦` index · `⚙` install · `✗` failed. States: running · paused (warn) · `✓ done` (ok) · failed (err). Title meta: `N running · M total`.

**Production notes:** rows fed by the `ui/widgets/jobs` monitor→`tea.Msg` bridge (backlog 2.3) — the panel is pure presentation over `IJobMonitor` events; pause/cancel map onto job control. Unhandled keys are inert (no accidental closes).

## Message log — `ctrl+L`

Persistent, timestamped event feed (Plan 02 §4) fed by the in-app event bus — the CliMessages/OAuthMessages analog (Analysis 03 §c). Toasts are transient (2.6 s in the mockup, status-line segment); the log is the durable record: applies, syncs, CLI-via-IPC calls, diagnostics, downloads (hash-verified), rate-limit retries, oauth refreshes, protocol-handler registration.

### Frame — hybrid · standard · dark · 118×30
```text
Apocrypha   Home                                                                                    3 games · 24 items
──────────────────────────────────────────────────────────────────────────────────────────────────────────────────────
╭────────────────────────────╮  Home                                              3 games managed · 24 library items  
│ MENU                       │                                                                                        
│ ▸ Home                     │  JUMP BACK IN                                                                          
│   Games        ╭──────────────────────────────────────────────────────────────────────────────────╮ago              
│   Library      │                                                                                  │days ago         
│   Downloads    │  Message log                                                                     │                 
│ GAMES          │  10 events · fed by the in-app event bus (CliMessages/OAuthMessages analog)      │                 
│   Skyrim Specia│                                                                                  │                 
│     Vanilla+   │  ✓ 14:02:11  Applied Vanilla+ to Skyrim SE (rev 42) — 8 files changed            │         2m ago  
│     Modded Madn│  · 14:01:58  sync: backed up 8 game files to CAS (12.4 MB)                       │        14m ago  
│     Testing    │  · 14:01:40  cli: loadout synchronize --id vanilla-plus (via IPC)                │         1h ago  
│   Fallout 4    │  ! 13:58:02  diagnostic: Frostfall.esp missing master Campfire.esm               │         3h ago  
│   Lethal Compan│  ✓ 13:47:19  Installed SkyUI 5.2 → Vanilla+ (revision 41)                        │         5h ago  
│ SYSTEM         │  · 13:46:55  download: SKSE64-2.2.6.7z complete (900 KB, verified sha256)        │         3d ago  
│   Settings     │  ✗ 13:40:08  download: Nexus update feed — 429 rate limited, retry in 60s        │                 
│                │  · 13:32:44  oauth: session refreshed (expires in 24h)                           │                 
│                │  · 13:30:01  nxm:// protocol handler registered for this install path            │                 
│                │  ✓ 13:29:58  Welcome to Apocrypha — storage at /data/apocrypha (412 GB f…        │                 
│                │                                                                                  │                 
│                │  ↑↓ scroll · pgup/pgdn page · esc close                                          │                 
│                │                                                                                  │                 
│                ╰──────────────────────────────────────────────────────────────────────────────────╯                 
│                            │                                                                                        
│                            │                                                                                        
│                            │                                                                                        
╰────────────────────────────╯                                                                                        
 ⇣ 1 active · 45% · 3.2 MB/s │ ⚡ Jaeger (premium)                            rl 180/200 · C hybrid · standard · dark 
 enter open game · esc back                                                         F1 help · ctrl+P palette · q quit 
```
### Keys
| Key | Action |
|---|---|
| `↑ ↓` | scroll one event |
| `pgup` / `pgdn` | scroll ten events |
| `home` / `end` | newest-top / oldest-bottom |
| `esc` · `q` · `enter` | close (here `q` closes the log — it never quits while the overlay is open) |

**Rendering:** windowed to `h−12` rows, scroll follows the selected row. Severity icons: `✓` ok · `!` warn · `✗` err · `·` info (dim); each row = icon + `HH:MM:SS` + text.

**Production notes:** subscribe the log to the same bus that drives status-line toasts and protocol-link notifications (Plan 02 §5: "event bus → status/toast in UI"); the login overlay deliberately logs the full authorize URL here (doc 17).
