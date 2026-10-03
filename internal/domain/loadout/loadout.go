// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

// Package loadout is the loadout domain: loadouts, groups, items, files,
// reified deletes, sort orders, conflict priorities, and the enable/disable
// rules — the C# LoadoutManager + LoadoutItem model ported onto journaled
// SQLite tables (migration 0004, Plan 02 §2 sketch refined per D16 and the
// LoadoutManager digest).
//
// Model mapping (C# → Go):
//   - Loadout (Loadout.cs) → loadouts row; Kind mirrors LoadoutKind
//     (Default|VanillaState|Deleted, LoadoutKind.cs:6-27); IsVisible ⇔
//     Kind == KindDefault (Loadout.cs:108).
//   - The shared-entity-id LoadoutItem hierarchy (group/file/deleted-file
//     subtypes over one id space) becomes separate tables with FKs —
//     semantics preserved: the Disabled marker exists on items AND groups
//     (LoadoutItem.cs:28), effective enablement is hierarchical
//     (Synchronizer.sql:26-28), and conflict priority is per group
//     (LoadoutItemGroupPriority.cs:7-14 → groups.priority).
//   - CreateLoadout makes exactly ONE group — the "My Mods" collection
//     (LoadoutManager.cs:115-128); the Overrides group is created lazily by
//     the synchronizer (MAIN:189-209); there is NO game-files group (removed
//     upstream by _0004_RemoveGameFiles.cs — the game layer comes from the
//     hashdb at sync time).
//
// Every mutation runs inside a journal revision through registered Codecs
// (D5): revisions, diffs, and revert work on loadout entities exactly like
// the C# datom store. Identity/marker tables (games, installations,
// sync_state) are deliberately NOT journaled.
package loadout

import "time"

// Kind is the LoadoutKind analog (LoadoutKind.cs:6-27).
type Kind string

const (
	// KindDefault — a normal user-visible loadout (IsVisible, Loadout.cs:108).
	KindDefault Kind = "default"
	// KindVanillaState — the hidden vanilla baseline (unused in wave 1;
	// the enum value exists for fidelity).
	KindVanillaState Kind = "vanilla_state"
	// KindDeleted — soft-delete marker; DeleteLoadout sets it in its own
	// revision before the hard delete (LoadoutManager.cs:254-261).
	KindDeleted Kind = "deleted"
)

// GroupKind classifies groups (C# subtypes: CollectionGroup,
// LoadoutOverridesGroup, plain LoadoutItemGroup / LibraryLinkedLoadoutItem).
type GroupKind string

const (
	// GroupRegular — a plain mod group (LibraryLinkedLoadoutItem analog
	// once library_item_id is set — LibraryLinkedLoadoutItem.cs:12-23).
	GroupRegular GroupKind = "regular"
	// GroupCollection — a user collection ("My Mods" — the group created
	// with every loadout, LoadoutManager.cs:115-128) or, later, a Nexus
	// collection (CollectionGroup.cs:20 IsReadOnly → ReadOnly).
	GroupCollection GroupKind = "collection"
	// GroupOverrides — the synchronizer's ingest target, created lazily
	// and named "Overrides" (MAIN:189-209).
	GroupOverrides GroupKind = "overrides"
)

// DefaultGroupName is the user collection created with every loadout
// ("My Mods" — LoadoutManager.cs:124).
const DefaultGroupName = "My Mods"

// OverridesGroupName is the lazily created ingest group (MAIN:193).
const OverridesGroupName = "Overrides"

// Journal entity-type keys (stable, never renamed — journal.Codec
// discipline).
const (
	EntityLoadout     = "loadout"
	EntityGroup       = "group"
	EntityItem        = "item"
	EntityFile        = "file"
	EntityDeletedFile = "deleted_file"
	EntitySortOrder   = "sort_order"
)

// Loadout is one loadout row.
type Loadout struct {
	ID             int64     `json:"id"`
	InstallationID int64     `json:"installation_id"`
	Name           string    `json:"name"`
	ShortName      string    `json:"short_name"`
	Kind           Kind      `json:"kind"`
	LocatorIDs     []string  `json:"locator_ids,omitempty"`
	GameVersion    string    `json:"game_version,omitempty"`
	CreatedAt      time.Time `json:"created_at"`
	// LastAppliedAt is zero when never applied (C# optional attribute,
	// Loadout.cs:64-68; the executor's commit hook stamps it — MAIN:546).
	LastAppliedAt time.Time `json:"last_applied_at,omitempty"`
}

// IsVisible ⇔ Kind == KindDefault (Loadout.cs:108).
func (l Loadout) IsVisible() bool { return l.Kind == KindDefault }

// Group is one groups row.
type Group struct {
	ID            int64     `json:"id"`
	LoadoutID     int64     `json:"loadout_id"`
	ParentID      *int64    `json:"parent_id,omitempty"`
	Name          string    `json:"name"`
	Kind          GroupKind `json:"kind"`
	ReadOnly      bool      `json:"read_only,omitempty"`
	Disabled      bool      `json:"disabled,omitempty"`
	Priority      int64     `json:"priority,omitempty"`
	LibraryItemID *int64    `json:"library_item_id,omitempty"`
	// CollectionMetaJSON carries collection linkage (IsRequired, download
	// refs) once Phase 4 lands — the C# NexusCollectionItemLoadoutGroup
	// attributes; empty for wave 1.
	CollectionMetaJSON string `json:"collection_meta_json,omitempty"`
}

// Item is one items row (LoadoutItem analog).
type Item struct {
	ID        int64  `json:"id"`
	LoadoutID int64  `json:"loadout_id"`
	GroupID   int64  `json:"group_id"`
	Name      string `json:"name"`
	Disabled  bool   `json:"disabled,omitempty"`
	CreatedAt string `json:"created_at,omitempty"`
}

// File is one files row (LoadoutFile analog — hash+size directly on the
// file in this fork, LoadoutFile.cs:34-39).
type File struct {
	ID         int64  `json:"id"`
	ItemID     int64  `json:"item_id"`
	TargetPath string `json:"target_path"`
	SHA256     string `json:"sha256"`
	Size       int64  `json:"size"`
}

// DeletedFile is one deleted_files row (reified delete —
// DeletedFile.cs:12-19).
type DeletedFile struct {
	ID         int64  `json:"id"`
	LoadoutID  int64  `json:"loadout_id"`
	TargetPath string `json:"target_path"`
	Reason     string `json:"reason,omitempty"`
}

// SortOrder is one sort_orders row (flattened SortOrder+SortOrderItem —
// see migration 0004 comment; Positions are payload strings, e.g. plugin
// file names, never entity ids).
type SortOrder struct {
	ID        int64    `json:"id"`
	LoadoutID int64    `json:"loadout_id"`
	Variety   string   `json:"variety"`
	Positions []string `json:"positions"`
}
