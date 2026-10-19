# 12 — Apply Diff — Apocrypha.TUI Wireframe

> Screen `scrApplyDiff` · Production: backlog 2.4 · package `internal/ui/screens/applydiff` (Plan 02 §4)
> **IMPLEMENTED 2026-10-19 (5.4 polish) as a flat list, not yet the tree:** the
> pending-apply overlay now carries the wireframe summary line
> (`+N −N ~N files · X.X MB`) and path-sorted `+ − ~` rows; the palette's
> "Show pending apply diff" opens it for the last-opened loadout. The
> tree/collapse/apply-from-tree form stays deferred (Work/05).
> Spec: Analysis 03 §b12 + §a Apply Diff page (p44, `DiffTreeViewModel` + `ISynchronizerService`) · Plan 02 §4 Loadout-footer row (Apply/status/Launch/Recognize/**Diff** — sync, jobs) + §3 pipeline · Decisions: D-UI-2, D-UI-13 · frozen against mockup `b6dfeb2`

## Purpose
File-tree preview of everything the next apply will change: `+` add / `−` remove / `~` replace
nodes with per-file sizes, collapsible directories, a `+N −N ~N files · X.X MB` summary, and apply
straight from the tree. C# parity: ApplyDiffPage (Analysis 03 p44 — "File-tree preview of pending
sync changes", `DiffTreeViewModel` + `ISynchronizerService`, Refresh), reached from the Apply
control's "Show changes" (§b12).

## Entry points
- **F9 on Mods → apply-confirm dialog → `Show diff`** — buttons `Cancel | Show diff | Apply`,
  default selection **Apply** (`applyDialog`, overlay.go); Show diff pushes the screen with the
  loadout context from `topContext()`.
- Palette **"Show pending apply diff"** (context-gated on a loadout).
- **F9 on this screen** re-opens the apply-confirm dialog — apply without going back
  (`screenKey` case `f9` fires on `scrMods` *and* `scrApplyDiff`).

## Reference frame — shape C hybrid · standard · dark · 118×30
```text
Apocrypha   Skyrim SE  ›  Vanilla+  ›  Apply diff                                                   3 games · 24 items
──────────────────────────────────────────────────────────────────────────────────────────────────────────────────────
╭────────────────────────────╮  Apply diff — Vanilla+                                        +3 −2 ~3 files · 8.3 MB  
│ MENU                       │    + add  − remove  ~ replace  enter expand/collapse · F9 apply                        
│ ▸ Home                     │                                                                                        
│   Games                    │    ~ ▾ Data                                                                            
│   Library                  │      ~ ▾ meshes                                                                        
│   Downloads                │        ~ ▾ clutter                                                                     
│ GAMES                      │          ~   steelhelmet.nif                                                 82 KB     
│   Skyrim Special Editi… ●  │          ~   ironhelm.nif                                                    76 KB     
│     Vanilla+            ✓  │      − ▾ Immersive Citizens                                                            
│     Modded Madness         │        −   iCAI_overrides.esp                                               1.2 MB     
│     Testing                │        −   iCAI_data.pex                                                    340 KB     
│   Fallout 4             ●  │      + ▾ Ordinator                                                                     
│   Lethal Company        ●  │        +   Ordinator.esm                                                    2.4 MB     
│ SYSTEM                     │        +   perks_interface.swf                                              118 KB     
│   Settings                 │      ~ ▾ textures                                                                      
│                            │        ~ ▾ worldspace                                                                  
│                            │          ~   map.dds                                                        4.1 MB     
│                            │    + ▾ SKSE                                                                            
│                            │      + ▾ Plugins                                                                       
│                            │        +   fiss.cfg                                                           1 KB     
│                            │                                                                                        
│                            │                                                                                        
│                            │                                                                                        
│                            │                                                                                        
│                            │                                                                                        
╰────────────────────────────╯                                                                                        
 ⇣ 1 active · 45% · 3.2 MB/s │ Vanilla+ · 1 pending change │ ⚡ Jaeger (premium)           C hybrid · standard · dark 
 enter expand/collapse · F9 apply · esc back                                        F1 help · ctrl+P palette · q quit 
```
Summary meta from `diffStats`: counts of non-dir nodes per state + summed size (`%.1f MB`; the
frame's `+3 −2 ~3 files · 8.3 MB` matches `fakeDiffTree`). Legend line doubles as inline help:
colored `+ add  − remove  ~ replace` (ok/err/warn) + `enter expand/collapse · F9 apply`. Tree:
2-space indent per depth; directories bold with `▾` expanded / `▸` collapsed (`diffMark` over
`diffCollapsed`); files carry the colored state glyph; sizes right-aligned in 10 cells. Multiple
roots are allowed (`Data`, `SKSE`); everything starts expanded. No column-header row; the cursor
row is reverse video (`rowSel`), which the ANSI-stripped dump cannot show.

## Keys
| Key | Action |
|---|---|
| `↑ ↓` (+ silent `j k`, D-UI-1) | move cursor over **visible** rows (`diffVisible` skips collapsed subtrees) |
| `pgup` `pgdn` · `home` `end` | page (h−10) · first / last node |
| `enter` | directory: toggle collapse/expand (`activate` case `scrApplyDiff`); file: no-op |
| `F9` | apply-confirm dialog; on Apply the screen stays pushed — `esc` returns to Mods |
| `esc` | back |
| click · click again · wheel | select · toggle dir · scroll |
| dialog + globals | docs 18 / 00 (`q` trapped while a dialog is open) |

Cmd-bar hints: `enter expand/collapse · F9 apply · esc back`.

## States
- **empty**: `applyDialog` short-circuits at `pendingCount()==0` ("No pending changes — … in sync
  at rev N", Close only), so the screen is not normally reached with an empty tree; if pushed
  anyway, `(nothing here yet)` renders.
- **narrow (D-UI-13)**: name column = width − 15 (floor 20), rows hard-truncate; the size column
  survives; ladder per doc 00.
- **error**: apply failures are dialogs/toasts, not tree states — executable-in-use → typed error
  surfaced as dialog (Plan 02 §3 guards; Analysis 03 §b12 `ExecutableInUseException` → messagebox).
  The tree itself is read-only.

## Production notes
- Tree fed by the `internal/sync` classify output (Plan 02 §3: `previousApplied` vs `desired` vs
  disk → action set — BackupFile→CAS / IngestFromDisk / ExtractToDisk / DeleteFromDisk); the same
  data the executor consumes. `store/journal` provides the revision-diff analog (Plan 02 §2
  "`diff` = delta comparison between applied rev and candidate state").
- Mockup fakes 17 nodes (`fakeDiffTree`) and applies synchronously (base=enabled, rev++, toast);
  production apply = a Synchronize job with progress on ctrl+J jobs panel + status segment (D-UI-11).
- The C# page has a **Refresh** action (p44); the mockup binds no key for it — production
  recomputes on push and should expose refresh via the palette (no new key; gap to close in 2.4).
- Cross-refs: doc 04 Mods (F9 origin, pending-changes footer) · doc 05 Revisions (historic diffs) ·
  doc 13 (conflict winners decide which copy a `~` node carries) · doc 18 (apply dialog).
