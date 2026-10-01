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
pauses downloads, `F9` apply, `F10` launch, `F4` revisions, `F2` new loadout, `x`
unmanage/cancel, `ctrl+P` palette, `F1` full keymap sheet, `q` quit.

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
`-screen home|games|game|mods|revisions|library|downloads|settings`,
`-dialog apply|new|detail|unmanage|palette|help`.

## Tests

```sh
go test ./...
```

Headless (no TTY): render matrix (3 shapes × 3 styles × 6 palettes × 6 sizes × 8 screen stacks,
frame contract = exactly `h` rows × ≤ `w` cells), full-bleed palette painting, overlay/dialog/
palette rendering, keyboard navigation, library filter combinations, mouse click/wheel mapping,
apply flow.
