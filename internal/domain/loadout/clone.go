// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package loadout

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/store/journal"
)

// Clone deep-copies a loadout — the CopyLoadout port (LoadoutManager.cs
// :165-250): every entity gets a fresh id through an old→new remap (the
// entityIdList dictionary :179), Name/ShortName are RESET (:218 skips them
// in the copy, :234-239 assigns "Loadout <newShort>" from the LATEST db —
// "using latest DB to prevent duplicate short names"), everything else —
// including priorities (:208-209) and sort orders (:201-206, the
// CopyLoadout_CopiesLoadOrder contract) — is copied verbatim.
func (s *Store) Clone(ctx context.Context, loadoutID int64, suggestedName string) (Loadout, error) {
	var clone Loadout
	label := fmt.Sprintf("loadout: clone %d", loadoutID)
	_, err := s.j.Revise(ctx, label, func(jtx *journal.Tx) error {
		tx := jtx.SQL()
		src, ok, err := snapshotLoadout(ctx, tx, loadoutID)
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("%w: loadout %d", ErrNotFound, loadoutID)
		}

		shortName, err := nextShortName(ctx, tx, src.InstallationID)
		if err != nil {
			return err
		}
		name := suggestedName
		if name == "" {
			name = "Loadout " + shortName // :236-238 — NOT "Copy of X"
		}
		newID, err := nextID(ctx, tx, "loadouts")
		if err != nil {
			return err
		}
		clone = src
		clone.ID = newID
		clone.Name = name
		clone.ShortName = shortName
		clone.CreatedAt = time.Now().UTC()
		row := clone
		if err := jtx.Mutate(ctx, EntityLoadout, strconv.FormatInt(newID, 10),
			func(ctx context.Context, tx *sql.Tx) error { return restoreLoadout(ctx, tx, newID, row) }); err != nil {
			return err
		}

		// groups: parents before children (remap needs the parent's new id);
		// priorities ride on the row and are copied verbatim (:208-209)
		groups, err := s.Groups(ctx, loadoutID)
		if err != nil {
			return err
		}
		groupMap := make(map[int64]int64, len(groups))
		pending := groups
		for pass := 0; len(pending) > 0; pass++ {
			if pass > len(groups)+1 {
				return fmt.Errorf("loadout: clone %d: group parent cycle", loadoutID)
			}
			var next []Group
			for _, g := range pending {
				if g.ParentID != nil {
					if _, done := groupMap[*g.ParentID]; !done {
						next = append(next, g)
						continue
					}
				}
				gid, err := nextID(ctx, tx, "groups")
				if err != nil {
					return err
				}
				ng := g
				ng.ID = gid
				ng.LoadoutID = newID
				if g.ParentID != nil {
					mapped := groupMap[*g.ParentID]
					ng.ParentID = &mapped
				}
				rowG := ng
				if err := jtx.Mutate(ctx, EntityGroup, strconv.FormatInt(gid, 10),
					func(ctx context.Context, tx *sql.Tx) error { return restoreGroup(ctx, tx, gid, rowG) }); err != nil {
					return err
				}
				groupMap[g.ID] = gid
			}
			if len(next) == len(pending) {
				return fmt.Errorf("loadout: clone %d: unresolvable group parent", loadoutID)
			}
			pending = next
		}

		// items → files (remap through the group map)
		for oldGID := range groupMap {
			items, err := s.Items(ctx, oldGID)
			if err != nil {
				return err
			}
			for _, it := range items {
				newItemID, err := nextID(ctx, tx, "items")
				if err != nil {
					return err
				}
				ni := it
				ni.ID = newItemID
				ni.LoadoutID = newID
				ni.GroupID = groupMap[oldGID]
				rowI := ni
				if err := jtx.Mutate(ctx, EntityItem, strconv.FormatInt(newItemID, 10),
					func(ctx context.Context, tx *sql.Tx) error { return restoreItem(ctx, tx, newItemID, rowI) }); err != nil {
					return err
				}
				files, err := s.ItemFiles(ctx, it.ID)
				if err != nil {
					return err
				}
				for _, f := range files {
					fid, err := nextID(ctx, tx, "files")
					if err != nil {
						return err
					}
					nf := f
					nf.ID = fid
					nf.ItemID = newItemID
					rowF := nf
					if err := jtx.Mutate(ctx, EntityFile, strconv.FormatInt(fid, 10),
						func(ctx context.Context, tx *sql.Tx) error { return restoreFile(ctx, tx, fid, rowF) }); err != nil {
						return err
					}
				}
			}
		}

		// reified deletes
		dels, err := s.DeletedFiles(ctx, loadoutID)
		if err != nil {
			return err
		}
		for _, d := range dels {
			did, err := nextID(ctx, tx, "deleted_files")
			if err != nil {
				return err
			}
			nd := d
			nd.ID = did
			nd.LoadoutID = newID
			rowD := nd
			if err := jtx.Mutate(ctx, EntityDeletedFile, strconv.FormatInt(did, 10),
				func(ctx context.Context, tx *sql.Tx) error { return restoreDeletedFile(ctx, tx, did, rowD) }); err != nil {
				return err
			}
		}

		// sort orders (:201-206 — copied and re-referenced to the clone;
		// positions are payload strings, see migration 0004 note)
		soRows, err := tx.QueryContext(ctx,
			`SELECT id, variety, position_json FROM sort_orders WHERE loadout_id = ?`, loadoutID)
		if err != nil {
			return err
		}
		var orders []SortOrder
		for soRows.Next() {
			var so SortOrder
			var posJS string
			if err := soRows.Scan(&so.ID, &so.Variety, &posJS); err != nil {
				_ = soRows.Close()
				return err
			}
			so.LoadoutID = newID
			if posJS != "" {
				if err := json.Unmarshal([]byte(posJS), &so.Positions); err != nil {
					_ = soRows.Close()
					return fmt.Errorf("loadout: clone sort order %d: %w", so.ID, err)
				}
			}
			orders = append(orders, so)
		}
		_ = soRows.Close()
		if err := soRows.Err(); err != nil {
			return err
		}
		for _, so := range orders {
			sid, err := nextID(ctx, tx, "sort_orders")
			if err != nil {
				return err
			}
			nso := so
			nso.ID = sid
			rowS := nso
			if err := jtx.Mutate(ctx, EntitySortOrder, strconv.FormatInt(sid, 10),
				func(ctx context.Context, tx *sql.Tx) error { return restoreSortOrder(ctx, tx, sid, rowS) }); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return Loadout{}, err
	}
	return clone, nil
}

// MarkDeleted soft-deletes a loadout in its own revision — DeleteLoadout
// step 1 (LoadoutManager.cs:254-261, "loadout shouldn't be visible
// anymore").
func (s *Store) MarkDeleted(ctx context.Context, loadoutID int64) error {
	_, err := s.j.Revise(ctx, fmt.Sprintf("loadout: mark deleted %d", loadoutID), func(jtx *journal.Tx) error {
		l, ok, err := snapshotLoadout(ctx, jtx.SQL(), loadoutID)
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("%w: loadout %d", ErrNotFound, loadoutID)
		}
		if l.Kind == KindDeleted {
			return nil
		}
		l.Kind = KindDeleted
		return jtx.Mutate(ctx, EntityLoadout, strconv.FormatInt(loadoutID, 10),
			func(ctx context.Context, tx *sql.Tx) error { return restoreLoadout(ctx, tx, loadoutID, l) })
	})
	return err
}

// HardDelete removes every entity of a loadout in one revision, FK-safe
// order (files → items → deleted_files → sort_orders → groups → loadout) —
// DeleteLoadout step 3 (:269-282). Refinement over C#: sort orders ARE
// deleted (C# leaves them dangling — only Copy/Clone bother with them);
// with FKs enforced and revertable journaling, dangling rows buy nothing.
func (s *Store) HardDelete(ctx context.Context, loadoutID int64) error {
	_, err := s.j.Revise(ctx, fmt.Sprintf("loadout: hard delete %d", loadoutID), func(jtx *journal.Tx) error {
		tx := jtx.SQL()
		groups, err := s.Groups(ctx, loadoutID)
		if err != nil {
			return err
		}
		for _, g := range groups {
			items, err := s.Items(ctx, g.ID)
			if err != nil {
				return err
			}
			for _, it := range items {
				if err := deleteItemTx(ctx, jtx, it.ID); err != nil {
					return err
				}
			}
		}
		dels, err := s.DeletedFiles(ctx, loadoutID)
		if err != nil {
			return err
		}
		for _, d := range dels {
			id := strconv.FormatInt(d.ID, 10)
			if err := jtx.Mutate(ctx, EntityDeletedFile, id, func(ctx context.Context, tx *sql.Tx) error {
				return exec(ctx, tx, `DELETE FROM deleted_files WHERE id = ?`, d.ID)
			}); err != nil {
				return err
			}
		}
		soIDs, err := collectIDs(ctx, tx, `SELECT id FROM sort_orders WHERE loadout_id = ?`, loadoutID)
		if err != nil {
			return err
		}
		for _, sid := range soIDs {
			id := strconv.FormatInt(sid, 10)
			if err := jtx.Mutate(ctx, EntitySortOrder, id, func(ctx context.Context, tx *sql.Tx) error {
				return exec(ctx, tx, `DELETE FROM sort_orders WHERE id = ?`, sid)
			}); err != nil {
				return err
			}
		}
		// child groups before parents (FK)
		for pass := 0; ; pass++ {
			remaining, err := collectIDs(ctx, tx,
				`SELECT id FROM groups WHERE loadout_id = ? AND id NOT IN (SELECT COALESCE(parent_id, 0) FROM groups WHERE loadout_id = ?)`,
				loadoutID, loadoutID)
			if err != nil {
				return err
			}
			if len(remaining) == 0 {
				break
			}
			if pass > len(groups)+1 {
				return fmt.Errorf("loadout: hard delete %d: group parent cycle", loadoutID)
			}
			for _, gid := range remaining {
				id := strconv.FormatInt(gid, 10)
				if err := jtx.Mutate(ctx, EntityGroup, id, func(ctx context.Context, tx *sql.Tx) error {
					return exec(ctx, tx, `DELETE FROM groups WHERE id = ?`, gid)
				}); err != nil {
					return err
				}
			}
		}
		id := strconv.FormatInt(loadoutID, 10)
		return jtx.Mutate(ctx, EntityLoadout, id, func(ctx context.Context, tx *sql.Tx) error {
			return exec(ctx, tx, `DELETE FROM loadouts WHERE id = ?`, loadoutID)
		})
	})
	return err
}

func collectIDs(ctx context.Context, tx *sql.Tx, q string, args ...any) ([]int64, error) {
	rows, err := tx.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}
