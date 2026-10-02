# 07 — Library (Collections) — Apocrypha.TUI Wireframe

> Screen `scrLibrary` (libTab 1 · Collections) · Production: backlog 2.4 · package `internal/ui/screens/library` (Plan 02 §4)
> Spec: Analysis 03 §a pages table — Library, Collections tab (p39) · §b8/§b9 collection flows · Plan 02 §4 "Library" row · Decisions: D-UI-1, D-UI-2, D-UI-9, D-UI-13 · frozen against mockup `b6dfeb2`

## Purpose
Second sub-tab of the Library screen: one row per downloaded Nexus collection revision — name, game, revision, mods (+optional), size, status badge (✓ installed / ⇡ update rN); Enter drills into the Collection Detail screen (doc 08). C# parity: LibraryPage Collections tab — downloaded revision cards (`CollectionCardViewModel`), browse-Nexus, add-from-link (Analysis 03 §a p39).

## Entry points
- Library screen → `→` (sub-tab strip " Mods  Collections ", active tab underlined); `←` returns to Mods (doc 06)
- Sidebar MENU ▸ Library / palette "Go to Library" land on Mods; one `→` reaches this tab
- Add-from-link (Analysis 03 §b9): palette "Install collection from link…" → nxm:// input dialog → resolve (mockup: toast) → install wizard; the downloaded revision then appears in this list

## Reference frame — shape C hybrid · standard · dark · 118×30
```text
Apocrypha   Library                                                                                 3 games · 24 items
──────────────────────────────────────────────────────────────────────────────────────────────────────────────────────
╭────────────────────────────╮  Library                                                                2 collections  
│ MENU                       │     Mods  Collections  · ←→ tab                                                        
│ ▸ Home                     │                                                                                        
│   Games                    │    NAME                     GAME             REV    MODS      SIZE  STATUS             
│   Library                  │  ▸ Curated Vanilla+         Skyrim SE      17     5+3     76 MB     ⇡ update r18       
│   Downloads                │    Wasteland Reborn Essen…  Fallout 4      4      4+0     46 MB     ✓ installed        
│ GAMES                      │                                                                                        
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
 enter open · ←→ mods/collections · esc back                                        F1 help · ctrl+P palette · q quit 
```

## Keys
| Key | Action |
|---|---|
| ↑ ↓ · pgup pgdn · home end | move · page (height−10) · first/last row (`hjkl` silent aliases, D-UI-1) |
| enter | push Collection Detail for the selected row (`activate`: `stackEntry{scrCollection, mi: row}`, action cursor reset) — doc 08; cmd-bar hint "enter open" |
| ← → | sub-tab: ← back to Mods (doc 06), → stays here; switching resets cursor + scroll (one shared list state per `scrLibrary`) |
| g · i · o · / | no-ops on this tab — guarded to the Mods sub-tab (`screenKey` checks `libTab == 0`): no hidden state mutation, no invisible filter input. The tab strip renders on both tabs but the filter/sort options line belongs to the Mods tab only (`libTabsLine` branches on `libTab`) |
| esc · tab · mouse | esc: back (pop) ▸ else focus sidebar ("esc back" advertised while the sidebar is visible); tab: sidebar ↔ content; click select · click-again open · wheel scroll |
| F1 / ? · ctrl+P · ctrl+J · ctrl+L · q | global: help · palette · jobs · messages · quit |

## States
- **empty**: no downloaded revisions → column-header row + "(nothing here yet)" (`renderRows`); title meta "0 collections".
- **narrow (D-UI-13)**: sidebar auto-collapses <110; the tab strip truncates inside its budget (`libTabsLine`); fixed columns GAME 13 · REV 5 · MODS 6 · SIZE 8 · STATUS 17 truncate per-cell (`truncPad`), NAME flexes; frame contract holds at 80×24 (Session-4 matrix stacks + the `assertFrame` cmd-bar-bottom guard).
- **error**: none rendered; production: revision-resolve / update-check failures → toast + `ctrl+L` log; add-from-link validates the scheme ("! Not an nxm:// link", verified in the palette dialog).

## Production notes
- Services per Plan 02 §4: Library row (`library, sources`, phase 3) + Collection rows (`collection`, phase 6) — card data from the collections store; "⇡ update rN" badge from the revision update check (`GetLastPublishedRevisionNumber` analog, Analysis 03 §b8).
- Mockup fakes: two static `fakeCollections()` entries; statuses flip only via the doc 08 dialogs. The column-header row renders like the Mods tab's (`headerLine`, restored in `5b957ed` — visible in the frame).
- Both sub-tab quirks found during extraction are fixed in the mockup: filter-key scoping (`5b957ed`) and cmd-bar hints (`0806a3b` — this tab shows "enter open · ←→ mods/collections" instead of the Mods-tab filter hints). Production keeps keys **and** hints scoped per sub-tab (D-UI-8/D-UI-9).
- Status enum (`collEntry.status`): installed · update available · downloaded; C# opens downloaded-not-installed revisions in CollectionDownloadPage (Analysis 03 §b8) — the TUI routes to the collection install-wizard overlay instead. Cross-refs: doc 06 (Mods tab) · doc 08 (detail + actions).
