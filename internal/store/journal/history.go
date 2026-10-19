// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package journal

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// Revision is a committed revision header. Entries/Added/Removed are the
// journal-row counts the revisions list renders as its CHANGES column:
// Added = rows whose entity did not exist before, Removed = rows whose entity
// no longer exists after (the wireframe's `+A −R` summary).
type Revision struct {
	ID        int64
	Label     string
	CreatedAt time.Time
	Entries   int
	Added     int
	Removed   int
}

// Entry is one journal row: a single entity change within a revision.
type Entry struct {
	RevID    int64
	Seq      int
	Op       string // "put" | "del"
	Entity   string
	EntityID string
	Before   []byte // nil ⇒ did not exist before
	After    []byte // nil ⇒ does not exist after
}

// ListRevisions returns all revisions in ascending id order (oldest first).
// The UI presents them reversed (newest first, like the C# revisions page —
// spec: Analysis 03 §Revisions).
func (j *Journal) ListRevisions(ctx context.Context) ([]Revision, error) {
	rows, err := j.db.QueryContext(ctx,
		`SELECT id, label, created_at,
		        (SELECT COUNT(*) FROM journal j WHERE j.revision_id = r.id),
		        (SELECT COUNT(*) FROM journal j WHERE j.revision_id = r.id AND j.before_json IS NULL),
		        (SELECT COUNT(*) FROM journal j WHERE j.revision_id = r.id AND j.after_json IS NULL)
		   FROM revisions r ORDER BY id ASC`)
	if err != nil {
		return nil, fmt.Errorf("journal: list revisions: %w", err)
	}
	defer rows.Close()

	var out []Revision
	for rows.Next() {
		var r Revision
		var createdAt string
		if err := rows.Scan(&r.ID, &r.Label, &createdAt, &r.Entries, &r.Added, &r.Removed); err != nil {
			return nil, fmt.Errorf("journal: scan revision: %w", err)
		}
		if r.CreatedAt, err = time.Parse(time.RFC3339Nano, createdAt); err != nil {
			// Tolerate second-granularity stamps from hand-written rows.
			if r.CreatedAt, err = time.Parse(time.RFC3339, createdAt); err != nil {
				return nil, fmt.Errorf("journal: revision %d timestamp %q: %w", r.ID, createdAt, err)
			}
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// Head returns the newest revision id, or 0 when history is empty.
func (j *Journal) Head(ctx context.Context) (int64, error) {
	var head sql.NullInt64
	if err := j.db.QueryRowContext(ctx,
		`SELECT MAX(id) FROM revisions`).Scan(&head); err != nil {
		return 0, fmt.Errorf("journal: head: %w", err)
	}
	return head.Int64, nil
}

// Diff returns journal entries with fromRev < revision_id <= toRev in
// (revision, seq) order. fromRev=0 means "from the beginning". Errors on an
// inverted range or unknown non-zero revision ids.
func (j *Journal) Diff(ctx context.Context, fromRev, toRev int64) ([]Entry, error) {
	if fromRev < 0 || toRev < 0 || fromRev >= toRev {
		return nil, fmt.Errorf("journal: invalid diff range (%d, %d]", fromRev, toRev)
	}
	for _, id := range []int64{fromRev, toRev} {
		if id != 0 {
			if err := j.requireRevision(ctx, id); err != nil {
				return nil, err
			}
		}
	}

	rows, err := j.db.QueryContext(ctx,
		`SELECT revision_id, seq, op, entity, entity_id, before_json, after_json
		   FROM journal
		  WHERE revision_id > ? AND revision_id <= ?
		  ORDER BY revision_id ASC, seq ASC`, fromRev, toRev)
	if err != nil {
		return nil, fmt.Errorf("journal: diff query: %w", err)
	}
	defer rows.Close()

	var out []Entry
	for rows.Next() {
		var e Entry
		var before, after sql.NullString
		if err := rows.Scan(&e.RevID, &e.Seq, &e.Op, &e.Entity, &e.EntityID, &before, &after); err != nil {
			return nil, fmt.Errorf("journal: diff scan: %w", err)
		}
		if before.Valid {
			e.Before = []byte(before.String)
		}
		if after.Valid {
			e.After = []byte(after.String)
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// Revert inverse-applies every entry after toRevID (newest first) inside a
// NEW revision labeled "revert to r<id>". History stays linear: the revert is
// recorded like any other change and can itself be reverted.
//
// toRevID=0 reverts the entire history (restores the empty state). When there
// is nothing to undo (toRevID is head), no revision is created and the head id
// is returned.
func (j *Journal) Revert(ctx context.Context, toRevID int64) (int64, error) {
	if toRevID < 0 {
		return 0, fmt.Errorf("journal: invalid revert target %d", toRevID)
	}
	if toRevID != 0 {
		if err := j.requireRevision(ctx, toRevID); err != nil {
			return 0, err
		}
	}

	head, err := j.Head(ctx)
	if err != nil {
		return 0, err
	}
	if toRevID >= head {
		return head, nil // nothing to undo — no empty revision noise
	}

	// The undo set is read INSIDE the write transaction: a writer landing
	// between a separate SELECT and the revision would be missed while the
	// revert still claimed to restore toRevID (P2-7).
	return j.Revise(ctx, fmt.Sprintf("revert to r%d", toRevID), func(tx *Tx) error {
		// Entries to undo, newest first.
		rows, err := tx.SQL().QueryContext(ctx,
			`SELECT revision_id, seq, op, entity, entity_id, before_json, after_json
			   FROM journal
			  WHERE revision_id > ?
			  ORDER BY revision_id DESC, seq DESC`, toRevID)
		if err != nil {
			return fmt.Errorf("journal: revert query: %w", err)
		}
		var undo []Entry
		for rows.Next() {
			var e Entry
			var before, after sql.NullString
			if err := rows.Scan(&e.RevID, &e.Seq, &e.Op, &e.Entity, &e.EntityID, &before, &after); err != nil {
				rows.Close()
				return fmt.Errorf("journal: revert scan: %w", err)
			}
			if before.Valid {
				e.Before = []byte(before.String)
			}
			if after.Valid {
				e.After = []byte(after.String)
			}
			undo = append(undo, e)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return fmt.Errorf("journal: revert iterate: %w", err)
		}
		rows.Close()

		for _, e := range undo {
			codec, ok := j.codecs[e.Entity]
			if !ok {
				return fmt.Errorf("%w: %q (needed to revert r%d)", ErrUnknownEntity, e.Entity, e.RevID)
			}
			// Restore the before-image; nil means the entity did not exist
			// and must be deleted again.
			if err := codec.Restore(ctx, tx.tx, e.EntityID, e.Before); err != nil {
				return fmt.Errorf("restore %s/%s: %w", e.Entity, e.EntityID, err)
			}
			// Mirror the entry: state went from e.After back to e.Before.
			op := "put"
			if e.Before == nil {
				op = "del"
			}
			if err := tx.appendRaw(ctx, op, e.Entity, e.EntityID, e.After, e.Before); err != nil {
				return fmt.Errorf("mirror %s/%s: %w", e.Entity, e.EntityID, err)
			}
		}
		return nil
	})
}

func (j *Journal) requireRevision(ctx context.Context, id int64) error {
	var n int
	if err := j.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM revisions WHERE id = ?`, id).Scan(&n); err != nil {
		return fmt.Errorf("journal: check revision %d: %w", id, err)
	}
	if n == 0 {
		return fmt.Errorf("%w: %d", ErrNoSuchRevision, id)
	}
	return nil
}
