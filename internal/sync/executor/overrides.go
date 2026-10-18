// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package executor

import (
	"context"
	"database/sql"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/store/journal"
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
	// CreatedRev is a monotonic sequence used as the tiebreak when the
	// executor folds entries back into the desired state (higher wins). The
	// production store uses the row id; a path never holds both kinds at
	// once because JournalPut retracts the opposite kind in the same
	// revision, so the tiebreak is defensive only.
	CreatedRev int64
}

// OverrideStore persists the executor's overrides-layer records. Per D16
// (full-C#-fidelity absorption) the production implementation is the
// loadout domain's (internal/domain/loadout.NewOverrideStore): ingested
// external changes are items+files in the loadout's "Overrides" group,
// reified deletes are deleted_files rows — the executor only ever talks to
// this interface and never names entities or tables.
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
