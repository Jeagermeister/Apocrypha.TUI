// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package loadout

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/store/journal"
)

// SetSortOrder upserts one (loadout, variety) load order in its own
// revision — the Go form of PluginSortOrderVariety.PersistSortOrderCore
// (PluginSortOrderVariety.cs:235-290: the whole order is reconciled at
// once; positions are payload strings — plugin file names).
func (s *Store) SetSortOrder(ctx context.Context, loadoutID int64, variety string, positions []string) error {
	_, err := s.j.Revise(ctx, fmt.Sprintf("loadout: set %s order (loadout %d)", variety, loadoutID),
		func(jtx *journal.Tx) error {
			return setSortOrderTx(ctx, jtx, loadoutID, variety, positions)
		})
	return err
}

func setSortOrderTx(ctx context.Context, jtx *journal.Tx, loadoutID int64, variety string, positions []string) error {
	tx := jtx.SQL()
	var id int64
	err := tx.QueryRowContext(ctx,
		`SELECT id FROM sort_orders WHERE loadout_id = ? AND variety = ?`, loadoutID, variety).Scan(&id)
	switch {
	case err == nil: // update
	case errors.Is(err, sql.ErrNoRows):
		id, err = nextID(ctx, tx, "sort_orders")
		if err != nil {
			return err
		}
	default:
		return fmt.Errorf("loadout: sort order lookup: %w", err)
	}
	so := SortOrder{ID: id, LoadoutID: loadoutID, Variety: variety, Positions: positions}
	return jtx.Mutate(ctx, EntitySortOrder, strconv.FormatInt(id, 10),
		func(ctx context.Context, tx *sql.Tx) error { return restoreSortOrder(ctx, tx, id, so) })
}

// GetSortOrder reads one load order; ok=false when unset.
func (s *Store) GetSortOrder(ctx context.Context, loadoutID int64, variety string) (SortOrder, bool, error) {
	var (
		so    SortOrder
		posJS string
	)
	err := s.db.QueryRowContext(ctx,
		`SELECT id, loadout_id, variety, position_json FROM sort_orders WHERE loadout_id = ? AND variety = ?`,
		loadoutID, variety).Scan(&so.ID, &so.LoadoutID, &so.Variety, &posJS)
	if errors.Is(err, sql.ErrNoRows) {
		return SortOrder{}, false, nil
	}
	if err != nil {
		return SortOrder{}, false, fmt.Errorf("loadout: get sort order: %w", err)
	}
	if posJS != "" {
		if err := json.Unmarshal([]byte(posJS), &so.Positions); err != nil {
			return SortOrder{}, false, fmt.Errorf("loadout: sort order positions: %w", err)
		}
	}
	return so, true, nil
}

// SortOrders lists every variety of a loadout's orders.
func (s *Store) SortOrders(ctx context.Context, loadoutID int64) ([]SortOrder, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, loadout_id, variety, position_json FROM sort_orders WHERE loadout_id = ? ORDER BY variety`,
		loadoutID)
	if err != nil {
		return nil, fmt.Errorf("loadout: sort orders: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []SortOrder
	for rows.Next() {
		var (
			so    SortOrder
			posJS string
		)
		if err := rows.Scan(&so.ID, &so.LoadoutID, &so.Variety, &posJS); err != nil {
			return nil, fmt.Errorf("loadout: sort orders: %w", err)
		}
		if posJS != "" {
			if err := json.Unmarshal([]byte(posJS), &so.Positions); err != nil {
				return nil, fmt.Errorf("loadout: sort orders: %w", err)
			}
		}
		out = append(out, so)
	}
	return out, rows.Err()
}

// MoveItems moves the named items to just before (after=false) or just after
// the target, keeping the moved items' relative order (the port of
// ASortOrderVariety.MoveItems, :88-152). Names fold case (SortItemKey folds).
// Unknown items are skipped; an unknown target or an empty move returns the
// order unchanged with ok=false (the C# aborts the whole move on a missing
// target and warns past missing items). A target among the movers anchors the
// block at the target's original slot (the C# matrix's [0,5,11] → 5 case).
func MoveItems(order, items []string, target string, after bool) ([]string, bool) {
	pos := map[string]int{}
	for i, n := range order {
		pos[strings.ToLower(n)] = i
	}
	t, found := pos[strings.ToLower(target)]
	if !found {
		return order, false
	}
	movers := map[string]bool{}
	var movedIdx []int
	for _, it := range items {
		k := strings.ToLower(it)
		i, ok := pos[k]
		if !ok || movers[k] {
			continue // missing or duplicate mover: skip
		}
		movers[k] = true
		movedIdx = append(movedIdx, i)
	}
	if len(movedIdx) == 0 {
		return order, false
	}
	sort.Ints(movedIdx) // the movers keep their relative order

	insert := t
	if after {
		insert = t + 1
	}
	// (:130-136) each mover originally ahead of the target shifts the insert
	// point back by one once the movers are removed.
	for _, i := range movedIdx {
		if i < t {
			insert--
		}
	}

	kept := make([]string, 0, len(order))
	for _, n := range order {
		if movers[strings.ToLower(n)] {
			continue
		}
		kept = append(kept, n)
	}
	out := make([]string, 0, len(order))
	out = append(out, kept[:insert]...)
	for _, i := range movedIdx {
		out = append(out, order[i])
	}
	out = append(out, kept[insert:]...)
	return out, true
}

// MoveItemDelta moves one item by delta positions, clamped to the ends (the
// port of ASortOrderVariety.MoveItemDelta, :155-194). ok=false when nothing
// moved (unknown item, delta 0, or already at the end).
func MoveItemDelta(order []string, item string, delta int) ([]string, bool) {
	idx := -1
	for i, n := range order {
		if strings.EqualFold(n, item) {
			idx = i
			break
		}
	}
	if idx < 0 || delta == 0 {
		return order, false
	}
	dst := idx + delta
	if dst < 0 {
		dst = 0
	}
	if dst > len(order)-1 {
		dst = len(order) - 1
	}
	if dst == idx {
		return order, false
	}
	rest := make([]string, 0, len(order)-1)
	rest = append(rest, order[:idx]...)
	rest = append(rest, order[idx+1:]...)
	out := make([]string, 0, len(order))
	out = append(out, rest[:dst]...)
	out = append(out, order[idx])
	out = append(out, rest[dst:]...)
	return out, true
}
