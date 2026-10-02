# 15 — External Changes — Apocrypha.TUI Wireframe

> Screen `scrExternal` · Production: backlog 2.4 · package `internal/ui/screens/external` (Plan 02 §4)
> Spec: Analysis 03 §b3 (external-changes detection, 3-way Cancel/Keep/Clean) + LeftMenu "External Changes (when overrides group exists)" + §d4 `GetExternalChangesItems` · Plan 02 §4 Games row ("external-changes prompt") + §3 execute ops · Decisions: D-UI-1 (`x` not `k`), D-UI-2, D-UI-13 · frozen against mockup `5b957ed`

## Purpose
Per-managed-game review of files modified/added/deleted **outside Apocrypha** since the last
apply, with two bulk dispositions: **ingest** (CAS backup + external-change revision — fully
revertable) and **keep** (mark ignored, disk untouched); Enter previews a row. C# parity: the
External Changes left-menu entry and `MyGamesViewModel` detection over `LoadoutOverridesGroup`
(§b3/§d4); the manage-game 3-way dialog's Clean/wipe path stays in that flow (doc 02) — this
screen is the after-the-fact review.

## Entry points
- **F3 on the Game (loadouts) screen** — game-scoped push (`gi` set, `li` −1): the breadcrumb
  reads `Skyrim SE › External changes` and the status line carries no loadout segment.
- Palette **"Review external changes"** (context-gated; routes Game → External).
- F3 means **Rules** on the Mods screen (doc 13) — same key, context decides.

## Reference frame — shape C hybrid · standard · dark · 118×30
```text
Apocrypha   Skyrim SE  ›  External changes                                                          3 games · 24 items
──────────────────────────────────────────────────────────────────────────────────────────────────────────────────────
╭────────────────────────────╮  External changes — Skyrim SE                                      6 since last apply  
│ MENU                       │    i ingest all → CAS + journal · x keep (ignore)                                      
│ ▸ Home                     │                                                                                        
│   Games                    │  ▸ Data/Skyrim.ini                                 modified    2 hours ago   4 KB      
│   Library                  │    Data/SkyrimPrefs.ini                            modified    2 hours ago   9 KB      
│   Downloads                │    Data/meshes/actor/dragon/dragon_skeleton.nif    modified    yesterday     410 KB    
│ GAMES                      │    Data/screenshots/20260928_141201.png            added       2 days ago    2.2 MB    
│   Skyrim Special Editi… ●  │    Data/old_save_backup.esp                        deleted     3 days ago    —         
│     Vanilla+            ✓  │    skse64_steam_loader.dll                         modified    4 days ago    180 KB    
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
 enter preview · i ingest all · x keep all · esc back                               F1 help · ctrl+P palette · q quit 
```
Columns: PATH (flex) · CHANGE (10 — `modified` warn · `added` ok · `deleted` err) · WHEN (12) ·
SIZE (8, right). Meta: `6 since last apply`; the sub-header echoes the bulk keys:
`i ingest all → CAS + journal · x keep (ignore)`. No column-header row.

### Ingest-all confirm (`i` — `extIngestDialog`)
```text
Apocrypha   Skyrim SE  ›  External changes                                                          3 games · 24 items
──────────────────────────────────────────────────────────────────────────────────────────────────────────────────────
╭────────────────────────────╮  External changes — Skyrim SE                                      6 since last apply  
│ MENU                       │    i ingest all → CAS + journal · x keep (ignore)                                      
│ ▸ Home                     │                                                                                        
│   Games                    │  ▸ Data/Skyrim.ini                                 modified    2 hours ago   4 KB      
│   Library                  │    Data/SkyrimPrefs.ini                            modified    2 hours ago   9 KB      
│   Downloads                │    Data/meshes/actor/dragon/dragon_skeleton.nif    modified    yesterday     410 KB    
│ GAMES                    ╭──────────────────────────────────────────────────────────────╮   2 days ago    2.2 MB    
│   Skyrim Special Editi… ●│                                                              │   3 days ago    —         
│     Vanilla+            ✓│  Ingest external changes                                     │   4 days ago    180 KB    
│     Modded Madness       │                                                              │                           
│     Testing              │    6 file(s) changed outside Apocrypha.                      │                           
│   Fallout 4             ●│                                                              │                           
│   Lethal Company        ●│    Each file is backed up to the CAS and recorded as an      │                           
│ SYSTEM                   │    external-change revision — fully revertable.              │                           
│   Settings               │                                                              │                           
│                          │                                  [ Cancel ]  [ Ingest all ]  │                           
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
 enter preview · i ingest all · x keep all · esc back                               F1 help · ctrl+P palette · q quit 
```
Buttons `Cancel | Ingest all`, default **Ingest all** (`sel: 1`). Body: count + the CAS-backup /
revision guarantee ("fully revertable").

### Keep-all confirm (`x` — `extKeepDialog`, no frozen dump)
"Keep external changes" — `Mark N file(s) as kept — Apocrypha will not re-prompt about them;
disk state stays untouched.` Buttons `Cancel | Keep all`, default **Keep all**.
**Deviation:** the binding is `x`, not `k` — `k` is the silent vim-up alias and cannot be
rebound (D-UI-1); `x` matches its cancel/discard semantics on Games/Downloads (Session-4 log).

## Keys
| Key | Action |
|---|---|
| `↑ ↓` (+ silent `j k`, D-UI-1) | move cursor |
| `pgup` `pgdn` · `home` `end` | page (h−10) · first / last row |
| `enter` | shared file-preview dialog for the row's path (`activate` case `scrExternal` → `previewDialog`; Edit button follows `isTextFile` — doc 14) |
| `i` | ingest-all confirm dialog |
| `x` | keep-all confirm dialog (`xAction` case `scrExternal`) |
| `esc` | back to the Game screen |
| click · click again · wheel | select · preview · scroll |
| dialog + globals | docs 18 / 00 (`q` trapped while a dialog is open) |

## States
- **empty**: nothing detected → `(nothing here yet)`, meta `0 since last apply`; C# shows the
  entry only when an overrides group exists (Analysis 03 LeftMenu) — production mirrors that gate.
- **narrow (D-UI-13)**: PATH ellipsizes; CHANGE/WHEN/SIZE hold their fixed widths; at 80 cols the
  status line's right segment drops the rate budget first (D-UI-3); ladder per doc 00.
- **error**: a file vanishing between scan and ingest, or a hash mismatch, fails the job →
  toast/status segment; execute order backs up to CAS **before** ingesting (Plan 02 §3:
  `BackupFile→CAS · IngestFromDisk→overrides group`), so a failure leaves disk untouched.

## Production notes
- Fed by the `internal/sync` disk indexer + classify (`disk_state` vs `previousApplied`, Plan 02
  §3; §4 Games-row services: detect, loadout, sync — phase 2). Ingest writes a journal revision +
  CAS refs (Plan 02 §2); the result shows up in Revisions (doc 05) and as a Diagnostics info
  entry ("N external changes ingested since last apply", doc 11).
- Keep = a persisted disposition that stops re-prompting (C# Keep semantics, §b3); the mockup
  only toasts (`✓ Marked N changes as kept`).
- Mockup fakes 6 rows (`fakeExternalChanges`); ingest/keep are toasts; preview reuses the doc-14
  dialog including its `$EDITOR` gate (D-UI-10 — e.g. `Skyrim.ini` editable, `.nif`/`.png` not).
- Cross-refs: doc 02 Games (manage-game 3-way dialog, §b3) · doc 03 Game screen (F3 origin) · doc 14 (preview).
