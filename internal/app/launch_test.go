// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/domain/game"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/domain/loadout"
)

// launchFixture boots the full app stack on isolated XDG dirs and registers
// a synthetic SkyrimSE installation pointing at a temp game directory.
func launchFixture(t *testing.T) (*Services, string, int64) {
	return launchFixtureGame(t, 489830)
}

// launchFixtureGame manages a sandboxed install of the given Steam appid and
// returns (services, game dir, installation id). XDG_* point into the temp
// root, so AppData destinations resolve there too.
func launchFixtureGame(t *testing.T, appid int) (*Services, string, int64) {
	t.Helper()
	ctx := context.Background()
	root := t.TempDir()
	for k, v := range map[string]string{
		"XDG_DATA_HOME":   filepath.Join(root, "data"),
		"XDG_CONFIG_HOME": filepath.Join(root, "cfg"),
		"XDG_STATE_HOME":  filepath.Join(root, "state"),
		"XDG_CACHE_HOME":  filepath.Join(root, "cache"),
		"XDG_RUNTIME_DIR": filepath.Join(root, "run"),
	} {
		t.Setenv(k, v)
	}
	a, err := Open(ctx)
	if err != nil {
		t.Fatalf("app.Open: %v", err)
	}
	t.Cleanup(func() { _ = a.Close() })

	svc, err := NewServices(a)
	if err != nil {
		t.Fatalf("NewServices: %v", err)
	}
	svc.LaunchSettleGrace = 5 * time.Millisecond // keep the exe-watch window tiny in tests
	gameDir := filepath.Join(root, "game")
	if err := os.MkdirAll(gameDir, 0o755); err != nil {
		t.Fatal(err)
	}
	g := game.BySteamAppID(appid)
	inst := game.Installation{
		Game: g, Store: game.StoreSteam, StoreID: strconv.Itoa(appid),
		Name: g.DisplayName, Path: gameDir, TargetOS: game.OSLinux,
	}
	id, err := svc.Games.Manage(ctx, inst, g)
	if err != nil {
		t.Fatalf("Manage: %v", err)
	}
	return svc, gameDir, id
}

// archiveMod adds a content blob to the CAS and returns its lowercase hex.
func archiveMod(t *testing.T, svc *Services, content string) string {
	t.Helper()
	h := sha256.Sum256([]byte(content))
	hexHash := hex.EncodeToString(h[:])
	got, _, err := svc.app.CAS.Ingest(context.Background(), strings.NewReader(content))
	if err != nil {
		t.Fatalf("CAS.Ingest: %v", err)
	}
	if got.String() != hexHash {
		t.Fatalf("CAS hash %s != %s", got, hexHash)
	}
	return hexHash
}

// TestExeWatcherSurvivesReaperBootRace — the observed live failure: the
// reaper returns before the game's exe opens (boot race), then the exe runs
// for a while. waitDone must block until the real exit.
func TestExeWatcherSurvivesReaperBootRace(t *testing.T) {
	var calls int32
	w := newExeWatcher("game.exe", 5*time.Second)
	w.interval = time.Millisecond
	w.inUse = func(string) (bool, error) {
		n := atomic.AddInt32(&calls, 1)
		return n >= 3 && n <= 5, nil // free, free (the "reaper" window) … in-use ×3 … free
	}
	w.start()
	w.waitDone(context.Background())
	if !w.sawExe() {
		t.Fatal("watcher never saw the exe — the boot race was not tracked")
	}
	// The contract: waitDone must not return before the exe's run finished —
	// the script's in-use window is calls 3-5, so the free call 6 must have
	// been consumed before the return.
	if n := atomic.LoadInt32(&calls); n < 6 {
		t.Fatalf("waitDone returned after %d probe calls — before the run finished", n)
	}
}

// TestExeWatcherCleanExitIsFree — a properly tracked run (exe seen, then
// gone when the launch returns) costs no grace window.
func TestExeWatcherCleanExitIsFree(t *testing.T) {
	var calls int32
	w := newExeWatcher("game.exe", 10*time.Second)
	w.interval = time.Millisecond
	w.inUse = func(string) (bool, error) {
		return atomic.AddInt32(&calls, 1) <= 2, nil // in-use twice (the run), then free
	}
	w.start()
	time.Sleep(10 * time.Millisecond) // let the ticker observe the run
	start := time.Now()
	w.waitDone(context.Background())
	if !w.sawExe() {
		t.Fatal("watcher never saw the exe")
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("clean exit took %v — must return without the grace window", elapsed)
	}
}

// TestExeWatcherGameNeverStarted — a failed/absent start costs only the
// grace window, then waitDone gives up quietly.
func TestExeWatcherGameNeverStarted(t *testing.T) {
	w := newExeWatcher("game.exe", 20*time.Millisecond)
	w.interval = time.Millisecond
	w.inUse = func(string) (bool, error) { return false, nil }
	w.start()
	start := time.Now()
	w.waitDone(context.Background())
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("never-started game took %v — want the grace window only", elapsed)
	}
}

func TestLaunchInstallationFullCycle(t *testing.T) {
	// the ToolManager.RunTool contract (ToolManager.cs:44-57): apply → run →
	// ingest, with the run's side effects landing in the post-run sync
	ctx := context.Background()
	svc, gameDir, instID := launchFixture(t)

	hexHash := archiveMod(t, svc, "esp data")
	l, err := svc.Loadouts.Create(ctx, instID, "Main")
	if err != nil {
		t.Fatal(err)
	}
	g, err := svc.Loadouts.AddModGroup(ctx, l.ID, "TestMod")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Loadouts.CreateItemWithFiles(ctx, g.ID, "test mod", []loadout.NewFile{
		{TargetPath: "Data/test.esp", SHA256: hexHash, Size: 8},
	}); err != nil {
		t.Fatal(err)
	}

	var order []string
	svc.Launch = func(_ context.Context, appID int, args []string) error {
		order = append(order, "launch")
		// simulate the game writing a save / the user's cloud sync dropping
		// a file while playing — must be ingested by the POST-run sync
		if err := os.WriteFile(filepath.Join(gameDir, "played_edit.dat"), []byte("in-game change"), 0o644); err != nil {
			t.Error(err)
		}
		return nil
	}

	rep, err := svc.LaunchInstallation(ctx, instID, l.ID, []string{"-nointro"})
	if err != nil {
		t.Fatalf("LaunchInstallation: %v", err)
	}
	if rep.AppID != 489830 {
		t.Errorf("appID = %d", rep.AppID)
	}
	// pre-run apply deployed the mod
	if rep.PreSync == nil || rep.PreSync.Extracted != 1 {
		t.Errorf("pre-sync = %+v, want the mod file extracted", rep.PreSync)
	}
	if content, err := os.ReadFile(filepath.Join(gameDir, "Data", "test.esp")); err != nil || string(content) != "esp data" {
		t.Errorf("mod file on disk = %q, %v", content, err)
	}
	// the launch actually ran between the syncs, with args passed through
	if len(order) != 1 {
		t.Fatalf("launch calls = %v, want exactly one", order)
	}
	// post-run ingest picked up the in-game change
	if rep.PostSync == nil || rep.PostSync.Ingested != 1 || rep.PostSync.BackedUp != 1 {
		t.Errorf("post-sync = %+v, want the played_edit ingested+backed up", rep.PostSync)
	}
	ovs, err := loadout.NewOverrideStore(svc.Loadouts).List(ctx, l.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(ovs) != 1 || ovs[0].Path != "played_edit.dat" {
		t.Errorf("overrides after run = %+v, want the played edit", ovs)
	}
	// the launch applied the loadout — it is now the active one
	active, ok, err := svc.Manager.ActiveLoadout(ctx, instID)
	if err != nil || !ok || active != l.ID {
		t.Errorf("active = %d/%v/%v, want %d", active, ok, err, l.ID)
	}
}

func TestLaunchGameArgsPassthrough(t *testing.T) {
	ctx := context.Background()
	svc, _, instID := launchFixture(t)
	l, _ := svc.Loadouts.Create(ctx, instID, "")
	var gotArgs []string
	var gotAppID int
	svc.Launch = func(_ context.Context, appID int, args []string) error {
		gotAppID, gotArgs = appID, args
		return nil
	}
	if _, err := svc.LaunchInstallation(ctx, instID, l.ID, []string{"-nointro", "+console"}); err != nil {
		t.Fatal(err)
	}
	if gotAppID != 489830 || len(gotArgs) != 2 || gotArgs[0] != "-nointro" || gotArgs[1] != "+console" {
		t.Errorf("launch got appid=%d args=%v", gotAppID, gotArgs)
	}
}

func TestLaunchRequiresLoadoutContext(t *testing.T) {
	ctx := context.Background()
	svc, _, instID := launchFixture(t)
	svc.Launch = func(context.Context, int, []string) error {
		t.Error("must not launch without a loadout")
		return nil
	}
	// no active loadout, none given → refuse
	_, err := svc.LaunchInstallation(ctx, instID, 0, nil)
	if err == nil || !strings.Contains(err.Error(), "no applied loadout") {
		t.Errorf("err = %v, want the no-applied-loadout refusal", err)
	}
	// after applying one, loadoutID=0 resolves to the active loadout
	svc.Launch = func(context.Context, int, []string) error { return nil }
	l, _ := svc.Loadouts.Create(ctx, instID, "")
	if _, err := svc.SyncLoadout(ctx, l.ID); err != nil {
		t.Fatal(err)
	}
	rep, err := svc.LaunchInstallation(ctx, instID, 0, nil)
	if err != nil || rep.LoadoutID != l.ID {
		t.Errorf("active-loadout launch = %+v, %v", rep, err)
	}
	// a deleted loadout is refused
	other, _ := svc.Loadouts.Create(ctx, instID, "gone")
	if err := svc.Loadouts.MarkDeleted(ctx, other.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.LaunchInstallation(ctx, instID, other.ID, nil); err == nil {
		t.Error("deleted loadout must not launch")
	}
}

func TestLaunchErrorKeepsPreSyncReport(t *testing.T) {
	ctx := context.Background()
	svc, _, instID := launchFixture(t)
	l, _ := svc.Loadouts.Create(ctx, instID, "")
	svc.Launch = func(context.Context, int, []string) error {
		return os.ErrPermission // e.g. steam:// handler refused
	}
	rep, err := svc.LaunchInstallation(ctx, instID, l.ID, nil)
	if err == nil {
		t.Fatal("launch failure must surface")
	}
	if rep == nil || rep.PreSync == nil {
		t.Fatal("the pre-run apply report must survive a launch failure (the loadout IS applied)")
	}
	if rep.PostSync != nil {
		t.Error("no post-run sync after a failed launch")
	}
}

func TestLaunchSwitchesToRequestedLoadout(t *testing.T) {
	// launching a NON-active loadout rides the executor's A→B swap
	// fast-path inside the pre-run sync (MAIN:1143-1152)
	ctx := context.Background()
	svc, gameDir, instID := launchFixture(t)

	a, _ := svc.Loadouts.Create(ctx, instID, "A")
	ha := archiveMod(t, svc, "mod A")
	ga, _ := svc.Loadouts.AddModGroup(ctx, a.ID, "ModA")
	if _, err := svc.Loadouts.CreateItemWithFiles(ctx, ga.ID, "a", []loadout.NewFile{
		{TargetPath: "Data/a.esp", SHA256: ha, Size: 5},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SyncLoadout(ctx, a.ID); err != nil { // A becomes active
		t.Fatal(err)
	}
	b, _ := svc.Loadouts.Create(ctx, instID, "B")
	hb := archiveMod(t, svc, "mod B")
	gb, _ := svc.Loadouts.AddModGroup(ctx, b.ID, "ModB")
	if _, err := svc.Loadouts.CreateItemWithFiles(ctx, gb.ID, "b", []loadout.NewFile{
		{TargetPath: "Data/b.esp", SHA256: hb, Size: 5},
	}); err != nil {
		t.Fatal(err)
	}

	svc.Launch = func(context.Context, int, []string) error { return nil }
	rep, err := svc.LaunchInstallation(ctx, instID, b.ID, nil)
	if err != nil {
		t.Fatal(err)
	}
	// swap semantics: B's file deployed, A's unique file removed
	if _, err := os.Stat(filepath.Join(gameDir, "Data", "b.esp")); err != nil {
		t.Errorf("B's mod not deployed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(gameDir, "Data", "a.esp")); err == nil {
		t.Error("A's unique mod survived the switch to B")
	}
	if rep.PreSync == nil || rep.PreSync.Extracted != 1 || rep.PreSync.Deleted != 1 {
		t.Errorf("pre-sync swap = %+v, want 1 extract + 1 delete", rep.PreSync)
	}
	active, _, _ := svc.Manager.ActiveLoadout(ctx, instID)
	if active != b.ID {
		t.Errorf("active = %d, want B (%d)", active, b.ID)
	}
}

func TestDryRunEnvSeam(t *testing.T) {
	ctx := context.Background()
	svc, _, instID := launchFixture(t)
	t.Setenv(EnvLaunchDryRun, "1")
	svcDry, err := NewServices(svc.app) // picks up the env seam
	if err != nil {
		t.Fatalf("NewServices dry: %v", err)
	}
	svcDry.LaunchSettleGrace = 5 * time.Millisecond // tiny exe-watch window in tests
	l, _ := svcDry.Loadouts.Create(ctx, instID, "")
	rep, err := svcDry.LaunchInstallation(ctx, instID, l.ID, nil)
	if err != nil {
		t.Fatalf("dry-run launch: %v", err)
	}
	if rep.PreSync == nil || rep.PostSync == nil {
		t.Error("dry run must still perform both syncs")
	}
}
