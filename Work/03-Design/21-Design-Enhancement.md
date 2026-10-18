# 21 — Design Enhancement (v2 look & layout)

> **Owner-directed, 2026-10-18.** The beta proves the flows; the current look is
> too plain: few colors, generic text treatment, inconsistent casing, almost no
> borders, and one dominant layout. This is a complete visual/design pass, not a
> theme tweak.
>
> Tracked as **backlog 2.8**; design review/sign-off gates implementation. Cross-
> references: `20-Wireframes` (00–18), D-UI-1…D-UI-15, `internal/ui/theme`,
> `internal/ui/shell`, screens.

## Owner requirements

- **More color** — the current six palettes × three densities are mostly
  foreground accents; body surfaces, panels, headers, selection, focus, borders,
  and status roles need a real semantic color system.
- **Text has character** — section titles in CAPS, labels/eyebrows distinct from
  body, consistent casing rules, stronger hierarchy (not one generic style).
- **Borders** — content panels, tables, dialogs, overlays, and grouped sections
  should have deliberate border language (rounded/heavy/ascii variants, not just
  the dialog primitive).
- **Layout variety** — different shapes/layouts per context (sidebar shapes
  A/B/C, list/detail split, wizard/step layouts, full-bleed vs inset panels),
  not every screen looking like the same table in a box.
- Keep the terminal-first constraints: 80×24 minimum, frame contract, no
  color-only information, `NO_COLOR`/16-color fallback, Unicode + ASCII border
  options.
- **Multiple palettes stay first-class.** Direction B is the default `mod
  console` palette, not a hard-coded look: `dark`, `dracula`, `nord`, `tokyo
  night`, `monokai`, and `light` remain selectable via `palette` in
  `config.toml`; `WithPalette`/`WithDensity`/`WithBorderStyle`/`WithShape` and
  `Shell.SetTheme` provide the runtime seam. Theme-aware screens re-render on a
  live switch.

## Audit of the current UI

- Theme: `internal/ui/theme` — 6 palettes, 3 densities, semantic fg colors,
  selected = reverse video, full-bleed truecolor paint for non-dark palettes.
- Chrome: 1-line top bar + rule + status + command bar. No content panel border.
- Dialogs/overlays: the only strong bordered surfaces (rounded dialog box).
- Screens: mostly `PadFrame(lines)` with ad-hoc `fmt` columns; tables are
  text-aligned rows; headers are plain uppercase strings.
- Typography: some uppercase section headers, some lowercase hints; no shared
  roles or casing policy.
- Layout: Home/Games/Game/Mods/Library/Downloads all use the same full-width
  content area; no list/detail split, no shape-C sidebar, no contextual panes.

## Design-system proposal

### Tokens (not raw colors at call sites)

| Group | Roles |
|---|---|
| Surfaces | canvas, panel, panel-raised, header, selection, focus, gutter |
| Text | title, heading, body, label/eyebrow, meta, faint, link, code |
| Semantic | ok, warn, error, info, success, progress, paused, disabled |
| Borders | neutral, subtle, focus, danger, ok; styles rounded / heavy / ascii |
| Type | `HEADING` (Caps), `LABEL` (Caps or small-caps), `Body`, `Meta`, `Code`, `Hint` |
| Space | 0/1/2/4 cell rhythm; density-scaled row pitch |
| Layout | list, list+detail, panel grid, wizard, full-bleed |

- Extend `Theme` with surface/border/type tokens and **border renderers**; keep
  each token mapped to fg/bg sequences so full-bleed paint still works.
- Add `BorderStyle` (rounded/heavy/ascii/none) and `LayoutShape` (A/B/C) to
  theme/settings. Theme remains the only package importing Lip Gloss.
- Casing policy: section headers CAPS; column labels CAPS; body/name/version
  mixed; hints lowercase; buttons Title Case. Encode as helpers, not per-screen
  literals.

### Screen templates

1. **Table/list** (Games, Library, Downloads): optional panel border, a header
   rule, stronger column labels, selection bar with accent, status glyphs.
2. **List + detail** (Library detail, Mods): left list / right detail pane;
   collapses to list-only at narrow widths (D-UI-13).
3. **Wizard** (login, FOMOD later): step header, progress rail, bordered content,
   footer buttons.
4. **Dashboard/Home**: cards/panels for managed games, recent activity, library
   totals; not a plain list.
5. **Shape-C sidebar** (D-UI-5): implement the deferred responsive sidebar;
   collapses below 110 cols.

### Constraints / acceptance

- Frame contract stays: exactly height rows, each ≤ width cells.
- Contrast: check text/selection on every palette; no color-only state.
- `NO_COLOR` and 16-color fallback retain hierarchy via borders/case/glyphs.
- Headless goldens for 80×24, 118×30, 140×32 on Home, Games, Library, Downloads,
  Mods, login, dialogs, jobs.
- Owner sign-off on mockups (three directions) **before** broad implementation.
- Keyboard map and information architecture unchanged unless explicitly agreed.

## Work breakdown (backlog 2.8)

- [x] **2.8.0 Audit + three visual directions** (mockups/frames): palette roles,
  casing, borders, layout shapes; owner picked **B — Mod Console** (D40).
- [x] **2.8.1 Theme tokens + border/type helpers**; settings for palette, density,
  border style, shape; tests. **DONE 2026-10-18:** added the `mod console`
  palette, surface/border/selection tokens, `BorderStyle` (rounded/heavy/ascii/
  none), `LayoutShape` (A/B/C), CAPS/body/meta/hint/code/link helpers, and
  `PanelBox`/`RuleLine`/`Section`; config now persists `palette`, `density`,
  `border_style`, `layout_shape` with validation and canonicalization. The TUI
  resolves the look from config. Tests cover parsing, tokens, casing, panel
  geometry, and config validation.
- [x] **2.8.2 Shell chrome + panel frame**; content borders/headers; status/cmd bar
  polish. **DONE 2026-10-18:** normal screens render into an inset, double-line
  `PanelBox`; dialogs/overlays remain full-surface modals. The top bar uses the
  `Apocrypha // <section>` motif, the header rule follows the border language,
  and success/warn/error toasts use their semantic colors.
- [x] **2.8.3 Screen templates** — Home dashboard, table/list, list+detail, wizard;
  migrate Games/Game/Mods/Library/Downloads/login/dialogs. **DONE 2026-10-18:**
  Home is the `OPERATIONS` dashboard with side-by-side managed-games/library
  cards and `JUMP BACK IN`; Library is the CAPS table with an accent selection
  bar, semantic installed/update states, and a wide-screen selected-item detail
  pane; Games/Game/Mods/Downloads use the same table language with semantic
  status and sync-safety colors. Dialogs follow the active border language and
  selection token; palette, help, jobs, About, and login overlays accept the
  active theme. All screens render through the theme-aware hook and were checked
  under all seven palettes.
- [x] **2.8.4 Shape-C sidebar** and responsive rules. **DONE 2026-10-18:** with
  `layout_shape = "C"` (or `A`) the shell renders a 24-column `NAVIGATION` rail
  at ≥110 columns, highlights the active screen, and insets the content; it
  collapses automatically below 110. Shape B starts edge-to-edge; **ctrl+B**
  toggles the rail on any shape at ≥110 columns (with a warning below it).
  **Navigation refinement is deferred by the owner 2026-10-18** until the app
  has seen more real use; the current rail/ctrl+B behaviour is the baseline.
- [x] **2.8.5 Accessibility/fallback + golden frames + docs**. **DONE
  2026-10-18:** `NO_COLOR` suppresses color/paint while borders, CAPS, glyphs and
  reverse selection remain; auto-detection selects truecolor, ANSI-256, ANSI-16
  or none from `COLORTERM`/`TERM`, with `APOCRYPHA_COLOR` as an override. Frozen
  goldens cover Home, Games, Game, Mods, Library, Downloads, login, dialog,
  jobs and the FOMOD wizard at 80×24, 118×30 and 140×32
  (`internal/ui/tui/testdata/golden`), with `GOLDEN_UPDATE=1` as the deliberate
  regeneration path.

## Placement / priority

Big item, after the live beta work (free-account lane, FOMOD wizard, P1-5) and
before the v1.0 hardening/packaging pass. It is substantial enough to land as
its own multi-PR slice; mockups first, then tokens, then screens.
