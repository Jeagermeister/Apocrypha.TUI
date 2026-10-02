# apocrypha-shell — interactive design mockup (task 2.0)

Fake data, real navigation. This is a **design artifact**, not production code: isolated Go
module (the main `apocrypha-tui` module never imports it), no persistence, no domain logic.
Built on the same pins the real app will use — Bubble Tea v2 + Lip Gloss v2 — so it doubles as
an early feel-test for the D4/2.1 spike.

## Run

```sh
cd Work/03-Design/mockups/apocrypha-shell
go run .
```

Requires a terminal ≥ 80×24. Mouse is enabled (click / click-again-to-open / wheel).

## What to evaluate (review toggles)

All three were **decided 2026-09-30** (design log D-UI-5/6/7) — the mockup boots with the decided
defaults (**C hybrid · standard · dark**); the toggles remain for comparison.

| Key | Cycles | Decision |
|---|---|---|
| `F8` | layout **A** stack · **B** sidebar · **C** hybrid | **D-UI-5: C hybrid** — sidebar ≥110 cols, auto-collapses to A-chrome when narrow; `ctrl+B` toggles manually |
| `F7` | style **compact** · **standard** · **heavy** | **D-UI-6: standard** — rounded borders + breathing room |
| `F6` | theme **dark** · **dracula** · **nord** · **tokyo night** · **monokai** · **light** | **D-UI-7: dark default** (terminal colors); the four named palettes + light ship as options. Named palettes are full-bleed truecolor; also settable via `ctrl+P` → "Use theme — …" or Settings → Theme |

Navigation: arrows + `Enter` + `Esc` + `Tab` (sidebar ↔ content in B/C), `space` toggles mods /
pauses downloads, `F9` apply, `F10` launch, `F4` revisions, `F2` new loadout, `F5` diagnostics,
`x` unmanage/cancel, `ctrl+P` palette (includes a Help entry), `ctrl+J` jobs panel, `ctrl+L`
message log, `F1` or `?` full keymap sheet (scrollable), `q` quit.

Session-3 surfaces to try:

- **FOMOD wizard** — Library → `Bijin Warmaidens` (or Campfire/Frostfall) → Install: multi-step
  installer, radio/checkbox groups, Required options locked, cursor option shows its description.
- **Nexus login** — `ctrl+P` → "Log in to Nexus…" (log out first via palette to see the
  not-logged-in status segment): OAuth URL + `o` open-browser + paste-callback input + API-key
  fallback + 3-min window. Paste anything containing `code=` to reach the success state.
- **Collection install wizard** — `ctrl+P` → "Install collection from link…" → Open wizard:
  required/optional tabs (`←→`), per-item `d`/`i`/`m` actions, bulk buttons, manual-download
  sub-overlay with MD5 verify (try a `.7z` path vs a `.txt` path).
- **Diagnostics** — `F5` on Mods (or palette → "Health check"): severity filter `s`, counts,
  plaintext detail on Enter.
- **Apply diff file tree** — `F9` on Mods → "Show diff": `+ − ~` tree, Enter collapses/expands
  directories, `F9` applies from here.
- **Jobs panel** — `ctrl+J`: all job kinds with bars/rates/ETAs, `space` pause/resume, `x` cancel,
  Enter jumps to Downloads.
- **Welcome tour** — `ctrl+P` → "Show welcome tour": 4-step first-run (intro → storage →
  theme with **live preview** on ↑↓ → scan results).
- **Message log** — `ctrl+L`: event-bus feed (CliMessages/OAuthMessages analog).

Session-4 surfaces to try:

- **Rules (load order + file conflicts)** — `F3` on Mods: `←→` switches the Load order / File
  conflicts tabs; `[`/`]` move a plugin in load order; on the conflicts tab `w` cycles the winner
  (first mod wins, losers stay in the CAS) and Enter opens the conflict report.
- **Library → Collections tab** — `←→` on Library: downloaded collections with rev/status;
  Enter opens the **collection detail** screen (stats + action rows: toggle, update to newer
  revision, make local editable copy, view on Nexus, uninstall — the last with a danger confirm).
- **Group files** — `v` on Mods: file tree of the selected mod (collapse/expand), Enter on a
  file → read-only preview with the **D-UI-10 `$EDITOR` handoff** button (text files only) and
  a danger Delete (CAS-backed).
- **External changes** — `F3` on a Game screen: files touched outside Apocrypha; `i` ingests
  all (CAS backup + revision), `x` keeps/ignores all, Enter previews a file.

Library filters (**D-UI-9**): `g` cycles the game filter, `i` cycles installed / not-installed /
all, `o` cycles sort (game ▸ name ▸ size ▸ source), `/` free-text filter — all combinable, and the
active state is always visible in the options line under the title. The GAME column appears when
no specific game is filtered and the terminal is ≥ 96 cols wide.

Things worth feeling: drill-down + breadcrumbs in A vs. the games tree in B; the apply-confirm
dialog (`F9` on a loadout with pending changes); creating a loadout (`F2`, text input); the
library filter (`/`); job progress in the Downloads screen and the status line; window resizing
in layout C.

## Headless frame dump (docs / SSH / review over chat)

```sh
go build -o /tmp/apocrypha-shell .
/tmp/apocrypha-shell -dump -shape b -style heavy -theme dracula -screen library -w 118 -h 30
/tmp/apocrypha-shell -dump -shape a -screen mods -dialog apply -w 100 -h 26
```

Flags: `-shape a|b|c`, `-style compact|standard|heavy`,
`-theme dark|dracula|nord|tokyonight|monokai|light` (or `-light`), `-w`, `-h`,
`-screen home|games|game|mods|revisions|library|downloads|settings|diagnostics|diff|rules|conflicts|collection|files|external`,
`-dialog apply|new|detail|unmanage|palette|help|fomod|login|collection|jobs|welcome|messages|conflict|preview|ingest|collupdate`.

## Tests

```sh
go test ./...
```

Headless (no TTY): render matrix (3 shapes × 3 styles × 6 palettes × 6 sizes × 14 screen stacks,
frame contract = exactly `h` rows × ≤ `w` cells), full-bleed palette painting, overlay/dialog/
palette rendering, wizard overlay interaction (FOMOD steps, login paste/error paths, collection
tabs/bulk/manual-MD5, jobs, welcome, message log), diagnostics + apply-diff screens, session-4
screens (rules load-order moves + winner cycle + conflict report, library collections tab,
collection detail actions incl. update confirm, group-files collapse + `$EDITOR` preview,
external-changes ingest/keep), global overlay keys (ctrl+J/ctrl+L, help scroll, modal focus
trap), keyboard navigation, library filter combinations, mouse click/wheel mapping, apply flow.
