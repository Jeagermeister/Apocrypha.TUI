// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package revisions

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/screens"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/theme"
)

// revisionSnap is a fixed world: loadout 11 with one pending change and a
// three-revision history (newest first, as the snapshot presents it).
func revisionSnap() *screens.Snapshot {
	return &screens.Snapshot{
		Managed: []screens.ManagedGame{{
			ID: 1, Name: "Subnautica",
			LoadoutList: []screens.LoadoutSummary{{
				ID: 11, InstallationID: 1, Name: "Loadout A", ShortName: "A",
				Active: true, PendingKnown: true, Pending: 1, AppliedRev: 38,
			}},
		}},
		Revisions: []screens.RevisionSummary{
			{ID: 39, Label: "enabled EasyCraft", CreatedAt: time.Now().Add(-2 * time.Minute), Entries: 1, Added: 1},
			{ID: 38, Label: "installed Tobey pack", CreatedAt: time.Now().Add(-25 * time.Hour), Entries: 5, Added: 4, Removed: 1},
			{ID: 37, Label: "initial revision", CreatedAt: time.Now().Add(-40 * 24 * time.Hour), Entries: 2, Added: 2},
		},
	}
}

func TestRevisionsRowsScopeAndPending(t *testing.T) {
	s := New(revisionSnap(), 11, map[int64]bool{38: true, 39: true})
	s.now = func() time.Time { return time.Now() } // age against wall clock
	body := s.Body(120, 20)

	// Pending phantom row + the two in-scope revisions; r37 is out of scope.
	for _, want := range []string{"(pending changes)", "enabled EasyCraft", "installed Tobey pack"} {
		if !strings.Contains(body, want) {
			t.Fatalf("body missing %q:\n%s", want, body)
		}
	}
	if strings.Contains(body, "initial revision") {
		t.Fatalf("out-of-scope revision leaked:\n%s", body)
	}
	if !strings.Contains(body, "~1") { // pending ~N and r38's −1 both match
		t.Fatalf("body missing pending changes marker:\n%s", body)
	}
	if !strings.Contains(s.Summary(), "Loadout A") || !strings.Contains(s.Summary(), "3 revisions") {
		t.Fatalf("summary = %q", s.Summary())
	}
	if s.Title() != "Revisions" {
		t.Fatalf("title = %q", s.Title())
	}
}

func TestRevisionsIntents(t *testing.T) {
	s := New(revisionSnap(), 11, nil) // all revisions
	// cursor[0] is the pending phantom row: enter and r are no-ops there.
	if _, cmd := s.Update(tea.KeyPressMsg{Code: tea.KeyEnter}); cmd != nil {
		t.Fatal("enter on the pending row must be a no-op")
	}
	if _, cmd := s.Update(tea.KeyPressMsg{Text: "r", Code: 'r'}); cmd != nil {
		t.Fatal("r on the pending row must be a no-op")
	}
	// Move to the first committed row (r39) → enter diffs, r reverts.
	s.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	_, cmd := s.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("enter on a committed row returned no command")
	}
	msg, ok := cmd().(screens.RevisionDiffMsg)
	if !ok || msg.RevID != 39 {
		t.Fatalf("enter produced %#v, want RevisionDiffMsg{39}", msg)
	}
	_, cmd = s.Update(tea.KeyPressMsg{Text: "r", Code: 'r'})
	msg2, ok := cmd().(screens.RevertToRevisionMsg)
	if !ok || msg2.RevID != 39 {
		t.Fatalf("r produced %#v, want RevertToRevisionMsg{39}", msg2)
	}
}

func TestRevisionsEmptyAndClean(t *testing.T) {
	// No revisions at all and a clean loadout → the empty state, no phantom row.
	snap := revisionSnap()
	snap.Revisions = nil
	snap.Managed[0].LoadoutList[0].Pending = 0
	s := New(snap, 11, nil)
	body := s.Body(120, 20)
	if !strings.Contains(body, "(nothing here yet)") {
		t.Fatalf("empty state missing:\n%s", body)
	}
	if strings.Contains(body, "pending") {
		t.Fatalf("clean loadout must not show a phantom row:\n%s", body)
	}
}

func TestRevisionsThemedSizes(t *testing.T) {
	for _, p := range theme.Palettes() {
		for _, sz := range [][2]int{{80, 24}, {118, 30}} {
			s := New(revisionSnap(), 11, nil)
			s.SetTheme(theme.NewLookProfile(p, theme.Standard, theme.BorderHeavy, theme.ShapeB, theme.ColorNone))
			body := s.Body(sz[0]-4, sz[1]-6)
			for i, l := range strings.Split(body, "\n") {
				if got := lipgloss.Width(l); got > sz[0]-4 {
					t.Fatalf("%s at %dx%d row %d is %d cells", p, sz[0], sz[1], i, got)
				}
			}
			if !strings.Contains(ansi.Strip(body), "WHEN") {
				t.Fatalf("%s: header missing:", p)
			}
		}
	}
}

func TestAgeColumn(t *testing.T) {
	now := time.Date(2026, 10, 18, 12, 0, 0, 0, time.Local)
	cases := []struct {
		delta time.Duration
		want  string
	}{
		{30 * time.Second, "just now"},
		{time.Minute, "1 minute ago"},
		{2 * time.Minute, "2 minutes ago"},
		{time.Hour, "1 hour ago"},
		{5 * time.Hour, "5 hours ago"},
		{30 * time.Hour, "yesterday"},
		{3 * 24 * time.Hour, "3 days ago"},
		{14 * 24 * time.Hour, "2 weeks ago"},
	}
	for _, c := range cases {
		if got := age(now, now.Add(-c.delta)); got != c.want {
			t.Errorf("age(%v) = %q, want %q", c.delta, got, c.want)
		}
	}
	if got := age(now, now.Add(-60*24*time.Hour)); got != now.Add(-60*24*time.Hour).Format("2006-01-02") {
		t.Errorf("old revision should fall back to a date, got %q", got)
	}
	if age(now, time.Time{}) != "—" {
		t.Error("zero time must render —")
	}
	// Cells must fit the 16-column WHEN budget (D-UI-4).
	for _, c := range cases {
		if w := lipgloss.Width(age(now, now.Add(-c.delta))); w > 16 {
			t.Errorf("age(%v) is %d cells, max 16", c.delta, w)
		}
	}
}

func TestChangesCell(t *testing.T) {
	cases := []struct {
		rev  screens.RevisionSummary
		want string
	}{
		{screens.RevisionSummary{Entries: 1, Added: 1}, "+1"},
		{screens.RevisionSummary{Entries: 1, Removed: 1}, "−1"},
		{screens.RevisionSummary{Entries: 4, Added: 3, Removed: 1}, "+3 −1"},
		{screens.RevisionSummary{Entries: 2}, "~2"},
		{screens.RevisionSummary{}, "—"},
	}
	for _, c := range cases {
		if got := changesCell(c.rev); got != c.want {
			t.Errorf("changesCell(%+v) = %q, want %q", c.rev, got, c.want)
		}
	}
}
