# 09 — Downloads — Apocrypha.TUI Wireframe

> Screen `scrDownloads` · Production: backlog 2.4 · package `internal/ui/screens/downloads` (Plan 02 §4)
> Spec: Analysis 03 §a pages table — Downloads (p47) · §b17 progress surfaces · Plan 02 §4 "Downloads" row · Decisions: D-UI-1, D-UI-3, D-UI-11, D-UI-13 · frozen against mockup `5b957ed`

## Purpose
Live table of download jobs — per-row 12-cell progress bar + percent, size, rate, state (downloading accent · paused warn · ✓ done ok) — with per-row pause/resume/cancel. C# parity: DownloadsPage (`DownloadsPageViewModel` — Analysis 03 §a p47): `IDownloadsService` rows, per-row pause/resume/cancel, toolbar bulk ops, empty state; the spine's aggregate badge (§b17) lives in the status-line segment (D-UI-3).

## Entry points
- Sidebar MENU ▸ Downloads (shapes B/C); palette: "Go to Downloads" (ctrl+P)
- ctrl+J jobs overlay → Enter routes to this screen (`jobsKey`)
- Install/update/collection flows queue rows here (docs 06, 08; collection install wizard)

## Reference frame — shape C hybrid · standard · dark · 118×30
```text
Apocrypha   Downloads                                                                               3 games · 24 items
──────────────────────────────────────────────────────────────────────────────────────────────────────────────────────
╭────────────────────────────╮  Downloads                                              1 active · 1 paused · 3 total  
│ MENU                       │                                                                                        
│ ▸ Home                     │  ▸ Ordinator - Perks of Sky…  15 MB    █████░░░░░░░  45%     3.2 MB/s    downloading   
│   Games                    │    Apocalypse - Magic of Sk…  10 MB    ███████░░░░░  62%     —           paused        
│   Library                  │    Static Mesh Improvement …  45 MB    ████████████ 100%     —           ✓ done        
│   Downloads                │                                                                                        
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
 space pause/resume · x cancel · esc back                                           F1 help · ctrl+P palette · q quit 
```

## Keys
| Key | Action |
|---|---|
| ↑ ↓ · pgup pgdn · home end | move · page (height−10) · first/last row (`hjkl` silent aliases, D-UI-1) |
| space | pause/resume the selected row: downloading → paused (rate "—") · paused → downloading (`spaceAction`) |
| x | cancel the selected row — removes it, "! Cancelled <name>" toast, cursor clamps (`xAction`) |
| enter | unbound on this screen — no `activate` case (click-again is a no-op for the same reason) |
| esc · tab · mouse | esc: back ▸ else focus sidebar — at root with the sidebar visible it moves focus there (cmd bar advertises "esc back"); tab: sidebar ↔ content; click select · wheel scroll |
| F1 / ? · ctrl+P · ctrl+J · ctrl+L · q | global: help · palette · jobs overlay (same space/x keys there) · messages · quit |

## States
- **empty**: "(nothing here yet)" (`renderRows`) — parity with the C# DownloadsPage empty state; title meta "0 active · 0 paused · 0 total".
- **narrow (D-UI-13)**: sidebar auto-collapses <110; with the sidebar at 118 the content box is 84 cols — NAME already truncates in the reference frame; fixed columns SIZE 7 · PROGRESS 20 · RATE 10 · STATE 12 keep the bar intact; overflow is cut at the right edge (`rowLine`), never wrapped (D-UI-4).
- **error**: no failed-row state in the mockup; production: failed jobs surface as ✗ failed in the ctrl+J feed + message log; retry-failed semantics per Analysis 03 §b11.

## Production notes
- Services per Plan 02 §4: `download, jobs` (phase 3); the real-time feed is backlog **2.3** (`ui/widgets/jobs` monitor→tea.Msg bridge) — this frame is the layout target (Session-2 owner feedback: real downloads with live progress).
- Mockup fakes: three static `fakeDownloads()` rows; percentages frozen; resume restores a hardcoded "3.2 MB/s". ETA appears only in the ctrl+J jobs overlay — this table's columns are NAME · SIZE · PROGRESS · RATE · STATE (`viewDownloads`).
- Real rows: HTTP download jobs with Range/If-Range resume + retry/backoff (`internal/download`); pause/resume/cancel via `internal/jobs` job control (D12); bulk ops (Plan 02 §4 "bulk", C# toolbar) are a production addition — palette commands per D-UI-11.
- Status-line segment "⇣ 1 active · 45% · 3.2 MB/s" mirrors the first active row (`viewStatus`, D-UI-3 priority). Cross-refs: jobs overlay doc (ctrl+J) · doc 06 (installs queue) · doc 08 (collection updates queue).
