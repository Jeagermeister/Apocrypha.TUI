# Design Session Log — Task 2.0 (Owner Design Gate)

> Living document for the Phase 2.0 design review (owner gate for 2.2/2.4).
> Decisions recorded here are the design record; the runnable mockup under
> `mockups/` is the review medium. Format: wireframes/mockup first, decisions
> appended as they are made, wireframe docs to follow per screen.

## Session 1 — 2026-09-29

### Tooling

- Installed the **`tui-design` skill** ([pageton/tui-design-skill](https://github.com/pageton/tui-design-skill), MIT) globally for OpenCode:
  `~/.config/opencode/skills/tui-design/` + `/tui-design` slash command. Source checkout kept at
  `/home/sirjeager/Source/tui-design-skill` (update via `git pull` + re-copy).
  - The second candidate link (`podo/design-agent-skills`) is only a catalogue stub redirecting to
    `gfargo/tui-design-skill`; the pageton pack supersedes it and has native OpenCode install docs.
- Skill guidance applied: keyboard-first with visible hints, one visible focus at all times,
  monochrome base + restrained color (status only), spacing scale, minimum-size gate (80×24),
  designed empty/loading states, the two-modal-primitive rule from Plan 02 §4.

### Decided

- **D-UI-1 — Keybinding philosophy: arrow-first, mouse-friendly** (owner choice).
  - Canonical keys: arrows + `Enter` + `Esc` + `Tab`; F-keys for screen actions; contextual hints
    always visible in the command bar; full keymap sheet on `F1`.
  - Mouse is additive: click selects, click-again opens, wheel scrolls (sidebar-aware).
  - `hjkl` also bound silently as an accommodation (never advertised in hints).
  - Global: `ctrl+P` palette · `F1` help · `q` quit · `ctrl+C` quit. Matches the skill's
    universal-bindings table; `ctrl+P` matches Plan 02 §4.
- **D-UI-2 — Two modal primitives suffice** (validates Plan 02 §4 / Analysis 03 §b20):
  everything in the mockup (confirm, destructive confirm, text-input, detail view, diff view,
  palette, help) is expressed as either a *dialog* (title/body/optional input/buttons) or an
  *overlay host*. No third shape needed.
- **D-UI-3 — Status line segment priority** (draft, exercised in mockup): toast ▸ jobs summary ▸
  loadout context (applied/pending) ▸ login ▸ rate budget ▸ look-indicator (mockup only).
  On narrow terminals the *right* segments yield first; left segments drop last-to-first.
- **D-UI-4 — Frame contract**: the UI owns exactly the terminal grid (alt screen); minimum size
  80×24 with a polite message below it; no line may ever wrap (enforced by a render safety net +
  headless render-matrix tests).

### Pending owner decision — ALL RESOLVED 2026-09-30 (see D-UI-5…D-UI-9 in Session 2)

- **P-1 Shell shape** (`F8` cycles) → **RESOLVED: C hybrid (D-UI-5)**:
  - **A — stack + chrome**: full-width screens, breadcrumb header, palette for jumps. Max table width.
  - **B — persistent sidebar**: games+loadouts tree (C# Spine/LeftMenu analog), `Tab` swaps focus.
  - **C — hybrid**: B when ≥110 cols, auto-collapses to A-chrome when narrow or via `ctrl+B`.
- **P-2 Style density** (`F7` cycles) → **RESOLVED: standard (D-UI-6)**: compact (no borders,
  tight) / standard (rounded borders, breathing room) / heavy (double borders, boxed dashboard).
- **P-3 Default theme** (`F6` cycles, revised in Session 2) → **RESOLVED: dark (D-UI-7)**: dark /
  **dracula** / **nord** / **tokyo night** / **monokai** / light. (Production will auto-detect
  with override.)
- **P-4 Command bar format** → **RESOLVED: contextual format (D-UI-8)**: current mockup shows
  `key action · key action` left (contextual) + global right. Owner: "I appreciate the commands
  listed out easily for me or anyone to see." (C#-style `F1 Help  F2 Add …` labels rejected.)
- **P-5 Library organization** (new in Session 2) → **RESOLVED: keep cycle-key filters
  (D-UI-9)**: `g` game filter, `i` installed filter, `o` sort cycle, `/` text filter, conditional
  GAME column, always-visible options line. Grouped section headers / saved presets deferred.

### Review medium

`mockups/apocrypha-shell/` — runnable Bubble Tea **v2** mockup (charm.land/bubbletea/v2 v2.0.10 +
lipgloss v2 v2.0.6 — same pins the real app will use, so this doubles as an early feel-test for
D4/2.1). Fake data, real navigation, isolated Go module (never imported by the main module).
See its `README.md` for run/dump/test instructions.

### Screens covered so far

Home (jump-back-in + activity) · Games (detect/manage/unmanage) · Game overview (loadouts table) ·
Mods (enable toggles, pending-changes footer, apply/launch/revisions actions) · Revisions (+diff
view) · Library (game/installed/sort/text filters, detail, install) · Downloads (progress bars,
pause/cancel) · Settings (data-driven toggle/combo/path rows incl. live theme setting) · Command
palette · Help/keymap sheet ·
Dialogs: apply-confirm, manage, unmanage (destructive), new-loadout (text input), mod detail, diff.

### Not yet covered (next design sessions)

FOMOD wizard overlay · Nexus login overlay · Collection install wizard · Diagnostics screen ·
Apply-diff (file tree) screen · Jobs/progress panel as overlay (`ctrl+J`?) · First-run/welcome ·
Text-editor screen decision (keep/drop) · Narrow-terminal (80-col) table degradation rules ·
Screen-by-screen ASCII wireframe docs in this folder (to be extracted from the mockup once
P-1/P-2 are decided).

## Session 2 — 2026-09-30

Owner tried the mockup (all shapes/styles, full drill-through). Feedback + responses:

### Owner feedback

1. **Command bar approved in spirit**: "I appreciate the commands listed out easily for me or
   anyone to see" → P-4 near-decided (contextual `key action · …` format).
2. **Downloads**: excited to see real downloads with live progress → no design change; that is
   backlog 2.3 (`ui/widgets/jobs` monitor→tea.Msg bridge) feeding 3.x download flows. The mockup
   screen is the layout target.
3. **Library organization** felt weak → new pending decision **P-5**; first iteration shipped
   this session (below).
4. **Themes**: owner asked for **Dracula, Nord, Tokyo Night, Monokai** → shipped this session;
   **P-3 revised** to a six-way palette choice.

### Shipped in Session 2

- **Library filters & options** (P-5 iteration 1): `g` game filter (cycles All → each game),
  `i` installed filter (all / installed / not installed), `o` sort (game ▸ name ▸ size ▸ source),
  `/` text filter now also matches game + source; all combinable. Always-visible options line
  under the title with non-default values accent-highlighted; GAME column shown when unfiltered
  and ≥96 cols; fake library extended to 24 items across Skyrim SE / Fallout 4 / Lethal Company
  (nexus / thunderstore / local sources). Detail dialog now shows the game.
- **Theme palettes**: dark · dracula · nord · tokyo night · monokai · light, via `F6`, Settings →
  Theme, or palette ("Use theme — …"). Named palettes are full-bleed truecolor — implemented as a
  final frame paint pass (`paintFrame` in the mockup's main.go): lipgloss v2 child spans end in a
  full SGR reset, so bg+base-fg are re-applied after every reset (CSS-inheritance style) and the
  status line paints with the palette's alt background. **Production note for 2.2**: the real
  shell needs the same paint-at-composition strategy (or per-style Background plumbing) — cheap
  to port, already proven by the render-matrix tests. Default dark/light keep the terminal's own
  background (zero-risk fallback, D-UI-3 colors unchanged).
- Tests: render matrix now 3 shapes × 3 styles × **6 palettes** × 6 sizes × 8 stacks; new
  `TestLibraryFilters` (filter combos + frame contract under filters) and `TestPaintedPalettes`
  (every row painted, contract holds). All pass.

### Design rationale notes

- Library filters use **cycle keys on the table** (g/i/o) instead of a filter-bar widget: keeps
  the two-modal-primitive rule (D-UI-2) intact — no third "dropdown" primitive — and every state
  is visible in the options line. If the owner wants richer filtering (multi-select, saved
  presets), the palette (ctrl+P) is the escape hatch rather than a new widget type.
- Sort defaults to "group by game, curated order within" so the unfiltered view reads as
  game-grouped sections without section-header rows (which would complicate row↔index mapping
  and mouse hit-testing).

### Decided — owner sign-off 2026-09-30

Owner exercised every shape/style/theme combination and the full drill-through, then confirmed:

- **D-UI-5 — Shell shape: C hybrid** (resolves P-1). Persistent games+loadouts sidebar at ≥110
  cols; auto-collapse to stack+breadcrumb chrome when narrow; `ctrl+B` manual toggle; `Tab` swaps
  sidebar ↔ content focus. Mockup now boots in C.
- **D-UI-6 — Density: standard** (resolves P-2). Rounded borders + section breathing room is the
  shipping default; compact/heavy stay in the mockup for comparison only (revisit as a setting
  only if real use demands it).
- **D-UI-7 — Theme: dark (terminal colors) default** (resolves P-3). ANSI-256 on the terminal's
  own background ships as default; **dracula / nord / tokyo night / monokai / light** ship as
  bundled options (full-bleed truecolor); production auto-detects terminal light/dark with a
  Settings override.
- **D-UI-8 — Command bar: contextual `key action · …` format** (resolves P-4). Left = contextual
  hints for the focused surface, right = global `F1 help · ctrl+P palette · q quit`; left hints
  truncate first on narrow terminals.
- **D-UI-9 — Library organization: cycle-key filters** (resolves P-5). `g` game · `i` installed ·
  `o` sort · `/` text, combinable, state always visible in the options line; GAME column when
  unfiltered and ≥96 cols. Grouped section headers and saved presets deferred (possible post-v1
  revisit).

**Gate status:** shell chrome + the 8 core screens + keymap + theme/density direction have owner
sign-off → **2.2 (shell primitives) and the reviewed screens of 2.4 are unblocked**. Task 2.0
stays open until the remaining screens are designed (FOMOD wizard, Nexus login, collection
install, diagnostics, apply-diff file tree, jobs overlay, first-run) and per-screen wireframe
docs are extracted.

## Session 3 — 2026-09-30 (evening)

Owner direction: finish the design sessions, then extract per-screen wireframe docs, then start
Phase 1 (game detection → Nexus API). This session mocked up the remaining seven surfaces + the
Plan 02 §4 message log, all spec-cited and all routed through the two modal primitives (D-UI-2).

### Shipped in Session 3

- **FOMOD wizard** (overlay host; spec: Analysis 03 §b6, Analysis 04 §3.3 `IGuidedInstaller`):
  multi-step walker — step dots + percent bar, radio groups (single-select) / checkbox groups,
  **Required options locked-checked**, cursor option's description rendered inline (images→text
  per Analysis 03 §e), Back/Next/Install button bar, cancel = "nothing written" toast. Reached
  from Library → mod detail → Install on FOMOD-flagged items.
- **Nexus login overlay** (spec: Analysis 05 §1.1 OAuth2+PKCE): full authorize URL shown (truncated)
  + `o` = xdg-open, "waiting for callback · 2:47 remaining (3-min window)", **paste-callback** input
  (`nxm://oauth/callback?code=…` — validated: missing `code=` → inline error), **API-key fallback**
  step, success state (persona + rate budget), cancel semantics. Status bar login segment is now
  stateful: `⚡ Jaeger (premium)` vs warn `⚡ not logged in`; palette offers Log in / Log out (demo).
- **Collection install wizard** (spec: Analysis 03 §b8): title/author/desc + installed progress
  bar, **Required/Optional tabs** (`←→`), per-item status badges (queued/downloading %/downloaded/
  manual needed/installed/failed), per-item `d`/`i`/`m` + bulk **Download all required** (premium
  parallel note) / **Install required** (blocked-by-manual guard), and the **manual-download
  sub-overlay**: expected MD5/size, browser open, path input, hash-verify (mismatch → rejected,
  nothing ingested). Reached via palette → "Install collection from link…" (nxm:// input dialog
  → resolve → wizard), matching the deep-link flow (Analysis 03 §b9).
- **Diagnostics screen** (spec: Analysis 03 pages — severity filters/counts, plaintext details):
  pushed via **F5** from any game-context screen or palette "Health check"; severity cycle `s`
  (all ▸ error ▸ warn ▸ info), counts in title meta, Enter → plaintext detail dialog
  (markdown→plain per Analysis 03 §e).
- **Apply-diff file tree screen** (spec: Analysis 03 §b12 ApplyDiffPage/`DiffTreeViewModel`):
  `+ − ~` colored tree with directory expand/collapse (Enter), per-file sizes, summary meta
  (+N −N ~N · total MB), legend line, F9 applies directly from the diff. Reached via apply
  dialog's new **Show diff** button (Cancel | Show diff | Apply, default = Apply).
- **Jobs panel** (`ctrl+J`; spec: Plan 02 §4 `IJobMonitor` surface, task 2.3): all job kinds
  (download ⇣ / sync ⇄ / index ▦ / install ⚙ / failed ✗) with bars, rates, ETAs; space
  pause/resume, x cancel, Enter → Downloads screen.
- **Message log** (`ctrl+L`; spec: Plan 02 §4 — event-bus fed, CliMessages/OAuthMessages analog):
  scrollable timestamped event feed with severity icons.
- **First-run welcome tour** (spec: Analysis 03 §b2 WelcomeOverlay): 4 steps with dot stepper —
  intro → storage location (path input) → theme (**live preview on ↑↓** — actually applies the
  palette) → scan results (per-game managed state) → Finish. Replayable via palette.
- **Help sheet is now scrollable** (windowed + "N above/below" indicator) since the keymap outgrew
  short terminals; opens at top on F1, resets on close.
- Tests: matrix stacks 8 → **10** (+diagnostics, +diff); new `TestWizardOverlays` (FOMOD radio/
  required-lock/step-walk, login success+error paths, collection tabs/bulk/manual-verify/
  mismatch, jobs pause/cancel, welcome live-theme, messages scroll, all overlays at 80×24),
  `TestDiagnosticsAndDiffScreens` (F5 push, severity filter, detail dialog, collapse/expand,
  F9-from-diff), `TestGlobalOverlayKeys` (ctrl+J/ctrl+L, help scroll, **modal focus trap**: q
  must not quit while a wizard is open). All pass.

### Pending owner decision — Session 3: ALL RESOLVED 2026-09-30 (→ D-UI-10…D-UI-12)

- **P-6 Text editor screen (keep/drop)** → **RESOLVED: DROP (D-UI-10)**. Owner: "I never even
  used it in the C# application anyway." Replace with read-only preview + $EDITOR handoff.
- **P-7 Jobs panel binding** → **RESOLVED: ctrl+J (D-UI-11)**, with the owner's discoverability
  condition: help must be reachable as a command — palette now carries a "Help — keyboard &
  command list (F1)" item, `?` opens the sheet from any screen, and the sheet footer points at
  ctrl+P as the searchable full command list.
- **P-8 Diagnostics entry points** → **RESOLVED: F5 + palette (D-UI-12)**; sidebar stays
  strictly games+loadouts.

### Decided — Session 3 (owner sign-off 2026-09-30)

- **D-UI-10 — No built-in text editor in v0.1** (resolves P-6; drops the C# Text Editor page,
  Analysis 03 page 46). Group-files views get a **read-only preview**; editing goes through an
  **"edit in $EDITOR" handoff**: export from CAS → temp file → `$EDITOR` → on save re-hash +
  `BackupFiles` + tx update (same semantics as `TextEditorPageViewModel.SaveCommand :85-113`).
  External edits remain safe via external-changes ingest regardless.
- **D-UI-11 — Jobs panel on ctrl+J; help discoverability rule** (resolves P-7). Every command
  must be findable without memorization: `ctrl+P` palette includes a Help entry, `F1`/`?` open
  the (scrollable) keymap sheet from any screen, the command bar always shows the global trio
  (`F1 help · ctrl+P palette · q quit`), and the help sheet footer advertises the palette as the
  searchable full command list. `ctrl+L` message log stays per Plan 02 §4.
- **D-UI-12 — Diagnostics entry: F5 from game-context screens + palette "Health check"**
  (resolves P-8). No per-game sidebar entry — the sidebar tree stays games+loadouts only.

### Not yet covered (remaining before wireframe extraction)

*(superseded by Session 4 below — rules/conflicts, collection detail, group files and external
changes are now mocked up; still open: changelog keep/drop → P-9, narrow-width ladder
codification → D-UI-13, and the per-screen ASCII wireframe docs themselves.)*

## Session 4 — 2026-09-30 late → 2026-10-01 — COMPLETE, OWNER-SIGNED

Goal: mock up the final uncovered surfaces (rules/conflicts, collection detail, group files,
external changes), then extract wireframe docs. Paused overnight mid-session at a clean compile
point (WIP commit `1b6d18f`); resumed 2026-10-01 and finished routing, dialogs, tests, docs.

### Shipped part 1 — views + fake data (WIP commit `1b6d18f`)

- `fake.go`: `fakeLoadOrder()` (10 plugins), `fakeConflicts()` (4 paths w/ priority lists),
  `fakeCollections()` (2 entries), `fakeGroupFiles(modName)` (tree), `fakeExternalChanges()`
  (6 rows), `fakeFilePreview(name)` (ini/binary/text variants — references D-UI-10).
- `main.go`: screenIDs `scrRules`/`scrCollection`/`scrGroupFiles`/`scrExternal` + labels;
  `stackEntry.mi` field (mod index for group-files / collection index for detail); model fields
  `loadOrder, conflicts, rulesTab, collections, libTab, groupFiles, gfCollapsed, extChanges`;
  newModel inits.
- `screens.go`: `screenLen`/`viewContent` cases; Library `libTab` branch + `libTabsLine` +
  `subTabs` helper; `viewLibraryCollections`; `viewRules` (Load order / File conflicts tabs,
  ←→ strip); `moveLoadOrder(delta)`; `cycleConflictWinner()`; `collActions` + `curCollection` +
  `viewCollection` (info header + 5 action rows, danger styling); `gfVisible` + `viewGroupFiles`
  (lazy-builds `groupFiles` when empty); `viewExternal`. All compile; existing tests untouched
  and green (6.6s).

### Shipped part 2 — routing, dialogs, tests, docs (resume, 2026-10-01)

- **Routing**: `F3` = Rules (mods) / External changes (game) · `v` = group files of the selected
  mod (seeds the per-mod tree on push) · `←`/`→` = sub-tabs on Library (Mods | Collections) and
  Rules (Load order | Conflicts) · `[`/`]` move load-order plugins (cursor follows) · `w` cycles
  the conflict winner (first-wins priority list — `ResolveFileConflicts`, Analysis 03 §b13) ·
  Enter on a collections row pushes the detail screen · `i` ingest / `x` keep on External
  changes. **Deviation from the WIP checklist:** keep-all moved from `k` → `x` because `k` is
  the silent vim-up alias (D-UI-1) and cannot be rebound; `x` matches its
  cancel/discard semantics elsewhere.
- **Dialogs**: conflict report (numbered priority list, "loser copies stay in the CAS — nothing
  is deleted"), file preview (read-only body; `Edit in $EDITOR` offered for text files only per
  D-UI-10; danger Delete with CAS-backup language), ingest-all / keep-all confirms, collection
  update confirm (rev++ → status installed) and uninstall danger-confirm (pops back to Library).
- **Collection detail** runs its 5 actions through the list primitive (danger row styling;
  toggle label flips Disable/Enable with status).
- **Chrome**: cmd-bar hints for all four screens; help sheet += F3, v, `[`/`]`, w, ←→ sub-tabs;
  palette += "Rules — load order & file conflicts" + "Review external changes" (context-gated);
  dump flags += `-screen rules|conflicts|collection|files|external`,
  `-dialog conflict|preview|ingest|collupdate`.
- **Tests**: render matrix 10 → **14 stacks**; new `TestSession4Screens` (F3 pushes, `[`/`]`
  reorder asserts, winner cycle, conflict report, collections tab switch, detail actions incl.
  update-confirm state change, group-files collapse + preview dialog, external ingest/keep
  dialogs, 80×24 frame contract on all four screens). All pass (9.1s suite).

### Pending owner decision — Session 4: ALL RESOLVED 2026-10-01 (→ D-UI-13, D-UI-14)

- **P-9 Changelog page (keep/drop)** → **RESOLVED: DROP (D-UI-14)**.
- **D-UI-13 Narrow-width degradation ladder** → **RESOLVED: codified as-is**.

### Decided — Session 4 (owner sign-off 2026-10-01)

- **D-UI-13 — Narrow-width degradation ladder.** The frame degrades in this order, inherited by
  production 2.2 with frame-contract tests: **≥110 cols** full sidebar ▸ **<110** sidebar
  auto-collapses (shape C; `ctrl+B` manual override per D-UI-5) ▸ **<96** the Library GAME column
  drops ▸ options rows / cmd-bar left hints truncate left-first (contextual hints before global)
  ▸ status-line right segments yield in D-UI-3 priority order ▸ **80×24 hard floor**: below it a
  polite full-screen "terminal too small (need ≥80×24)" message replaces the UI. No line ever
  wraps; every surface holds the D-UI-4 frame contract at every step of the ladder.
- **D-UI-14 — No in-TUI changelog screen** (resolves P-9; drops the C# Changelog page,
  Analysis 03 §e). Replaced by a palette command **"Open changelog in browser"** (xdg-open →
  GitHub releases). Rationale: GitHub markdown renders poorly in a terminal, fetch adds a
  network failure mode to a low-value screen, and the palette keeps it discoverable (D-UI-11).

**Gate status:** every screen/overlay of the Plan 02 §4 map is now designed, mocked up and
owner-signed (D-UI-1…14). Task 2.0 stays open **only** for the per-screen ASCII wireframe doc
extraction into `Work/03-Design/` — then the gate closes. 2.2/2.4 were already unblocked.

### THEN (owner-stated sequence)

Extract per-screen ASCII wireframe docs into `Work/03-Design/` (all ~14 screens + overlays,
now that shapes/density/themes are decided) → close gate 2.0 → start **Phase 1.1 game
detection**, eventually Nexus API (Phase 3).

## Wireframe extraction — 2026-10-02 — **GATE 2.0 CLOSED**

Owner drove the full mockup (`go run .`) on 2026-10-02 and approved: "AWESOME … Great
navigation, easy to use and easy to reference, good filtering and sorting. I say we are good to
take [wireframe extraction & Phase 1.1]."

### Deliverable

`Work/03-Design/wireframes/` — **20 docs**, committed `b6dfeb2`:

- `README.md` — index + frame-regeneration procedure (dumps are machine-captured, never hand-drawn)
- `00-Shell-Chrome.md` — chrome anatomy, all three shapes framed, density/theme variants,
  frame contract, D-UI-13 ladder (incl. the content-box nuance: column gates measure the content
  box, so the ≥96 GAME column needs ≈126 terminal cols with the sidebar visible), global keys
- `01`–`15` — one doc per screen: purpose + C# parity cite, entry points, verbatim reference
  frame (hybrid · standard · dark · 118×30) plus minimum-size/wide/state frames where relevant,
  keys table verified against the mockup source, states, production notes
- `16-Overlays-Global.md` — palette / help / jobs (ctrl+J) / messages (ctrl+L) + the shared
  focus-trap rules · `17-Overlays-Wizards.md` — welcome (4 steps), login (OAuth states), FOMOD
  (3 steps), collection install + manual-download sub-overlay (12 frames) ·
  `18-Dialogs.md` — dialog primitive anatomy + geometry + full 15-row dialog inventory

All docs frozen against mockup commit `b6dfeb2`; frames regenerated via the extended dump flags
(`-screen librarycoll|rules|conflicts|collection|files|external`, `-step N` wizard states,
`-shape a` fixed to actually select stack, default now `c` = decided hybrid).

### Extraction review found (and fixed) real defects

The doc-writer review pass doubled as a design QA gate — three mockup defects found, fixed at
the source before freezing (`0806a3b`, `b6dfeb2`):

1. **Settings hint-column off-by-2** — `hintW` subtracted 56 for a 58-cell row prefix; a
   full-width hint wrapped and the frame safety-net clip ate the command bar (D-UI-4 violation).
2. **Library tabs-line overflow** — tab prefix prepended to an options line truncated only to the
   full content width → wrapped with active filters. `libTabsLine` now budgets the prefix.
3. **Collections-tab chrome leaks** — filter keys mutated hidden Mods-tab state and the cmd bar
   showed Mods hints; keys are now guarded per sub-tab, hints scoped, tab strip renders without
   the options line (original session-4 design restored).

Regression guard: `assertFrame` now requires the bottom row to be the command bar (below the
80×24 floor exempt) — wrapped-row bugs can no longer pass the render matrix.

Also fixed during extraction: dead `x unmanage` hint on the Game screen (now bound), Enter on
Mods now opens group files (dead click-again affordance), F5 hints advertised on Game/Revisions,
`-dialog detail` opens the highlighted row, stale fake.go comment, dump `-shape a` semantics.

### Production hand-off notes parked in the docs (for 2.2/2.4)

Palette: scrolling match window (mockup renders first 9, no scroll) + feed palette/help/cmd-bar
from one command registry · Dialogs: bodies need scroll/clamp (capOverlay silently clips tails —
long diagnostic details) · Rules: per-variety sort orders (`ISortOrderVariety`) post-v0.1 ·
Settings: windowed list for the real config inventory; rows must truncate like `rowLine` ·
Apply-diff: recompute-on-push + palette refresh entry (C# had a Refresh button) · External
changes: everything `isTextFile` rejects previews as binary · Overlays: consider centering
dialogs on the content region instead of the full terminal (sidebar overlap is cosmetic) ·
Manual-download mismatch: TUI deliberately deviates from C# (rejects ingest, keeps the file on
disk; C# deleted it) — documented in doc 17.

### Gate status

**2.0 CLOSED.** Design record: D-UI-1…14 + P-1…P-9 all resolved; 20 wireframe docs frozen at
`b6dfeb2`; mockup remains runnable as the executable spec. **2.1 (table spike), 2.2 (shell
primitives), 2.3 (jobs bridge), 2.4 (screens) fully unblocked.** Phase 1.1 shipped the same day
(commit `c045205` — see backlog for the completion note); next coding path: 1.2 indexer.

### D-UI-15 — Production keymap amendment (2026-10-17, owner-approved)

The frozen wireframes bind `F2` (new loadout), `F9` (apply, confirm), `F10` (launch) and reserve
`x` on the Game screen for **unmanage** (docs 03/18). Production ships a letter-first map with
the doc-18 dialogs intact. Owner decision: keep the letters **and** re-bless them here rather
than force F-keys everywhere.

- **Game (loadouts):** `enter` open · `n` new (F2 retained as an alias) · `c` clone ·
  `delete`/`D` delete loadout (confirmation) · `x` **unmanage** (matches docs 03/18).
- **Games:** `enter`/`m` open a managed game or the Manage dialog for a detected-only game;
  `x` unmanage (warn toast on an unmanaged row).
- **Mods:** `space` toggle · `a` apply (F9 alias) · `d` diff · `l` launch (F10 alias).
- F-keys remain global-only where the shell owns them (`F1` help); screen F-key aliases are
  additive, never a replacement.

Dialogs follow doc 18 exactly: manage confirm (default Manage, "Creates an initial loadout and
indexes the game folder."), apply confirm (`Cancel · Show diff · Apply`), unmanage confirm
(default Cancel), new-loadout name input with empty-name warn (`Loadout name empty — nothing
created`). Clone/delete keys were never specified in the frozen docs; `c`/`delete` are the
production choice and are recorded here.
