# 18 — Dialogs — Apocrypha.TUI Wireframe

> Hosted by: **dialog primitive** — the second of the two modal primitives (D-UI-2) · Production: backlog 2.2 · `internal/ui/shell` — `Prompt(spec) → (buttonID, inputText)` (Plan 02 §4)
> Spec: Analysis 03 §b20 — the C# `DialogFactory` (title/text/markdown/input-label/`DialogButtonDefinition` with Accept·Reject·Destructive·Primary styling) collapses into this one shape; §e — markdown bodies degrade to plain text
> Decisions: D-UI-2 · D-UI-10 ($EDITOR handoff button on the file-preview dialog)
> Frozen against mockup `5b957ed`. Frames: headless `-dump`, hybrid · standard · dark · 118×30 (capture-settings note: doc 16 header); each dialog shown over the screen that triggers it. Focus trap: doc 16 header — `q` never quits while a dialog is open; mouse is ignored.

## The primitive (D-UI-2)

**Anatomy** (`dialogSpec` → `dialogView`, top → bottom): title · wrapped body lines · optional labelled single-line input field · right-aligned button row · footer hint `tab move · enter confirm · esc cancel`. Geometry: width `min(58, w−14)`; content clipped at `h−4` rows (`capOverlay`) so the framed dialog never breaks the D-UI-4 contract, at 80×24 included.

**Rules:**
- The selected button renders highlighted; **destructive buttons get danger styling and are never the default** — destructive dialogs default to `Cancel`, affirmative dialogs to the action button.
- `esc` = the `Cancel` button *without running any action*: **"nothing written"**.
- Confirm runs the selected button's action with the trimmed input text; the dialog always closes first — one modal at a time (e.g. mod detail → Install closes the dialog, then the FOMOD overlay opens, doc 17).
- Input dialogs start with the field focused (caret `█`); arrow keys move the *button* selection even while typing (single-line field, no cursor navigation).
- A dialog takes precedence over any overlay in routing and compositing; in practice surfaces never stack — each closes before the next opens.

### Keys — every dialog (`dialogKey`)
| Key | Action |
|---|---|
| `esc` | cancel — close, no action |
| `tab` / `shift+tab` | leave input focus; then cycle buttons |
| `← ↑` / `→ ↓` | move button selection |
| `enter` | input focused → blur the field (second `enter` confirms); else run selected button |
| printable · `backspace` | edit the input while focused (ctrl/alt chords ignored) |

## New loadout — `F2` (input dialog)

Trigger: `F2` on the Game (loadouts) screen (doc 03; spec Analysis 03 §b5 create-loadout). Field `Name`, focused on open. Buttons `Cancel | Create` (default **Create**). Empty name → dialog closes, toast `! Loadout name empty — nothing created`. Create → loadout at rev 1 (body copy: starts empty, install from the Library afterwards), sidebar rebuilds, toast `✓ Created loadout <name>`.

### Frame — over the Game (loadouts) screen · hybrid · standard · dark · 118×30
```text
Apocrypha   Skyrim SE  ›  Loadouts                                                                  3 games · 24 items
──────────────────────────────────────────────────────────────────────────────────────────────────────────────────────
╭────────────────────────────╮  Skyrim Special Edition                                          steam · appid 489830  
│ MENU                       │                                                                                        
│ ▸ Home                     │    ~/.local/share/Steam/steamapps/common/Skyrim Special Edition                        
│   Games                    │    proton: ~/.local/share/Steam/steamapps/compatdata/489830/pfx                        
│   Library                  │    ● Vanilla+ applied · rev 42 · 2 minutes ago                                         
│   Downloads                │                                                                                        
│ GAMES                    ╭──────────────────────────────────────────────────────────────╮                           
│   Skyrim Special Editi… ●│                                                              │US       LAST APPLIED      
│     Vanilla+            ✓│  New loadout — Skyrim Special Edition                        │plied    2 minutes ago     
│     Modded Madness       │                                                              │         3 days ago        
│     Testing              │    A fresh loadout starts empty; install mods from the       │         never             
│   Fallout 4             ●│    Library afterwards.                                       │                           
│   Lethal Company        ●│                                                              │                           
│ SYSTEM                   │    Name: [ █ ]                                               │                           
│   Settings               │                                                              │                           
│                          │                                      [ Cancel ]  [ Create ]  │                           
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
 enter open loadout · F2 new loadout · F3 external · F5 diagnostics · x unmanage ·  F1 help · ctrl+P palette · q quit 
```

## Unmanage game — `x` (destructive confirm)

Trigger: `x` on the Games screen (managed row; doc 02 — unmanaged rows get an info toast instead) or `x` on the game's Game (loadouts) screen (doc 03). Spec: Analysis 03 §b4 (`RemoveAllLoadoutsCommand`/`RemoveGame`). The body states the blast radius: N loadouts leave management; **game files on disk are NOT touched; library archives are kept** (the C# overlay additionally offered "delete downloads?" — v0.1 keeps archives, and the body copy is the contract). Buttons `Cancel (default) | Unmanage (danger)`. Confirm → game flips to unmanaged, loadouts dropped, navigation resets to the Games root, toast `! Unmanaged <game>`.

### Frame — over the Games screen · hybrid · standard · dark · 118×30
```text
Apocrypha   Games                                                                                   3 games · 24 items
──────────────────────────────────────────────────────────────────────────────────────────────────────────────────────
╭────────────────────────────╮  Games                                                         4 detected · 3 managed  
│ MENU                       │                                                                                        
│ ▸ Home                     │    NAME        STORE   LOADOUTS  STATUS        PATH                                    
│   Games                    │  ▸ Skyrim Sp…  steam   3         ● managed     ~/.local/share/Steam/steamapps/common/  
│   Library                  │    Fallout 4   steam   2         ● managed     ~/.local/share/Steam/steamapps/common/  
│   Downloads                │    Lethal Co…  steam   1         ● managed     ~/.local/share/Steam/steamapps/common/  
│ GAMES                    ╭──────────────────────────────────────────────────────────────╮e/Steam/steamapps/common/  
│   Skyrim Special Editi… ●│                                                              │                           
│     Vanilla+            ✓│  Unmanage Skyrim Special Edition?                            │                           
│     Modded Madness       │                                                              │                           
│     Testing              │    This removes 3 loadouts from management.                  │                           
│   Fallout 4             ●│    Game files on disk are NOT touched; library archives are  │                           
│   Lethal Company        ●│    kept.                                                     │                           
│ SYSTEM                   │                                                              │                           
│   Settings               │                                    [ Cancel ]  [ Unmanage ]  │                           
│                          │                                                              │                           
│                          │  tab move · enter confirm · esc cancel                       │                           
│                          │                                                              │                           
│                          ╰──────────────────────────────────────────────────────────────╯                           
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

## Update collection — confirm

Trigger: Collection detail screen (doc 08) → "Update to revision N" action — only offered while status is `update available`; otherwise toast `! Already on the latest revision (rN)`. Spec: Analysis 03 §b8 (update check via `GetLastPublishedRevisionNumber`). Body: `<name>: revision N → N+1`; new downloads are fetched first; local tweaks in optional mods are preserved (3-way merge where possible). Buttons `Cancel | Update to r<N+1>` (default **Update**). Confirm → revision bumps, status → `installed`, downloads queue (toast `⇣ Updating collection — 1 new download queued`).

### Frame — over the Collection detail screen · hybrid · standard · dark · 118×30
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

## Full dialog inventory

Every `dialogSpec` in the app (mockup `overlay.go`), with trigger, buttons (**bold** = default, `(danger)` = destructive styling), input field, the wireframe doc that shows it in context, and where its frame lives. Dialogs 1–2 share one builder; rows 4/5/13 are framed in this doc.

| # | Dialog | Trigger | Buttons (default bold) | Input | Context doc | Frame |
|---|---|---|---|---|---|---|
| 1 | Apply loadout | `F9` on Mods / Apply-diff · palette "Apply …" | Cancel · Show diff · **Apply** | — | 04 · 12 | 04 |
| 2 | Apply — nothing pending (info variant) | same triggers with 0 pending changes | **Close** | — | 04 | — |
| 3 | Manage game | `enter` on unmanaged game (Games) | Cancel · **Manage** | — | 02 | — |
| 4 | Unmanage game | `x` on Games screen (managed row) or Game screen | **Cancel** · Unmanage (danger) | — | 02 · 03 | 18 (here) |
| 5 | New loadout | `F2` on Game screen | Cancel · **Create** | Name | 03 | 18 (here) |
| 6 | Mod detail | `enter` on Library row (Mods tab) | Close · **Install → \<loadout\>** (FOMOD items → wizard, doc 17) | — | 06 | 06 |
| 7 | Revision diff | `enter` on Revisions row | **Close** | — | 05 | — |
| 8 | Diagnostics detail | `enter` on Diagnostics row | **Close** | — | 11 | — |
| 9 | File conflict report | `enter` on Rules → Conflicts row | **Close** | — | 13 | 13 |
| 10 | File preview | `enter` on Group-files file / External-changes row | **Close** · Edit in $EDITOR (text files only, D-UI-10) · Delete file (danger) | — | 14 · 15 | 14 |
| 11 | Ingest external changes | `i` on External changes | Cancel · **Ingest all** | — | 15 | 15 |
| 12 | Keep external changes | `x` on External changes | Cancel · **Keep all** | — | 15 | — |
| 13 | Update collection | Collection detail → Update action | Cancel · **Update to r\<N+1\>** | — | 08 | 18 (here) |
| 14 | Uninstall collection | Collection detail → Uninstall action | **Cancel** · Uninstall (danger) | — | 08 | — |
| 15 | Install collection from link | palette "Install collection from link…" | Cancel · **Resolve** · Open wizard | Link (prefilled `nxm://…`) | 17 (wizard entry) | — |

Row 15: `Open wizard` is a mockup demo shortcut that skips resolution — the production flow is Resolve → wizard (doc 17).

**Production notes (2.2):** one Dialog component; `dialogSpec` maps 1:1 onto Plan 02 §4's `Prompt(spec) → (buttonID, inputText)` and covers the C# `DialogButtonDefinition` roles (Analysis 03 §b20). Bodies render plain text (§e). No business logic inside dialogs — button actions call services; inline tx/logic in dialog handlers was the C# leak pattern (§d). Content taller than the `h−4` cap is clipped (`capOverlay`) — design body copy to fit; no dialog scrolling in v0.1.
