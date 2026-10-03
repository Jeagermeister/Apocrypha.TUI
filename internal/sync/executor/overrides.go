// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package executor

import (
	"context"
	"database/sql"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/store/journal"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/store/syncstate"
)

// OverrideKind distinguishes the two records the executor owns at the
// overrides layer (layer 2 of the desired state).
type OverrideKind string

const (
	// OverrideKindFile is an ingested external change — the C#
	// Overrides-group LoadoutFile (MAIN:988-1068).
	OverrideKindFile OverrideKind = "override"
	// OverrideKindDelete is a reified delete — the C# DeletedFile entity
	// (MAIN:807-853).
	OverrideKindDelete OverrideKind = "reified_delete"
)

// OverrideEntry is one overrides-layer record.
type OverrideEntry struct {
	LoadoutID int64
	Path      string // declared casing; joins fold case
	Kind      OverrideKind
	SHA256    string // file kind only
	Size      int64  // file kind only
	Reason    string // delete kind only
	// CreatedRev is the journal revision that created/updated the record —
	// the Seq tiebreak when the executor folds entries back into the
	// desired state (higher wins).
	CreatedRev int64
}

// OverrideStore persists the executor's overrides-layer records. D16
// (full-C#-fidelity absorption): today the syncstate adapter below is the
// implementation; when the loadout domain lands (task 1.6), the Overrides
// group's real entities (items/files + deleted_files rows) implement this
// interface, migration 0005 dissolves sync_overrides, and the executor does
// not change.
//
// Journal semantics live INSIDE the implementation: JournalPut/JournalDelete
// perform the state change and record the before/after images through the
// revision's Tx (D5), using whatever entity/id scheme the backing store
// owns. The executor never names entities or ids.
type OverrideStore interface {
	// List returns all records for a loadout, sorted by path.
	List(ctx context.Context, loadoutID int64) ([]OverrideEntry, error)
	// Get reads one record; tx may be nil to read outside a transaction
	// (in-tx reads must see earlier mutations of the same revision).
	Get(ctx context.Context, tx *sql.Tx, loadoutID int64, path string) (OverrideEntry, bool, error)
	// JournalPut upserts a record inside the revision (journaled).
	JournalPut(ctx context.Context, jtx *journal.Tx, e OverrideEntry) error
	// JournalDelete removes a record inside the revision (journaled).
	JournalDelete(ctx context.Context, jtx *journal.Tx, loadoutID int64, path string) error
}

// syncstateOverrides adapts *syncstate.Store to OverrideStore — the bridge
// implementation until the loadout domain absorbs the table (D16).
type syncstateOverrides struct {
	s *syncstate.Store
}

// SyncstateOverrides wraps a syncstate store as the executor's OverrideStore
// (default when Deps.Overrides is nil).
func SyncstateOverrides(s *syncstate.Store) OverrideStore {
	return syncstateOverrides{s: s}
}

func toEntry(o syncstate.Override) OverrideEntry {
	return OverrideEntry{
		LoadoutID:  o.LoadoutID,
		Path:       o.Path,
		Kind:       OverrideKind(o.Kind),
		SHA256:     o.SHA256,
		Size:       o.Size,
		Reason:     o.Reason,
		CreatedRev: o.CreatedRev,
	}
}

func fromEntry(e OverrideEntry) syncstate.Override {
	return syncstate.Override{
		LoadoutID:  e.LoadoutID,
		Path:       e.Path,
		Kind:       string(e.Kind),
		SHA256:     e.SHA256,
		Size:       e.Size,
		Reason:     e.Reason,
		CreatedRev: e.CreatedRev,
	}
}

func (a syncstateOverrides) List(ctx context.Context, loadoutID int64) ([]OverrideEntry, error) {
	rows, err := a.s.ListOverrides(ctx, loadoutID)
	if err != nil {
		return nil, err
	}
	out := make([]OverrideEntry, 0, len(rows))
	for _, o := range rows {
		out = append(out, toEntry(o))
	}
	return out, nil
}

func (a syncstateOverrides) Get(ctx context.Context, tx *sql.Tx, loadoutID int64, path string) (OverrideEntry, bool, error) {
	o, ok, err := a.s.GetOverride(ctx, tx, loadoutID, path)
	if err != nil || !ok {
		return OverrideEntry{}, ok, err
	}
	return toEntry(o), true, nil
}

func (a syncstateOverrides) JournalPut(ctx context.Context, jtx *journal.Tx, e OverrideEntry) error {
	id := syncstate.OverrideID(e.LoadoutID, e.Path)
	row := fromEntry(e)
	return jtx.Mutate(ctx, syncstate.OverrideEntity, id, func(ctx context.Context, tx *sql.Tx) error {
		return a.s.PutOverride(ctx, tx, row)
	})
}

func (a syncstateOverrides) JournalDelete(ctx context.Context, jtx *journal.Tx, loadoutID int64, path string) error {
	id := syncstate.OverrideID(loadoutID, path)
	return jtx.Mutate(ctx, syncstate.OverrideEntity, id, func(ctx context.Context, tx *sql.Tx) error {
		return a.s.DeleteOverride(ctx, tx, loadoutID, path)
	})
}
