// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package loadout

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path"
	"sort"
	"strconv"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/store/journal"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/sync/executor"
)

// OverrideStore implements executor.OverrideStore on the REAL loadout
// entities — the D16 full-fidelity absorption of the old sync_overrides
// table:
//
//   - ingested external changes become an item + file inside the lazily
//     created "Overrides" group (GetOrCreateOverridesGroup, MAIN:189-209;
//     entity creation :1033-1052; update-in-place :1015-1029)
//   - reified deletes become deleted_files rows (DeletedFile entity,
//     MAIN:838-851)
//
// Lookups fold case (the C# GamePath case-insensitivity); Seq values are
// the row ids (the deterministic `item.Id DESC`-style tiebreak when the
// executor folds entries into the desired state).
type OverrideStore struct {
	s *Store
}

// NewOverrideStore adapts a loadout Store for executor.Deps.Overrides.
func NewOverrideStore(s *Store) *OverrideStore {
	return &OverrideStore{s: s}
}

// ensureGroup is GetOrCreateOverridesGroup (MAIN:189-209): lazy, named
// "Overrides", journaled when created.
func (o *OverrideStore) ensureGroup(ctx context.Context, jtx *journal.Tx, loadoutID int64) (int64, error) {
	var id int64
	err := jtx.SQL().QueryRowContext(ctx,
		`SELECT id FROM groups WHERE loadout_id = ? AND kind = ?`, loadoutID, string(GroupOverrides)).Scan(&id)
	if err == nil {
		return id, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, fmt.Errorf("loadout: overrides group lookup: %w", err)
	}
	g, err := createGroupTx(ctx, jtx, loadoutID, OverridesGroupName, GroupOverrides, nil)
	if err != nil {
		return 0, err
	}
	return g.ID, nil
}

// findOverrideFile locates an overrides-group file by case-folded path
// (tx-aware). Returns file id, item id, and the stored row.
func (o *OverrideStore) findOverrideFile(ctx context.Context, tx *sql.Tx, loadoutID int64, p string) (File, int64, bool, error) {
	var f File
	err := tx.QueryRowContext(ctx,
		`SELECT f.id, f.item_id, f.target_path, f.sha256, f.size
		 FROM files f
		 JOIN items i ON i.id = f.item_id
		 JOIN groups g ON g.id = i.group_id
		 WHERE g.loadout_id = ? AND g.kind = ? AND lower(f.target_path) = lower(?)`,
		loadoutID, string(GroupOverrides), p).
		Scan(&f.ID, &f.ItemID, &f.TargetPath, &f.SHA256, &f.Size)
	if errors.Is(err, sql.ErrNoRows) {
		return File{}, 0, false, nil
	}
	if err != nil {
		return File{}, 0, false, fmt.Errorf("loadout: find override %q: %w", p, err)
	}
	return f, f.ItemID, true, nil
}

func (o *OverrideStore) findDeletedFile(ctx context.Context, tx *sql.Tx, loadoutID int64, p string) (DeletedFile, bool, error) {
	var d DeletedFile
	err := tx.QueryRowContext(ctx,
		`SELECT id, loadout_id, target_path, reason FROM deleted_files
		 WHERE loadout_id = ? AND lower(target_path) = lower(?)`, loadoutID, p).
		Scan(&d.ID, &d.LoadoutID, &d.TargetPath, &d.Reason)
	if errors.Is(err, sql.ErrNoRows) {
		return DeletedFile{}, false, nil
	}
	if err != nil {
		return DeletedFile{}, false, fmt.Errorf("loadout: find reified delete %q: %w", p, err)
	}
	return d, true, nil
}

// List returns every overrides-layer record for a loadout, sorted by path.
// A path never carries both a file record and a reified delete: JournalPut
// retracts the opposite kind in the same revision (the C# reify-retraction
// shape, MAIN:833), so "newer intent wins" is structural rather than a
// comparison of ids from two independent AUTOINCREMENT sequences.
func (o *OverrideStore) List(ctx context.Context, loadoutID int64) ([]executor.OverrideEntry, error) {
	var out []executor.OverrideEntry
	fileRows, err := o.s.db.QueryContext(ctx,
		`SELECT f.id, f.target_path, f.sha256, f.size
		 FROM files f
		 JOIN items i ON i.id = f.item_id
		 JOIN groups g ON g.id = i.group_id
		 WHERE g.loadout_id = ? AND g.kind = ?
		 ORDER BY f.target_path`, loadoutID, string(GroupOverrides))
	if err != nil {
		return nil, fmt.Errorf("loadout: list overrides: %w", err)
	}
	for fileRows.Next() {
		var e executor.OverrideEntry
		var fileID int64
		if err := fileRows.Scan(&fileID, &e.Path, &e.SHA256, &e.Size); err != nil {
			_ = fileRows.Close()
			return nil, fmt.Errorf("loadout: list overrides: %w", err)
		}
		e.LoadoutID = loadoutID
		e.Kind = executor.OverrideKindFile
		e.CreatedRev = fileID // monotonic tiebreak (opposite kind is retracted)
		out = append(out, e)
	}
	if err := fileRows.Err(); err != nil {
		_ = fileRows.Close()
		return nil, fmt.Errorf("loadout: list overrides: %w", err)
	}
	_ = fileRows.Close()

	delRows, err := o.s.db.QueryContext(ctx,
		`SELECT id, target_path, reason FROM deleted_files WHERE loadout_id = ? ORDER BY target_path`,
		loadoutID)
	if err != nil {
		return nil, fmt.Errorf("loadout: list reified deletes: %w", err)
	}
	for delRows.Next() {
		var (
			e     executor.OverrideEntry
			delID int64
		)
		if err := delRows.Scan(&delID, &e.Path, &e.Reason); err != nil {
			_ = delRows.Close()
			return nil, fmt.Errorf("loadout: list reified deletes: %w", err)
		}
		e.LoadoutID = loadoutID
		e.Kind = executor.OverrideKindDelete
		e.CreatedRev = delID
		out = append(out, e)
	}
	if err := delRows.Err(); err != nil {
		_ = delRows.Close()
		return nil, fmt.Errorf("loadout: list reified deletes: %w", err)
	}
	_ = delRows.Close()

	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out, nil
}

// Get reads one record (file entries take precedence — they are what the
// reify-retraction branch looks for, MAIN:829-833). tx may be nil.
func (o *OverrideStore) Get(ctx context.Context, tx *sql.Tx, loadoutID int64, p string) (executor.OverrideEntry, bool, error) {
	db := o.s.db
	if tx == nil {
		var f File
		err := db.QueryRowContext(ctx,
			`SELECT f.id, f.item_id, f.target_path, f.sha256, f.size
			 FROM files f JOIN items i ON i.id = f.item_id JOIN groups g ON g.id = i.group_id
			 WHERE g.loadout_id = ? AND g.kind = ? AND lower(f.target_path) = lower(?)`,
			loadoutID, string(GroupOverrides), p).
			Scan(&f.ID, &f.ItemID, &f.TargetPath, &f.SHA256, &f.Size)
		if err == nil {
			return executor.OverrideEntry{
				LoadoutID: loadoutID, Path: f.TargetPath, Kind: executor.OverrideKindFile,
				SHA256: f.SHA256, Size: f.Size, CreatedRev: f.ID,
			}, true, nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return executor.OverrideEntry{}, false, fmt.Errorf("loadout: get override %q: %w", p, err)
		}
		var d DeletedFile
		err = db.QueryRowContext(ctx,
			`SELECT id, loadout_id, target_path, reason FROM deleted_files
			 WHERE loadout_id = ? AND lower(target_path) = lower(?)`, loadoutID, p).
			Scan(&d.ID, &d.LoadoutID, &d.TargetPath, &d.Reason)
		if errors.Is(err, sql.ErrNoRows) {
			return executor.OverrideEntry{}, false, nil
		}
		if err != nil {
			return executor.OverrideEntry{}, false, fmt.Errorf("loadout: get reified delete %q: %w", p, err)
		}
		return executor.OverrideEntry{
			LoadoutID: loadoutID, Path: d.TargetPath, Kind: executor.OverrideKindDelete,
			Reason: d.Reason, CreatedRev: d.ID,
		}, true, nil
	}
	// in-tx path
	f, _, ok, err := o.findOverrideFile(ctx, tx, loadoutID, p)
	if err != nil {
		return executor.OverrideEntry{}, false, err
	}
	if ok {
		return executor.OverrideEntry{
			LoadoutID: loadoutID, Path: f.TargetPath, Kind: executor.OverrideKindFile,
			SHA256: f.SHA256, Size: f.Size, CreatedRev: f.ID,
		}, true, nil
	}
	d, ok, err := o.findDeletedFile(ctx, tx, loadoutID, p)
	if err != nil || !ok {
		return executor.OverrideEntry{}, false, err
	}
	return executor.OverrideEntry{
		LoadoutID: loadoutID, Path: d.TargetPath, Kind: executor.OverrideKindDelete,
		Reason: d.Reason, CreatedRev: d.ID,
	}, true, nil
}

// JournalPut upserts a record inside the revision. File kind: update the
// existing overrides file in place (C# :1015-1029) or create item+file
// (:1033-1052). Delete kind: upsert the deleted_files row (:838-851).
func (o *OverrideStore) JournalPut(ctx context.Context, jtx *journal.Tx, e executor.OverrideEntry) error {
	switch e.Kind {
	case executor.OverrideKindFile:
		return o.putFile(ctx, jtx, e)
	case executor.OverrideKindDelete:
		return o.putDelete(ctx, jtx, e)
	default:
		return fmt.Errorf("loadout: unknown override kind %q", e.Kind)
	}
}

func (o *OverrideStore) putFile(ctx context.Context, jtx *journal.Tx, e executor.OverrideEntry) error {
	gid, err := o.ensureGroup(ctx, jtx, e.LoadoutID)
	if err != nil {
		return err
	}
	// A restored file retracts a coexisting reified delete: otherwise the
	// delete (a different table's id space) could win the executor's Seq
	// tiebreak and re-delete the file on every apply (P1-4).
	if err := o.retractDelete(ctx, jtx, e.LoadoutID, e.Path); err != nil {
		return err
	}
	existing, _, found, err := o.findOverrideFile(ctx, jtx.SQL(), e.LoadoutID, e.Path)
	if err != nil {
		return err
	}
	if found {
		// update-in-place (C# :1015-1029 — same entity, new hash/size)
		updated := existing
		updated.SHA256 = e.SHA256
		updated.Size = e.Size
		id := strconv.FormatInt(existing.ID, 10)
		return jtx.Mutate(ctx, EntityFile, id, func(ctx context.Context, tx *sql.Tx) error {
			return restoreFile(ctx, tx, existing.ID, updated)
		})
	}
	// create item + file (C# :1033-1052 — LoadoutItem + LoadoutFile in the
	// Overrides group; item name = file name)
	newItemID, err := nextID(ctx, jtx.SQL(), "items")
	if err != nil {
		return err
	}
	it := Item{
		ID: newItemID, LoadoutID: e.LoadoutID, GroupID: gid,
		Name: path.Base(e.Path),
	}
	if err := jtx.Mutate(ctx, EntityItem, strconv.FormatInt(newItemID, 10),
		func(ctx context.Context, tx *sql.Tx) error { return restoreItem(ctx, tx, newItemID, it) }); err != nil {
		return err
	}
	newFileID, err := nextID(ctx, jtx.SQL(), "files")
	if err != nil {
		return err
	}
	f := File{ID: newFileID, ItemID: newItemID, TargetPath: e.Path, SHA256: e.SHA256, Size: e.Size}
	return jtx.Mutate(ctx, EntityFile, strconv.FormatInt(newFileID, 10),
		func(ctx context.Context, tx *sql.Tx) error { return restoreFile(ctx, tx, newFileID, f) })
}

func (o *OverrideStore) putDelete(ctx context.Context, jtx *journal.Tx, e executor.OverrideEntry) error {
	// A reified delete retracts a coexisting file record in the same
	// revision — the two kinds are mutually exclusive at a path (P1-4).
	if err := o.retractFile(ctx, jtx, e.LoadoutID, e.Path); err != nil {
		return err
	}
	existing, found, err := o.findDeletedFile(ctx, jtx.SQL(), e.LoadoutID, e.Path)
	if err != nil {
		return err
	}
	if found {
		existing.Reason = e.Reason
		id := strconv.FormatInt(existing.ID, 10)
		row := existing
		return jtx.Mutate(ctx, EntityDeletedFile, id, func(ctx context.Context, tx *sql.Tx) error {
			return restoreDeletedFile(ctx, tx, existing.ID, row)
		})
	}
	id, err := nextID(ctx, jtx.SQL(), "deleted_files")
	if err != nil {
		return err
	}
	d := DeletedFile{ID: id, LoadoutID: e.LoadoutID, TargetPath: e.Path, Reason: e.Reason}
	return jtx.Mutate(ctx, EntityDeletedFile, strconv.FormatInt(id, 10),
		func(ctx context.Context, tx *sql.Tx) error { return restoreDeletedFile(ctx, tx, id, d) })
}

// JournalDelete removes a record inside the revision. A file entry deletes
// the file row AND its item when that was the item's last file (the C#
// reify-retraction deletes the whole override item, MAIN:833 tx.Delete).
func (o *OverrideStore) JournalDelete(ctx context.Context, jtx *journal.Tx, loadoutID int64, p string) error {
	_, _, found, err := o.findOverrideFile(ctx, jtx.SQL(), loadoutID, p)
	if err != nil {
		return err
	}
	if found {
		return o.retractFile(ctx, jtx, loadoutID, p)
	}
	return o.retractDelete(ctx, jtx, loadoutID, p)
}

// retractFile deletes an overrides-group file row and its item when the
// item has no other files (the C# tx.Delete shape, MAIN:833).
func (o *OverrideStore) retractFile(ctx context.Context, jtx *journal.Tx, loadoutID int64, p string) error {
	f, itemID, found, err := o.findOverrideFile(ctx, jtx.SQL(), loadoutID, p)
	if err != nil || !found {
		return err
	}
	fid := strconv.FormatInt(f.ID, 10)
	if err := jtx.Mutate(ctx, EntityFile, fid, func(ctx context.Context, tx *sql.Tx) error {
		return exec(ctx, tx, `DELETE FROM files WHERE id = ?`, f.ID)
	}); err != nil {
		return err
	}
	var remaining int
	if err := jtx.SQL().QueryRowContext(ctx,
		`SELECT COUNT(*) FROM files WHERE item_id = ?`, itemID).Scan(&remaining); err != nil {
		return err
	}
	if remaining == 0 {
		iid := strconv.FormatInt(itemID, 10)
		if err := jtx.Mutate(ctx, EntityItem, iid, func(ctx context.Context, tx *sql.Tx) error {
			return exec(ctx, tx, `DELETE FROM items WHERE id = ?`, itemID)
		}); err != nil {
			return err
		}
	}
	return nil
}

// retractDelete removes a reified-delete row if one exists.
func (o *OverrideStore) retractDelete(ctx context.Context, jtx *journal.Tx, loadoutID int64, p string) error {
	d, found, err := o.findDeletedFile(ctx, jtx.SQL(), loadoutID, p)
	if err != nil || !found {
		return err
	}
	id := strconv.FormatInt(d.ID, 10)
	return jtx.Mutate(ctx, EntityDeletedFile, id, func(ctx context.Context, tx *sql.Tx) error {
		return exec(ctx, tx, `DELETE FROM deleted_files WHERE id = ?`, d.ID)
	})
}

// compile-time proof the domain store satisfies the executor contract
var _ executor.OverrideStore = (*OverrideStore)(nil)
