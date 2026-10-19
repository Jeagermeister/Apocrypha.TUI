// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package journal

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"sync"
	"testing"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/store/db"
)

// ---- synthetic test entity -------------------------------------------------

type note struct {
	ID   string `json:"id"`
	Body string `json:"body"`
}

// notesCodec journals the test-local `notes` table. The table is created by the
// test harness (not by migrations) because it exists only for these tests.
type notesCodec struct{}

func (notesCodec) Entity() string { return "note" }

func (notesCodec) Snapshot(ctx context.Context, tx *sql.Tx, id string) ([]byte, bool, error) {
	var n note
	err := tx.QueryRowContext(ctx, `SELECT id, body FROM notes WHERE id = ?`, id).Scan(&n.ID, &n.Body)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	data, err := json.Marshal(n)
	return data, true, err
}

func (notesCodec) Restore(ctx context.Context, tx *sql.Tx, id string, data []byte) error {
	if data == nil {
		_, err := tx.ExecContext(ctx, `DELETE FROM notes WHERE id = ?`, id)
		return err
	}
	var n note
	if err := json.Unmarshal(data, &n); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx,
		`INSERT INTO notes (id, body) VALUES (?, ?)
		 ON CONFLICT(id) DO UPDATE SET body = excluded.body`, n.ID, n.Body)
	return err
}

// ---- harness ---------------------------------------------------------------

func setup(t *testing.T) (*Journal, *db.DB) {
	t.Helper()
	ctx := context.Background()
	d, err := db.Open(ctx, filepath.Join(t.TempDir(), "journal.db"))
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	t.Cleanup(func() { _ = d.Close() })
	if _, err := d.SQL().ExecContext(ctx,
		`CREATE TABLE notes (id TEXT PRIMARY KEY, body TEXT NOT NULL)`); err != nil {
		t.Fatalf("create notes: %v", err)
	}
	j, err := New(d.SQL(), notesCodec{})
	if err != nil {
		t.Fatalf("journal.New: %v", err)
	}
	return j, d
}

// helpers operating OUTSIDE revisions (direct reads for assertions)

func readNote(t *testing.T, d *db.DB, id string) (note, bool) {
	t.Helper()
	var n note
	err := d.SQL().QueryRow(`SELECT id, body FROM notes WHERE id = ?`, id).Scan(&n.ID, &n.Body)
	if errors.Is(err, sql.ErrNoRows) {
		return note{}, false
	}
	if err != nil {
		t.Fatalf("readNote: %v", err)
	}
	return n, true
}

func putNote(n note) func(context.Context, *sql.Tx) error {
	return func(ctx context.Context, t *sql.Tx) error {
		_, err := t.ExecContext(ctx,
			`INSERT INTO notes (id, body) VALUES (?, ?)
			 ON CONFLICT(id) DO UPDATE SET body = excluded.body`, n.ID, n.Body)
		return err
	}
}

func delNote(id string) func(context.Context, *sql.Tx) error {
	return func(ctx context.Context, tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `DELETE FROM notes WHERE id = ?`, id)
		return err
	}
}

func create(j *Journal, t *testing.T, label string, n note) int64 {
	t.Helper()
	rev, err := j.Revise(context.Background(), label, func(tx *Tx) error {
		return tx.Mutate(context.Background(), "note", n.ID, putNote(n))
	})
	if err != nil {
		t.Fatalf("Revise(%s): %v", label, err)
	}
	return rev
}

// ---- tests -----------------------------------------------------------------

// TestListRevisionsCounts — the CHANGES column data: total journal rows plus
// the added (before NULL) / removed (after NULL) split.
func TestListRevisionsCounts(t *testing.T) {
	ctx := context.Background()
	j, _ := setup(t)

	r1 := create(j, t, "add two", note{ID: "n1", Body: "a"})
	// Second revision: update n1, insert n2, delete n1 later? No — delete the
	// pre-existing n1 AFTER updating it is still one del row; use n2 created
	// here plus a delete of n1, and drop a silently-unchanged no-op.
	if _, err := j.Revise(ctx, "mix", func(tx *Tx) error {
		if err := tx.Mutate(ctx, "note", "n1", putNote(note{ID: "n1", Body: "b"})); err != nil {
			return err
		}
		if err := tx.Mutate(ctx, "note", "n2", putNote(note{ID: "n2", Body: "x"})); err != nil {
			return err
		}
		if err := tx.Mutate(ctx, "note", "n1", delNote("n1")); err != nil {
			return err
		}
		// No-op: deleting a row that never existed journals nothing.
		return tx.Mutate(ctx, "note", "n-missing", delNote("n-missing"))
	}); err != nil {
		t.Fatal(err)
	}

	revs, err := j.ListRevisions(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(revs) != 2 {
		t.Fatalf("revisions = %d, want 2", len(revs))
	}
	// r1: one insert → 1 entry, 1 added, 0 removed.
	if revs[0].ID != r1 || revs[0].Entries != 1 || revs[0].Added != 1 || revs[0].Removed != 0 {
		t.Errorf("r1 counts = %d/%d/%d, want 1/1/0", revs[0].Entries, revs[0].Added, revs[0].Removed)
	}
	// r2: update + insert + delete (the no-op journals nothing) → 3 entries,
	// 1 added, 1 removed.
	if revs[1].Entries != 3 || revs[1].Added != 1 || revs[1].Removed != 1 {
		t.Errorf("r2 counts = %d/%d/%d, want 3/1/1", revs[1].Entries, revs[1].Added, revs[1].Removed)
	}
}

func TestReviseCreateJournalsPut(t *testing.T) {
	ctx := context.Background()
	j, d := setup(t)

	rev := create(j, t, "add shopping list", note{ID: "n1", Body: "milk"})

	revs, err := j.ListRevisions(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(revs) != 1 || revs[0].ID != rev || revs[0].Label != "add shopping list" {
		t.Fatalf("revisions = %+v, want one r%d 'add shopping list'", revs, rev)
	}
	if revs[0].CreatedAt.IsZero() {
		t.Error("CreatedAt not parsed")
	}

	entries, err := j.Diff(ctx, 0, rev)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("entries = %d, want 1", len(entries))
	}
	e := entries[0]
	if e.Op != "put" || e.Entity != "note" || e.EntityID != "n1" || e.Before != nil {
		t.Errorf("entry = %+v, want put note/n1 before=nil", e)
	}
	var after note
	if err := json.Unmarshal(e.After, &after); err != nil || after.Body != "milk" {
		t.Errorf("after image = %s (%v)", e.After, err)
	}
	if got, ok := readNote(t, d, "n1"); !ok || got.Body != "milk" {
		t.Errorf("state = %+v/%v, want milk", got, ok)
	}
}

func TestMutateUpdateAndDeleteImages(t *testing.T) {
	ctx := context.Background()
	j, d := setup(t)

	r1 := create(j, t, "create", note{ID: "n1", Body: "v1"})
	_, err := j.Revise(ctx, "update", func(tx *Tx) error {
		return tx.Mutate(ctx, "note", "n1", putNote(note{ID: "n1", Body: "v2"}))
	})
	if err != nil {
		t.Fatal(err)
	}
	r3, err := j.Revise(ctx, "delete", func(tx *Tx) error {
		return tx.Mutate(ctx, "note", "n1", delNote("n1"))
	})
	if err != nil {
		t.Fatal(err)
	}

	entries, err := j.Diff(ctx, r1, r3)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("entries in (r%d, r%d] = %d, want 2", r1, r3, len(entries))
	}
	upd, del := entries[0], entries[1]
	if upd.Op != "put" || string(upd.Before) == "" || !contains(upd.After, "v2") || !contains(upd.Before, "v1") {
		t.Errorf("update entry wrong: %+v", upd)
	}
	if del.Op != "del" || del.After != nil || !contains(del.Before, "v2") {
		t.Errorf("delete entry wrong: %+v", del)
	}
	if _, ok := readNote(t, d, "n1"); ok {
		t.Error("note should be gone from state")
	}
}

func TestMutateNoopIsNotJournaled(t *testing.T) {
	ctx := context.Background()
	j, _ := setup(t)

	r1 := create(j, t, "create", note{ID: "n1", Body: "same"})
	r2, err := j.Revise(ctx, "noop", func(tx *Tx) error {
		return tx.Mutate(ctx, "note", "n1", putNote(note{ID: "n1", Body: "same"}))
	})
	if err != nil {
		t.Fatal(err)
	}
	entries, err := j.Diff(ctx, r1, r2)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Errorf("noop produced %d entries, want 0", len(entries))
	}
}

func TestReviseRollsBackOnError(t *testing.T) {
	ctx := context.Background()
	j, d := setup(t)
	create(j, t, "create", note{ID: "n1", Body: "keep"})

	boom := errors.New("boom")
	_, err := j.Revise(ctx, "broken", func(tx *Tx) error {
		if err := tx.Mutate(ctx, "note", "n1", putNote(note{ID: "n1", Body: "mutated"})); err != nil {
			return err
		}
		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v, want wrapped boom", err)
	}
	if got, _ := readNote(t, d, "n1"); got.Body != "keep" {
		t.Errorf("state mutated despite rollback: %+v", got)
	}
	revs, _ := j.ListRevisions(ctx)
	if len(revs) != 1 {
		t.Errorf("rollback left %d revisions, want 1", len(revs))
	}
}

func TestMutateUnknownEntity(t *testing.T) {
	ctx := context.Background()
	j, _ := setup(t)
	_, err := j.Revise(ctx, "bad", func(tx *Tx) error {
		return tx.Mutate(ctx, "loadout", "x", func(context.Context, *sql.Tx) error { return nil })
	})
	if !errors.Is(err, ErrUnknownEntity) {
		t.Fatalf("err = %v, want ErrUnknownEntity", err)
	}
}

func TestDiffValidation(t *testing.T) {
	ctx := context.Background()
	j, _ := setup(t)
	r1 := create(j, t, "a", note{ID: "n1", Body: "a"})

	if _, err := j.Diff(ctx, r1, r1); err == nil {
		t.Error("from==to must error")
	}
	if _, err := j.Diff(ctx, r1+100, r1+200); err == nil {
		t.Error("unknown revisions must error")
	}
	if _, err := j.Diff(ctx, -1, r1); err == nil {
		t.Error("negative range must error")
	}
}

func TestRevertUpdateRestoresOldState(t *testing.T) {
	ctx := context.Background()
	j, d := setup(t)

	r1 := create(j, t, "create", note{ID: "n1", Body: "v1"})
	_, err := j.Revise(ctx, "update", func(tx *Tx) error {
		return tx.Mutate(ctx, "note", "n1", putNote(note{ID: "n1", Body: "v2"}))
	})
	if err != nil {
		t.Fatal(err)
	}

	r3, err := j.Revert(ctx, r1)
	if err != nil {
		t.Fatalf("Revert: %v", err)
	}
	if r3 <= r1+1 {
		t.Errorf("revert revision id = %d, want a NEW revision after r2", r3)
	}
	if got, ok := readNote(t, d, "n1"); !ok || got.Body != "v1" {
		t.Errorf("state after revert = %+v/%v, want v1", got, ok)
	}
	revs, _ := j.ListRevisions(ctx)
	if len(revs) != 3 || revs[2].Label != fmt.Sprintf("revert to r%d", r1) {
		t.Errorf("history = %+v, want third revision labeled 'revert to r%d'", revs, r1)
	}
	// The revert itself is journaled (mirror entry) so it shows in diffs:
	// window (r1, r3] = the update (r2) + the revert's mirror row (r3).
	entries, err := j.Diff(ctx, r1, r3)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("entries across update+revert = %d, want 2", len(entries))
	}
}

func TestRevertCreateDeletesAndRevertDeleteRecreates(t *testing.T) {
	ctx := context.Background()
	j, d := setup(t)

	create(j, t, "create", note{ID: "n1", Body: "v1"})
	if _, err := j.Revert(ctx, 0); err != nil {
		t.Fatalf("revert-to-zero: %v", err)
	}
	if _, ok := readNote(t, d, "n1"); ok {
		t.Fatal("revert-to-zero must delete entities created after r0")
	}

	// Recreate, delete via revision, then revert the deletion.
	create(j, t, "recreate", note{ID: "n1", Body: "v3"})
	r4, err := j.Revise(ctx, "delete", func(tx *Tx) error {
		return tx.Mutate(ctx, "note", "n1", delNote("n1"))
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := j.Revert(ctx, r4-1); err != nil { // undo r4 only
		t.Fatalf("revert delete: %v", err)
	}
	if got, ok := readNote(t, d, "n1"); !ok || got.Body != "v3" {
		t.Errorf("after reverting delete: %+v/%v, want v3 recreated", got, ok)
	}
}

func TestRevertInterleavedEntities(t *testing.T) {
	ctx := context.Background()
	j, d := setup(t)

	// r1: create a,b — r2: update a, create c — r3: delete b — r4: update a again
	create(j, t, "r1a", note{ID: "a", Body: "a1"})
	if _, err := j.Revise(ctx, "r1b", func(tx *Tx) error {
		return tx.Mutate(ctx, "note", "b", putNote(note{ID: "b", Body: "b1"}))
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := j.Revise(ctx, "r2", func(tx *Tx) error {
		if err := tx.Mutate(ctx, "note", "a", putNote(note{ID: "a", Body: "a2"})); err != nil {
			return err
		}
		return tx.Mutate(ctx, "note", "c", putNote(note{ID: "c", Body: "c1"}))
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := j.Revise(ctx, "r3", func(tx *Tx) error {
		return tx.Mutate(ctx, "note", "b", delNote("b"))
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := j.Revise(ctx, "r4", func(tx *Tx) error {
		return tx.Mutate(ctx, "note", "a", putNote(note{ID: "a", Body: "a3"}))
	}); err != nil {
		t.Fatal(err)
	}

	if _, err := j.Revert(ctx, 0); err != nil {
		t.Fatalf("revert everything: %v", err)
	}
	for _, id := range []string{"a", "b", "c"} {
		if _, ok := readNote(t, d, id); ok {
			t.Errorf("entity %q survived full revert", id)
		}
	}
	var n int
	if err := d.SQL().QueryRow(`SELECT COUNT(*) FROM notes`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Errorf("notes rows = %d after full revert, want 0", n)
	}
}

func TestRevertOfRevert(t *testing.T) {
	ctx := context.Background()
	j, d := setup(t)

	r1 := create(j, t, "create", note{ID: "n1", Body: "v1"})
	r2, err := j.Revise(ctx, "update", func(tx *Tx) error {
		return tx.Mutate(ctx, "note", "n1", putNote(note{ID: "n1", Body: "v2"}))
	})
	if err != nil {
		t.Fatal(err)
	}
	r3, err := j.Revert(ctx, r1) // back to v1
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := readNote(t, d, "n1"); got.Body != "v1" {
		t.Fatalf("after revert: %+v", got)
	}
	// Revert the revert → back to v2.
	if _, err := j.Revert(ctx, r2); err != nil {
		t.Fatalf("revert-of-revert: %v", err)
	}
	if got, _ := readNote(t, d, "n1"); got.Body != "v2" {
		t.Errorf("after revert-of-revert: %+v, want v2", got)
	}
	_ = r3
}

func TestRevertNothingToDo(t *testing.T) {
	ctx := context.Background()
	j, _ := setup(t)
	r1 := create(j, t, "create", note{ID: "n1", Body: "v1"})

	head, err := j.Revert(ctx, r1)
	if err != nil {
		t.Fatal(err)
	}
	if head != r1 {
		t.Errorf("Revert(head) = %d, want %d (no new revision)", head, r1)
	}
	revs, _ := j.ListRevisions(ctx)
	if len(revs) != 1 {
		t.Errorf("revisions = %d, want 1 (no empty revert revision)", len(revs))
	}
}

func TestRevertUnknownRevision(t *testing.T) {
	ctx := context.Background()
	j, _ := setup(t)
	create(j, t, "create", note{ID: "n1", Body: "v1"})
	if _, err := j.Revert(ctx, 999); !errors.Is(err, ErrNoSuchRevision) {
		t.Errorf("err = %v, want ErrNoSuchRevision", err)
	}
	if _, err := j.Revert(ctx, -1); err == nil {
		t.Error("negative target must error")
	}
}

func TestHead(t *testing.T) {
	ctx := context.Background()
	j, _ := setup(t)
	if head, err := j.Head(ctx); err != nil || head != 0 {
		t.Errorf("empty head = %d/%v, want 0", head, err)
	}
	r1 := create(j, t, "a", note{ID: "a", Body: "a"})
	if head, err := j.Head(ctx); err != nil || head != r1 {
		t.Errorf("head = %d/%v, want %d", head, err, r1)
	}
}

func TestConcurrentRevisions(t *testing.T) {
	ctx := context.Background()
	j, d := setup(t)

	const n = 10
	var wg sync.WaitGroup
	errs := make(chan error, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, err := j.Revise(ctx, fmt.Sprintf("concurrent-%d", i), func(tx *Tx) error {
				note := note{ID: fmt.Sprintf("n%d", i), Body: "x"}
				return tx.Mutate(ctx, "note", note.ID, putNote(note))
			})
			if err != nil {
				errs <- err
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Errorf("concurrent revise: %v", err)
	}

	revs, err := j.ListRevisions(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(revs) != n {
		t.Errorf("revisions = %d, want %d", len(revs), n)
	}
	entries, err := j.Diff(ctx, 0, int64(n))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != n {
		t.Errorf("journal entries = %d, want %d", len(entries), n)
	}
	var notes int
	if err := d.SQL().QueryRow(`SELECT COUNT(*) FROM notes`).Scan(&notes); err != nil {
		t.Fatal(err)
	}
	if notes != n {
		t.Errorf("notes = %d, want %d", notes, n)
	}
}

func TestNewRejectsDuplicateCodecs(t *testing.T) {
	_, d := setup(t)
	if _, err := New(d.SQL(), notesCodec{}, notesCodec{}); err == nil {
		t.Error("duplicate codecs must error")
	}
	if _, err := New(nil); err == nil {
		t.Error("nil db must error")
	}
}

func contains(b []byte, s string) bool {
	return bytes.Contains(b, []byte(s))
}
