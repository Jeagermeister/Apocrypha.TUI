# Wireframes — Apocrypha.TUI (design gate 2.0)

Frozen per-screen ASCII wireframes extracted from the owner-approved interactive mockup
(`../mockups/apocrypha-shell`, commit `d7c7303`). These docs are the **design reference for
production tasks 2.2/2.4** — if implementation and wireframe disagree, one of them must change
via a D-record in `Work/02-Plan/01-Strategy-and-Decisions.md`.

Decision record (D-UI-1…14) and session history: [`../00-Design-Session-Log.md`](../00-Design-Session-Log.md).
Feature-parity checklist these screens satisfy: `Work/01-Analysis/03-GUI-Feature-Inventory.md`.

## Index

| Doc | Surface | Entry |
|---|---|---|
| [00-Shell-Chrome](00-Shell-Chrome.md) | shapes A/B/C, sidebar, status line, command bar, frame contract, degradation ladder, themes | — |
| [01-Home](01-Home.md) | recent games + activity | sidebar ▸ Home |
| [02-Games](02-Games.md) | managed/unmanaged game list | sidebar ▸ Games |
| [03-Game-Loadouts](03-Game-Loadouts.md) | loadouts of one game | Games ▸ enter |
| [04-Mods](04-Mods.md) | loadout mod list, toggle/apply/launch | loadout ▸ enter |
| [05-Revisions](05-Revisions.md) | journal revision history | Mods ▸ F4 |
| [06-Library-Mods](06-Library-Mods.md) | all library items, filters g/i/o + / | sidebar ▸ Library |
| [07-Library-Collections](07-Library-Collections.md) | downloaded collections tab | Library ▸ → |
| [08-Collection-Detail](08-Collection-Detail.md) | collection stats + actions | Collections ▸ enter |
| [09-Downloads](09-Downloads.md) | download jobs, progress, pause/cancel | sidebar ▸ Downloads |
| [10-Settings](10-Settings.md) | config inventory | sidebar ▸ Settings |
| [11-Diagnostics](11-Diagnostics.md) | health check, severity filters | Mods/Game ▸ F5 |
| [12-Apply-Diff](12-Apply-Diff.md) | pending-change file tree | apply dialog ▸ Show diff |
| [13-Rules](13-Rules.md) | load order + file conflicts | Mods ▸ F3 |
| [14-Group-Files](14-Group-Files.md) | mod file tree, preview, $EDITOR handoff | Mods ▸ v |
| [15-External-Changes](15-External-Changes.md) | out-of-band file changes, ingest/keep | Game ▸ F3 |
| [16-Overlays-Global](16-Overlays-Global.md) | palette ctrl+P · help F1 · jobs ctrl+J · messages ctrl+L | global |
| [17-Overlays-Wizards](17-Overlays-Wizards.md) | welcome · Nexus login · FOMOD · collection install | palette / flows |
| [18-Dialogs](18-Dialogs.md) | dialog primitive + confirm/input dialog inventory | contextual |

## Regenerating frames

Frames are headless dumps of the real mockup binary (ANSI stripped) — never hand-drawn:

```sh
cd Work/03-Design/mockups/apocrypha-shell
go build -o /tmp/apocrypha-shell .
/tmp/apocrypha-shell -dump -screen mods -w 118 -h 30 | sed 's/\x1b\[[0-9;]*m//g'
```

Reference capture settings: **shape C hybrid (default) · standard density · dark theme ·
118×30**; minimum-size captures use **80×24** (sidebar auto-collapsed, D-UI-13). Wizard states
use `-step N`; all flag values are listed in the mockup README. If a screen changes, re-dump and
update its doc in the same commit.
