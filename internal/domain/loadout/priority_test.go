// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package loadout

import (
	"context"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/store/journal"
	"testing"
)

// TestPriorityTxFuncsDenseAndOrdered is the port of the governing C# test
// PriorityTxFuncs_ResolveAndWinAll_KeepPrioritiesDenseAndOrdered
// (GeneralLoadoutManagementTests.cs:180-253): every reorder keeps the
// priorities a DENSE 1..N sequence and HIGHER number wins.
func TestPriorityTxFuncsDenseAndOrdered(t *testing.T) {
	ctx := context.Background()
	s, j, _ := newTestStore(t)
	l, err := s.Create(ctx, 1, "")
	if err != nil {
		t.Fatal(err)
	}

	// four mod groups installed in order → priorities 1..4 (AddPriority =
	// max+1, new installs land on top — GetNextPriority Queries.cs:11-21)
	a, err := s.AddModGroup(ctx, l.ID, "A")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := s.AddModGroup(ctx, l.ID, "B")
	c, _ := s.AddModGroup(ctx, l.ID, "C")
	d, _ := s.AddModGroup(ctx, l.ID, "D")
	assertOrder(t, s, l.ID, "initial", []int64{a.ID, b.ID, c.ID, d.ID})

	// ResolveFileConflicts(winners [D], loser B): D moves immediately above
	// B → A,B,D,C (:232-236)
	loser := b.ID
	revise(t, j, "resolve", func(jtx *journal.Tx) error {
		return ResolveFileConflicts(ctx, jtx, l.ID, []int64{d.ID}, &loser)
	})
	assertOrder(t, s, l.ID, "resolve D over B", []int64{a.ID, b.ID, d.ID, c.ID})

	// WinAllFileConflicts([A]): A moves after the current highest →
	// B,D,C,A (:238-244 "HIGHER number wins")
	revise(t, j, "win-all", func(jtx *journal.Tx) error {
		return WinAllFileConflicts(ctx, jtx, l.ID, []int64{a.ID})
	})
	assertOrder(t, s, l.ID, "win all A", []int64{b.ID, d.ID, c.ID, a.ID})

	// LoseAllFileConflicts([C]): C to the front (lowest, loses everything)
	// → C,B,D,A (:246-252)
	revise(t, j, "lose-all", func(jtx *journal.Tx) error {
		return LoseAllFileConflicts(ctx, jtx, l.ID, []int64{c.ID})
	})
	assertOrder(t, s, l.ID, "lose all C", []int64{c.ID, b.ID, d.ID, a.ID})
}

// TestAddPriorityDense — new groups always land on top with max+1.
func TestAddPriorityDense(t *testing.T) {
	ctx := context.Background()
	s, _, _ := newTestStore(t)
	l, _ := s.Create(ctx, 1, "")
	g1, _ := s.AddModGroup(ctx, l.ID, "first")
	g2, _ := s.AddModGroup(ctx, l.ID, "second")
	if g1.Priority != 1 || g2.Priority != 2 {
		t.Errorf("priorities = %d,%d; want 1,2 (max+1 install order)", g1.Priority, g2.Priority)
	}
	// the default collection group carries NO priority (coalesce-0 case)
	groups, _ := s.Groups(ctx, l.ID)
	for _, g := range groups {
		if g.Kind == GroupCollection && g.Priority != 0 {
			t.Errorf("collection group got priority %d, want 0", g.Priority)
		}
	}
}

// TestRebalanceAfterRemoval — RemoveItem/RemoveGroup rebalance to dense
// 1..N (RebalancePrioritiesTxFunc, TxFuncs.cs:38-59; RemoveItems
// :476-479).
func TestRebalanceAfterRemoval(t *testing.T) {
	ctx := context.Background()
	s, _, _ := newTestStore(t)
	l, _ := s.Create(ctx, 1, "")
	a, _ := s.AddModGroup(ctx, l.ID, "A")
	b, _ := s.AddModGroup(ctx, l.ID, "B")
	c, _ := s.AddModGroup(ctx, l.ID, "C")
	// give B one item so removal is an item-level op on a priority holder? —
	// rebalance renumbers surviving rows; deleting the GROUP drops its row
	if err := s.RemoveGroup(ctx, b.ID); err != nil {
		t.Fatal(err)
	}
	rows, err := s.GroupPriorities(ctx, l.ID)
	if err != nil {
		t.Fatal(err)
	}
	want := [][2]int64{{a.ID, 1}, {c.ID, 2}}
	if len(rows) != len(want) {
		t.Fatalf("priorities = %v, want %v", rows, want)
	}
	for i := range want {
		if rows[i] != want[i] {
			t.Errorf("priorities[%d] = %v, want %v (dense renumber after removal)", i, rows[i], want[i])
		}
	}
}

// assertOrder checks the ASC priority ordering equals want AND the
// priorities are dense 1..N (the invariant every step asserts,
// GeneralLoadoutManagementTests.cs:251).
func assertOrder(t *testing.T, s *Store, loadoutID int64, step string, want []int64) {
	t.Helper()
	rows, err := s.GroupPriorities(context.Background(), loadoutID)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != len(want) {
		t.Fatalf("%s: %d priority rows, want %d (%v)", step, len(rows), len(want), rows)
	}
	for i := range want {
		if rows[i][0] != want[i] {
			t.Errorf("%s: position %d = group %d, want %d", step, i, rows[i][0], want[i])
		}
		if rows[i][1] != int64(i+1) {
			t.Errorf("%s: position %d priority = %d, want %d (dense 1..N)", step, i, rows[i][1], i+1)
		}
	}
}
