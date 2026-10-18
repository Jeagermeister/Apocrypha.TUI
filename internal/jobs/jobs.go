// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

// Package jobs implements the background-job monitor (Plan D12, Backlog
// 0.5): a small, race-free state machine for long-running operations
// (downloads, installs, syncs, loadout creation) with progress reporting,
// cooperative pause/resume, cancellation, and group bookkeeping.
//
// It ports the behavior — not the code — of the C# reference job system
// (Sdk/Jobs + Backend/Jobs, Analysis 02 §6) onto goroutines and
// context.Context. The package is stdlib-only.
//
// # Lifecycle
//
// A Monitor hands out one Handle per submitted Def; Submit starts the job
// goroutine immediately. Statuses flow:
//
//	Created → Running → Completed | Failed | Cancelled
//	          Running ↔ Paused   (cooperative)
//
// The Created→Running transition happens at goroutine start. Completed and
// Failed are chosen from Def.Run's return value (nil → Completed).
// Cancelled takes precedence over Failed whenever cancellation was
// requested or Run surfaced a context cancellation error.
// spec: Sdk/Jobs/JobStatus.cs (Analysis 02 §3 "Cancellation/pause", §6)
//
// Pause and Resume are cooperative, mirroring the C# reference where only
// pausable definitions honor pause (IJobDefinition.SupportsPausing):
// Handle.Pause marks the job Paused immediately, but the job goroutine
// keeps executing until it reaches a RunContext.WaitIfPaused checkpoint,
// where it blocks until Resume or cancellation. Pause/Resume on a terminal
// job (or Pause on a job that is not Running) are no-ops; Cancel is
// idempotent. Cancellation while paused unblocks WaitIfPaused with an
// error, so cancelled jobs never stay stuck.
//
// # Event delivery
//
// Handle.Events returns a new independent subscription channel per call
// (multi-subscriber). Each channel is buffered; delivery guarantees:
//
//   - Progress events may be coalesced or dropped under subscriber
//     backpressure. The job goroutine NEVER blocks on a stalled subscriber:
//     all sends are non-blocking.
//   - Terminal events (Completed/Cancelled/Failed) are never dropped for
//     live subscribers: if a subscription buffer is full, the oldest
//     buffered event is evicted to make room. Each subscription channel is
//     closed immediately after its terminal event, so range loops over a
//     subscription always end.
//   - Events() called after the job is terminal returns a channel that
//     replays the single terminal event and is already closed
//     (replay-or-close semantics); the Handle stays fully usable after the
//     Monitor stops tracking it.
//   - Events are ordered per subscription: status transitions and the
//     progress reported between them arrive in the order they occurred.
//
// # Wait
//
// Handle.Wait blocks until the job is terminal, i.e. until Def.Run has
// returned and the terminal state is recorded. It returns the job's
// outcome: nil for Completed, Run's error for Failed, and a
// context.Canceled-matching error for Cancelled. The context passed to Wait
// governs the WAIT only: if it is cancelled first, Wait returns ctx.Err()
// while the job itself keeps running. Use Handle.Cancel to stop the job.
//
// # Monitor bookkeeping
//
// Terminal jobs leave the Monitor's tracking (Jobs/JobsInGroup), mirroring
// the C# JobMonitor which removes finished jobs (Analysis 02 §3,
// DownloadsService). Def.Group is an optional parent-job identifier,
// informational for now; Phase 6 collection installs will use it to hang
// per-mod install jobs under a collection parent job
// (spec: Sdk/Jobs/IJobGroup.cs, Analysis 02 §4).
package jobs

import (
	"fmt"
	"math"
	"time"
)

// Status is the lifecycle state of a job.
// spec: Sdk/Jobs/JobStatus.cs — Created/Running/Paused/Completed/
// Cancelled/Failed (Analysis 02 §3 "Cancellation/pause", §6)
type Status int32

const (
	// StatusCreated is the state between Submit and goroutine start.
	StatusCreated Status = iota
	// StatusRunning means the job's Def.Run is executing.
	StatusRunning
	// StatusPaused means a cooperative pause is in effect; the goroutine
	// blocks at its next RunContext.WaitIfPaused checkpoint.
	StatusPaused
	// StatusCompleted is terminal: Def.Run returned nil.
	StatusCompleted
	// StatusCancelled is terminal: cancellation was requested and Def.Run
	// returned (possibly with a context error).
	StatusCancelled
	// StatusFailed is terminal: Def.Run returned a non-context error.
	StatusFailed
)

// String returns the reference-implementation name of the status.
// spec: Sdk/Jobs/JobStatus.cs (Analysis 02 §6)
func (s Status) String() string {
	switch s {
	case StatusCreated:
		return "Created"
	case StatusRunning:
		return "Running"
	case StatusPaused:
		return "Paused"
	case StatusCompleted:
		return "Completed"
	case StatusCancelled:
		return "Cancelled"
	case StatusFailed:
		return "Failed"
	default:
		return fmt.Sprintf("Status(%d)", int(s))
	}
}

// Terminal reports whether s is a final state. Once a job is terminal it
// never transitions again; Pause/Resume/Cancel are no-ops.
func (s Status) Terminal() bool {
	return s == StatusCompleted || s == StatusCancelled || s == StatusFailed
}

// Event is one status/progress notification for a job. Events are emitted
// on every status transition and on every RunContext.Report/ReportBytes
// call that survives subscriber backpressure (see the package doc).
type Event struct {
	// JobID is the Handle.ID of the job that emitted the event.
	JobID string
	// Status is the job state at emission time (progress events carry the
	// current non-terminal state; the final event carries the terminal one).
	Status Status
	// Percent is the fraction complete in [0,1]
	// (spec: Sdk/Jobs/Percent.cs — validated [0,1], Analysis 02 §3).
	Percent float64
	// Rate is the transfer/processing rate in bytes per second, 0 when
	// unknown (i.e. the job never called ReportBytes).
	Rate float64
	// Message is the last human-readable status text
	// (spec: SynchronizeLoadoutJob.SetStatus phase strings, Analysis 02 §1).
	Message string
	// Done and Total are the byte counters from the last ReportBytes call
	// (0 when the job reports phases only). They let the UI compute ETA.
	Done  int64
	Total int64
	// Err is set on Failed terminal events only; nil otherwise.
	Err error
	// At is the wall-clock emission time.
	At time.Time
}

// Def describes a job to be submitted to a Monitor.
type Def struct {
	// Name is a human-readable job name (IJobDefinition.DisplayName analog).
	Name string
	// Kind is an optional UI icon/kind ("sync", "index", "install",
	// "download", "launch"). The jobs panel maps it to a glyph; the jobs
	// package itself treats it as opaque.
	Kind string
	// Group is an optional parent-job identifier, informational for now;
	// collection installs will set it to the parent job's Handle.ID.
	// spec: Sdk/Jobs/IJobGroup.cs, Backend/Jobs/JobGroupCreator.cs
	// (Analysis 02 §4, §6)
	Group string
	// Run executes the job body on its own goroutine. It must honor
	// cancellation via RunContext.Ctx and pause via
	// RunContext.WaitIfPaused checkpoints. Returning nil completes the job;
	// returning an error fails it (unless cancellation takes precedence).
	Run func(*RunContext) error
}

// clampPercent normalizes a reported fraction to the valid [0,1] range.
// spec: Sdk/Jobs/Percent.cs — Percent validated [0,1] (Analysis 02 §3)
func clampPercent(p float64) float64 {
	if math.IsNaN(p) || p < 0 {
		return 0
	}
	if p > 1 {
		return 1
	}
	return p
}
