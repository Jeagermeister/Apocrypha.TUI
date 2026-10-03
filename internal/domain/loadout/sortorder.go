// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package loadout

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"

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
