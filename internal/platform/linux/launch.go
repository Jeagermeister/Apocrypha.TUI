// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package linux

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"time"
)

// Launcher runs games and tracks their process trees.
//
// Steam launches go through the steam:// protocol and then wait on Steam's
// `reaper` process — a child-process reaper Steam spawns per game — so the
// caller knows when the game actually exited (spec: RunGameTool.cs:172-204;
// reaper: https://github.com/sonic2kk/steamtinkerlaunch/wiki/Steam-Reaper).
// Direct launches track preloader chains (e.g. skse64_loader → SkyrimSE.exe)
// by name until no tracked process remains (spec: RunGameTool.cs:88-130).
//
// All I/O points are injectable for tests; DefaultLauncher wires the real
// implementations (xdg-open, /proc, os/exec).
type Launcher struct {
	// OpenURI hands a steam:// URL to the desktop (spec: LinuxInterop.OpenUri).
	OpenURI func(ctx context.Context, uri string) error
	// Procs snapshots running processes.
	Procs func() ([]Proc, error)
	// Run starts a program directly and waits for the initial process to
	// exit (spec: RunGameTool.cs:133-141 — CliWrap RunCommand with working
	// directory = program parent, or UseShell).
	Run func(ctx context.Context, program, workdir string, args []string) error
	// Poll is the process-scan interval (spec: RunGameTool.cs:226 — 300 ms).
	Poll time.Duration
	// Timeout bounds the wait-for-process-start phases
	// (spec: RunGameTool.cs:176 — 5 minutes).
	Timeout time.Duration
	// ChainPoll is the preloader-chain re-check interval
	// (spec: RunGameTool.cs:127 — Task.Delay(2000)).
	ChainPoll time.Duration
}

// DefaultLauncher returns a Launcher wired to xdg-open, /proc and os/exec
// with the spec's timings.
func DefaultLauncher() *Launcher {
	return &Launcher{
		OpenURI:   OpenURI,
		Procs:     ListProcs,
		Run:       runProgram,
		Poll:      300 * time.Millisecond,
		Timeout:   5 * time.Minute,
		ChainPoll: 2 * time.Second,
	}
}

func runProgram(ctx context.Context, program, workdir string, args []string) error {
	cmd := exec.CommandContext(ctx, program, args...)
	if workdir != "" {
		cmd.Dir = workdir
	}
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("linux: run %s: %w", program, err)
	}
	return nil
}

// RunSteamGame launches a Steam game via steam://run and blocks until the
// game's reaper process exits (i.e. the game closed), so callers can re-sync
// / ingest external changes afterwards (spec: RunGameTool.cs:64-78,172-204).
//
// Semantics ported faithfully:
//   - existing reaper PIDs are snapshotted BEFORE opening the URI, so only
//     the NEW reaper for this launch is awaited (spec: :178-180 NOTE(erri120));
//   - waiting for the `steam` process, then the new `reaper`, uses 300 ms
//     polling with a 5-minute timeout; failure to observe either ABANDONS
//     QUIETLY (nil error) — the game may still have launched (spec: :219-254
//     WaitForProcessToStart returns null on timeout/cancel, launch proceeds);
//   - once the new reaper is found, waits for its exit (bounded by ctx).
func (l *Launcher) RunSteamGame(ctx context.Context, appID int, args []string) error {
	existing, err := l.pidsNamed("reaper")
	if err != nil {
		return err
	}
	if err := l.OpenURI(ctx, SteamRunURL(appID, args)); err != nil {
		return err
	}
	// Wait for the Steam client to pick up the launch.
	if _, err := l.waitForNew(ctx, "steam", nil); err != nil {
		return abandon(ctx, err)
	}
	reaper, err := l.waitForNew(ctx, "reaper", existing)
	if err != nil {
		return abandon(ctx, err)
	}
	return l.waitExit(ctx, reaper)
}

// abandon distinguishes the two wait-failure modes: a caller cancellation
// propagates (Go convention — the 1.7 tool-manager analog needs it), while a
// process-observation timeout abandons quietly exactly like the C# reference
// (spec: RunGameTool.cs:219-254 — WaitForProcessToStart returns null on
// timeout, the launch proceeds without tracking).
func abandon(ctx context.Context, waitErr error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	// The C# reference abandons quietly; we keep the same launch semantics
	// but make the untracked run visible to the caller/log (P1-6).
	slog.Warn("linux: launch tracking abandoned — game may still be running", "wait_error", waitErr)
	return nil
}

// RunDirect launches a program directly and tracks its preloader chain:
// after the initial process exits, keeps waiting while any process whose name
// is in tracked (minus the pre-launch snapshot) still runs — the skse64_loader
// → SkyrimSE.exe hand-off pattern (spec: RunGameTool.cs:88-130). The tracked
// name set upstream = {program filename ± extension, primary file ± extension}
// (:80-86); callers pass their equivalent.
func (l *Launcher) RunDirect(ctx context.Context, program, workdir string, args, tracked []string) error {
	existing, err := l.pidsNamedSet(tracked)
	if err != nil {
		return err
	}
	if err := l.Run(ctx, program, workdir, args); err != nil {
		return err
	}
	// Poll until no tracked-name process outside the original snapshot remains.
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		procs, err := l.Procs()
		if err != nil {
			return nil // /proc unavailable: nothing to track, degrade quietly
		}
		running := false
		for _, p := range procs {
			if existing[p.PID] {
				continue
			}
			for _, name := range tracked {
				if p.Name == name {
					running = true
					break
				}
			}
			if running {
				break
			}
		}
		if !running {
			return nil
		}
		if !sleep(ctx, l.ChainPoll) {
			return ctx.Err()
		}
	}
}

// waitForNew polls until a process named `name` appears whose PID is not in
// exclude; returns its PID. Timeout/ctx-cancel → error (caller decides the
// silent-abandon semantics).
func (l *Launcher) waitForNew(ctx context.Context, name string, exclude map[int]bool) (int, error) {
	deadline := time.Now().Add(l.Timeout)
	for {
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		procs, err := l.Procs()
		if err == nil {
			for _, p := range procs {
				if p.Name == name && !exclude[p.PID] {
					return p.PID, nil
				}
			}
		}
		if time.Now().After(deadline) {
			return 0, fmt.Errorf("linux: timed out waiting for %q process", name)
		}
		if !sleep(ctx, l.Poll) {
			return 0, ctx.Err()
		}
	}
}

// waitExit polls /proc until pid disappears (the reaper is not our child, so
// waitpid is not an option — same as the C# WaitForExitAsync on a foreign
// process handle).
func (l *Launcher) waitExit(ctx context.Context, pid int) error {
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		procs, err := l.Procs()
		if err != nil {
			return nil // /proc unavailable: stop tracking quietly
		}
		alive := false
		for _, p := range procs {
			if p.PID == pid {
				alive = true
				break
			}
		}
		if !alive {
			return nil
		}
		if !sleep(ctx, l.Poll) {
			return ctx.Err()
		}
	}
}

func (l *Launcher) pidsNamed(name string) (map[int]bool, error) {
	return l.pidsNamedSet([]string{name})
}

func (l *Launcher) pidsNamedSet(names []string) (map[int]bool, error) {
	procs, err := l.Procs()
	if err != nil {
		// No snapshot possible: proceed with an empty set — the wait phases
		// then match any process with the name (spec degrades quietly).
		return map[int]bool{}, nil
	}
	out := map[int]bool{}
	for _, p := range procs {
		for _, n := range names {
			if p.Name == n {
				out[p.PID] = true
				break
			}
		}
	}
	return out, nil
}

// sleep waits d or until ctx is done; reports false when ctx fired.
func sleep(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}
