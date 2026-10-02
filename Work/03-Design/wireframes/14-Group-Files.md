# 14 — Group Files — Apocrypha.TUI Wireframe

> Screen `scrGroupFiles` · Production: backlog 2.4 · package `internal/ui/screens/groupfiles` (Plan 02 §4)
> Spec: Analysis 03 §a Loadout Group Files (p45) + Text Editor (p46 — dropped) · Plan 02 §4 Mods-in-loadout row + §1 `domain/loadout`, `store/cas` · Decisions: D-UI-10, D-UI-2, D-UI-13 · frozen against mockup `b6dfeb2`

## Purpose
File tree of one mod's loadout group: read-only preview, `$EDITOR` handoff for text files,
danger-confirmed delete. C# parity: LoadoutGroupFilesPage (p45 — file tree of a mod group, open
editor, delete file/folder via `LoadoutItemGroupHelpers` raw tx, §d7). The C# Text Editor page
(p46) is **dropped by D-UI-10** — preview + `$EDITOR` handoff keeps its save semantics:
re-hash + `BackupFiles` + tx update (`TextEditorPageViewModel.SaveCommand :85-113`).

## Entry points
- **`enter` or `v` on Mods** with a mod selected — both route through `openGroupFiles` (enter
  added in `5b957ed`, fixing the dead click-again affordance): seeds the per-mod tree on push and
  carries the mod index in the stack entry (`stackEntry.mi`); title and breadcrumb show the mod
  name. `viewGroupFiles` also lazy-builds the tree if empty.
- No palette entry (the session-4 palette additions are Rules / external / health / diff only).
- The preview dialog is shared with the External-changes screen (doc 15).

## Reference frame — shape C hybrid · standard · dark · 118×30
```text
Apocrypha   Skyrim SE  ›  Vanilla+  ›  Files                                                        3 games · 24 items
──────────────────────────────────────────────────────────────────────────────────────────────────────────────────────
╭────────────────────────────╮  Files — SkyUI                                                                5 files  
│ MENU                       │    enter: expand/collapse · files preview read-only · edit via $EDITOR                 
│ ▸ Home                     │                                                                                        
│   Games                    │    ▾ SkyUI                                                                             
│   Library                  │      ▾ Data                                                                            
│   Downloads                │        ▾ meshes                                                                        
│ GAMES                      │            steelhelmet.nif                                                      82 KB  
│   Skyrim Special Editi… ●  │            ironhelm.nif                                                         76 KB  
│     Vanilla+            ✓  │        ▾ textures                                                                      
│     Modded Madness         │          ▾ armor                                                                       
│     Testing                │              steel_d.dds                                                       2.1 MB  
│   Fallout 4             ●  │              steel_n.dds                                                       1.8 MB  
│   Lethal Company        ●  │        SkyUI.ini                                                                 1 KB  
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
 enter preview / expand · esc back                                                  F1 help · ctrl+P palette · q quit 
```
Title meta counts non-directory nodes (`5 files`). The sub-header is the D-UI-10 contract in one
line: `enter: expand/collapse · files preview read-only · edit via $EDITOR`. Tree renders like the
apply-diff tree (doc 12) minus state glyphs: root node = mod name, 2-space indent per depth, dirs
bold with `▾`/`▸` (`gfCollapsed`), sizes right-aligned in 10 cells. No column-header row; the
cursor row is reverse video (`rowSel`), invisible in the ANSI-stripped dump.

### File preview dialog — the D-UI-10 `$EDITOR` handoff (`previewDialog`)
```text
Apocrypha   Skyrim SE  ›  Vanilla+  ›  Files                                                        3 games · 24 items
──────────────────────────────────────────────────────────────────────────────────────────────────────────────────────
╭────────────────────────────╮  Files — SkyUI                                                                5 files  
│ MENU                       │    enter: expand/collapse · files preview read-only · edit via $EDITOR                 
│ ▸ Home                     │                                                                                        
│   Games                    │    ▾ SkyUI                                                                             
│   Library                ╭──────────────────────────────────────────────────────────────╮                           
│   Downloads              │                                                              │                           
│ GAMES                    │  File — Skyrim.ini                                           │                    82 KB  
│   Skyrim Special Editi… ●│                                                              │                    76 KB  
│     Vanilla+            ✓│    [General]                                                 │                           
│     Modded Madness       │    sLanguage=ENGLISH                                         │                           
│     Testing              │    uGridsToLoad=5                                            │                   2.1 MB  
│   Fallout 4             ●│    [Display]                                                 │                   1.8 MB  
│   Lethal Company        ●│    iMaxAnisotropy=16                                         │                     1 KB  
│ SYSTEM                   │    fShadowDistance=3000.0                                    │                           
│   Settings               │                                                              │                           
│                          │    … 142 lines total — full edit via $EDITOR (D-UI-10)       │                           
│                          │                                                              │                           
│                          │             [ Close ]  [ Edit in $EDITOR ]  [ Delete file ]  │                           
│                          │                                                              │                           
│                          │  tab move · enter confirm · esc cancel                       │                           
│                          │                                                              │                           
│                          ╰──────────────────────────────────────────────────────────────╯                           
│                            │                                                                                        
│                            │                                                                                        
│                            │                                                                                        
╰────────────────────────────╯                                                                                        
 ⇣ 1 active · 45% · 3.2 MB/s │ Vanilla+ · 1 pending change │ ⚡ Jaeger (premium)           C hybrid · standard · dark 
 enter preview / expand · esc back                                                  F1 help · ctrl+P palette · q quit 
```
(Dump artifact: `-dialog preview` hardcodes `Skyrim.ini` as the target — content representative.)
Buttons: **Close** · **Edit in $EDITOR** — only for text extensions `.ini .txt .cfg .json .xml
.toml` (`isTextFile`) · **Delete file** (danger). Binary files get `(binary file — no text
preview)` + sha256/CAS note and **no** Edit button (`fakeFilePreview`). The mockup toasts the
handoff; production: extract from CAS → temp file → suspend the TUI for `$EDITOR` → on save
re-hash + backup + tx update (D-UI-10). Delete keeps the previous copy in the CAS and bumps the
revision (real = journal delete + CAS backup — `DeleteFromDisk (only w/ CAS backup)`, Plan 02 §3).

## Keys
| Key | Action |
|---|---|
| `↑ ↓` (+ silent `j k`, D-UI-1) | move cursor over **visible** rows (`gfVisible` skips collapsed subtrees) |
| `pgup` `pgdn` · `home` `end` | page (h−10) · first / last node |
| `enter` | directory: toggle collapse/expand; file: preview dialog (`activate` case `scrGroupFiles`) |
| `esc` | back to Mods (inside the dialog: close it) |
| click · click again · wheel | select · open · scroll |
| dialog: `tab` `←→` `enter` `esc` | move across Close · Edit in $EDITOR · Delete file; confirm; cancel |
| globals | doc 00 (`q` trapped while the dialog is open) |

## States
- **empty**: group without files → `(nothing here yet)`, meta `0 files`.
- **narrow (D-UI-13)**: name column floor 20, size column keeps its 10 cells, rows hard-truncate;
  ladder per doc 00.
- **error**: preview/delete operate on CAS content — a missing blob or an unset `$EDITOR` must
  fail as toast/dialog with disk state untouched; the mockup models neither (it is extension-gated
  preview only).

## Production notes
- Fed by `domain/loadout` group listings (`files(id, item_id, target_path, sha256, size)` —
  Plan 02 §2) and `store/cas` for content; delete and `$EDITOR`-save write journal + CAS per
  Plan 02 §2–3. Domain logic for group deletes must live in services, not the screen (§d7).
- Mockup fakes the tree per mod name (`fakeGroupFiles`) and previews via `fakeFilePreview`;
  Edit and Delete are toasts only.
- The preview's binary gate is extension-based and incomplete in the mockup — `.png`/`.dll`/`.esp`
  fall into the generic *text* branch of `fakeFilePreview`; production should treat everything
  `isTextFile` rejects as binary (no preview body, no Edit button).
- Cross-refs: doc 04 Mods (`enter`/`v` origin) · doc 12 (tree render) · doc 15 (shared preview) · doc 18.
