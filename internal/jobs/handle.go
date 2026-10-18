// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package jobs

import (
	"context"
	crand "crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	mrand "math/rand/v2"
	"sync"
	"sync/atomic"
	"time"
)

// eventBuffer is the capacity of each subscription channel. It bounds the
// memory a stalled subscriber can hold and the number of progress events
// that survive a brief stall without being coalesced away.
const eventBuffer = 64

// subscription is one Events() channel plus its delivery state.
//
// All sends are performed by the job goroutine (or by a Handle method that
// transitions status) under the job's mutex and never block: progress
// events are dropped when the buffer is full, terminal events evict the
// oldest buffered event instead (see deliver).
type subscription struct {
	mu     sync.Mutex
	ch     chan Event
	closed bool
}

// deliver hands ev to the subscriber without ever blocking the caller.
// After delivering a terminal event the channel is closed exactly once.
func (s *subscription) deliver(ev Event) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	if ev.Status.Terminal() {
		// Terminal events must not be dropped for live subscribers:
		// evict the oldest buffered event until the send fits
		// (eventBuffer >= 1 guarantees termination of this loop).
		for {
			select {
			case s.ch <- ev:
				close(s.ch)
				s.closed = true
				return
			default:
				select {
				case <-s.ch:
				default:
				}
			}
		}
	}
	select {
	case s.ch <- ev:
	default:
		// Subscriber too slow: coalesce/drop this progress event.
	}
}

// jobState is the shared state of one job. Handle is its public face,
// RunContext its job-side face.
//
// Locking discipline: mu serializes all status transitions and event
// emission, so per-subscription event order matches occurrence order.
// status is additionally mirrored into an atomic for lock-free Status()
// snapshots; it is written only under mu. Lock order is job.mu →
// Monitor.mu (only finalize takes both); the reverse never occurs.
type jobState struct {
	id    string
	name  string
	kind  string
	group string
	run   func(*RunContext) error

	ctx    context.Context
	cancel context.CancelFunc
	done   chan struct{} // closed once the terminal state is recorded

	status atomic.Int32 // Status; written under mu

	mu              sync.Mutex
	cancelRequested bool
	resultErr       error   // raw error returned by Run
	percent         float64 // last reported fraction [0,1]
	rate            float64 // last computed bytes/sec
	doneBytes       int64   // last ReportBytes counters
	totalBytes      int64
	message         string          // last status message
	rateWin         *rateWindow     // trailing-sample rate estimator
	subs            []*subscription // live subscriptions
	resumeCh        chan struct{}   // closed+replaced by Resume
	terminalEvent   *Event          // replayed to late Events() callers

	monitor *Monitor // nil-safe; the job is untracked when it goes terminal
}

// newID returns a random 16-hex-char job id (8 bytes from crypto/rand,
// with a math/rand fallback should the system source ever fail).
func newID() string {
	var b [8]byte
	if _, err := crand.Read(b[:]); err != nil {
		binary.LittleEndian.PutUint64(b[:], mrand.Uint64())
	}
	return hex.EncodeToString(b[:])
}

func newJob(def Def, m *Monitor) *jobState {
	ctx, cancel := context.WithCancel(context.Background())
	j := &jobState{
		id:       newID(),
		name:     def.Name,
		kind:     def.Kind,
		group:    def.Group,
		run:      def.Run,
		ctx:      ctx,
		cancel:   cancel,
		done:     make(chan struct{}),
		resumeCh: make(chan struct{}),
		monitor:  m,
	}
	j.status.Store(int32(StatusCreated))
	return j
}

// start launches the job goroutine. Panics escaping Def.Run are recovered
// and fail the job rather than taking down the process.
func (j *jobState) start() {
	go func() {
		var runErr error
		defer func() {
			if r := recover(); r != nil {
				runErr = fmt.Errorf("jobs: job %q panicked: %v", j.name, r)
			}
			j.finalize(runErr)
		}()
		j.beginRun()
		runErr = j.run(&RunContext{job: j})
	}()
}

// beginRun performs the Created→Running transition at goroutine start.
// spec: Sdk/Jobs/JobStatus.cs (Analysis 02 §6)
func (j *jobState) beginRun() {
	j.mu.Lock()
	defer j.mu.Unlock()
	if Status(j.status.Load()).Terminal() {
		return
	}
	j.status.Store(int32(StatusRunning))
	j.emit(StatusRunning, j.percent, j.rate, j.message, nil)
}

// finalize records the terminal state, emits the terminal event, untracks
// the job, and closes done. It runs exactly once per job (guarded by the
// terminal check) even if Def.Run misbehaves.
func (j *jobState) finalize(runErr error) {
	j.mu.Lock()
	if Status(j.status.Load()).Terminal() {
		j.mu.Unlock()
		return
	}
	var st Status
	switch {
	case j.cancelRequested || errors.Is(runErr, context.Canceled):
		// Cancelled takes precedence over Failed when the job was
		// cancelled, including when Run returned a context error.
		// spec: Sdk/Jobs/JobCancellationToken.cs, JobStatus.cs
		// (Analysis 02 §6)
		st = StatusCancelled
	case runErr != nil:
		st = StatusFailed
	default:
		st = StatusCompleted
	}
	j.resultErr = runErr
	j.status.Store(int32(st))
	j.rate = 0
	j.rateWin = nil
	var evErr error
	if st == StatusFailed {
		evErr = runErr // Event.Err is set on Failed only
	}
	j.emit(st, j.percent, 0, j.message, evErr)
	if j.monitor != nil {
		j.monitor.remove(j) // before close(done): Wait implies untracked
	}
	close(j.done)
	j.mu.Unlock()
}

// emit builds and publishes an event to all live subscriptions.
// j.mu must be held; delivery never blocks (see subscription.deliver).
func (j *jobState) emit(status Status, percent, rate float64, message string, err error) {
	ev := Event{
		JobID:   j.id,
		Status:  status,
		Percent: percent,
		Rate:    rate,
		Message: message,
		Done:    j.doneBytes,
		Total:   j.totalBytes,
		Err:     err,
		At:      time.Now(),
	}
	if status.Terminal() {
		j.terminalEvent = &ev
	}
	for _, s := range j.subs {
		s.deliver(ev)
	}
}

// result maps the terminal state to Wait's return value. Call only after
// done is closed.
func (j *jobState) result() error {
	j.mu.Lock()
	defer j.mu.Unlock()
	switch Status(j.status.Load()) {
	case StatusFailed:
		return j.resultErr
	case StatusCancelled:
		if errors.Is(j.resultErr, context.Canceled) {
			return j.resultErr // preserve wrapped cancellation errors
		}
		return context.Canceled
	default:
		return nil
	}
}

// Handle controls and observes one submitted job. A Handle remains fully
// usable after the job goes terminal and after the Monitor drops it from
// tracking: Status and Wait keep reporting the final state, and Events
// replays the terminal event on a closed channel. All methods are safe for
// concurrent use by multiple goroutines.
//
// Handle mirrors the C# per-call consumption pattern: await the job task
// and drive it through its id (IJobMonitor.Cancel/Pause/Resume by JobId,
// Analysis 02 §6).
type Handle struct {
	job *jobState
}

// ID returns the job's unique identifier (16 hex chars from crypto/rand).
// JobId analog (spec: Sdk/Jobs/JobId.cs, Analysis 02 §6).
func (h *Handle) ID() string { return h.job.id }

// Name returns the Def.Name the job was submitted with.
func (h *Handle) Name() string { return h.job.name }

// Kind returns the Def.Kind the job was submitted with (opaque UI hint).
func (h *Handle) Kind() string { return h.job.kind }

// Group returns the Def.Group the job was submitted with ("" if none).
func (h *Handle) Group() string { return h.job.group }

// Status returns an atomic snapshot of the job's current state.
func (h *Handle) Status() Status { return Status(h.job.status.Load()) }

// Events returns a new subscription channel (multi-subscriber: every call
// yields an independent channel). The subscriber receives all events
// emitted from subscription time onward — progress events may be dropped
// under backpressure, the terminal event never is — and the channel is
// closed after the terminal event. If the job is already terminal, the
// returned channel carries the replayed terminal event and is closed.
func (h *Handle) Events() <-chan Event {
	j := h.job
	j.mu.Lock()
	defer j.mu.Unlock()
	ch := make(chan Event, eventBuffer)
	if j.terminalEvent != nil {
		ch <- *j.terminalEvent
		close(ch)
		return ch
	}
	j.subs = append(j.subs, &subscription{ch: ch})
	return ch
}

// Cancel requests cancellation of the job. It is idempotent and safe on
// terminal jobs (no-op). Cooperative jobs observe cancellation through
// RunContext.Ctx (and WaitIfPaused unblocks with an error, including while
// paused); the job transitions to Cancelled once Def.Run returns.
// spec: IJobMonitor.Cancel / JobCancellationToken (Analysis 02 §3, §6)
func (h *Handle) Cancel() {
	j := h.job
	j.mu.Lock()
	j.cancelRequested = true
	j.mu.Unlock()
	j.cancel() // context.CancelFunc is idempotent
}

// Pause marks the job Paused. The pause is cooperative: the job goroutine
// keeps running until it reaches a RunContext.WaitIfPaused checkpoint.
// No-op unless the job is currently Running (in particular, no-op on
// Created, already-Paused, and terminal jobs).
// spec: IJobMonitor.Pause, IJobDefinition.SupportsPausing (Analysis 02 §3)
func (h *Handle) Pause() {
	j := h.job
	j.mu.Lock()
	defer j.mu.Unlock()
	if Status(j.status.Load()) != StatusRunning {
		return
	}
	j.status.Store(int32(StatusPaused))
	j.emit(StatusPaused, j.percent, j.rate, j.message, nil)
}

// Resume undoes Pause and releases the job goroutine from its
// WaitIfPaused checkpoint. No-op unless the job is currently Paused.
// spec: IJobMonitor.Resume (Analysis 02 §3)
func (h *Handle) Resume() {
	j := h.job
	j.mu.Lock()
	defer j.mu.Unlock()
	if Status(j.status.Load()) != StatusPaused {
		return
	}
	j.status.Store(int32(StatusRunning))
	close(j.resumeCh) // release everyone parked in WaitIfPaused
	j.resumeCh = make(chan struct{})
	j.emit(StatusRunning, j.percent, j.rate, j.message, nil)
}

// Wait blocks until the job is terminal (Def.Run has returned and the
// terminal state is recorded) and reports the job's outcome:
//
//   - Completed → nil
//   - Failed    → the exact error Def.Run returned (errors.Is-compatible)
//   - Cancelled → context.Canceled, or the wrapped context error Run
//     returned if it matches context.Canceled
//
// The ctx argument governs the WAIT only: if ctx is done first, Wait
// returns ctx.Err() and the job itself keeps running — call Cancel to stop
// it. A nil ctx is treated as context.Background().
func (h *Handle) Wait(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	j := h.job
	select {
	case <-j.done:
		return j.result() // prefer the job outcome when both are ready
	default:
	}
	select {
	case <-j.done:
		return j.result()
	case <-ctx.Done():
		return ctx.Err()
	}
}

// RunContext is handed to Def.Run. Every method is goroutine-safe (the job
// may report progress from helper goroutines) and no method ever blocks on
// unconsumed event channels: progress events are dropped instead, per the
// package doc. It is the IJobContext analog
// (spec: Sdk/Jobs/IJobContext.cs, Backend/Jobs/JobContext.cs,
// Analysis 02 §6).
type RunContext struct {
	job *jobState
}

// Ctx returns the job's context. It is cancelled by Handle.Cancel and by
// Monitor.Close; long-running loops should select on Ctx().Done().
func (rc *RunContext) Ctx() context.Context { return rc.job.ctx }

// Paused reports whether the job is currently marked Paused. Informational
// only — use WaitIfPaused to actually honor a pause.
func (rc *RunContext) Paused() bool {
	return Status(rc.job.status.Load()) == StatusPaused
}

// WaitIfPaused blocks while the job is paused and returns nil once it is
// running again. It is the cooperative pause checkpoint: call it at the top
// of each work iteration. If the passed ctx or the job's own context is
// cancelled while waiting — including cancellation while paused — it
// returns that context's error, so cancelled jobs never stay stuck. A nil
// ctx is treated as context.Background().
func (rc *RunContext) WaitIfPaused(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	j := rc.job
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := j.ctx.Err(); err != nil {
			return err
		}
		// Read status and resume channel under one lock so a Resume
		// racing with this check cannot be missed: Resume closes the
		// channel that was current while it observed StatusPaused.
		j.mu.Lock()
		paused := Status(j.status.Load()) == StatusPaused
		resumed := j.resumeCh
		j.mu.Unlock()
		if !paused {
			return nil
		}
		select {
		case <-resumed:
		case <-ctx.Done():
			return ctx.Err()
		case <-j.ctx.Done():
			return j.ctx.Err()
		}
	}
}

// Report publishes a progress event with an explicit fraction complete and
// a status message. percent is clamped to [0,1]
// (spec: Sdk/Jobs/Percent.cs, Analysis 02 §3). It is a no-op once the job
// is terminal and never blocks.
func (rc *RunContext) Report(percent float64, message string) {
	j := rc.job
	j.mu.Lock()
	defer j.mu.Unlock()
	if Status(j.status.Load()).Terminal() {
		return
	}
	j.percent = clampPercent(percent)
	j.message = message
	j.doneBytes, j.totalBytes = 0, 0 // phase reports, not byte counters
	j.emit(Status(j.status.Load()), j.percent, j.rate, message, nil)
}

// ReportBytes publishes progress derived from byte counts: percent becomes
// done/total (clamped to [0,1]; unchanged when total <= 0) and Rate becomes
// a moving average over a ~2s trailing window of (time, cumulative-bytes)
// samples — the StreamProgressWrapper analog, which samples bytes+speed
// over a 1s window in the reference (spec: Sdk/Jobs/StreamProgressWrapper.cs,
// Analysis 02 §3; window widened to 2s per Backlog 0.5). Counter resets
// (done decreasing) restart the window. No-op once terminal; never blocks.
func (rc *RunContext) ReportBytes(done, total int64) {
	j := rc.job
	now := time.Now()
	j.mu.Lock()
	defer j.mu.Unlock()
	if Status(j.status.Load()).Terminal() {
		return
	}
	if j.rateWin == nil {
		j.rateWin = newRateWindow()
	}
	j.rate = j.rateWin.update(now, done)
	if total > 0 {
		j.percent = clampPercent(float64(done) / float64(total))
	}
	j.doneBytes, j.totalBytes = done, total
	j.message = fmt.Sprintf("%d / %d bytes", done, total)
	j.emit(Status(j.status.Load()), j.percent, j.rate, j.message, nil)
}
