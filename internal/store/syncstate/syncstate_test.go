// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package syncstate

import (
	"context"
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
	j, err := journal.New(d.SQL())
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

func TestRollbackAppliedAfter(t *testing.T) {
	// The revert companion, pinned: CommitSync re-stamps EVERY row with the
	// commit revision, so reverting to any past revision drops the whole
	// applied snapshot (wipe-and-reconverge, documented on
	// RollbackAppliedAfter; Services.RevertJournal). The next scan+apply
	// rebuilds it; nothing is deleted from disk by the rollback itself.
	ctx := context.Background()
	d := openDB(t)
	s := New(d.SQL())
	j, err := journal.New(d.SQL())
	if err != nil {
		t.Fatal(err)
	}
	// rev 1: applied {old.txt}; rev 2: applied {old.txt, new.txt}
	rev1, err := j.Revise(ctx, "apply 1", func(tx *journal.Tx) error {
		return s.CommitSync(ctx, tx.SQL(), 1, 5, tx.ID(), []diskstate.Row{
			{Path: "old.txt", SHA256: "aa", Size: 1, MtimeNs: 10},
		})
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := j.Revise(ctx, "apply 2", func(tx *journal.Tx) error {
		return s.CommitSync(ctx, tx.SQL(), 1, 5, tx.ID(), []diskstate.Row{
			{Path: "old.txt", SHA256: "aa", Size: 1, MtimeNs: 10},
			{Path: "new.txt", SHA256: "bb", Size: 2, MtimeNs: 20},
		})
	}); err != nil {
		t.Fatal(err)
	}
	n, err := s.RollbackAppliedAfter(ctx, 1, rev1)
	if err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		// CommitSync replaces wholesale and stamps EVERY row with the commit
		// rev — so both rows carry rev2 > rev1 and both drop. The next scan
		// + apply restores the accurate snapshot (convergence documented on
		// RollbackAppliedAfter).
		t.Errorf("rolled back %d rows, want 2 (rev2 rewrote the whole snapshot)", n)
	}
	rows, _ := s.LoadApplied(ctx, 1)
	if len(rows) != 0 {
		t.Errorf("applied after rollback = %+v, want empty", rows)
	}
	// rolling back with rev = head drops nothing new
	n, err = s.RollbackAppliedAfter(ctx, 1, rev1+100)
	if err != nil || n != 0 {
		t.Errorf("no-op rollback = %d, %v", n, err)
	}
}
