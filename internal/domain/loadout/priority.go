// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package loadout

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"strconv"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/store/journal"
)

// Conflict priorities — the LoadoutItemGroupPriority port
// (Conflicts/LoadoutItemGroupPriority.cs:7-14 + ConflictPriority.cs:9-18).
// C# stores one entity per (loadout, target group); Go stores the value on
// groups.priority (a group belongs to exactly one loadout, so the shapes are
// equivalent; 0 = the C# "no priority row" coalesce-0 case,
// Synchronizer.sql:66-69).
//
// Invariants (the PriorityTxFuncs contract, LoadoutManager.TxFuncs.cs:38-114,
// asserted by GeneralLoadoutManagementTests.cs:180-253):
//   - HIGHER number WINS (ConflictPriority.cs:10)
//   - prioritized groups per loadout form a DENSE 1..N sequence — every
//     reordering operation renumbers from 1
//   - new installs land on TOP (AddPriority = max+1 — GetNextPriority,
//     LoadoutManager.Queries.cs:11-21)

// groupPriority is one (group, priority) pair in ascending order.
type groupPriority struct {
	groupID  int64
	priority int64
}

// querier abstracts *sql.DB and *sql.Tx for read helpers.
type querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

// priorityRows loads the prioritized groups of a loadout ASC (priority > 0
// only — unprioritized groups stay at coalesce-0 and are not part of the
// dense set).
func priorityRows(ctx context.Context, tx querier, loadoutID int64) ([]groupPriority, error) {
	rows, err := tx.QueryContext(ctx,
		`SELECT id, priority FROM groups WHERE loadout_id = ? AND priority > 0 ORDER BY priority ASC, id ASC`,
		loadoutID)
	if err != nil {
		return nil, fmt.Errorf("loadout: priority rows: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []groupPriority
	for rows.Next() {
		var gp groupPriority
		if err := rows.Scan(&gp.groupID, &gp.priority); err != nil {
			return nil, fmt.Errorf("loadout: priority rows: %w", err)
		}
		out = append(out, gp)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("loadout: priority rows: %w", err)
	}
	return out, nil
}

// setPriority writes one group's priority through the journal (revert
// restores the old value).
func setPriority(ctx context.Context, jtx *journal.Tx, groupID, priority int64) error {
	id := strconv.FormatInt(groupID, 10)
	return jtx.Mutate(ctx, EntityGroup, id, func(ctx context.Context, tx *sql.Tx) error {
		g, ok, err := snapshotGroup(ctx, tx, groupID)
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("%w: group %d for priority update", ErrNotFound, groupID)
		}
		g.Priority = priority
		return restoreGroup(ctx, tx, groupID, g)
	})
}

// AddPriority gives a group the next dense priority — new installs land on
// top (AddPriorityTxFunc, LoadoutManager.TxFuncs.cs:120-147, invoked on
// every install at LoadoutManager.cs:392/:429). Runs inside the caller's
// revision.
func AddPriority(ctx context.Context, jtx *journal.Tx, loadoutID, groupID int64) (int64, error) {
	rows, err := priorityRows(ctx, jtx.SQL(), loadoutID)
	if err != nil {
		return 0, err
	}
	next := int64(1) // empty → From(1) (Queries.cs:19-20)
	if len(rows) > 0 {
		next = rows[len(rows)-1].priority + 1
	}
	if err := setPriority(ctx, jtx, groupID, next); err != nil {
		return 0, err
	}
	return next, nil
}

// ResolveFileConflicts moves the winner groups immediately above the loser
// (or to the bottom when loser is nil) and renumbers the dense 1..N
// sequence — the ResolveFileConflictsTxFunc port (TxFuncs.cs:78-114:
// winners removed from the ASC list with loser-index adjustment :98,
// insertIndex = loserIndex+1 or 0 :102, renumber ++start :108-113).
// Winners keep their given relative order.
func ResolveFileConflicts(ctx context.Context, jtx *journal.Tx, loadoutID int64, winners []int64, loser *int64) error {
	rows, err := priorityRows(ctx, jtx.SQL(), loadoutID)
	if err != nil {
		return err
	}
	winSet := make(map[int64]bool, len(winners))
	for _, w := range winners {
		winSet[w] = true
	}

	// remove winners; the loser's index in the reduced list is exactly the
	// C# adjusted index (:96-100 — winners removed before the loser shift
	// it down, which len(remaining) accounts for naturally)
	var remaining []groupPriority
	loserIndex := -1
	for _, gp := range rows {
		if winSet[gp.groupID] {
			continue
		}
		if loser != nil && gp.groupID == *loser {
			loserIndex = len(remaining)
		}
		remaining = append(remaining, gp)
	}

	insertIndex := 0 // no loser → bottom (:102)
	if loserIndex >= 0 {
		insertIndex = loserIndex + 1
	}

	// reinsert winners (in the caller's order) at insertIndex
	out := make([]groupPriority, 0, len(rows))
	out = append(out, remaining[:min(insertIndex, len(remaining))]...)
	for _, w := range winners {
		out = append(out, groupPriority{groupID: w})
	}
	out = append(out, remaining[min(insertIndex, len(remaining)):]...)

	return renumber(ctx, jtx, out)
}

// renumber writes the dense 1..N sequence (:108-113).
func renumber(ctx context.Context, jtx *journal.Tx, ordered []groupPriority) error {
	for i, gp := range ordered {
		if err := setPriority(ctx, jtx, gp.groupID, int64(i+1)); err != nil {
			return err
		}
	}
	return nil
}

// WinAllFileConflicts moves groups above the current highest-priority group
// — "HIGHER number wins, WinAllFileConflicts moves [them] after the current
// highest" (LoadoutManager.cs:698-707 + test comment
// GeneralLoadoutManagementTests.cs:238-239).
func WinAllFileConflicts(ctx context.Context, jtx *journal.Tx, loadoutID int64, winners []int64) error {
	rows, err := priorityRows(ctx, jtx.SQL(), loadoutID)
	if err != nil {
		return err
	}
	var loser *int64
	if len(rows) > 0 {
		top := rows[len(rows)-1].groupID // ASC → last = max (:701-704)
		loser = &top
	}
	return ResolveFileConflicts(ctx, jtx, loadoutID, winners, loser)
}

// LoseAllFileConflicts moves groups to the bottom — "moves C to the front
// (lowest priority, loses everything)" (LoadoutManager.cs:684-696, test
// :246-252): ResolveFileConflicts with no loser.
func LoseAllFileConflicts(ctx context.Context, jtx *journal.Tx, loadoutID int64, losers []int64) error {
	return ResolveFileConflicts(ctx, jtx, loadoutID, losers, nil)
}

// RebalancePriorities renumbers after removals: rows whose group vanished
// are dropped, toSkip targets keep their slot out of the renumber, the rest
// become dense 1..N — the RebalancePrioritiesTxFunc port (TxFuncs.cs:38-59,
// invalid-target deletion :50-54, ++start renumber :56-57).
func RebalancePriorities(ctx context.Context, jtx *journal.Tx, loadoutID int64, toSkip []int64) error {
	rows, err := priorityRows(ctx, jtx.SQL(), loadoutID)
	if err != nil {
		return err
	}
	skip := make(map[int64]bool, len(toSkip))
	for _, s := range toSkip {
		skip[s] = true
	}
	// drop rows whose group no longer exists (:50-54)
	var live []groupPriority
	for _, gp := range rows {
		var n int
		if err := jtx.SQL().QueryRowContext(ctx,
			`SELECT COUNT(*) FROM groups WHERE id = ?`, gp.groupID).Scan(&n); err != nil {
			return fmt.Errorf("loadout: rebalance probe %d: %w", gp.groupID, err)
		}
		if n == 0 {
			continue
		}
		if skip[gp.groupID] {
			continue // excluded from the renumber (the caller just removed/owns them)
		}
		live = append(live, gp)
	}
	sort.SliceStable(live, func(i, j int) bool { return live[i].priority < live[j].priority })
	return renumber(ctx, jtx, live)
}

// Priorities returns the current dense ordering (ASC priority) — CLI/debug
// surface for the conflict views.
func (s *Store) Priorities(ctx context.Context, loadoutID int64) ([]groupPriority, error) {
	return priorityRows(ctx, s.db, loadoutID)
}

// GroupPriorities is the exported read shape for tests/CLI: (groupID,
// priority) ASC.
func (s *Store) GroupPriorities(ctx context.Context, loadoutID int64) ([][2]int64, error) {
	rows, err := s.Priorities(ctx, loadoutID)
	if err != nil {
		return nil, err
	}
	out := make([][2]int64, 0, len(rows))
	for _, gp := range rows {
		out = append(out, [2]int64{gp.groupID, gp.priority})
	}
	return out, nil
}
