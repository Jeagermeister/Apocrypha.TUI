# 22 — Design Directions (v2)

> **SELECTED 2026-10-18: Direction B — Mod Console.** Owner review after lunch
> chose B. Implementation proceeds from B's palette/type/border/layout system
> (with the narrow-width low-chrome fallback noted below).
>
> **Purpose:** pick the visual language before implementation (backlog 2.8.0).
> Three directions, all compliant with the 80×24 minimum, D-UI-4 frame contract,
> D-UI-13 responsive rules, `NO_COLOR`/16-color fallback, and the existing keymap.
>
> Colored preview: `Work/03-Design/22-Design-Directions.html` (open in a browser).
> Frames below are 118×30; borders/rules are deliberately part of the mockup.

## How to review

For each direction ask:

1. Does this feel like a tool you want to stare at for an hour?
2. Is the hierarchy obvious without reading every word?
3. Is the color doing semantic work (state/focus) rather than decoration?
4. Do the borders help grouping, or just consume space?
5. Does the layout scale from 80×24 to 140×32?

---

# Direction A — Control Room

**Pitch:** a precise instrument panel: graphite surfaces, teal focus, amber
warnings, thin rounded borders, dense but calm. Closest to the current codebase;
lowest-risk upgrade.

**Mood:** technical, exact, quiet. “Operations console,” not “game launcher.”

### Palette

| Token | Hex | Use |
|---|---|---|
| canvas | `#0B0F14` | terminal background |
| panel | `#121A22` | content/sidebar panels |
| panel-raised | `#17232D` | selected/hover rows, detail |
| border | `#2A3A48` | normal panel borders |
| border-focus | `#34D1BF` | focused panel / selection outline |
| text | `#D7E2EA` | body |
| heading | `#F1F7FA` | headings, names |
| dim | `#7C8B99` | secondary text |
| faint | `#4E5D6A` | rules, placeholders |
| accent | `#34D1BF` | active state, progress, selection |
| accent-alt | `#5AA9FF` | links, protocol/online |
| ok | `#5BD68A` | success |
| warn | `#F2B84B` | warnings, paused |
| err | `#FF6B6B` | errors |
| selected | bg `#1E4B49` / fg `#E9FFFB` | row selection |

### Type & casing

- Section titles: **UPPERCASE** + tracking (`MANAGED GAMES`, `RECENT ACTIVITY`).
- Column labels: **UPPERCASE**, dim.
- Body/names/versions: **Sentence case** (`Better Rewards`, `7.06`).
- Hints/help: **lowercase** (`enter open · esc back`).
- Buttons: **Title Case** (`[ Install ]`).

### Borders & layout

- Single rounded borders (`╭─╮`) for panels; no double lines.
- One content panel + a 26-col navigation rail; status/command bars are part of
  the shell, not boxed.
- Home is a dashboard: stat strip, “jump back in,” recent activity.
- Library is a table; at ≥120 cols a right-hand detail pane opens.

### Home — 118×30

```text
Apocrypha                                    OPERATIONS                         3 games · 24 items
──────────────────────────────────────────────────────────────────────────────────────────────────────
╭─ NAVIGATION ──────────────╮ ╭─ TODAY ──────────────────────────────────────────────────────────────╮
│ ▸ HOME                    │ │  MANAGED GAMES 3     LIBRARY 24     DOWNLOADS 0 active            │
│   GAMES                   │ │                                                                      │
│   LIBRARY                 │ │  JUMP BACK IN                                                        │
│   DOWNLOADS               │ │  ▸ No Man's Sky                      Loadout A · applied 2m ago      │
│                           │ │    Skyrim Special Edition            Vanilla+ · applied 3d ago       │
│ GAMES                     │ │                                                                      │
│   No Man's Sky          ● │ │  RECENT ACTIVITY                                                     │
│     Loadout A           ✓ │ │  14:32  Better Rewards installed               NMS                   │
│   Skyrim SE             ● │ │  14:29  Loadout A applied                      NMS                   │
│     Vanilla+            ✓ │ │  14:21  Nexus session refreshed                                      │
│                           │ │                                                                      │
│ SYSTEM                    │ │                                                                      │
│   SETTINGS                │ │                                                                      │
╰───────────────────────────╯ ╰──────────────────────────────────────────────────────────────────────╯
 ⇣ idle │ ⚡ Jaeger (premium)                               rl 176/200 · standard · control room
 enter open · g games · l library · d downloads                         F1 help · ctrl+P palette · q quit
```

### Library — 118×30

```text
Apocrypha   LIBRARY                                                                  24 items · 3 games
──────────────────────────────────────────────────────────────────────────────────────────────────────
╭─ NAVIGATION ──────────────╮ ╭─ LIBRARY ─────────────────────────────────────────────────────────────╮
│ ▸ HOME                    │ │ FILTER all · GAME No Man's Sky · INSTALLED all                        │
│   GAMES                   │ │                                                                      │
│   LIBRARY                 │ │ NAME                              VERSION   SIZE    SOURCE   INSTALLED │
│   DOWNLOADS               │ │ ▸ Better Rewards                  7.06      18 KB   nexus    1 loadout │
│                           │ │   JJs Better Ships                5.4       7 KB    nexus    1 loadout │
│ GAMES                     │ │   Unlockable Expedition Techs     7.01      6 KB    nexus    1 loadout │
│   No Man's Sky          ● │ │   Faster Scanning v7.0            7.0       25 KB   nexus    —         │
│     Loadout A           ✓ │ │                                                                      │
│   Skyrim SE             ● │ │                                                                      │
│     Vanilla+            ✓ │ │                                                                      │
│                           │ │                                                                      │
│ SYSTEM                    │ │                                                                      │
│   SETTINGS                │ ╰──────────────────────────────────────────────────────────────────────╯
╰───────────────────────────╯ ╭─ DETAIL ─────────────────────────────────────────────────────────────╮
                              │ Better Rewards · 7.06 · 18 KB · nexus                                 │
                              │ Loose EXML/MBIN · 3 files · update available ↑                        │
                              │ [ Install ]   [ Update ]   [ Delete ]                                 │
                              ╰──────────────────────────────────────────────────────────────────────╯
 ⇣ idle │ ⚡ Jaeger (premium)                               rl 176/200 · standard · control room
 enter install · u update · a add · delete delete · / filter             F1 help · ctrl+P palette · q quit
```

**Best at:** dense data, keyboard-first users, low visual fatigue.
**Risk:** can still feel “generic terminal” if the type hierarchy is timid.

---

# Direction B — Mod Console

**Pitch:** a bold arcade cabinet: double-line chrome, saturated violet/cyan/lime,
label chips, thick panels, cards, and a persistent account/budget strip. This is
the biggest departure from the current look.

**Mood:** energetic, game-native, “mod console.” Deliberately more color.

### Palette

| Token | Hex | Use |
|---|---|---|
| canvas | `#120C1A` | background |
| panel | `#1D1329` | panels |
| panel-raised | `#2A1A3B` | cards, selected row |
| border | `#5B3B8C` | normal frames |
| border-focus | `#FF4FD8` | focused/frame highlight |
| text | `#F1E9FF` | body |
| heading | `#FFFFFF` | headings |
| dim | `#A896C2` | secondary |
| faint | `#6E5A88` | rules |
| accent | `#FF4FD8` | primary accent |
| accent-alt | `#5EF2FF` | links/online |
| ok | `#B6FF5C` | success |
| warn | `#FFB347` | warning/paused |
| err | `#FF5C7A` | errors |
| selected | bg `#4A1F5C` / fg `#FFFFFF` | row selection |

### Type & casing

- Headings: **UPPERCASE**, bold, with a leading `▰` accent chip.
- Labels: **UPPERCASE** on inverse/dark chips.
- Body: Sentence case; names may keep author casing.
- Hints: **UPPERCASE** in the status/command bars (arcade console feel).
- Numbers/version: tabular, accent when primary.

### Borders & layout

- Outer shell: **double-line** (`╔═╗`), always visible.
- Cards: heavy single/double mixes, `┏━┓`; selected row gets a `▌` accent bar.
- Top tab strip (HOME / GAMES / LIBRARY / DOWNLOADS) + optional nav rail.
- Home is a card dashboard; Library is a high-contrast table with optional
  detail card.

### Home — 118×30

```text
╔══════════════════════════════════════════════════════════════════════════════════════════════════╗
║ APOCRYPPHA  //  MOD CONSOLE                                                   3 GAMES · 24 ITEMS ║
╠══════════════════════════════════════════════════════════════════════════════════════════════════╣
║  HOME    GAMES    LIBRARY    DOWNLOADS                                      [ NEXUS: PREMIUM ]   ║
╠══════════════════════════════════════════════════════════════════════════════════════════════════╣
║  ┏━ MANAGED GAMES ━━━━━━━━━┓ ┏━ LIBRARY ━━━━━━━━━━━━━━┓ ┏━ TRANSFERS ━━━━━━━━━━━━━━━━━┓        ║
║  ┃ 3 ACTIVE                ┃ ┃ 24 ITEMS                ┃ ┃ 0 ACTIVE · 0 PAUSED         ┃        ║
║  ┃ No Man's Sky       ●    ┃ ┃ 3 INSTALLED             ┃ ┃ ░░░░░░░░░░░░  0%            ┃        ║
║  ┃ Skyrim SE          ●    ┃ ┃ 2 UPDATES               ┃ ┃                             ┃        ║
║  ┗━━━━━━━━━━━━━━━━━━━━━━━━━┛ ┗━━━━━━━━━━━━━━━━━━━━━━━━━┛ ┗━━━━━━━━━━━━━━━━━━━━━━━━━━━━━┛        ║
║                                                                                                  ║
║  ▰ JUMP BACK IN                                                                                  ║
║    No Man's Sky        LOADOUT A       APPLIED 2M AGO       [ LAUNCH ]                            ║
║    Skyrim SE           VANILLA+        APPLIED 3D AGO       [ LAUNCH ]                            ║
║                                                                                                  ║
║  ▰ ACTIVITY  //  Better Rewards installed · 14:32 · No Man's Sky                                 ║
║                                                                                                  ║
╚══════════════════════════════════════════════════════════════════════════════════════════════════╝
 1 ACTIVE │ ⚡ JAEGER (PREMIUM)                              RL 176/200 · STANDARD · MOD CONSOLE
 ENTER OPEN · G GAMES · L LIBRARY · D DOWNLOADS                  F1 HELP · CTRL+P PALETTE · Q QUIT
```

### Library — 118×30

```text
╔══════════════════════════════════════════════════════════════════════════════════════════════════╗
║ LIBRARY  //  MODS                                                             24 ITEMS · 3 GAMES ║
╠══════════════════════════════════════════════════════════════════════════════════════════════════╣
║  GAME: ALL      INSTALLED: ALL      SORT: GAME                                  / SEARCH          ║
╠══════════════════════════════════════════════════════════════════════════════════════════════════╣
║  ▌NAME                              VERSION    SIZE    SOURCE     INSTALLED                       ║
║  ▌Better Rewards                    7.06       18 KB   NEXUS      1 LOADOUT                       ║
║   JJs Better Ships                  5.4        7 KB    NEXUS      1 LOADOUT                       ║
║   Unlockable Expedition Techs       7.01       6 KB    NEXUS      1 LOADOUT                       ║
║   Faster Scanning v7.0              7.0        25 KB   NEXUS      —                               ║
║                                                                                                  ║
║  ┏━ SELECTED ━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━┓   ║
║  ┃ BETTER REWARDS  //  7.06  //  18 KB  //  NEXUS                                            ┃   ║
║  ┃ Loose EXML/MBIN tree · 3 files · update available ↑                                       ┃   ║
║  ┃ [ INSTALL ]   [ UPDATE ]   [ DELETE ]                                                     ┃   ║
║  ┗━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━┛   ║
╚══════════════════════════════════════════════════════════════════════════════════════════════════╝
 1 ACTIVE │ ⚡ JAEGER (PREMIUM)                              RL 176/200 · STANDARD · MOD CONSOLE
 ENTER INSTALL · U UPDATE · A ADD · DELETE DELETE · / FILTER          F1 HELP · CTRL+P PALETTE · Q QUIT
```

**Best at:** personality, first-run delight, strong grouping.
**Risk:** color noise, accessibility, and a lot of chrome at 80×24; needs a
reduced “low-chrome” fallback for narrow widths and `NO_COLOR`.

---

# Direction C — Editorial Terminal

**Pitch:** a calm, editorial layout: warm charcoal, cream text, rust/sky/olive
accents, hairline rules, rounded inset panels, and a genuine list+detail
composition. Lower density, higher readability.

**Mood:** considered, premium, “magazine for your mod library.”

### Palette

| Token | Hex | Use |
|---|---|---|
| canvas | `#14130F` | background |
| panel | `#1D1B15` | inset panels |
| panel-raised | `#262319` | focused/detail |
| border | `#4A4433` | hairline borders |
| border-focus | `#D9A441` | focused/detail |
| text | `#E9E1CF` | body |
| heading | `#FFF8E8` | headings |
| dim | `#9A907A` | secondary |
| faint | `#66604F` | rules |
| accent | `#D9A441` | primary accent |
| accent-alt | `#7FB4C9` | links/info |
| ok | `#9BC47A` | success |
| warn | `#E0A35A` | warning/paused |
| err | `#D97A6C` | errors |
| selected | bg `#3A3322` / fg `#FFF3D0` | row/selection |

### Type & casing

- Eyebrow labels: **UPPERCASE**, tracked, dim (`YOUR GAMES`, `RECENTLY`).
- Headings: **Sentence case**, bold, generous space.
- Body: Sentence case; names as authored.
- Hints: lowercase, faint.
- Buttons: Sentence case (`Install`, `Update`) in bordered pills.

### Borders & layout

- Hairline rules as the primary grouping device; rounded inset panels used
  sparingly (filters, detail).
- No always-on outer shell; the terminal background is the canvas.
- Home is an editorial stack: welcome, games, recent activity, counts.
- Library is master–detail: list left, selected item pane right; collapses to
  list-only below 100 content cols.

### Home — 118×30

```text
Apocrypha                                Home                                   3 games · 24 items
──────────────────────────────────────────────────────────────────────────────────────────────────────
  Good afternoon.

  YOUR GAMES
  ────────────────────────────────────────────────────────────────────────────────────────────────────
  No Man's Sky                                               Loadout A · applied 2 minutes ago
  Skyrim Special Edition                                     Vanilla+ · applied 3 days ago

  RECENTLY
  ────────────────────────────────────────────────────────────────────────────────────────────────────
  Better Rewards                        installed into Loadout A                          14:32
  Loadout A                             applied                                           14:29
  Nexus session                         refreshed                                         14:21

  ┌─ AT A GLANCE ──────────────────────────────────────────────────────────────────────────────────┐
  │  Library 24 items     Downloads idle     Managed 3 games     Nexus Jaeger (premium)          │
  └────────────────────────────────────────────────────────────────────────────────────────────────┘

  enter open · g games · l library · d downloads                    F1 help · ctrl+P palette · q quit
```

### Library — 118×30

```text
Apocrypha   Library                                                         24 items · 3 games
──────────────────────────────────────────────────────────────────────────────────────────────────────
  ┌─ Filters ──────────────────────────────────────────────────────────────────────────────────────┐
  │  game  all          installed  all          sort  name                                          │
  └────────────────────────────────────────────────────────────────────────────────────────────────┘

  NAME                                  VERSION    SIZE     SOURCE     INSTALLED
  ────────────────────────────────────────────────────────────────────────────────────────────────────
  ▸ Better Rewards                      7.06       18 KB    nexus      Loadout A
    JJs Better Ships                    5.4        7 KB     nexus      Loadout A
    Unlockable Expedition Techs         7.01       6 KB     nexus      Loadout A
    Faster Scanning v7.0                7.0        25 KB    nexus      —

  ── Selected ────────────────────────────────────────────────────────────────────────────────────────
  Better Rewards · 7.06 · 18 KB · nexus
  Loose EXML/MBIN tree · 3 files · update available ↑
  ┌─ Actions ──────────────────────────────────────────────────────────────────────────────────────┐
  │  [ Install ]      [ Update ]      [ Delete ]                                                   │
  └────────────────────────────────────────────────────────────────────────────────────────────────┘
  enter install · u update · a add · delete delete · / filter        F1 help · ctrl+P palette · q quit
```

**Best at:** readability, a calmer multi-mod workflow, strong detail views.
**Risk:** less information density; needs careful use of vertical space at 80×24.

---

# Comparison

| Dimension | A — Control Room | B — Mod Console | C — Editorial |
|---|---|---|---|
| Color volume | Medium (semantic teal/amber) | High (violet/magenta/cyan/lime) | Low-medium (rust/sky/olive) |
| Chrome / borders | Thin rounded panels | Double-line shell + cards | Hairline rules + inset panels |
| Density | High | High (but visually louder) | Medium |
| Type | CAPS headings, sentence body | CAPS + chips, mixed body | Eyebrow caps, sentence headings/body |
| Layout | Nav rail + panel | Top tabs + cards | Master–detail / editorial stack |
| 80×24 fit | Excellent | Good with reduced chrome | Good with detail collapsed |
| Risk | Could feel too plain | Could overwhelm / accessibility | Could waste space |
| Build effort | Lowest | Medium | Medium |

## Recommendation

- If the priority is **ship the upgrade with low risk**, choose **A** and add the
  dashboard/card touches from B selectively.
- If the priority is **personality for the beta/v1.0**, choose **B**, with a
  low-chrome fallback for narrow widths.
- If the priority is **long-session readability and a distinctive non-generic
  feel**, choose **C**.

## Implementation mapping (after sign-off)

1. Extend `theme.Theme` with the selected palette roles + `BorderStyle` and
   `TypeRole` helpers; keep full-bleed paint.
2. Add shell panel/rule primitives; migrate Home first, then Library, then the
   remaining screens.
3. Add shape-C/responsive layout rules; golden frames at 80×24/118×30/140×32.
4. Keep the keymap and information architecture unchanged.
