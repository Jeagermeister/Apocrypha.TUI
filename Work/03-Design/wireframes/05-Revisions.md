# 05 — Revisions — Apocrypha.TUI Wireframe

> Screen `scr4` · Production: backlog 2.4 · package `internal/ui/screens/revisions` (Plan 02 §4)
> **IMPLEMENTED 2026-10-18 (5.4):** list (REV/LABEL/WHEN/CHANGES with journal add/remove counts) · loadout scoping via `Services.RevisionScope` · pending phantom row · enter → plaintext diff overlay · r → global-revert confirm. F4 from Mods. Golden-frozen.
> Spec: Plan 02 §2 (revisions/journal tables — list = journal group-by, diff, revert) · Plan 02 §4 (Revisions row → journal, phase 5) · Analysis 03 §a/§b12 (Apply Diff page — nearest C# parity; the C# app has no revision-list page) · Decisions: D-UI-1, D-UI-2, D-UI-8, D-UI-13

## Purpose
Revision history of one loadout: REV number, label, age and change summary (`+1`, `−1`, `+3 −1`), preceded by a warn-styled phantom row for queued-not-applied changes (`43 (pending changes) … ~1`); enter opens a plaintext revision-diff dialog on committed rows.
C# parity analog: none for the list — journal history is the Go-side construct replacing MnemonicDB changesets (Plan 02 §2; `internal/store/journal` ListRevisions/Diff/Revert, backlog 0.3). Diff-preview parity is the Apply Diff page (`Pages/Diff/ApplyDiff/` — `DiffTreeViewModel` + `ISynchronizerService`, Analysis 03 §a/§b12).

## Entry points
- F4 from doc 04 (Mods) — pushes this screen with the game/loadout context (`screenKey` f4 via `topContext`).
- Palette (context-gated) → "Revisions of <loadout>" (routes Game → Mods → Revisions).
- Breadcrumb `<game> › <loadout> › Revisions`; esc returns to Mods; status line keeps the loadout segment (`Vanilla+ · 1 pending change`, D-UI-3).

## Reference frame — shape C hybrid · standard · dark · 118×30
```text
Apocrypha   Skyrim SE  ›  Vanilla+  ›  Revisions                                                    3 games · 24 items
──────────────────────────────────────────────────────────────────────────────────────────────────────────────────────
╭────────────────────────────╮  Revisions                                                     Vanilla+ · 6 revisions  
│ MENU                       │                                                                                        
│ ▸ Home                     │  ▸ 43     (pending changes)                               —                 ~1         
│   Games                    │    42     enabled SkyUI                                   2 minutes ago     +1         
│   Library                  │    41     installed SKSE64 2.2.6                          1 hour ago        +4         
│   Downloads                │    40     disabled Trade and Barter                       yesterday         −1         
│ GAMES                      │    39     installed Campfire 1.9                          3 days ago        +3 −1      
│   Skyrim Special Editi… ●  │    38     initial revision                                2 weeks ago       +128       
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
 ⇣ 1 active · 45% · 3.2 MB/s │ Vanilla+ · 1 pending change │ ⚡ Jaeger (premium)           C hybrid · standard · dark 
 enter view diff · F5 diagnostics · esc back                                        F1 help · ctrl+P palette · q quit 
```

## Keys
| Key | Action |
|---|---|
| ↑ ↓ · pgup pgdn · home end | move/page the revision list (hjkl silent, D-UI-1) |
| enter | committed row → **Revision diff dialog** (plaintext `+`/`−` file lines + Close, D-UI-2); pending row → no-op (`activate` skips `rows[i].pending`) |
| F5 | push Diagnostics (entry point per D-UI-12) — advertised in the cmd-bar hints (`F5 diagnostics`, mockup fix `5b957ed`) |
| esc | back to Mods (doc 04) — shown in the cmd bar because stack depth > 1 |
| click · click again · wheel | select row · open (= enter) · scroll (D-UI-1) |
| F1 or ? · ctrl+P · ctrl+J · ctrl+L · q | help · palette · jobs · message log · quit (D-UI-8/11) |

## States
- **empty**: no committed revisions and nothing pending → `(nothing here yet)` (`renderRows`); a rev-0 loadout with queued changes shows only the pending row (`revisionsFor` emits committed rows only while `rev-i >= 1`). Mockup history always ends at "initial revision"; production pages the real journal.
- **narrow (D-UI-13)**: the reference frame keeps the full sidebar (≥110 cols, D-UI-5); below 110 cols it collapses, the LABEL flex column ellipsizes while REV/WHEN/CHANGES keep fixed widths, and cmd-bar/status degrade per D-UI-8/D-UI-3; no line wraps (D-UI-4).
- **error**: the pending row is warn-colored (label + `~N`); the diff dialog is plaintext (markdown → plain per Analysis 03 §e) and self-declares as a mock ("(mock diff — real diffs render the sync file tree)"); a failed apply leaves the pending row in place — the apply flow itself reports via dialog/toast (doc 04).

## Production notes
- Plan 02 §4 map: Revisions (list/diff/revert) · **phase 5** (backlog 5.4 parity closeout) · service: **journal** (`internal/store/journal` — ListRevisions, Diff(from,to], Revert = inverse-apply inside a NEW revision, linear history; backlog 0.3, already built). The screen package scaffolds with the 2.4 batch even though its data lands in phase 5.
- Mockup fakes: five canned labels/ages (`revisionsFor` in fake.go) and the diff-dialog body — real diffs render the sync file tree, i.e. the same `+ − ~` file-tree widget as the Apply-diff screen (wireframe doc 12); diff = delta comparison between applied rev and candidate state (Plan 02 §2).
- **Revert** is in the Plan 02 §4 row but has no mockup key — production adds a revert action confirmed through the dialog primitive (D-UI-2; revert-to-head is a no-op without empty-revision noise, backlog 0.3 semantics).
- The pending row ties to the Mods footer/`(N⚠)` badges (docs 03/04) — one shared pending-changes concept fed by sync/journal state; the apply dialog (doc 04, F9) is what converts it into a committed revision.
