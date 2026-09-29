// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

// Package journal implements the revision system (Plan 01 D5, Plan 02 §2):
// every mutation happens inside a revision and records before/after images in
// an append-only journal, giving the app its git-like loadout behavior —
// revision history, diffs, and revert — without a datom store.
//
// Model:
//   - Revise(ctx, label, fn) runs fn inside one SQLite transaction. fn mutates
//     state through Tx.Mutate, which captures before/after images per entity
//     via the registered Codec and appends journal rows. Commit assigns the
//     revision id; rollback leaves no trace.
//   - Revert(toRev) creates NO rewrite of history: it inverse-applies every
//     entry after toRev (newest first) inside a new revision, so the journal
//     stays linear and a revert is itself revertable.
//   - Diff(from, to) returns the journal entries in the half-open range
//     (from, to] — enough for the three concrete features the C# app shipped
//     (revisions list, apply-diff preview, revert; spec: Analysis 03).
//
// Entities are opaque to this package: a Codec knows how to snapshot and
// restore one entity type (JSON images). Domain packages register their
// codecs at composition time (Phase 1: loadouts, groups, items, files...).
package journal

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// Codec serializes and restores one entity type for the journal.
// All methods run inside the revision's transaction.
type Codec interface {
	// Entity is the journal's entity-type key (stable, never renamed —
	// persisted identities; same discipline as the C# model names).
	Entity() string
	// Snapshot returns the current state of id as JSON, or exists=false when
	// the entity does not exist.
	Snapshot(ctx context.Context, tx *sql.Tx, id string) (data []byte, exists bool, err error)
	// Restore sets the entity to the state encoded in data. data == nil means
	// "delete the entity". Restore must be idempotent.
	Restore(ctx context.Context, tx *sql.Tx, id string, data []byte) error
}

// ErrUnknownEntity is returned when a mutation names an entity type with no
// registered codec.
var ErrUnknownEntity = errors.New("journal: unknown entity type")

// ErrNoSuchRevision is returned when referencing a revision id that does not
// exist (id 0 is valid and means "before the first revision").
var ErrNoSuchRevision = errors.New("journal: no such revision")

// Journal writes revisions and reads history for one datastore.
// Safe for concurrent use; SQLite (WAL + busy_timeout) serializes writers.
type Journal struct {
	db     *sql.DB
	codecs map[string]Codec
}

// New creates a Journal. Duplicate entity names are an error.
func New(db *sql.DB, codecs ...Codec) (*Journal, error) {
	if db == nil {
		return nil, errors.New("journal: nil db")
	}
	m := make(map[string]Codec, len(codecs))
	for _, c := range codecs {
		if c == nil {
			return nil, errors.New("journal: nil codec")
		}
		if _, dup := m[c.Entity()]; dup {
			return nil, fmt.Errorf("journal: duplicate codec for entity %q", c.Entity())
		}
		m[c.Entity()] = c
	}
	return &Journal{db: db, codecs: m}, nil
}

// Tx is an in-progress revision. Not safe for concurrent use by multiple
// goroutines (one revision = one writer).
type Tx struct {
	j   *Journal
	tx  *sql.Tx
	id  int64
	seq int
}

// ID is the revision id (valid after Revise returns successfully).
func (t *Tx) ID() int64 { return t.id }

// SQL exposes the underlying transaction for reads and for callers that need
// to query state while mutating (writes to journaled entities must go through
// Mutate or they will not be recorded).
func (t *Tx) SQL() *sql.Tx { return t.tx }

// Revise runs fn inside a new revision and commits it. If fn returns an error
// (or any journal operation fails), the whole revision is rolled back and the
// error is returned wrapped with the label. An fn that mutates nothing still
// produces an (empty) revision — commits are the history markers.
func (j *Journal) Revise(ctx context.Context, label string, fn func(*Tx) error) (int64, error) {
	tx, err := j.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("journal: begin %q: %w", label, err)
	}

	res, err := tx.ExecContext(ctx,
		`INSERT INTO revisions (label, created_at) VALUES (?, ?)`,
		label, time.Now().UTC().Format(time.RFC3339Nano))
	if err != nil {
		_ = tx.Rollback()
		return 0, fmt.Errorf("journal: open revision %q: %w", label, err)
	}
	revID, err := res.LastInsertId()
	if err != nil {
		_ = tx.Rollback()
		return 0, fmt.Errorf("journal: revision id %q: %w", label, err)
	}

	rtx := &Tx{j: j, tx: tx, id: revID}
	if err := fn(rtx); err != nil {
		_ = tx.Rollback()
		return 0, fmt.Errorf("journal: revision %q rolled back: %w", label, err)
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("journal: commit %q: %w", label, err)
	}
	return revID, nil
}

// Mutate records one entity change inside the revision: it snapshots the
// entity, runs apply (which performs the actual state-table changes via the
// same transaction), snapshots again, and appends a journal row when the
// state actually changed. Unchanged state is a silent no-op.
func (t *Tx) Mutate(ctx context.Context, entity, id string, apply func(ctx context.Context, tx *sql.Tx) error) error {
	codec, ok := t.j.codecs[entity]
	if !ok {
		return fmt.Errorf("%w: %q", ErrUnknownEntity, entity)
	}

	before, existed, err := codec.Snapshot(ctx, t.tx, id)
	if err != nil {
		return fmt.Errorf("journal: snapshot %s/%s before: %w", entity, id, err)
	}
	if err := apply(ctx, t.tx); err != nil {
		return fmt.Errorf("journal: apply %s/%s: %w", entity, id, err)
	}
	after, exists, err := codec.Snapshot(ctx, t.tx, id)
	if err != nil {
		return fmt.Errorf("journal: snapshot %s/%s after: %w", entity, id, err)
	}

	if existed == exists && bytes.Equal(before, after) {
		return nil // no-op: nothing to journal
	}

	op := "put"
	if !exists {
		op = "del"
	}
	if !existed {
		before = nil
	}
	if !exists {
		after = nil
	}

	t.seq++
	if _, err := t.tx.ExecContext(ctx,
		`INSERT INTO journal (revision_id, seq, op, entity, entity_id, before_json, after_json)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		t.id, t.seq, op, entity, id, nullStr(before), nullStr(after),
	); err != nil {
		return fmt.Errorf("journal: append %s/%s: %w", entity, id, err)
	}
	return nil
}

// appendRaw writes a journal row with pre-computed images (used by Revert,
// which mirrors existing entries instead of re-snapshotting).
func (t *Tx) appendRaw(ctx context.Context, op, entity, id string, before, after []byte) error {
	t.seq++
	_, err := t.tx.ExecContext(ctx,
		`INSERT INTO journal (revision_id, seq, op, entity, entity_id, before_json, after_json)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		t.id, t.seq, op, entity, id, nullStr(before), nullStr(after))
	return err
}

func nullStr(b []byte) any {
	if b == nil {
		return nil
	}
	return string(b)
}
