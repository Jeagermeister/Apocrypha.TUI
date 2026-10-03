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
	"strings"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/store/journal"
)

// Enable/disable rules — the HandleToggleItemEnabledState port
// (LoadoutViewModel.cs:737-812; storage is the Disabled marker on items AND
// groups, LoadoutItem.cs:28).
//
// Rules carried over:
//   - Toggleable filter (:743-750): collection-REQUIRED items are locked
//     ("This mod is required by the collection ... and can't be turned
//     off"), and items under a DISABLED parent are not toggleable ("The
//     collection ... is switched off — turn the collection on to use its
//     mods") — their state is implied. Skipped entities are reported, never
//     silently dropped. (C# checks the parent COLLECTION specifically; the
//     Go filter covers the direct group and its parent — a superset
//     consistent with the unbounded IsEnabled ancestor walk,
//     LoadoutItemExtensions.cs:87-103.)
//   - Toggling a GROUP sets only the group's marker (:796-799) — children
//     keep their own markers; effective enablement is hierarchical (the
//     synchronizer deploys by the three-level rule, Synchronizer.sql:26-28:
//     item ∧ group ∧ parent-collection).
//   - Batch direction (:774-775): "We only enable if ALL items are
//     disabled, otherwise we disable" — ToggleDirection below.
//   - The dependency-enable cascade (:777-780, RequiredDependencyEnabler)
//     needs Nexus requirement edges — Phase 3/4; the seam is a no-op here.

// SkipKind classifies why an entity was excluded from a toggle.
type SkipKind string

const (
	SkipCollectionRequired SkipKind = "collection-required"
	SkipParentDisabled     SkipKind = "parent-disabled"
)

// Skipped is one excluded toggle target (the C# toast explanations,
// :752-772, as structured data for CLI/TUI rendering).
type Skipped struct {
	ID     int64
	Target string // "item" | "group"
	Reason SkipKind
	// Parent names the disabling ancestor or the locking collection.
	Parent string
}

// SetEnabled flips the Disabled marker on items and/or groups in one
// revision, applying the toggleable filter. Returns the number of markers
// actually changed and the skipped targets. enabled=true clears markers
// (C# Retract), enabled=false sets them (C# Add).
func (s *Store) SetEnabled(ctx context.Context, loadoutID int64, itemIDs, groupIDs []int64, enabled bool) (int, []Skipped, error) {
	var changed int
	var skipped []Skipped
	verb := "disable"
	if enabled {
		verb = "enable"
	}
	label := fmt.Sprintf("loadout: %s %d item(s), %d group(s) (loadout %d)",
		verb, len(itemIDs), len(groupIDs), loadoutID)
	_, err := s.j.Revise(ctx, label, func(jtx *journal.Tx) error {
		tx := jtx.SQL()
		for _, id := range itemIDs {
			skip, err := itemSkip(ctx, tx, id)
			if err != nil {
				return err
			}
			if skip != nil {
				skipped = append(skipped, *skip)
				continue
			}
			ch, err := s.setItemDisabled(ctx, jtx, id, !enabled)
			if err != nil {
				return err
			}
			if ch {
				changed++
			}
		}
		for _, id := range groupIDs {
			skip, err := groupSkip(ctx, tx, id)
			if err != nil {
				return err
			}
			if skip != nil {
				skipped = append(skipped, *skip)
				continue
			}
			ch, err := s.setGroupDisabled(ctx, jtx, id, !enabled)
			if err != nil {
				return err
			}
			if ch {
				changed++
			}
		}
		return nil
	})
	if err != nil {
		return 0, nil, err
	}
	return changed, skipped, nil
}

// itemSkip applies the toggleable filter to one item: nil = toggleable.
func itemSkip(ctx context.Context, tx *sql.Tx, itemID int64) (*Skipped, error) {
	var (
		groupDisabled, parentDisabled int
		groupName, meta               string
	)
	err := tx.QueryRowContext(ctx,
		`SELECT g.disabled, g.name, g.collection_meta_json, COALESCE(pg.disabled, 0)
		 FROM items i
		 JOIN groups g ON g.id = i.group_id
		 LEFT JOIN groups pg ON pg.id = g.parent_id
		 WHERE i.id = ?`, itemID).
		Scan(&groupDisabled, &groupName, &meta, &parentDisabled)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("%w: item %d", ErrNotFound, itemID)
	}
	if err != nil {
		return nil, fmt.Errorf("loadout: toggle filter item %d: %w", itemID, err)
	}
	if groupDisabled != 0 || parentDisabled != 0 {
		return &Skipped{ID: itemID, Target: "item", Reason: SkipParentDisabled, Parent: groupName}, nil
	}
	if requiredByCollection(meta) {
		return &Skipped{ID: itemID, Target: "item", Reason: SkipCollectionRequired, Parent: groupName}, nil
	}
	return nil, nil
}

// groupSkip applies the filter to one group: a group under a disabled
// parent is implied; a collection-required group is locked.
func groupSkip(ctx context.Context, tx *sql.Tx, groupID int64) (*Skipped, error) {
	var (
		parentDisabled  int
		groupName, meta string
		parentName      sql.NullString
	)
	err := tx.QueryRowContext(ctx,
		`SELECT g.name, g.collection_meta_json, COALESCE(pg.disabled, 0), pg.name
		 FROM groups g
		 LEFT JOIN groups pg ON pg.id = g.parent_id
		 WHERE g.id = ?`, groupID).
		Scan(&groupName, &meta, &parentDisabled, &parentName)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("%w: group %d", ErrNotFound, groupID)
	}
	if err != nil {
		return nil, fmt.Errorf("loadout: toggle filter group %d: %w", groupID, err)
	}
	if parentDisabled != 0 {
		return &Skipped{ID: groupID, Target: "group", Reason: SkipParentDisabled, Parent: parentName.String}, nil
	}
	if requiredByCollection(meta) {
		return &Skipped{ID: groupID, Target: "group", Reason: SkipCollectionRequired, Parent: groupName}, nil
	}
	return nil, nil
}

// setItemDisabled writes one item marker (journaled); reports whether the
// value actually changed (unchanged → Mutate's no-op detection keeps the
// journal clean).
func (s *Store) setItemDisabled(ctx context.Context, jtx *journal.Tx, itemID int64, disabled bool) (bool, error) {
	var changed bool
	err := jtx.Mutate(ctx, EntityItem, strconv.FormatInt(itemID, 10),
		func(ctx context.Context, tx *sql.Tx) error {
			it, ok, err := snapshotItem(ctx, tx, itemID)
			if err != nil {
				return err
			}
			if !ok {
				return fmt.Errorf("%w: item %d", ErrNotFound, itemID)
			}
			if it.Disabled == disabled {
				return nil
			}
			changed = true
			it.Disabled = disabled
			return restoreItem(ctx, tx, itemID, it)
		})
	return changed, err
}

func (s *Store) setGroupDisabled(ctx context.Context, jtx *journal.Tx, groupID int64, disabled bool) (bool, error) {
	var changed bool
	err := jtx.Mutate(ctx, EntityGroup, strconv.FormatInt(groupID, 10),
		func(ctx context.Context, tx *sql.Tx) error {
			g, ok, err := snapshotGroup(ctx, tx, groupID)
			if err != nil {
				return err
			}
			if !ok {
				return fmt.Errorf("%w: group %d", ErrNotFound, groupID)
			}
			if g.Disabled == disabled {
				return nil
			}
			changed = true
			g.Disabled = disabled
			return restoreGroup(ctx, tx, groupID, g)
		})
	return changed, err
}

// ItemEnabled reports the EFFECTIVE enablement of an item — the three-level
// rule the synchronizer deploys by (Synchronizer.sql:26-28).
func (s *Store) ItemEnabled(ctx context.Context, itemID int64) (bool, error) {
	var enabled bool
	err := s.db.QueryRowContext(ctx,
		`SELECT NOT i.disabled AND NOT g.disabled AND COALESCE(pg.disabled, 0) = 0
		 FROM items i
		 JOIN groups g ON g.id = i.group_id
		 LEFT JOIN groups pg ON pg.id = g.parent_id
		 WHERE i.id = ?`, itemID).Scan(&enabled)
	if err != nil {
		return false, fmt.Errorf("loadout: item enabled %d: %w", itemID, err)
	}
	return enabled, nil
}

// ToggleDirection implements the batch rule (:774-775): enable only when
// EVERY addressed item is currently disabled; otherwise disable.
func (s *Store) ToggleDirection(ctx context.Context, itemIDs []int64) (bool, error) {
	for _, id := range itemIDs {
		var disabled int
		if err := s.db.QueryRowContext(ctx, `SELECT disabled FROM items WHERE id = ?`, id).Scan(&disabled); err != nil {
			return false, fmt.Errorf("loadout: toggle direction %d: %w", id, err)
		}
		if disabled == 0 {
			return false, nil // at least one enabled item → the batch disables
		}
	}
	return true, nil
}

// collectionMeta is the parsed collection_meta_json seam (Phase 4 fills it;
// the required-lock rule reads it today — the IsRequired attribute presence
// + value check, NexusCollectionItemLoadoutGroup.cs:16).
type collectionMeta struct {
	Required bool `json:"required"`
}

func requiredByCollection(metaJSON string) bool {
	if strings.TrimSpace(metaJSON) == "" {
		return false
	}
	var m collectionMeta
	if err := json.Unmarshal([]byte(metaJSON), &m); err != nil {
		return false
	}
	return m.Required
}
