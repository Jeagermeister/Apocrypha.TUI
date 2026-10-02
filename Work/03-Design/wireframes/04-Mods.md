# 04 — Mods — Apocrypha.TUI Wireframe

> Screen `scr3` · Production: backlog 2.4 · package `internal/ui/screens/mods` (Plan 02 §4)
> Spec: Analysis 03 §a (LoadoutPage Mods sub-tab; Apply control footer) · §b12 (apply + launch) · §d2 (toggle-rule extraction) · Plan 02 §4 (Mods-in-loadout + Loadout footer rows) · Decisions: D-UI-1, D-UI-2, D-UI-3, D-UI-8, D-UI-10, D-UI-12, D-UI-13

## Purpose
The loadout's mod grid — `[✓]/[ ]` enable toggle, name (dimmed when disabled, bold when pending), version — plus the sync-state footer (`⚠ 1 pending change · applied rev 42 (2 minutes ago)` vs `✓ in sync · rev N`); hosts the action cluster: apply F9 (confirm dialog), launch F10, rules F3, revisions F4, diagnostics F5, group files v/enter.
C# parity analog: LoadoutPage Mods sub-tab (items grid + enable/disable toggles — Analysis 03 §a `LoadoutViewModel.cs`; toggle rules §d2) and the left-menu Apply control footer (APPLY → `ISynchronizerService.Synchronize`, "Show changes" → ApplyDiffPage, LAUNCH → `IToolManager.RunTool(IRunGameTool)` — §a/§b12).

## Entry points
- enter on a loadout in doc 03 · enter/click on a sidebar loadout item (✓ badge = applied one, D-UI-5); breadcrumb `<game> › <loadout> › Mods`, status line adds the loadout segment (D-UI-3).
- Palette (context-gated): "Apply <loadout> to <game>" opens the F9 dialog directly; "Revisions of <loadout>", "Rules — load order & file conflicts", "Health check (diagnostics)", "Show pending apply diff" all route through this screen.

## Reference frame — shape C hybrid · standard · dark · 118×30
```text
Apocrypha   Skyrim SE  ›  Vanilla+  ›  Mods                                                         3 games · 24 items
──────────────────────────────────────────────────────────────────────────────────────────────────────────────────────
╭────────────────────────────╮  Mods                          Vanilla+ · Skyrim Special Edition · 8 mods · 7 enabled  
│ MENU                       │                                                                                        
│ ▸ Home                     │  ▸ [✓]   Unofficial Skyrim Special Edition Patch                         4.2.6a        
│   Games                    │    [✓]   SkyUI                                                           5.2           
│   Library                  │    [ ]   SKSE64                                                          2.2.6         
│   Downloads                │    [✓]   Static Mesh Improvement Mod                                     3.1           
│ GAMES                      │    [✓]   Alternate Start - Live Another Life                             4.1.4         
│   Skyrim Special Editi… ●  │    [✓]   A Quality World Map                                             8.4           
│     Vanilla+            ✓  │    [✓]   Relationship Dialogue Overhaul                                  1.2           
│     Modded Madness         │    [✓]   FNIS Behavior                                                   7.6           
│     Testing                │                                                                                        
│   Fallout 4             ●  │    ⚠ 1 pending change · applied rev 42 (2 minutes ago)                                 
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
 space toggle · F9 apply · F10 launch · F4 revisions · F5 diagnostics · F3 rules ·  F1 help · ctrl+P palette · q quit 
```

### Minimum frame — 80×24 (sidebar auto-collapsed, D-UI-13)
```text
Apocrypha   Skyrim SE  ›  Vanilla+  ›  Mods                   3 games · 24 items
────────────────────────────────────────────────────────────────────────────────
  Mods                  Vanilla+ · Skyrim Special Edition · 8 mods · 7 enabled  
                                                                                
  ▸ [✓]   Unofficial Skyrim Special Edition Patch                 4.2.6a        
    [✓]   SkyUI                                                   5.2           
    [ ]   SKSE64                                                  2.2.6         
    [✓]   Static Mesh Improvement Mod                             3.1           
    [✓]   Alternate Start - Live Another Life                     4.1.4         
    [✓]   A Quality World Map                                     8.4           
    [✓]   Relationship Dialogue Overhaul                          1.2           
    [✓]   FNIS Behavior                                           7.6           
                                                                                
    ⚠ 1 pending change · applied rev 42 (2 minutes ago)                         
                                                                                
                                                                                
                                                                                
                                                                                
                                                                                
                                                                                
                                                                                
                                                                                
 ⇣ 1 active · 45% · 3.2 MB/s                         C hybrid · standard · dark 
 space toggle · F9 apply · F10 launch · F4 re F1 help · ctrl+P palette · q quit 
```

### Apply dialog (F9)
```text
Apocrypha   Skyrim SE  ›  Vanilla+  ›  Mods                                                         3 games · 24 items
──────────────────────────────────────────────────────────────────────────────────────────────────────────────────────
╭────────────────────────────╮  Mods                          Vanilla+ · Skyrim Special Edition · 8 mods · 7 enabled  
│ MENU                       │                                                                                        
│ ▸ Home                     │  ▸ [✓]   Unofficial Skyrim Special Edition Patch                         4.2.6a        
│   Games                    │    [✓]   SkyUI                                                           5.2           
│   Library                  │    [ ]   SKSE64                                                          2.2.6         
│   Downloads              ╭──────────────────────────────────────────────────────────────╮             3.1           
│ GAMES                    │                                                              │             4.1.4         
│   Skyrim Special Editi… ●│  Apply loadout                                               │             8.4           
│     Vanilla+            ✓│                                                              │             1.2           
│     Modded Madness       │    1 change will be applied to Vanilla+ (Skyrim SE):         │             7.6           
│     Testing              │                                                              │                           
│   Fallout 4             ●│      − disable SKSE64                                        │                           
│   Lethal Company        ●│                                                              │                           
│ SYSTEM                   │    Game files are backed up to the CAS before any change.    │                           
│   Settings               │                                                              │                           
│                          │                        [ Cancel ]  [ Show diff ]  [ Apply ]  │                           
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
 ⇣ 1 active · 45% · 3.2 MB/s │ Vanilla+ · 1 pending change │ ⚡ Jaeger (premium)           C hybrid · standard · dark 
 space toggle · F9 apply · F10 launch · F4 revisions · F5 diagnostics · F3 rules ·  F1 help · ctrl+P palette · q quit 
```

## Keys
| Key | Action |
|---|---|
| ↑ ↓ · pgup pgdn · home end | move/page the mod list (hjkl silent, D-UI-1) |
| space | toggle enable/disable of the selected mod — queues a pending change (footer, status segment and doc 03 `(N⚠)` update live) |
| F9 | **apply-confirm dialog** (frame 3): tab/←→ move · enter confirm (default **Apply**) · esc cancel; zero pending → info dialog "No pending changes — … in sync at rev N" (Close) |
| F10 | launch the game via `steam://run/<appid>` (mockup: toast `▶ Launching Skyrim Special Edition via steam://run/489830 (mockup)`) |
| F3 · F4 · F5 | push Rules (load order + file conflicts) · Revisions (doc 05) · Diagnostics (D-UI-12) |
| v · enter | push Group files screen (doc 14) for the selected mod — tree + read-only preview + `$EDITOR` handoff (D-UI-10); enter was bound in mockup fix `5b957ed`, which also makes click-again-open work on rows |
| esc · click/wheel · globals | back to doc 03 · select/open-row/scroll (D-UI-1) · F1/ctrl+P/ctrl+J/ctrl+L/q (D-UI-8/11) |

## States
- **empty**: no loadout context → `no loadout context` fallback (`viewMods` guard); zero mods → `(nothing here yet)` + `✓ in sync` footer.
- **narrow (D-UI-13)**: even the reference frame truncates the left hints — `v files` and `esc back` don't fit beside the sidebar (`… F3 rules ·  F1 help`); contextual yields before global, by design. In frame 2 (80×24, sidebar collapsed) the NAME flex shrinks (ON/VERSION fixed widths survive), hints cut to `… F4 re`, and status drops loadout + login segments, keeping jobs (D-UI-3 left drops last-to-first, right yields `rl`); nothing wraps (D-UI-4).
- **error**: pending changes → warn footer + warn status segment; the apply dialog itemizes every change (`− disable SKSE64`, ≤6 lines + `… and N more`) and states the CAS-backup guarantee; production apply failures (executable-in-use typed error → dialog, vanished-files mass-delete guard — Plan 02 §3) surface through the same dialog primitive (D-UI-2).

## Production notes
- Plan 02 §4 map: Mods-in-loadout (toggle/uninstall/move; collection locks) → **loadout rules** — toggle semantics ported from `HandleToggleItemEnabledState :737-812` (collection-required locks + disabled-parent rule; neither modeled, and uninstall/move-to-collection are unbound — backlog 2.4 scope). Loadout footer (Apply/status/Launch/Recognize/Diff) → **sync** executor, **platform launch** (`steam://run/<appid>//<args>/` via xdg-open + reaper wait, backlog 1.1/1.7, incl. the RUNNING label flip from `GameRunningTracker`, §b12), **jobs** progress, **hashdb recognizer** (Recognize action placeholder until 5.5 — absent from the mockup bar).
- Apply dialog: "Game files are backed up to the CAS before any change." = standing rule 4 + Plan 02 §3 executor (BackupFile→CAS before any DeleteFromDisk). Confirm runs the sync as a job (the mockup flips `base=enabled`, bumps `rev`, moves the applied badge and toasts `✓ Applied … — rev N` instantly). **Show diff** pushes the Apply-diff screen — wireframe doc 12; F9 applies from that screen too (`screenKey` binds F9 on both).
- Pending state: mockup diffs per-mod `enabled != base`; production diffs the desired tree against the applied revision (journal/sync) — one shared concept with doc 03 `(N⚠)` and the doc 05 pending row. All rows/versions are fake (`fake.go`); Rules → doc 13, Group files → doc 14, Diagnostics → doc 11.
