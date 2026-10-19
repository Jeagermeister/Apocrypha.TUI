# 11 — Diagnostics — Apocrypha.TUI Wireframe

> Screen `scrDiagnostics` · Production: backlog 2.4 · package `internal/ui/screens/diagnostics` (Plan 02 §4)
> **IMPLEMENTED 2026-10-19 (5.4):** F5 from Game/Mods/Revisions + palette; severity
> list with counts, `s` filter cycle, enter → plaintext detail dialog. Emitters:
> storage/permissions/free space, config, schema, CAS refs/blob store, journal,
> installation folder, Proton prefix, BepInEx loader + winhttp override,
> executable-in-use probe, loadout pending/applied/interrupted marker, Nexus
> session + rate budget, nxm handler ownership, downloads. `internal/diagnosis`
> is the I/O-free model (severity/filter/counts/sort); `Services.Diagnose`
> composes the emitters. Golden-frozen.
> Spec: Analysis 03 §a Diagnostics list/details (p43) + LeftMenu Health-Check entry · Plan 02 §4 "Diagnostics (severity filters, plaintext details)" phase 5 · Decisions: D-UI-12, D-UI-2, D-UI-13 · frozen against mockup `b6dfeb2`

## Purpose
Read-only health report for the current game/loadout context: severity-iconned entries with counts
and a cycle filter; Enter renders the full entry as plaintext in a dialog. C# parity: Diagnostics
list/details pages (Analysis 03 p43 — severity filter chips, counts, entries; details rendered by
`IDiagnosticWriter` markdown formatters → plaintext per §e) and the LeftMenu "Diagnostics/Health
Check" entry (severity counts via `IDiagnosticManager.CountDiagnostics`, gated by
`DiagnosticSettings.MinimumSeverity`).

## Entry points
- **F5** from Mods, Game (loadouts) or Revisions — pushes with that screen's game+loadout context
  (`screenKey` case `f5`; hint advertised on all three cmd bars as of `5b957ed`); the whole F5 story per **D-UI-12**.
- Palette **"Health check (diagnostics)"** — offered whenever a loadout context exists on the stack.
- No sidebar entry by decision — the sidebar stays games+loadouts only (D-UI-12).

## Reference frame — shape C hybrid · standard · dark · 118×30
```text
Apocrypha   Skyrim SE  ›  Vanilla+  ›  Diagnostics                                                  3 games · 24 items
──────────────────────────────────────────────────────────────────────────────────────────────────────────────────────
╭────────────────────────────╮  Diagnostics — Skyrim SE · Vanilla+                         2 error · 3 warn · 3 info  
│ MENU                       │    severity: all   (s cycles)                                                          
│ ▸ Home                     │                                                                                        
│   Games                    │  ▸ ✗ error   Frostfall.esp missing master Campfire.e…  Frostfall - Hypothermia Campi…  
│   Library                  │    ✗ error   Executable in use — cannot sync           Skyrim Special Edition          
│   Downloads                │    ! warn    2 mods modify the same file               Vanilla+                        
│ GAMES                      │    ! warn    Mod installed outside any collection      Ordinator - Perks of Skyrim     
│   Skyrim Special Editi… ●  │    ! warn    Game version unknown                      Fallout 4                       
│     Vanilla+            ✓  │    · info    SKSE64 is up to date (2.2.6)              SKSE64                          
│     Modded Madness         │    · info    Loadout applied 2 minutes ago             Vanilla+                        
│     Testing                │    · info    12 external changes ingested since last…  Skyrim Special Edition          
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
 enter details · s severity filter · esc back                                       F1 help · ctrl+P palette · q quit 
```
Title meta (`2 error · 3 warn · 3 info`) is computed over **all** entries regardless of the active
filter (`viewDiagnostics` counts map); the options line shows filter state — `severity: all
(s cycles)`, non-default values accent+bold. Rows: severity cell (8 wide — `✗ error` bold/err ·
`! warn` warn · `· info` dim, `sevCell`), TITLE (flex), SOURCE (30). No column-header row is rendered.

### Detail dialog (`diagDetailDialog`, overlay.go — no frozen dump)
Dialog primitive (D-UI-2): title = entry title; body = `severity: <sev> · source: <src>`, blank
line, then the entry's detail text split verbatim into lines (multi-paragraph prose + indented
file lists, see `fakeDiagnostics`). Single **Close** button; `tab`/`←→` cycle buttons, `enter`
confirms, `esc` cancels. Details are plaintext — markdown rendering is dropped (Analysis 03 §e);
production writes them through the `diagnosis` package's PlainText renderer (`IDiagnosticWriter`
analog, Plan 02 §1). Overlay content is capped at frame height − 4 (`capOverlay`) — longer details
truncate instead of scrolling in the mockup.

## Keys
| Key | Action |
|---|---|
| `↑ ↓` (+ silent `j k`, D-UI-1) | move cursor |
| `pgup` `pgdn` · `home` `end` | page (h−10 rows) · first / last entry |
| `enter` | open the plaintext detail dialog |
| `s` | cycle severity filter: all ▸ error ▸ warn ▸ info (`diagSeverities`; cursor resets to 0) |
| `esc` | back — pop to the originating screen |
| click · click again · wheel | select row · open detail · scroll (D-UI-1 mouse) |
| `F1`/`?` · `ctrl+P` · `ctrl+J` · `ctrl+L` · `tab` · `q` | globals per doc 00; `q` is trapped while the dialog is open |

Cmd-bar hints: `enter details · s severity filter · esc back` (D-UI-8 contextual format).

## States
- **empty**: zero entries — or a filter matching none — renders the single dim row
  `(nothing here yet)` (`renderRows` n=0); title meta still shows all-zero counts.
- **narrow (D-UI-13)**: sidebar auto-collapses <110; SOURCE stays 30 wide while TITLE flexes
  (floor 10) and ellipsizes; the severity options line hard-truncates at content width; the
  D-UI-4 frame contract holds down to the 80×24 floor.
- **error**: this screen *is* the error surface — `✗ error` rows carry remediation text in the
  detail dialog (e.g. "Executable in use — cannot sync" mirrors the sync guard, Plan 02 §3).
  Failure to run the checks themselves surfaces as toast/status segment, never a broken list.

## Production notes
- Fed by `internal/domain/diagnosis` — "diagnostic templates + emitters (severity, PlainText
  rendering)" (Plan 02 §1; §4 phase-5 row). Bethesda emitters (missing-master, save-break,
  engine-limits) live in `internal/games/bethesda` (Plan 02 §1).
- Mockup fakes 8 hand-authored entries (`fakeDiagnostics`); filtering/counts are live in the view.
- "Health check sensitivity" (Analysis 03 settings inventory — `DiagnosticSettings`) gates emitters
  in production; it is a Settings row, not surfaced on this screen.
- Cross-refs: doc 00 (chrome, D-UI-13 ladder) · docs 03/04/05 (F5 origins) · doc 15 (an info entry
  here reports ingested external changes) · doc 18 (dialog primitive).
