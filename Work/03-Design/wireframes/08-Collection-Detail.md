# 08 — Collection Detail — Apocrypha.TUI Wireframe

> Screen `scrCollection` · Production: backlog 2.4 · package `internal/ui/screens/collection` (Plan 02 §4)
> Spec: Analysis 03 §a pages table — Collection read-only (p41) · §b8 collection flows · Plan 02 §4 "Collection detail" row · Decisions: D-UI-1, D-UI-2, D-UI-13 · frozen against mockup `b6dfeb2`

## Purpose
Read-only detail of one downloaded Nexus collection + a five-row ACTIONS list: info header (revision · mods (+optional) · size; endorsed · downloads · % positive; status badge), wrapped description, actions run with Enter. C# parity: CollectionLoadoutPage (`CollectionLoadoutViewModel` — Analysis 03 §a p41): enable/disable whole, uninstall, view page, update to newer revision, "Make local editable copy".

## Entry points
- Library ▸ Collections tab (doc 07) → Enter on a row — pushed on the screen stack with the row index (`mi`); esc pops back
- No palette/deep-link entry in the mockup — `scrCollection` is only reached from the Collections tab (install-from-link opens the wizard overlay instead)

## Reference frame — shape C hybrid · standard · dark · 118×30
```text
Apocrypha   Collection                                                                              3 games · 24 items
──────────────────────────────────────────────────────────────────────────────────────────────────────────────────────
╭────────────────────────────╮  Curated Vanilla+                                                           Skyrim SE  
│ MENU                       │    revision 17 · 5 mods (+3 optional) · 76 MB                                          
│ ▸ Home                     │    endorsed 412 · 8.9K downloads · 94% positive                                        
│   Games                    │    status: ⇡ update available → r18                                                    
│   Library                  │                                                                                        
│   Downloads                │    A hand-picked stability-first collection: bugfixes, UI, and light visuals. No       
│ GAMES                      │    gameplay overhauls.                                                                 
│   Skyrim Special Editi… ●  │                                                                                        
│     Vanilla+            ✓  │  ACTIONS                                                                               
│     Modded Madness         │  ▸ Disable whole collection                                                            
│     Testing                │    Update to revision 18 (current r17)                                                 
│   Fallout 4             ●  │    Make local editable copy                                                            
│   Lethal Company        ●  │    View on Nexus                                                                       
│ SYSTEM                     │    Uninstall collection                                                                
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
 enter run action · esc back                                                        F1 help · ctrl+P palette · q quit 
```
### Update-confirm dialog — Enter on "Update to revision N+1"
```text
Apocrypha   Collection                                                                              3 games · 24 items
──────────────────────────────────────────────────────────────────────────────────────────────────────────────────────
╭────────────────────────────╮  Curated Vanilla+                                                           Skyrim SE  
│ MENU                       │    revision 17 · 5 mods (+3 optional) · 76 MB                                          
│ ▸ Home                     │    endorsed 412 · 8.9K downloads · 94% positive                                        
│   Games                    │    status: ⇡ update available → r18                                                    
│   Library                  │                                                                                        
│   Downloads              ╭──────────────────────────────────────────────────────────────╮nd light visuals. No       
│ GAMES                    │                                                              │                           
│   Skyrim Special Editi… ●│  Update collection                                           │                           
│     Vanilla+            ✓│                                                              │                           
│     Modded Madness       │    Curated Vanilla+: revision 17 → 18.                       │                           
│     Testing              │                                                              │                           
│   Fallout 4             ●│    New downloads are fetched first; local tweaks in          │                           
│   Lethal Company        ●│    optional                                                  │                           
│ SYSTEM                   │    mods are preserved (3-way merge where possible).          │                           
│   Settings               │                                                              │                           
│                          │                               [ Cancel ]  [ Update to r18 ]  │                           
│                          │                                                              │                           
│                          │  tab move · enter confirm · esc cancel                       │                           
│                          │                                                              │                           
│                          ╰──────────────────────────────────────────────────────────────╯                           
│                            │                                                                                        
│                            │                                                                                        
│                            │                                                                                        
│                            │                                                                                        
│                            │                                                                                        
╰────────────────────────────╯                                                                                        
 ⇣ 1 active · 45% · 3.2 MB/s │ ⚡ Jaeger (premium)                            rl 180/200 · C hybrid · standard · dark 
 enter run action · esc back                                                        F1 help · ctrl+P palette · q quit 
```

## Keys
| Key | Action |
|---|---|
| ↑ ↓ · pgup pgdn · home end | select among the 5 ACTIONS rows (`collActions`; `hjkl` silent aliases, D-UI-1) |
| enter | run the selected action (`runCollAction`) — per-row semantics below |
| esc | back — pops to Library ▸ Collections (advertised as "esc back" in the cmd bar) |
| click · click again · wheel | select action row · run it · scroll (rows hit-tested via `lay.rows`) |
| dialogs: tab · ←→ · enter · esc | cycle/choose button · confirm · cancel (dialog primitive, D-UI-2) |
| F1 / ? · ctrl+P · ctrl+J · ctrl+L · q | global: help · palette · jobs · messages · quit |

Action rows — labels are status-dependent (verified `collActions` + `runCollAction`):
- **Disable / Enable whole collection** — label flips with status; toggles installed ↔ disabled, toast "all mods toggled off/on"
- **Update to revision N+1 (current rN)** — label only when an update is available; opens the update confirm (frame 2; default = Update button): confirm → rev++, status ✓ installed, "1 new download queued" toast; when already current → "! Already on the latest revision (rN)" toast
- **Make local editable copy** — toast in the mockup; production `CollectionCreator.MakeEditableLocalCollection`
- **View on Nexus** — xdg-open the collection page
- **Uninstall collection** — danger styling (reverse video when selected); danger-confirm (default = Cancel): confirm → status "not installed", pops back to Library, toast: game files restored from CAS, downloaded archives stay in the library

## States
- **empty**: "(none selected)" title fallback when no collection is referenced (defensive; unreachable via the Enter route).
- **narrow (D-UI-13)**: description wraps at content width−4 (`wrapPlain` — visible in the reference frame: the sidebar leaves 84 content cols); action labels truncate at width−6; frame contract holds at 80×24 (Session-4 matrix stacks).
- **error**: update on the latest revision → warning toast; destructive/irreversible actions always route through confirm dialogs — no single keystroke can uninstall.

## Production notes
- Services per Plan 02 §4: `collection` (phase 6). Mockup fakes: every action is a toast/local state flip on `collEntry`; both dialogs are wired but their effects are mocked.
- Production wiring: enable/disable whole = bulk toggle honoring collection-required locks (`HandleToggleItemEnabledState`, Analysis 03 §d2); update = revision check + `CollectionDownloader` fetch; uninstall = CAS restore + archive retention (dialog copy is the contract).
- Both confirms route through the single dialog primitive (D-UI-2): update dialog `sel:1` (Update focused), uninstall dialog `sel:0` (Cancel focused) + danger button styling.
- Cross-refs: doc 07 (entry list + status badges) · collection install-wizard overlay (fresh installs/manual downloads, separate doc) · doc 09 (updates queue downloads).
