# internal/ui — TUI notes

Spec first: the matching wireframe in `Work/03-Design/wireframes/` (00 = shell chrome,
01–18 per screen/overlay) defines layout, keys and copy. Direction B (Mod Console) is the
default look (D40).

## Contract

- Screens implement `shell.Screen` (`shell/screen.go`): `Update`, `Body(width, height)`,
  `Title`, `Summary`, `Hints`. They are not `tea.Model`s; the shell owns all chrome.
  Optional `SetTheme(*theme.Theme)` opts into the design system.
- Screens render from the shared `*screens.Snapshot` and return **intent messages**
  (`screens/snapshot.go`, e.g. `OpenGameMsg`, `CreateLoadoutMsg`) via a `tea.Cmd`.
  The root (`tui/root.go`) executes them — it owns the services and every mutation.
  A screen never calls a service or touches the domain directly.
- Frame contract: `Body` returns **exactly `height` rows, each ≤ `width` cells**. Measure
  with cell width (Lip Gloss / `ansi`), never `len()` — wide glyphs and ANSI codes break it.
- Color comes from the theme; respect the fallbacks (truecolor → ANSI-256 → ANSI-16 →
  `NO_COLOR`). No hard-coded colors in screens.

## Goldens

`tui/golden_test.go` freezes every primary surface at **80×24, 118×30, 140×32**
(ANSI-stripped). A new screen or overlay gets added to its list. Regenerate deliberately:

```sh
GOLDEN_UPDATE=1 go test ./internal/ui/tui -run TestGoldenFrames
git diff --stat internal/ui/tui/testdata/golden   # review every changed frame
```

Check a frame by hand without a TTY:
`APOCRYPHA_TUI_DUMP=1 APOCRYPHA_TUI_DUMP_SCREEN=<id> APOCRYPHA_TUI_DUMP_WIDTH=80 APOCRYPHA_TUI_DUMP_HEIGHT=24 go run ./cmd/apocrypha`
