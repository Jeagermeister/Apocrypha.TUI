// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package linux

import (
	"context"
	"os"
	"testing"
	"time"
)

// scriptedProcs replays a queue of process snapshots; the last snapshot
// repeats forever (models a steady state).
type scriptedProcs struct {
	snaps [][]Proc
	calls int
}

func (s *scriptedProcs) fn() ([]Proc, error) {
	i := s.calls
	if i >= len(s.snaps) {
		i = len(s.snaps) - 1
	}
	s.calls++
	return s.snaps[i], nil
}

func fastLauncher(procs func() ([]Proc, error)) (*Launcher, *[]string) {
	var opened []string
	l := &Launcher{
		OpenURI: func(_ context.Context, uri string) error {
			opened = append(opened, uri)
			return nil
		},
		Procs:     procs,
		Poll:      time.Millisecond,
		Timeout:   50 * time.Millisecond,
		ChainPoll: time.Millisecond,
	}
	return l, &opened
}

func TestRunSteamGameHappyPath(t *testing.T) {
	// spec: RunGameTool.cs:172-204 — pre-existing reapers are snapshotted
	// BEFORE the URI opens; only the NEW reaper is awaited; done when it exits.
	p := &scriptedProcs{snaps: [][]Proc{
		{{PID: 10, Name: "reaper"}},                                                     // snapshot: existing reaper
		{{PID: 10, Name: "reaper"}, {PID: 5, Name: "steam"}},                            // steam client picked it up
		{{PID: 10, Name: "reaper"}, {PID: 5, Name: "steam"}, {PID: 20, Name: "reaper"}}, // NEW reaper
		{{PID: 10, Name: "reaper"}, {PID: 5, Name: "steam"}, {PID: 20, Name: "reaper"}}, // still running
		{{PID: 10, Name: "reaper"}, {PID: 5, Name: "steam"}},                            // game exited
	}}
	l, opened := fastLauncher(p.fn)
	if err := l.RunSteamGame(context.Background(), 489830, []string{"-console"}); err != nil {
		t.Fatalf("RunSteamGame: %v", err)
	}
	if len(*opened) != 1 || (*opened)[0] != "steam://run/489830//-console/" {
		t.Errorf("opened = %v", *opened)
	}
	if p.calls < 5 {
		t.Errorf("procs polled %d times, want ≥5 (snapshot, steam, reaper, alive, exited)", p.calls)
	}
}

func TestRunSteamGameIgnoresPreexistingReaper(t *testing.T) {
	// If the pre-existing reaper (pid 10) were mistaken for ours, the wait
	// would never end — steady state keeps only pid 10 alive.
	p := &scriptedProcs{snaps: [][]Proc{
		{{PID: 10, Name: "reaper"}},
		{{PID: 10, Name: "reaper"}, {PID: 5, Name: "steam"}},
	}}
	l, _ := fastLauncher(p.fn)
	done := make(chan error, 1)
	go func() { done <- l.RunSteamGame(context.Background(), 1, nil) }()
	select {
	case err := <-done:
		// silent abandon on timeout is the spec'd behavior (:219-254)
		if err != nil {
			t.Fatalf("RunSteamGame = %v, want nil (silent abandon)", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("RunSteamGame hung — pre-existing reaper was awaited")
	}
}

func TestRunSteamGameTimeoutIsSilent(t *testing.T) {
	// no steam process ever appears → wait times out → nil (launch abandoned
	// quietly, spec: RunGameTool.cs:219-254)
	p := &scriptedProcs{snaps: [][]Proc{{}}}
	l, opened := fastLauncher(p.fn)
	start := time.Now()
	if err := l.RunSteamGame(context.Background(), 489830, nil); err != nil {
		t.Fatalf("RunSteamGame = %v, want nil", err)
	}
	if len(*opened) != 1 {
		t.Errorf("URI must still be opened before the wait: %v", *opened)
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Errorf("timeout took %v, want ≈Launcher.Timeout", elapsed)
	}
}

func TestRunSteamGameCancel(t *testing.T) {
	p := &scriptedProcs{snaps: [][]Proc{{}}}
	l, _ := fastLauncher(p.fn)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := l.RunSteamGame(ctx, 1, nil); err == nil {
		t.Fatal("cancelled context must surface an error from the wait phase")
	}
}

func TestRunDirectPreloaderChain(t *testing.T) {
	// spec: RunGameTool.cs:88-130 — skse64_loader exits, SkyrimSE.exe (same
	// tracked-name set) takes over; RunDirect returns only when NO tracked
	// process outside the initial snapshot remains.
	p := &scriptedProcs{snaps: [][]Proc{
		{},                                // pre-launch snapshot: nothing tracked
		{{PID: 30, Name: "SkyrimSE.exe"}}, // preloader handed off to the game
		{{PID: 30, Name: "SkyrimSE.exe"}}, // still running
		{},                                // exited → done
	}}
	var ranProgram string
	var ranWorkdir string
	l, _ := fastLauncher(p.fn)
	l.Run = func(_ context.Context, program, workdir string, _ []string) error {
		ranProgram, ranWorkdir = program, workdir
		return nil
	}
	err := l.RunDirect(context.Background(), "/games/skyrim/skse64_loader", "/games/skyrim",
		nil, []string{"skse64_loader", "SkyrimSE.exe"})
	if err != nil {
		t.Fatalf("RunDirect: %v", err)
	}
	if ranProgram != "/games/skyrim/skse64_loader" || ranWorkdir != "/games/skyrim" {
		t.Errorf("Run got program=%q workdir=%q", ranProgram, ranWorkdir)
	}
	if p.calls < 4 {
		t.Errorf("procs polled %d times, want ≥4 (snapshot + chain until clear)", p.calls)
	}
}

func TestRunDirectRunErrorPropagates(t *testing.T) {
	p := &scriptedProcs{snaps: [][]Proc{{}}}
	l, _ := fastLauncher(p.fn)
	wantErr := context.DeadlineExceeded // any non-nil sentinel
	l.Run = func(context.Context, string, string, []string) error { return wantErr }
	if err := l.RunDirect(context.Background(), "x", "", nil, nil); err != wantErr {
		t.Fatalf("RunDirect = %v, want the run error propagated", err)
	}
}

func TestListProcsSelf(t *testing.T) {
	// smoke: the /proc walker must at least see this test process
	procs, err := ListProcs()
	if err != nil {
		t.Skipf("/proc unavailable: %v", err)
	}
	found := false
	for _, p := range procs {
		if p.PID == os.Getpid() {
			found = true
			if p.Name == "" {
				t.Errorf("self proc has empty name")
			}
		}
	}
	if !found {
		t.Errorf("ListProcs (%d procs) did not include self", len(procs))
	}
}
