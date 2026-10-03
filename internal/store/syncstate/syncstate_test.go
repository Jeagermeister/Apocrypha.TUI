// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package syncstate

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/store/db"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/store/diskstate"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/store/journal"
)

func openDB(t *testing.T) *db.DB {
	t.Helper()
	d, err := db.Open(context.Background(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	t.Cleanup(func() { _ = d.Close() })
	return d
}

func TestGetUnknownInstallation(t *testing.T) {
	ctx := context.Background()
	s := New(openDB(t).SQL())
	st, err := s.Get(ctx, 42)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if st.LastSyncedLoadoutID != nil || st.SwitchInProgressLoadoutID != nil ||
		st.LastSyncedTx != 0 || st.LastScannedTx != 0 {
		t.Errorf("unknown installation must yield the zero State: %+v", st)
	}
}

func TestMarkSwitchAndCommitClears(t *testing.T) {
	ctx := context.Background()
	d := openDB(t)
	s := New(d.SQL())

	// marker set in its own tx, visible immediately (crash between here and
	// the commit MUST leave it set — that is the recovery signal)
	if err := s.MarkSwitchInProgress(ctx, 1, 7); err != nil {
		t.Fatalf("MarkSwitchInProgress: %v", err)
	}
	st, err := s.Get(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if st.SwitchInProgressLoadoutID == nil || *st.SwitchInProgressLoadoutID != 7 {
		t.Fatalf("marker = %+v, want 7", st.SwitchInProgressLoadoutID)
	}

	// CommitSync inside a journal revision clears the marker and stamps
	// last-synced + applied snapshot atomically (MAIN:529-547)
	j, err := journal.New(d.SQL(), OverrideCodec())
	if err != nil {
		t.Fatal(err)
	}
	applied := []diskstate.Row{
		{Path: "a.txt", SHA256: "aa", Size: 1, MtimeNs: 10},
		{Path: "b/c.txt", SHA256: "bb", Size: 2, MtimeNs: 20},
	}
	rev, err := j.Revise(ctx, "test commit", func(tx *journal.Tx) error {
		return s.CommitSync(ctx, tx.SQL(), 1, 7, tx.ID(), applied)
	})
	if err != nil {
		t.Fatalf("Revise+CommitSync: %v", err)
	}
	st, err = s.Get(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if st.SwitchInProgressLoadoutID != nil {
		t.Errorf("marker must be cleared by the commit: %+v", st.SwitchInProgressLoadoutID)
	}
	if st.LastSyncedLoadoutID == nil || *st.LastSyncedLoadoutID != 7 {
		t.Errorf("last synced = %+v, want 7", st.LastSyncedLoadoutID)
	}
	if st.LastSyncedTx != rev || st.LastScannedTx != rev {
		t.Errorf("tx stamps = %d/%d, want revision %d", st.LastSyncedTx, st.LastScannedTx, rev)
	}
	rows, err := s.LoadApplied(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || rows[0].Path != "a.txt" || rows[1].SHA256 != "bb" || rows[0].ScannedRev != rev {
		t.Errorf("applied roundtrip = %+v", rows)
	}

	// reset mode: loadoutID 0 retracts last-synced to NULL (MAIN:767-771)
	if _, err := j.Revise(ctx, "reset", func(tx *journal.Tx) error {
		return s.CommitSync(ctx, tx.SQL(), 1, 0, tx.ID(), nil)
	}); err != nil {
		t.Fatal(err)
	}
	st, _ = s.Get(ctx, 1)
	if st.LastSyncedLoadoutID != nil {
		t.Errorf("reset must retract last-synced: %+v", st.LastSyncedLoadoutID)
	}
	rows, _ = s.LoadApplied(ctx, 1)
	if len(rows) != 0 {
		t.Errorf("reset must clear the applied snapshot: %+v", rows)
	}
}

func TestClearSwitchMarker(t *testing.T) {
	ctx := context.Background()
	s := New(openDB(t).SQL())
	if err := s.MarkSwitchInProgress(ctx, 1, 9); err != nil {
		t.Fatal(err)
	}
	if err := s.ClearSwitchMarker(ctx, 1); err != nil {
		t.Fatal(err)
	}
	st, _ := s.Get(ctx, 1)
	if st.SwitchInProgressLoadoutID != nil {
		t.Errorf("marker not cleared: %+v", st.SwitchInProgressLoadoutID)
	}
	// clearing on a fresh installation must not fail (upsert)
	if err := s.ClearSwitchMarker(ctx, 2); err != nil {
		t.Errorf("clear on unknown installation: %v", err)
	}
}

func TestOverrideCRUD(t *testing.T) {
	ctx := context.Background()
	d := openDB(t)
	s := New(d.SQL())

	ov := Override{LoadoutID: 3, Path: "cfg.ini", Kind: KindOverride, SHA256: "cc", Size: 5, CreatedRev: 2}
	tx, err := d.SQL().BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.PutOverride(ctx, tx, ov); err != nil {
		t.Fatal(err)
	}
	// upsert: same PK updates in place
	ov.SHA256, ov.Size, ov.CreatedRev = "dd", 6, 4
	if err := s.PutOverride(ctx, tx, ov); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}

	got, exists, err := s.GetOverride(ctx, nil, 3, "cfg.ini") // nil tx → db read
	if err != nil || !exists {
		t.Fatalf("GetOverride = %v, %v", exists, err)
	}
	if got.SHA256 != "dd" || got.Size != 6 || got.CreatedRev != 4 || got.Kind != KindOverride {
		t.Errorf("upsert lost fields: %+v", got)
	}
	_, exists, err = s.GetOverride(ctx, nil, 3, "absent")
	if err != nil || exists {
		t.Errorf("absent override: exists = %v, err = %v", exists, err)
	}

	// reified delete row + isolation across loadouts
	tx, _ = d.SQL().BeginTx(ctx, nil)
	if err := s.PutOverride(ctx, tx, Override{LoadoutID: 4, Path: "gone.esp", Kind: KindReifiedDelete, Reason: "Reified delete"}); err != nil {
		t.Fatal(err)
	}
	_ = tx.Commit()
	l3, err := s.ListOverrides(ctx, 3)
	if err != nil {
		t.Fatal(err)
	}
	l4, _ := s.ListOverrides(ctx, 4)
	if len(l3) != 1 || l3[0].Path != "cfg.ini" || len(l4) != 1 || l4[0].Kind != KindReifiedDelete {
		t.Errorf("list/isolation: l3=%+v l4=%+v", l3, l4)
	}

	tx, _ = d.SQL().BeginTx(ctx, nil)
	if err := s.DeleteOverride(ctx, tx, 3, "cfg.ini"); err != nil {
		t.Fatal(err)
	}
	_ = tx.Commit()
	l3, _ = s.ListOverrides(ctx, 3)
	if len(l3) != 0 {
		t.Errorf("after delete: %+v", l3)
	}
}

func TestOverrideCodec(t *testing.T) {
	ctx := context.Background()
	d := openDB(t)
	s := New(d.SQL())
	j, err := journal.New(d.SQL(), OverrideCodec())
	if err != nil {
		t.Fatal(err)
	}
	c := OverrideCodec()
	if c.Entity() != OverrideEntity {
		t.Errorf("Entity = %q, want %q", c.Entity(), OverrideEntity)
	}

	// the executor's exact mutation pattern: Mutate(put) inside a revision
	id := OverrideID(5, "Data/plugin.esp")
	rev, err := j.Revise(ctx, "ingest", func(tx *journal.Tx) error {
		return tx.Mutate(ctx, OverrideEntity, id, func(ctx context.Context, sqlTx *sql.Tx) error {
			return s.PutOverride(ctx, sqlTx, Override{
				LoadoutID: 5, Path: "Data/plugin.esp", Kind: KindOverride,
				SHA256: "ee", Size: 9, CreatedRev: 11,
			})
		})
	})
	if err != nil {
		t.Fatalf("Revise+Mutate: %v", err)
	}
	if rev == 0 {
		t.Error("revision id must be assigned")
	}

	// snapshot sees the row; an unknown id snapshots as absent
	tx, _ := d.SQL().BeginTx(ctx, nil)
	img, exists, err := c.Snapshot(ctx, tx, id)
	if err != nil || !exists || len(img) == 0 {
		t.Fatalf("Snapshot = %q, %v, %v", img, exists, err)
	}
	_, exists, err = c.Snapshot(ctx, tx, OverrideID(5, "nope"))
	if err != nil || exists {
		t.Errorf("absent snapshot: %v, %v", exists, err)
	}
	// restore(nil) deletes; restore(img) puts back
	if err := c.Restore(ctx, tx, id, nil); err != nil {
		t.Fatal(err)
	}
	if _, exists, _ = c.Snapshot(ctx, tx, id); exists {
		t.Error("Restore(nil) must delete the row")
	}
	if err := c.Restore(ctx, tx, id, img); err != nil {
		t.Fatal(err)
	}
	img2, exists, _ := c.Snapshot(ctx, tx, id)
	if !exists || string(img2) != string(img) {
		t.Errorf("Restore(img) roundtrip: %q vs %q", img2, img)
	}
	_ = tx.Rollback()

	// malformed ids must error, not panic
	if _, _, err := c.Snapshot(ctx, tx, "no-colon"); err == nil {
		t.Error("malformed id must error")
	}
}
