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

// rowCodec is the generic journal.Codec adapter: entities are table rows,
// images are their JSON, ids are decimal strings. Restore(data==nil)
// deletes; Restore(data) upserts with the SAME id (revert round-trips keep
// FKs intact).
type rowCodec[T any] struct {
	entity   string
	snapshot func(ctx context.Context, tx *sql.Tx, id int64) (T, bool, error)
	restore  func(ctx context.Context, tx *sql.Tx, id int64, v T) error
	remove   func(ctx context.Context, tx *sql.Tx, id int64) error
}

func (c rowCodec[T]) Entity() string { return c.entity }

func (c rowCodec[T]) Snapshot(ctx context.Context, tx *sql.Tx, id string) ([]byte, bool, error) {
	n, err := strconv.ParseInt(id, 10, 64)
	if err != nil {
		return nil, false, fmt.Errorf("loadout: malformed %s id %q: %w", c.entity, id, err)
	}
	v, ok, err := c.snapshot(ctx, tx, n)
	if err != nil || !ok {
		return nil, false, err
	}
	data, err := json.Marshal(v)
	if err != nil {
		return nil, false, fmt.Errorf("loadout: encode %s %d: %w", c.entity, n, err)
	}
	return data, true, nil
}

func (c rowCodec[T]) Restore(ctx context.Context, tx *sql.Tx, id string, data []byte) error {
	n, err := strconv.ParseInt(id, 10, 64)
	if err != nil {
		return fmt.Errorf("loadout: malformed %s id %q: %w", c.entity, id, err)
	}
	if data == nil {
		return c.remove(ctx, tx, n)
	}
	var v T
	if err := json.Unmarshal(data, &v); err != nil {
		return fmt.Errorf("loadout: decode %s %d: %w", c.entity, n, err)
	}
	return c.restore(ctx, tx, n, v)
}

// Codecs returns the six loadout-domain journal codecs — register them at
// composition: journal.New(db, loadout.Codecs()...).
func Codecs() []journal.Codec {
	return []journal.Codec{
		rowCodec[Loadout]{EntityLoadout, snapshotLoadout, restoreLoadout,
			func(ctx context.Context, tx *sql.Tx, id int64) error {
				return exec(ctx, tx, `DELETE FROM loadouts WHERE id = ?`, id)
			}},
		rowCodec[Group]{EntityGroup, snapshotGroup, restoreGroup,
			func(ctx context.Context, tx *sql.Tx, id int64) error {
				return exec(ctx, tx, `DELETE FROM groups WHERE id = ?`, id)
			}},
		rowCodec[Item]{EntityItem, snapshotItem, restoreItem,
			func(ctx context.Context, tx *sql.Tx, id int64) error {
				return exec(ctx, tx, `DELETE FROM items WHERE id = ?`, id)
			}},
		rowCodec[File]{EntityFile, snapshotFile, restoreFile,
			func(ctx context.Context, tx *sql.Tx, id int64) error {
				return exec(ctx, tx, `DELETE FROM files WHERE id = ?`, id)
			}},
		rowCodec[DeletedFile]{EntityDeletedFile, snapshotDeletedFile, restoreDeletedFile,
			func(ctx context.Context, tx *sql.Tx, id int64) error {
				return exec(ctx, tx, `DELETE FROM deleted_files WHERE id = ?`, id)
			}},
		rowCodec[SortOrder]{EntitySortOrder, snapshotSortOrder, restoreSortOrder,
			func(ctx context.Context, tx *sql.Tx, id int64) error {
				return exec(ctx, tx, `DELETE FROM sort_orders WHERE id = ?`, id)
			}},
	}
}

func exec(ctx context.Context, tx *sql.Tx, q string, args ...any) error {
	_, err := tx.ExecContext(ctx, q, args...)
	return err
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

// ---- loadouts ----

func scanLoadout(scan func(...any) error) (Loadout, bool, error) {
	var (
		l         Loadout
		kind      string
		locatorJS string
		created   string
		applied   string
	)
	err := scan(&l.ID, &l.InstallationID, &l.Name, &l.ShortName, &kind, &locatorJS, &l.GameVersion, &created, &applied)
	if err == sql.ErrNoRows {
		return Loadout{}, false, nil
	}
	if err != nil {
		return Loadout{}, false, err
	}
	l.Kind = Kind(kind)
	if locatorJS != "" && locatorJS != "[]" {
		if err := json.Unmarshal([]byte(locatorJS), &l.LocatorIDs); err != nil {
			return Loadout{}, false, fmt.Errorf("loadout: locator_json %d: %w", l.ID, err)
		}
	}
	if t, err := time.Parse(time.RFC3339, created); err == nil {
		l.CreatedAt = t
	}
	if applied != "" {
		if t, err := time.Parse(time.RFC3339, applied); err == nil {
			l.LastAppliedAt = t
		}
	}
	return l, true, nil
}

const loadoutCols = `id, installation_id, name, short_name, kind, locator_json, game_version, created_at, last_applied_at`

func snapshotLoadout(ctx context.Context, tx *sql.Tx, id int64) (Loadout, bool, error) {
	return scanLoadout(tx.QueryRowContext(ctx,
		`SELECT `+loadoutCols+` FROM loadouts WHERE id = ?`, id).Scan)
}

func restoreLoadout(ctx context.Context, tx *sql.Tx, id int64, l Loadout) error {
	locators, err := json.Marshal(firstNonNil(l.LocatorIDs))
	if err != nil {
		return err
	}
	created := l.CreatedAt
	if created.IsZero() {
		created = time.Now().UTC()
	}
	applied := ""
	if !l.LastAppliedAt.IsZero() {
		applied = l.LastAppliedAt.UTC().Format(time.RFC3339)
	}
	return exec(ctx, tx,
		`INSERT INTO loadouts (id, installation_id, name, short_name, kind, locator_json, game_version, created_at, last_applied_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(id) DO UPDATE SET
		   installation_id = excluded.installation_id, name = excluded.name,
		   short_name = excluded.short_name, kind = excluded.kind,
		   locator_json = excluded.locator_json, game_version = excluded.game_version,
		   created_at = excluded.created_at, last_applied_at = excluded.last_applied_at`,
		id, l.InstallationID, l.Name, l.ShortName, string(orDefault(l.Kind, KindDefault)),
		string(locators), l.GameVersion, created.UTC().Format(time.RFC3339), applied)
}

func firstNonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func orDefault[T comparable](v, def T) T {
	var zero T
	if v == zero {
		return def
	}
	return v
}

// ---- groups ----

func snapshotGroup(ctx context.Context, tx *sql.Tx, id int64) (Group, bool, error) {
	var (
		g         Group
		kind      string
		ro, dis   int
		parentID  sql.NullInt64
		libraryID sql.NullInt64
	)
	err := tx.QueryRowContext(ctx,
		`SELECT id, loadout_id, parent_id, name, kind, read_only, disabled, priority, library_item_id, collection_meta_json
		 FROM groups WHERE id = ?`, id).
		Scan(&g.ID, &g.LoadoutID, &parentID, &g.Name, &kind, &ro, &dis, &g.Priority, &libraryID, &g.CollectionMetaJSON)
	if err == sql.ErrNoRows {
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

func restoreGroup(ctx context.Context, tx *sql.Tx, id int64, g Group) error {
	return exec(ctx, tx,
		`INSERT INTO groups (id, loadout_id, parent_id, name, kind, read_only, disabled, priority, library_item_id, collection_meta_json)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(id) DO UPDATE SET
		   loadout_id = excluded.loadout_id, parent_id = excluded.parent_id,
		   name = excluded.name, kind = excluded.kind, read_only = excluded.read_only,
		   disabled = excluded.disabled, priority = excluded.priority,
		   library_item_id = excluded.library_item_id, collection_meta_json = excluded.collection_meta_json`,
		id, g.LoadoutID, g.ParentID, g.Name, string(orDefault(g.Kind, GroupRegular)),
		btoi(g.ReadOnly), btoi(g.Disabled), g.Priority, g.LibraryItemID, g.CollectionMetaJSON)
}

// ---- items ----

func snapshotItem(ctx context.Context, tx *sql.Tx, id int64) (Item, bool, error) {
	var (
		i   Item
		dis int
	)
	err := tx.QueryRowContext(ctx,
		`SELECT id, loadout_id, group_id, name, disabled, created_at FROM items WHERE id = ?`, id).
		Scan(&i.ID, &i.LoadoutID, &i.GroupID, &i.Name, &dis, &i.CreatedAt)
	if err == sql.ErrNoRows {
		return Item{}, false, nil
	}
	if err != nil {
		return Item{}, false, err
	}
	i.Disabled = dis != 0
	return i, true, nil
}

func restoreItem(ctx context.Context, tx *sql.Tx, id int64, i Item) error {
	return exec(ctx, tx,
		`INSERT INTO items (id, loadout_id, group_id, name, disabled, created_at)
		 VALUES (?, ?, ?, ?, ?, ?)
		 ON CONFLICT(id) DO UPDATE SET
		   loadout_id = excluded.loadout_id, group_id = excluded.group_id,
		   name = excluded.name, disabled = excluded.disabled, created_at = excluded.created_at`,
		id, i.LoadoutID, i.GroupID, i.Name, btoi(i.Disabled), i.CreatedAt)
}

// ---- files ----

func snapshotFile(ctx context.Context, tx *sql.Tx, id int64) (File, bool, error) {
	var f File
	err := tx.QueryRowContext(ctx,
		`SELECT id, item_id, target_path, sha256, size FROM files WHERE id = ?`, id).
		Scan(&f.ID, &f.ItemID, &f.TargetPath, &f.SHA256, &f.Size)
	if err == sql.ErrNoRows {
		return File{}, false, nil
	}
	if err != nil {
		return File{}, false, err
	}
	return f, true, nil
}

func restoreFile(ctx context.Context, tx *sql.Tx, id int64, f File) error {
	return exec(ctx, tx,
		`INSERT INTO files (id, item_id, target_path, sha256, size)
		 VALUES (?, ?, ?, ?, ?)
		 ON CONFLICT(id) DO UPDATE SET
		   item_id = excluded.item_id, target_path = excluded.target_path,
		   sha256 = excluded.sha256, size = excluded.size`,
		id, f.ItemID, f.TargetPath, f.SHA256, f.Size)
}

// ---- deleted_files ----

func snapshotDeletedFile(ctx context.Context, tx *sql.Tx, id int64) (DeletedFile, bool, error) {
	var d DeletedFile
	err := tx.QueryRowContext(ctx,
		`SELECT id, loadout_id, target_path, reason FROM deleted_files WHERE id = ?`, id).
		Scan(&d.ID, &d.LoadoutID, &d.TargetPath, &d.Reason)
	if err == sql.ErrNoRows {
		return DeletedFile{}, false, nil
	}
	if err != nil {
		return DeletedFile{}, false, err
	}
	return d, true, nil
}

func restoreDeletedFile(ctx context.Context, tx *sql.Tx, id int64, d DeletedFile) error {
	return exec(ctx, tx,
		`INSERT INTO deleted_files (id, loadout_id, target_path, reason)
		 VALUES (?, ?, ?, ?)
		 ON CONFLICT(id) DO UPDATE SET
		   loadout_id = excluded.loadout_id, target_path = excluded.target_path, reason = excluded.reason`,
		id, d.LoadoutID, d.TargetPath, d.Reason)
}

// ---- sort_orders ----

func snapshotSortOrder(ctx context.Context, tx *sql.Tx, id int64) (SortOrder, bool, error) {
	var (
		s     SortOrder
		posJS string
	)
	err := tx.QueryRowContext(ctx,
		`SELECT id, loadout_id, variety, position_json FROM sort_orders WHERE id = ?`, id).
		Scan(&s.ID, &s.LoadoutID, &s.Variety, &posJS)
	if err == sql.ErrNoRows {
		return SortOrder{}, false, nil
	}
	if err != nil {
		return SortOrder{}, false, err
	}
	if posJS != "" {
		if err := json.Unmarshal([]byte(posJS), &s.Positions); err != nil {
			return SortOrder{}, false, fmt.Errorf("loadout: position_json %d: %w", id, err)
		}
	}
	return s, true, nil
}

func restoreSortOrder(ctx context.Context, tx *sql.Tx, id int64, s SortOrder) error {
	pos, err := json.Marshal(firstNonNil(s.Positions))
	if err != nil {
		return err
	}
	return exec(ctx, tx,
		`INSERT INTO sort_orders (id, loadout_id, variety, position_json)
		 VALUES (?, ?, ?, ?)
		 ON CONFLICT(id) DO UPDATE SET
		   loadout_id = excluded.loadout_id, variety = excluded.variety,
		   position_json = excluded.position_json`,
		id, s.LoadoutID, s.Variety, string(pos))
}
