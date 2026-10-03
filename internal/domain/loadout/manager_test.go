// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package loadout

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/domain/game"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/store/cas"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/store/db"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/store/diskstate"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/store/journal"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/store/syncstate"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/sync/executor"
)

type hookLog struct {
	synced  []int64
	reset   []int64
	gcCalls int
}

func newTestManager(t *testing.T) (*Manager, *hookLog, *db.DB) {
	t.Helper()
	ctx := context.Background()
	d, err := db.Open(ctx, filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })
	j, err := journal.New(d.SQL(), Codecs()...)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.SQL().ExecContext(ctx,
		`INSERT INTO games (id, nexus_game_id, display_name, store_json, module)
		 VALUES ('Test.Game', 0, 'Test Game', '{}', 'generic')`); err != nil {
		t.Fatal(err)
	}
	if _, err := d.SQL().ExecContext(ctx,
		`INSERT INTO installations (id, game_id, store, store_id, name, path, managed_at)
		 VALUES (1, 'Test.Game', 'steam', '123', 'Test Game', '/games/test', '2026-01-01T00:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	log := &hookLog{}
	m := &Manager{
		Store:     NewStore(d.SQL(), j),
		Games:     game.NewRepo(d.SQL()),
		SyncState: syncstate.New(d.SQL()),
		DiskState: diskstate.New(d.SQL()),
		Hooks: SyncHooks{
			Sync:  func(_ context.Context, id int64) error { log.synced = append(log.synced, id); return nil },
			Reset: func(_ context.Context, id int64) error { log.reset = append(log.reset, id); return nil },
			GC:    func(context.Context, GcMode) error { log.gcCalls++; return nil },
		},
	}
	return m, log, d
}

// markApplied simulates a successful apply commit for the marker state
// (sync_state rows without running the executor).
func markApplied(t *testing.T, m *Manager, j *journal.Journal, installationID, loadoutID int64) {
	t.Helper()
	ctx := context.Background()
	if _, err := j.Revise(ctx, "test: mark applied", func(tx *journal.Tx) error {
		return m.SyncState.CommitSync(ctx, tx.SQL(), installationID, loadoutID, tx.ID(), nil)
	}); err != nil {
		t.Fatal(err)
	}
}

func TestManagerCreateInitialSync(t *testing.T) {
	ctx := context.Background()
	m, log, _ := newTestManager(t)

	// nothing applied yet → the first loadout syncs (LoadoutManager.cs
	// :133-138 "we can ingest the game folder")
	l, err := m.CreateLoadout(ctx, 1, "First")
	if err != nil {
		t.Fatal(err)
	}
	if len(log.synced) != 1 || log.synced[0] != l.ID {
		t.Errorf("initial sync = %v, want exactly [%d]", log.synced, l.ID)
	}
}

func TestManagerCreateSkipsSyncWhenApplied(t *testing.T) {
	ctx := context.Background()
	m, log, d := newTestManager(t)
	j, _ := journal.New(d.SQL(), Codecs()...)
	a, _ := m.Store.Create(ctx, 1, "A")
	markApplied(t, m, j, 1, a.ID)

	log.synced = nil
	b, err := m.CreateLoadout(ctx, 1, "B")
	if err != nil {
		t.Fatal(err)
	}
	if len(log.synced) != 0 {
		t.Errorf("create synced %v despite an active loadout — only the FIRST loadout auto-syncs", log.synced)
	}
	// a STALE last-synced pointer (deleted loadout) re-syncs (:139-148)
	if err := m.Store.MarkDeleted(ctx, a.ID); err != nil {
		t.Fatal(err)
	}
	if err := m.Store.HardDelete(ctx, a.ID); err != nil {
		t.Fatal(err)
	}
	log.synced = nil
	if _, err := m.CreateLoadout(ctx, 1, "C"); err != nil {
		t.Fatal(err)
	}
	if len(log.synced) != 1 || log.synced[0] != b.ID+1 {
		t.Errorf("stale-pointer create synced %v, want the new loadout", log.synced)
	}
}

func TestManagerDeleteActiveDeactivates(t *testing.T) {
	ctx := context.Background()
	m, log, d := newTestManager(t)
	j, _ := journal.New(d.SQL(), Codecs()...)
	l, _ := m.Store.Create(ctx, 1, "A")
	markApplied(t, m, j, 1, l.ID)

	log.synced, log.reset = nil, nil
	if err := m.DeleteLoadout(ctx, l.ID, GcRun, true); err != nil {
		t.Fatal(err)
	}
	// DeactivateCurrentLoadout: sync first ("so we don't lose any
	// changes" :304-305), then reset (:315)
	if len(log.synced) != 1 || log.synced[0] != l.ID {
		t.Errorf("delete-active sync hook = %v, want [%d]", log.synced, l.ID)
	}
	if len(log.reset) != 1 || log.reset[0] != 1 {
		t.Errorf("delete-active reset hook = %v, want [1]", log.reset)
	}
	if log.gcCalls != 1 {
		t.Errorf("gc calls = %d, want 1 (GcRun)", log.gcCalls)
	}
	// hard-deleted: row gone
	if _, ok, _ := m.Store.Get(ctx, l.ID); ok {
		t.Error("loadout row survived HardDelete")
	}
	var n int
	if err := d.SQL().QueryRowContext(ctx, `SELECT COUNT(*) FROM groups WHERE loadout_id = ?`, l.ID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Errorf("groups survived: %d", n)
	}

	// deleting an INACTIVE loadout does not deactivate
	l2, _ := m.Store.Create(ctx, 1, "B")
	log.synced, log.reset, log.gcCalls = nil, nil, 0
	if err := m.DeleteLoadout(ctx, l2.ID, GcDoNotRun, true); err != nil {
		t.Fatal(err)
	}
	if len(log.synced) != 0 || len(log.reset) != 0 || log.gcCalls != 0 {
		t.Errorf("inactive delete ran hooks: %+v %+v gc=%d", log.synced, log.reset, log.gcCalls)
	}
}

func TestManagerUnmanage(t *testing.T) {
	ctx := context.Background()
	m, log, d := newTestManager(t)
	j, _ := journal.New(d.SQL(), Codecs()...)
	casStore, err := cas.Open(t.TempDir(), d.SQL())
	if err != nil {
		t.Fatal(err)
	}
	m.CAS = casStore
	l, _ := m.Store.Create(ctx, 1, "A")
	markApplied(t, m, j, 1, l.ID)
	// a game-backup pin to release (GameBackedUpFile retraction analog)
	h, _, err := casStore.Ingest(ctx, strings.NewReader("backed up"))
	if err != nil {
		t.Fatal(err)
	}
	if err := casStore.AddRef(ctx, h, executor.RefKindGameBackup, "1"); err != nil {
		t.Fatal(err)
	}
	// disk state + applied rows to clear
	if err := m.DiskState.SaveReplace(ctx, 1, []diskstate.Row{{Path: "x", SHA256: "aa", Size: 1}}); err != nil {
		t.Fatal(err)
	}

	log.synced, log.reset = nil, nil
	if err := m.Unmanage(ctx, 1, GcRun, true); err != nil {
		t.Fatal(err)
	}
	// deactivated first (sync + reset)
	if len(log.synced) != 1 || len(log.reset) != 1 {
		t.Errorf("unmanage hooks: sync=%v reset=%v", log.synced, log.reset)
	}
	// loadouts gone
	vis, _ := m.Store.ListVisible(ctx, 1)
	if len(vis) != 0 {
		t.Errorf("loadouts survived: %+v", vis)
	}
	// sync + disk state cleared
	st, _ := m.SyncState.Get(ctx, 1)
	if st.LastSyncedLoadoutID != nil || st.SwitchInProgressLoadoutID != nil {
		t.Errorf("markers survived: %+v", st)
	}
	applied, _ := m.SyncState.LoadApplied(ctx, 1)
	if len(applied) != 0 {
		t.Errorf("applied state survived: %+v", applied)
	}
	diskRows, _ := m.DiskState.Load(ctx, 1)
	if len(diskRows) != 0 {
		t.Errorf("disk state survived: %+v", diskRows)
	}
	// CAS pin released
	if rc, err := casStore.RefCount(ctx, h); err != nil || rc != 0 {
		t.Errorf("refcount = %d, %v; want 0 (game-backup pins must be released)", rc, err)
	}
	// blob still exists — GC (hook) decides, unmanage never deletes content
	if !casStore.Exists(h) {
		t.Error("unmanage must not delete CAS blobs directly (GC's job)")
	}
	// installation row gone; games registry kept
	if _, ok, _ := m.Games.Get(ctx, 1); ok {
		t.Error("installation row survived")
	}
	var games int
	if err := d.SQL().QueryRowContext(ctx, `SELECT COUNT(*) FROM games`).Scan(&games); err != nil {
		t.Fatal(err)
	}
	if games != 1 {
		t.Error("games registry row must survive unmanage")
	}
	if log.gcCalls != 1 {
		t.Errorf("gc calls = %d, want 1", log.gcCalls)
	}
}

func TestManagerActiveLoadout(t *testing.T) {
	ctx := context.Background()
	m, _, d := newTestManager(t)
	j, _ := journal.New(d.SQL(), Codecs()...)
	if _, ok, _ := m.ActiveLoadout(ctx, 1); ok {
		t.Error("fresh installation has no active loadout")
	}
	l, _ := m.Store.Create(ctx, 1, "")
	markApplied(t, m, j, 1, l.ID)
	id, ok, err := m.ActiveLoadout(ctx, 1)
	if err != nil || !ok || id != l.ID {
		t.Errorf("active = %d/%v/%v, want %d", id, ok, err, l.ID)
	}
}
