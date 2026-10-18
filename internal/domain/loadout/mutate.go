// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package loadout

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/store/journal"
)

// NewFile is the content-addressed file spec for item creation (the C#
// test/installer helper shape — AddFileInternal, AGameTest.cs:129-143).
type NewFile struct {
	TargetPath string
	SHA256     string
	Size       int64
}

// CreateGroup adds one group in its own revision. Priority is NOT assigned
// here — collections and the overrides group carry none; mod groups get
// theirs via AddModGroup (install-time AddPriorityTxFunc, LoadoutManager
// .cs:392/:429).
func (s *Store) CreateGroup(ctx context.Context, loadoutID int64, name string, kind GroupKind, parentID *int64) (Group, error) {
	var created Group
	label := fmt.Sprintf("loadout: create group %q (loadout %d)", name, loadoutID)
	_, err := s.j.Revise(ctx, label, func(jtx *journal.Tx) error {
		g, err := createGroupTx(ctx, jtx, loadoutID, name, kind, parentID)
		created = g
		return err
	})
	return created, err
}

func createGroupTx(ctx context.Context, jtx *journal.Tx, loadoutID int64, name string, kind GroupKind, parentID *int64) (Group, error) {
	id, err := nextID(ctx, jtx.SQL(), "groups")
	if err != nil {
		return Group{}, err
	}
	g := Group{ID: id, LoadoutID: loadoutID, ParentID: parentID, Name: name, Kind: kind}
	if err := jtx.Mutate(ctx, EntityGroup, strconv.FormatInt(id, 10),
		func(ctx context.Context, tx *sql.Tx) error { return restoreGroup(ctx, tx, id, g) }); err != nil {
		return Group{}, err
	}
	return g, nil
}

// AddModGroup creates a regular mod group AND gives it the top priority —
// the install-time shape: new installs always win until the user resolves
// conflicts otherwise (AddPriorityTxFunc on every install,
// LoadoutManager.cs:392/:429; GetNextPriority = max+1).
func (s *Store) AddModGroup(ctx context.Context, loadoutID int64, name string) (Group, error) {
	var created Group
	label := fmt.Sprintf("loadout: add mod group %q (loadout %d)", name, loadoutID)
	_, err := s.j.Revise(ctx, label, func(jtx *journal.Tx) error {
		g, err := createGroupTx(ctx, jtx, loadoutID, name, GroupRegular, nil)
		if err != nil {
			return err
		}
		if _, err := AddPriority(ctx, jtx, loadoutID, g.ID); err != nil {
			return err
		}
		created = g
		return nil
	})
	if err != nil {
		return Group{}, err
	}
	created.Priority = s.groupPriorityAfter(ctx, created.ID)
	return created, nil
}

func (s *Store) groupPriorityAfter(ctx context.Context, groupID int64) int64 {
	var p int64
	_ = s.db.QueryRowContext(ctx, `SELECT priority FROM groups WHERE id = ?`, groupID).Scan(&p)
	return p
}

// AddModGroupTx is AddModGroup inside a caller-owned revision (installers run
// their candidate chain in one outer revision + savepoints). libraryItemID
// links the group to a library item — the C# LibraryLinkedLoadoutItem
// (:12-23) — and is journaled with the group.
func AddModGroupTx(ctx context.Context, jtx *journal.Tx, loadoutID int64, name string, libraryItemID *int64) (Group, error) {
	g, err := createGroupTx(ctx, jtx, loadoutID, name, GroupRegular, nil)
	if err != nil {
		return Group{}, err
	}
	if libraryItemID != nil {
		g.LibraryItemID = libraryItemID
		id := strconv.FormatInt(g.ID, 10)
		if err := jtx.Mutate(ctx, EntityGroup, id, func(ctx context.Context, tx *sql.Tx) error {
			return restoreGroup(ctx, tx, g.ID, g)
		}); err != nil {
			return Group{}, err
		}
	}
	p, err := AddPriority(ctx, jtx, loadoutID, g.ID)
	if err != nil {
		return Group{}, err
	}
	g.Priority = p
	return g, nil
}

// CreateItemWithFilesTx is CreateItemWithFiles inside a caller-owned revision
// (installer chain). Files are CAS hashes already present in the store.
func CreateItemWithFilesTx(ctx context.Context, jtx *journal.Tx, groupID int64, name string, files []NewFile) (Item, error) {
	return createItemTx(ctx, jtx, groupID, name, files)
}

// CreateItemWithFiles adds an item and its files in one revision (the
// installer/test helper shape).
func (s *Store) CreateItemWithFiles(ctx context.Context, groupID int64, name string, files []NewFile) (Item, error) {
	var created Item
	label := fmt.Sprintf("loadout: create item %q (group %d)", name, groupID)
	_, err := s.j.Revise(ctx, label, func(jtx *journal.Tx) error {
		it, err := createItemTx(ctx, jtx, groupID, name, files)
		created = it
		return err
	})
	return created, err
}

func createItemTx(ctx context.Context, jtx *journal.Tx, groupID int64, name string, files []NewFile) (Item, error) {
	tx := jtx.SQL()
	var loadoutID int64
	if err := tx.QueryRowContext(ctx, `SELECT loadout_id FROM groups WHERE id = ?`, groupID).Scan(&loadoutID); err != nil {
		return Item{}, fmt.Errorf("loadout: group %d: %w", groupID, err)
	}
	itemID, err := nextID(ctx, tx, "items")
	if err != nil {
		return Item{}, err
	}
	it := Item{
		ID: itemID, LoadoutID: loadoutID, GroupID: groupID, Name: name,
		CreatedAt: time.Now().UTC().Format(time.RFC3339),
	}
	if err := jtx.Mutate(ctx, EntityItem, strconv.FormatInt(itemID, 10),
		func(ctx context.Context, tx *sql.Tx) error { return restoreItem(ctx, tx, itemID, it) }); err != nil {
		return Item{}, err
	}
	for _, nf := range files {
		fid, err := nextID(ctx, tx, "files")
		if err != nil {
			return Item{}, err
		}
		f := File{ID: fid, ItemID: itemID, TargetPath: nf.TargetPath, SHA256: nf.SHA256, Size: nf.Size}
		if err := jtx.Mutate(ctx, EntityFile, strconv.FormatInt(fid, 10),
			func(ctx context.Context, tx *sql.Tx) error { return restoreFile(ctx, tx, fid, f) }); err != nil {
			return Item{}, err
		}
	}
	return it, nil
}

// Groups lists a loadout's groups ordered by id.
func (s *Store) Groups(ctx context.Context, loadoutID int64) ([]Group, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, loadout_id, parent_id, name, kind, read_only, disabled, priority, library_item_id, collection_meta_json
		 FROM groups WHERE loadout_id = ? ORDER BY id`, loadoutID)
	if err != nil {
		return nil, fmt.Errorf("loadout: groups: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []Group
	for rows.Next() {
		g, ok, err := scanGroupRow(rows.Scan)
		if err != nil {
			return nil, fmt.Errorf("loadout: groups: %w", err)
		}
		if ok {
			out = append(out, g)
		}
	}
	return out, rows.Err()
}

func scanGroupRow(scan func(...any) error) (Group, bool, error) {
	var (
		g         Group
		kind      string
		ro, dis   int
		parentID  sql.NullInt64
		libraryID sql.NullInt64
	)
	err := scan(&g.ID, &g.LoadoutID, &parentID, &g.Name, &kind, &ro, &dis, &g.Priority, &libraryID, &g.CollectionMetaJSON)
	if errors.Is(err, sql.ErrNoRows) {
		return Group{}, false, nil
	}
	if err != nil {
		return Group{}, false, err
	}
	g.Kind = GroupKind(kind)
	g.ReadOnly, g.Disabled = ro != 0, dis != 0
	if parentID.Valid {
		g.ParentID = &parentID.Int64
	}
	if libraryID.Valid {
		g.LibraryItemID = &libraryID.Int64
	}
	return g, true, nil
}

// Group loads one group.
func (s *Store) Group(ctx context.Context, id int64) (Group, bool, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT id, loadout_id, parent_id, name, kind, read_only, disabled, priority, library_item_id, collection_meta_json
		 FROM groups WHERE id = ?`, id)
	g, ok, err := scanGroupRow(row.Scan)
	if err != nil {
		return Group{}, false, fmt.Errorf("loadout: group %d: %w", id, err)
	}
	return g, ok, nil
}

// Items lists a group's items.
func (s *Store) Items(ctx context.Context, groupID int64) ([]Item, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, loadout_id, group_id, name, disabled, created_at FROM items WHERE group_id = ? ORDER BY id`, groupID)
	if err != nil {
		return nil, fmt.Errorf("loadout: items: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []Item
	for rows.Next() {
		var (
			i   Item
			dis int
		)
		if err := rows.Scan(&i.ID, &i.LoadoutID, &i.GroupID, &i.Name, &dis, &i.CreatedAt); err != nil {
			return nil, fmt.Errorf("loadout: items: %w", err)
		}
		i.Disabled = dis != 0
		out = append(out, i)
	}
	return out, rows.Err()
}

// ItemFiles lists an item's files.
func (s *Store) ItemFiles(ctx context.Context, itemID int64) ([]File, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, item_id, target_path, sha256, size FROM files WHERE item_id = ? ORDER BY target_path`, itemID)
	if err != nil {
		return nil, fmt.Errorf("loadout: files: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []File
	for rows.Next() {
		var f File
		if err := rows.Scan(&f.ID, &f.ItemID, &f.TargetPath, &f.SHA256, &f.Size); err != nil {
			return nil, fmt.Errorf("loadout: files: %w", err)
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// DeletedFiles lists a loadout's reified deletes.
func (s *Store) DeletedFiles(ctx context.Context, loadoutID int64) ([]DeletedFile, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, loadout_id, target_path, reason FROM deleted_files WHERE loadout_id = ? ORDER BY target_path`, loadoutID)
	if err != nil {
		return nil, fmt.Errorf("loadout: deleted files: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []DeletedFile
	for rows.Next() {
		var d DeletedFile
		if err := rows.Scan(&d.ID, &d.LoadoutID, &d.TargetPath, &d.Reason); err != nil {
			return nil, fmt.Errorf("loadout: deleted files: %w", err)
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// RemoveItem deletes an item and its files (recursive) and rebalances the
// loadout's priorities — the RemoveItems port (LoadoutManager.cs:441-480:
// tx.Delete(recursive) :458, priority cleanup :460-464, RebalancePriorities
// :476-479).
func (s *Store) RemoveItem(ctx context.Context, itemID int64) error {
	_, err := s.j.Revise(ctx, fmt.Sprintf("loadout: remove item %d", itemID), func(jtx *journal.Tx) error {
		tx := jtx.SQL()
		var loadoutID int64
		if err := tx.QueryRowContext(ctx, `SELECT loadout_id FROM items WHERE id = ?`, itemID).Scan(&loadoutID); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return fmt.Errorf("%w: item %d", ErrNotFound, itemID)
			}
			return err
		}
		if err := deleteItemTx(ctx, jtx, itemID); err != nil {
			return err
		}
		return RebalancePriorities(ctx, jtx, loadoutID, nil)
	})
	return err
}

func deleteItemTx(ctx context.Context, jtx *journal.Tx, itemID int64) error {
	files, err := jtx.SQL().QueryContext(ctx, `SELECT id FROM files WHERE item_id = ?`, itemID)
	if err != nil {
		return err
	}
	var fileIDs []int64
	for files.Next() {
		var id int64
		if err := files.Scan(&id); err != nil {
			_ = files.Close()
			return err
		}
		fileIDs = append(fileIDs, id)
	}
	if err := files.Err(); err != nil {
		_ = files.Close()
		return err
	}
	_ = files.Close()
	for _, fid := range fileIDs {
		id := strconv.FormatInt(fid, 10)
		if err := jtx.Mutate(ctx, EntityFile, id, func(ctx context.Context, tx *sql.Tx) error {
			return exec(ctx, tx, `DELETE FROM files WHERE id = ?`, fid)
		}); err != nil {
			return err
		}
	}
	id := strconv.FormatInt(itemID, 10)
	return jtx.Mutate(ctx, EntityItem, id, func(ctx context.Context, tx *sql.Tx) error {
		return exec(ctx, tx, `DELETE FROM items WHERE id = ?`, itemID)
	})
}

// RemoveGroup deletes a group with its whole subtree and rebalances. A
// read-only (collection-locked) group refuses — the IsReadOnly gate
// (LoadoutManager.cs:488, MoveItems_ToReadOnlyCollection_Throws).
func (s *Store) RemoveGroup(ctx context.Context, groupID int64) error {
	_, err := s.j.Revise(ctx, fmt.Sprintf("loadout: remove group %d", groupID), func(jtx *journal.Tx) error {
		g, ok, err := snapshotGroup(ctx, jtx.SQL(), groupID)
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("%w: group %d", ErrNotFound, groupID)
		}
		if g.ReadOnly {
			return fmt.Errorf("loadout: group %d is read-only (collection-locked)", groupID)
		}
		// child groups first (FK order), then items, then the group
		childRows, err := jtx.SQL().QueryContext(ctx, `SELECT id FROM groups WHERE parent_id = ?`, groupID)
		if err != nil {
			return err
		}
		var children []int64
		for childRows.Next() {
			var id int64
			if err := childRows.Scan(&id); err != nil {
				_ = childRows.Close()
				return err
			}
			children = append(children, id)
		}
		_ = childRows.Close()
		for _, c := range children {
			if err := s.removeGroupSubtree(ctx, jtx, c); err != nil {
				return err
			}
		}
		if err := s.removeGroupSubtree(ctx, jtx, groupID); err != nil {
			return err
		}
		return RebalancePriorities(ctx, jtx, g.LoadoutID, nil)
	})
	return err
}

func (s *Store) removeGroupSubtree(ctx context.Context, jtx *journal.Tx, groupID int64) error {
	itemRows, err := jtx.SQL().QueryContext(ctx, `SELECT id FROM items WHERE group_id = ?`, groupID)
	if err != nil {
		return err
	}
	var items []int64
	for itemRows.Next() {
		var id int64
		if err := itemRows.Scan(&id); err != nil {
			_ = itemRows.Close()
			return err
		}
		items = append(items, id)
	}
	_ = itemRows.Close()
	for _, i := range items {
		if err := deleteItemTx(ctx, jtx, i); err != nil {
			return err
		}
	}
	id := strconv.FormatInt(groupID, 10)
	return jtx.Mutate(ctx, EntityGroup, id, func(ctx context.Context, tx *sql.Tx) error {
		return exec(ctx, tx, `DELETE FROM groups WHERE id = ?`, groupID)
	})
}
