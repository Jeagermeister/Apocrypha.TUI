// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

// Package revisions is the Revisions screen (wireframe 05): one loadout's
// journal history — REV number, label, age, change summary — preceded by a
// warn-styled phantom row for queued-not-applied changes. Enter opens the
// plaintext revision diff; r reverts (global, D23 — confirmed by the root).
package revisions

import (
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/screens"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/shell"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/theme"
)

// Screen renders the journal history of one loadout.
type Screen struct {
	snap      *screens.Snapshot
	loadoutID int64
	// scope is the loadout's revision-id set (Services.RevisionScope). nil
	// means "all revisions" (headless dumps without a live datastore).
	scope map[int64]bool

	cursor int
	off    int
	vis    int

	theme *theme.Theme
	now   func() time.Time // WHEN column seam (tests)
}

// New builds the Revisions screen for a loadout. scope may be nil (show all).
func New(snap *screens.Snapshot, loadoutID int64, scope map[int64]bool) *Screen {
	return &Screen{snap: snap, loadoutID: loadoutID, scope: scope, now: time.Now}
}

// NewAt is New with a fixed clock — headless dumps and tests freeze the WHEN
// column this way (goldens must not drift).
func NewAt(snap *screens.Snapshot, loadoutID int64, scope map[int64]bool, now func() time.Time) *Screen {
	s := New(snap, loadoutID, scope)
	if now != nil {
		s.now = now
	}
	return s
}

// SetTheme opts Revisions into the design system.
func (s *Screen) SetTheme(th *theme.Theme) { s.theme = th }

// LoadoutID is the screen's loadout context (the root refreshes the scope
// after mutating actions).
func (s *Screen) LoadoutID() int64 { return s.loadoutID }

// SetScope replaces the loadout's revision-id filter.
func (s *Screen) SetScope(scope map[int64]bool) { s.scope = scope }

// row is one rendered revision (or the pending phantom row).
type row struct {
	pending bool
	rev     screens.RevisionSummary
	changes string
	when    string
}

// Update handles movement plus enter (diff) and r (revert).
func (s *Screen) Update(msg tea.Msg) (shell.Screen, tea.Cmd) {
	key, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return s, nil
	}
	switch key.String() {
	case "up", "k":
		s.move(-1)
	case "down", "j":
		s.move(1)
	case "pgup", "pageup":
		s.move(-s.pageSize())
	case "pgdn", "pgdown", "pagedown":
		s.move(s.pageSize())
	case "home", "g":
		s.selectRow(0)
	case "end", "G":
		s.selectRow(len(s.rows()) - 1)
	case "enter":
		if r, ok := s.selected(); ok && !r.pending {
			return s, func() tea.Msg {
				return screens.RevisionDiffMsg{RevID: r.rev.ID, Label: r.rev.Label}
			}
		}
	case "r":
		if r, ok := s.selected(); ok && !r.pending {
			return s, func() tea.Msg {
				return screens.RevertToRevisionMsg{RevID: r.rev.ID, Label: r.rev.Label}
			}
		}
	case "f5":
		if lo, ok := s.loadout(); ok {
			return s, func() tea.Msg {
				return screens.OpenDiagnosticsMsg{InstallationID: lo.InstallationID, LoadoutID: s.loadoutID}
			}
		}
	}
	return s, nil
}

// Title implements shell.Screen (breadcrumb leaf).
func (s *Screen) Title() string { return "Revisions" }

// Summary implements shell.Screen.
func (s *Screen) Summary() string {
	name := ""
	if lo, ok := s.loadout(); ok {
		name = lo.Name + " · "
	}
	return fmt.Sprintf("%s%d revisions", name, len(s.rows()))
}

// Hints implements shell.Screen.
func (s *Screen) Hints() []shell.Hint {
	return []shell.Hint{
		{Key: "enter", Action: "view diff"},
		{Key: "r", Action: "revert"},
		{Key: "f5", Action: "diagnostics"},
		{Key: "esc", Action: "back"},
	}
}

// Body implements shell.Screen.
func (s *Screen) Body(width, height int) string {
	if s.theme != nil {
		return s.themedBody(width, height)
	}
	return s.legacyBody(width, height)
}

// legacyBody is the pre-2.8 renderer retained for direct tests.
func (s *Screen) legacyBody(width, height int) string {
	lines := []string{"", "  REVISIONS", ""}
	rows := s.rows()
	if len(rows) == 0 {
		lines = append(lines, "  (nothing here yet)")
		return shell.PadFrame(lines, width, height)
	}
	s.vis = height - 7
	if s.vis < 1 {
		s.vis = 1
	}
	s.clamp()
	lines = append(lines, fmt.Sprintf("    %-5.5s %-34.34s %-16.16s %s", "REV", "LABEL", "WHEN", "CHANGES"))
	end := s.off + s.vis
	if end > len(rows) {
		end = len(rows)
	}
	for i := s.off; i < end; i++ {
		r := rows[i]
		line := fmt.Sprintf("    %-5.5s %-34.34s %-16.16s %s", revID(r), revLabel(r), r.when, r.changes)
		if i == s.cursor {
			line = lipgloss.NewStyle().Reverse(true).Render(line)
		}
		lines = append(lines, line)
	}
	lines = append(lines, "", "  enter diff · r revert · f5 diag · esc back")
	return shell.PadFrame(lines, width, height)
}

// themedBody is the wireframe-05 table: REV / LABEL / WHEN / CHANGES with a
// warn-styled pending phantom row.
func (s *Screen) themedBody(width, height int) string {
	th := s.theme
	rows := s.rows()
	lines := []string{
		"",
		"  " + th.Section("Revisions", maxOf(1, width-2)),
		"  " + th.MetaText(s.Summary()),
		"",
	}
	if len(rows) == 0 {
		lines = append(lines, "  "+th.MetaText("(nothing here yet)"))
		return shell.PadFrame(lines, width, height)
	}

	s.vis = height - len(lines) - 4 // header + divider + blank + footer
	if s.vis < 1 {
		s.vis = 1
	}
	s.clamp()

	// Column budget: REV 5 · WHEN 16 · CHANGES 9; LABEL absorbs the rest and
	// ellipsizes under pressure (D-UI-13).
	contentW := maxOf(10, width-2)
	revW, whenW, changesW, gaps := 5, 16, 9, 6
	labelW := contentW - (revW + whenW + changesW + gaps)
	if labelW < 12 {
		labelW = 12
	}
	rowLine := func(rev, label, when, changes string) string {
		return "  " + padCell(rev, revW) + "  " +
			padCell(label, labelW) + "  " +
			padCell(when, whenW) + "  " + padCell(changes, changesW)
	}
	lines = append(lines,
		rowLine(th.LabelText("REV"), th.LabelText("LABEL"), th.LabelText("WHEN"), th.LabelText("CHANGES")),
		"  "+th.Divider(contentW))

	end := s.off + s.vis
	if end > len(rows) {
		end = len(rows)
	}
	for i := s.off; i < end; i++ {
		r := rows[i]
		var revCell, labelCell, whenCell, changesCell string
		if r.pending {
			revCell = th.WarnStyle.Render(revID(r))
			labelCell = th.WarnStyle.Render(revLabel(r))
			whenCell = th.FaintStyle.Render(r.when)
			changesCell = th.WarnStyle.Render(r.changes)
		} else {
			revCell = th.MetaText(revID(r))
			labelCell = th.BodyText(revLabel(r))
			whenCell = th.MetaText(r.when)
			changesCell = th.MetaText(r.changes)
		}
		line := rowLine(revCell, labelCell, whenCell, changesCell)
		if i == s.cursor {
			plain := rowLine("▍"+revID(r), revLabel(r), r.when, r.changes)
			line = th.SelectedStyle.Render(padCell(plain, width))
		}
		lines = append(lines, line)
	}
	lines = append(lines, "",
		"  "+th.HintText("enter diff · r revert · f5 diag · esc back"))
	return shell.PadFrame(lines, width, height)
}

// rows builds the render rows: the pending phantom row first, then committed
// revisions (newest first) filtered to the loadout's scope.
func (s *Screen) rows() []row {
	var rows []row
	if lo, ok := s.loadout(); ok && s.pendingShown(lo) {
		label := "(pending changes)"
		if !lo.PendingKnown {
			label = "(pending changes unknown)"
		}
		next := int64(1)
		if len(s.snap.Revisions) > 0 {
			next = s.snap.Revisions[0].ID + 1
		}
		rows = append(rows, row{
			pending: true,
			rev:     screens.RevisionSummary{ID: next, Label: label},
			when:    "—",
			changes: pendingChanges(lo),
		})
	}
	for _, rev := range s.snap.Revisions {
		if s.scope != nil && !s.scope[rev.ID] {
			continue
		}
		rows = append(rows, row{rev: rev, changes: changesCell(rev), when: age(s.now(), rev.CreatedAt)})
	}
	return rows
}

// pendingShown reports whether the phantom row appears: queued changes (or an
// unknown diff — never claim clean) wire to the Mods footer (wireframe 05).
func (s *Screen) pendingShown(lo screens.LoadoutSummary) bool {
	return lo.Pending > 0 || !lo.PendingKnown
}

func pendingChanges(lo screens.LoadoutSummary) string {
	if !lo.PendingKnown {
		return "~?"
	}
	return fmt.Sprintf("~%d", lo.Pending)
}

// changesCell renders the wireframe's `+A −R` (~M) summary.
func changesCell(rev screens.RevisionSummary) string {
	var parts []string
	if rev.Added > 0 {
		parts = append(parts, fmt.Sprintf("+%d", rev.Added))
	}
	if rev.Removed > 0 {
		parts = append(parts, fmt.Sprintf("−%d", rev.Removed))
	}
	if mod := rev.Entries - rev.Added - rev.Removed; mod > 0 {
		parts = append(parts, fmt.Sprintf("~%d", mod))
	}
	if len(parts) == 0 {
		return "—"
	}
	return strings.Join(parts, " ")
}

// age renders the WHEN column (wireframe 05: "2 minutes ago" · "yesterday" ·
// "3 days ago" · dates beyond a month).
func age(now, t time.Time) string {
	if t.IsZero() {
		return "—"
	}
	d := now.Sub(t)
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		n := int(d.Minutes())
		if n == 1 {
			return "1 minute ago"
		}
		return fmt.Sprintf("%d minutes ago", n)
	case d < 24*time.Hour:
		n := int(d.Hours())
		if n == 1 {
			return "1 hour ago"
		}
		return fmt.Sprintf("%d hours ago", n)
	case d < 48*time.Hour:
		return "yesterday"
	case d < 7*24*time.Hour:
		return fmt.Sprintf("%d days ago", int(d.Hours()/24))
	case d < 31*24*time.Hour:
		n := int(d.Hours() / 24 / 7)
		if n == 1 {
			return "1 week ago"
		}
		return fmt.Sprintf("%d weeks ago", n)
	default:
		return t.Local().Format("2006-01-02")
	}
}

func revID(r row) string {
	return fmt.Sprintf("%d", r.rev.ID)
}

func revLabel(r row) string { return r.rev.Label }

func (s *Screen) loadout() (screens.LoadoutSummary, bool) {
	for _, g := range s.snap.Managed {
		for _, lo := range g.LoadoutList {
			if lo.ID == s.loadoutID {
				return lo, true
			}
		}
	}
	return screens.LoadoutSummary{}, false
}

func (s *Screen) selected() (row, bool) {
	rows := s.rows()
	if s.cursor < 0 || s.cursor >= len(rows) {
		return row{}, false
	}
	return rows[s.cursor], true
}

func (s *Screen) pageSize() int {
	if s.vis <= 1 {
		return 1
	}
	return s.vis
}

func (s *Screen) move(delta int) {
	if len(s.rows()) == 0 {
		return
	}
	s.selectRow(s.cursor + delta)
}

func (s *Screen) selectRow(i int) {
	n := len(s.rows())
	if n == 0 {
		s.cursor, s.off = 0, 0
		return
	}
	if i < 0 {
		i = 0
	}
	if i > n-1 {
		i = n - 1
	}
	s.cursor = i
	s.clamp()
}

func (s *Screen) clamp() {
	if s.vis < 1 {
		s.vis = 1
	}
	if n := len(s.rows()); n == 0 {
		s.cursor, s.off = 0, 0
		return
	} else if s.cursor > n-1 {
		s.cursor = n - 1
	}
	if s.cursor < 0 {
		s.cursor = 0
	}
	if s.cursor < s.off {
		s.off = s.cursor
	}
	if s.cursor >= s.off+s.vis {
		s.off = s.cursor - s.vis + 1
	}
	if max := len(s.rows()) - s.vis; s.off > max {
		s.off = max
	}
	if s.off < 0 {
		s.off = 0
	}
}

func padCell(s string, width int) string {
	if width <= 0 {
		return ""
	}
	s = ansi.Truncate(s, width, "")
	gap := width - lipgloss.Width(s)
	if gap <= 0 {
		return s
	}
	return s + strings.Repeat(" ", gap)
}

func maxOf(a, b int) int {
	if a > b {
		return a
	}
	return b
}
