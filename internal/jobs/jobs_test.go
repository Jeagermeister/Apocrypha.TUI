// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package jobs

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"
)

// ---------------------------------------------------------------------------
// helpers
// ---------------------------------------------------------------------------

// drainClosed reads ch until it closes and returns every event seen. It
// fails the test if the channel is not closed within the timeout (every
// subscription must close after its terminal event).
func drainClosed(t *testing.T, ch <-chan Event) []Event {
	t.Helper()
	var out []Event
	deadline := time.After(5 * time.Second)
	for {
		select {
		case ev, ok := <-ch:
			if !ok {
				return out
			}
			out = append(out, ev)
		case <-deadline:
			t.Fatal("subscription channel not closed after terminal event")
		}
	}
}

// waitStatus polls until the handle reports want, or fails after 2s.
func waitStatus(t *testing.T, h *Handle, want Status) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for h.Status() != want {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for status %v (have %v)", want, h.Status())
		}
		time.Sleep(time.Millisecond)
	}
}

// blockingDef returns a Def whose Run parks on the job context until
// cancelled, signaling start first.
func blockingDef(name string, started chan<- struct{}) Def {
	return Def{Name: name, Run: func(rc *RunContext) error {
		if started != nil {
			close(started)
		}
		<-rc.Ctx().Done()
		return rc.Ctx().Err()
	}}
}

// ---------------------------------------------------------------------------
// 1. happy path
// ---------------------------------------------------------------------------

func TestHappyPath(t *testing.T) {
	m := New()
	defer m.Close()

	release := make(chan struct{})
	h := m.Submit(Def{Name: "happy", Run: func(rc *RunContext) error {
		<-release // let the test subscribe before any progress is emitted
		rc.Report(0, "starting")
		rc.Report(0.5, "halfway")
		rc.Report(1, "done")
		return nil
	}})
	ch := h.Events()
	close(release)

	evs := drainClosed(t, ch) // returns only once the channel closed
	if len(evs) == 0 {
		t.Fatal("no events received")
	}

	// Exactly one terminal event, and it is last: Completed.
	terminals := 0
	for i, ev := range evs {
		if ev.JobID != h.ID() {
			t.Errorf("event %d: JobID = %q, want %q", i, ev.JobID, h.ID())
		}
		if ev.At.IsZero() {
			t.Errorf("event %d: At is zero", i)
		}
		if ev.Status.Terminal() {
			terminals++
			if i != len(evs)-1 {
				t.Errorf("terminal event at index %d of %d, want last", i, len(evs))
			}
			if ev.Status != StatusCompleted {
				t.Errorf("terminal status = %v, want Completed", ev.Status)
			}
			if ev.Err != nil {
				t.Errorf("terminal Err = %v, want nil", ev.Err)
			}
		}
	}
	if terminals != 1 {
		t.Fatalf("got %d terminal events, want exactly 1", terminals)
	}

	// Ordered progress: 0% / 50% / 100% with messages, in emission order.
	// (The Running transition event may or may not precede them depending
	// on subscription timing; it carries an empty message.)
	var msgs []string
	var pcts []float64
	for _, ev := range evs {
		if ev.Status.Terminal() || ev.Message == "" {
			continue
		}
		msgs = append(msgs, ev.Message)
		pcts = append(pcts, ev.Percent)
	}
	wantMsgs := []string{"starting", "halfway", "done"}
	wantPcts := []float64{0, 0.5, 1}
	if fmt.Sprint(msgs) != fmt.Sprint(wantMsgs) {
		t.Errorf("messages = %v, want %v", msgs, wantMsgs)
	}
	if fmt.Sprint(pcts) != fmt.Sprint(wantPcts) {
		t.Errorf("percents = %v, want %v", pcts, wantPcts)
	}

	if st := h.Status(); st != StatusCompleted {
		t.Errorf("Status() = %v, want Completed", st)
	}
	if err := h.Wait(context.Background()); err != nil {
		t.Errorf("Wait = %v, want nil", err)
	}
}

// ---------------------------------------------------------------------------
// 2. failure
// ---------------------------------------------------------------------------

func TestFailure(t *testing.T) {
	m := New()
	defer m.Close()

	boom := errors.New("boom")
	h := m.Submit(Def{Name: "fail", Run: func(rc *RunContext) error {
		rc.Report(0.25, "about to break")
		return boom
	}})

	err := h.Wait(context.Background())
	if !errors.Is(err, boom) {
		t.Fatalf("Wait = %v, want errors.Is(err, boom)", err)
	}
	if err != boom {
		t.Errorf("Wait = %v, want the exact Run error", err)
	}
	if st := h.Status(); st != StatusFailed {
		t.Errorf("Status() = %v, want Failed", st)
	}

	// Post-terminal Events(): replay the terminal event, then close.
	evs := drainClosed(t, h.Events())
	if len(evs) != 1 {
		t.Fatalf("replay gave %d events, want exactly the terminal one", len(evs))
	}
	ev := evs[0]
	if ev.Status != StatusFailed {
		t.Errorf("terminal status = %v, want Failed", ev.Status)
	}
	if !errors.Is(ev.Err, boom) {
		t.Errorf("terminal Err = %v, want boom", ev.Err)
	}
	if ev.Percent != 0.25 {
		t.Errorf("terminal Percent = %v, want last reported 0.25", ev.Percent)
	}
}

// ---------------------------------------------------------------------------
// 3. cancel of a running job
// ---------------------------------------------------------------------------

func TestCancelRunning(t *testing.T) {
	m := New()
	defer m.Close()

	started := make(chan struct{})
	h := m.Submit(blockingDef("long", started))
	<-started
	waitStatus(t, h, StatusRunning)

	begin := time.Now()
	h.Cancel()
	h.Cancel() // idempotent

	wctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	err := h.Wait(wctx)
	if wctx.Err() != nil {
		t.Fatalf("job did not reach terminal state within 5s of Cancel (err=%v)", err)
	}
	if elapsed := time.Since(begin); elapsed > 100*time.Millisecond {
		t.Errorf("Cancel→terminal took %v, want <100ms", elapsed)
	}
	if st := h.Status(); st != StatusCancelled {
		t.Errorf("Status() = %v, want Cancelled", st)
	}
	if !errors.Is(err, context.Canceled) {
		t.Errorf("Wait = %v, want context.Canceled", err)
	}

	evs := drainClosed(t, h.Events())
	if len(evs) != 1 || evs[0].Status != StatusCancelled {
		t.Errorf("post-terminal replay = %v, want single Cancelled event", evs)
	}
}

// ---------------------------------------------------------------------------
// 4. cancel while paused
// ---------------------------------------------------------------------------

func TestCancelWhilePaused(t *testing.T) {
	m := New()
	defer m.Close()

	h := m.Submit(Def{Name: "pausable", Run: func(rc *RunContext) error {
		for {
			if err := rc.WaitIfPaused(rc.Ctx()); err != nil {
				return err
			}
			select {
			case <-rc.Ctx().Done():
				return rc.Ctx().Err()
			default:
			}
			time.Sleep(2 * time.Millisecond)
		}
	}})
	waitStatus(t, h, StatusRunning)

	h.Pause()
	waitStatus(t, h, StatusPaused)
	time.Sleep(20 * time.Millisecond) // let the goroutine park in WaitIfPaused

	begin := time.Now()
	h.Cancel() // must unblock the parked checkpoint, not deadlock

	wctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	err := h.Wait(wctx)
	if wctx.Err() != nil {
		t.Fatalf("paused job stuck after Cancel (err=%v)", err)
	}
	if elapsed := time.Since(begin); elapsed > time.Second {
		t.Errorf("Cancel-while-paused took %v, want prompt", elapsed)
	}
	if st := h.Status(); st != StatusCancelled {
		t.Errorf("Status() = %v, want Cancelled", st)
	}
	if !errors.Is(err, context.Canceled) {
		t.Errorf("Wait = %v, want context.Canceled", err)
	}
}

// ---------------------------------------------------------------------------
// 5. pause/resume progress flow
// ---------------------------------------------------------------------------

func TestPauseResumeProgress(t *testing.T) {
	m := New()
	defer m.Close()

	h := m.Submit(Def{Name: "ticker", Run: func(rc *RunContext) error {
		for i := int64(1); ; i++ {
			if err := rc.WaitIfPaused(rc.Ctx()); err != nil {
				return err
			}
			select {
			case <-rc.Ctx().Done():
				return rc.Ctx().Err()
			default:
			}
			rc.ReportBytes(i*1000, 1<<30)
			time.Sleep(5 * time.Millisecond)
		}
	}})
	ch := h.Events()
	waitStatus(t, h, StatusRunning)

	// See some progress first.
	var lastBeforePause float64
	seen := 0
	for seen < 3 {
		select {
		case ev := <-ch:
			if !ev.Status.Terminal() {
				lastBeforePause = ev.Percent
				seen++
			}
		case <-time.After(2 * time.Second):
			t.Fatal("no progress events while Running")
		}
	}

	h.Pause()
	waitStatus(t, h, StatusPaused)
	time.Sleep(50 * time.Millisecond) // let the goroutine park in WaitIfPaused
	settleWall := time.Now()

	// While paused and settled: no progress events emitted for >=100ms.
	// Stragglers emitted before settling carry At < settleWall.
	quiet := time.After(150 * time.Millisecond)
	stragglers := 0
quiesce:
	for {
		select {
		case ev, ok := <-ch:
			if !ok {
				t.Fatal("subscription closed while job was only paused")
			}
			if ev.At.After(settleWall) && !ev.Status.Terminal() && ev.Status != StatusPaused {
				t.Fatalf("progress event %v during pause (At=%v)", ev.Status, ev.At)
			}
			stragglers++
		case <-quiet:
			break quiesce
		}
	}
	t.Logf("pause window: %d buffered straggler events, none emitted after settle", stragglers)

	resumeWall := time.Now()
	h.Resume()
	waitStatus(t, h, StatusRunning)

	// Progress flows again after Resume.
	deadline := time.After(2 * time.Second)
	gotProgress := false
	for !gotProgress {
		select {
		case ev, ok := <-ch:
			if !ok {
				t.Fatal("subscription closed after Resume")
			}
			if !ev.Status.Terminal() && ev.Status != StatusPaused &&
				ev.At.After(resumeWall) && ev.Percent > lastBeforePause {
				gotProgress = true
			}
		case <-deadline:
			t.Fatal("no progress events after Resume")
		}
	}

	h.Cancel()
	if err := h.Wait(context.Background()); !errors.Is(err, context.Canceled) {
		t.Errorf("Wait = %v, want context.Canceled", err)
	}
	drainClosed(t, ch) // terminal event arrives, then the channel closes
}

// ---------------------------------------------------------------------------
// 6. rate estimation
// ---------------------------------------------------------------------------

func TestReportBytesRate(t *testing.T) {
	m := New()
	defer m.Close()

	const step = int64(10_000) // bytes per report
	const interval = 20 * time.Millisecond
	h := m.Submit(Def{Name: "rated", Run: func(rc *RunContext) error {
		for i := int64(1); i <= 10; i++ {
			rc.ReportBytes(i*step, 1_000_000)
			if i < 10 {
				time.Sleep(interval)
			}
		}
		return nil
	}})
	ch := h.Events()
	if err := h.Wait(context.Background()); err != nil {
		t.Fatalf("Wait = %v, want nil", err)
	}

	evs := drainClosed(t, ch)
	var maxRate, lastProgressRate, lastProgressPct float64
	for _, ev := range evs {
		if ev.Status.Terminal() || ev.Rate == 0 {
			continue
		}
		if ev.Rate > maxRate {
			maxRate = ev.Rate
		}
		lastProgressRate = ev.Rate
		lastProgressPct = ev.Percent
	}
	// True rate ≈ step/interval = 500_000 B/s. Accept a wide plausible
	// band (sleeps only overshoot, lowering the measured rate).
	if maxRate <= 0 {
		t.Fatal("Rate never became > 0")
	}
	if lastProgressRate < 50_000 || lastProgressRate > 5_000_000 {
		t.Errorf("final Rate = %.0f B/s, want within [5e4, 5e6] of ~5e5", lastProgressRate)
	}
	if lastProgressPct != 0.1 { // 100_000 / 1_000_000
		t.Errorf("final Percent = %v, want 0.1", lastProgressPct)
	}
}

// ---------------------------------------------------------------------------
// 7. backpressure
// ---------------------------------------------------------------------------

func spamDef(release <-chan struct{}, reports int) Def {
	return Def{Name: "spam", Run: func(rc *RunContext) error {
		<-release
		for i := 0; i < reports; i++ {
			rc.Report(float64(i)/float64(reports), "spam")
		}
		return nil
	}}
}

func TestBackpressureNoSubscribers(t *testing.T) {
	m := New()
	defer m.Close()

	release := make(chan struct{})
	h := m.Submit(spamDef(release, 10_000))
	close(release)

	wctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := h.Wait(wctx); err != nil {
		t.Fatalf("Wait = %v; job must complete fast with zero subscribers", err)
	}
	if st := h.Status(); st != StatusCompleted {
		t.Errorf("Status() = %v, want Completed", st)
	}
}

func TestBackpressureStalledSubscriber(t *testing.T) {
	m := New()
	defer m.Close()

	release := make(chan struct{})
	h := m.Submit(spamDef(release, 10_000))
	// Both subscribers attach BEFORE any progress is emitted (Run is gated
	// on release): one drains, one never reads.
	draining := h.Events()
	stalled := h.Events()
	close(release)

	begin := time.Now()
	wctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := h.Wait(wctx); err != nil {
		t.Fatalf("Wait = %v; job goroutine must never block on a stalled subscriber", err)
	}
	if elapsed := time.Since(begin); elapsed > 5*time.Second {
		t.Errorf("10k reports with a stalled subscriber took %v, want fast", elapsed)
	}

	// Both subscriptions still deliver the terminal event, then close.
	for name, ch := range map[string]<-chan Event{"draining": draining, "stalled": stalled} {
		evs := drainClosed(t, ch)
		if len(evs) == 0 {
			t.Fatalf("%s subscriber got no events", name)
		}
		last := evs[len(evs)-1]
		if last.Status != StatusCompleted {
			t.Errorf("%s subscriber: last event = %v, want Completed", name, last.Status)
		}
		terminals := 0
		for _, ev := range evs {
			if ev.Status.Terminal() {
				terminals++
			}
		}
		if terminals != 1 {
			t.Errorf("%s subscriber: %d terminal events, want exactly 1", name, terminals)
		}
		if name == "draining" && len(evs) < 2 {
			t.Errorf("draining subscriber got only %d events, want progress + terminal", len(evs))
		}
		if name == "stalled" && len(evs) > eventBuffer+1 {
			t.Errorf("stalled subscriber buffered %d events, want <= cap+terminal", len(evs))
		}
	}
}

// ---------------------------------------------------------------------------
// 8. groups
// ---------------------------------------------------------------------------

func TestGroups(t *testing.T) {
	m := New()
	defer m.Close()

	release := make(chan struct{})
	parent := m.Submit(Def{Name: "collection", Run: func(rc *RunContext) error {
		<-release
		return nil
	}})
	// Children carry the parent's ID as Group — the Phase 6 collection
	// install pattern (Analysis 02 §4).
	child1 := m.Submit(Def{Name: "mod-a", Group: parent.ID(), Run: func(rc *RunContext) error {
		<-rc.Ctx().Done()
		return rc.Ctx().Err()
	}})
	child2 := m.Submit(Def{Name: "mod-b", Group: parent.ID(), Run: func(rc *RunContext) error {
		<-rc.Ctx().Done()
		return rc.Ctx().Err()
	}})
	other := m.Submit(Def{Name: "unrelated", Group: "elsewhere", Run: func(rc *RunContext) error {
		<-rc.Ctx().Done()
		return rc.Ctx().Err()
	}})
	defer other.Cancel()

	kids := m.JobsInGroup(parent.ID())
	if len(kids) != 2 {
		t.Fatalf("JobsInGroup(%q) = %d handles, want 2", parent.ID(), len(kids))
	}
	ids := map[string]bool{kids[0].ID(): true, kids[1].ID(): true}
	if !ids[child1.ID()] || !ids[child2.ID()] {
		t.Errorf("JobsInGroup returned %v, want both children", kids)
	}

	// Parent completing doesn't disturb the children.
	close(release)
	if err := parent.Wait(context.Background()); err != nil {
		t.Fatalf("parent Wait = %v, want nil", err)
	}
	if st := parent.Status(); st != StatusCompleted {
		t.Errorf("parent Status = %v, want Completed", st)
	}
	kids = m.JobsInGroup(parent.ID())
	if len(kids) != 2 {
		t.Fatalf("after parent completion JobsInGroup = %d, want 2 (children live)", len(kids))
	}
	for _, k := range kids {
		if st := k.Status(); st != StatusRunning && st != StatusCreated {
			t.Errorf("child %q status = %v, want live", k.Name(), st)
		}
	}
	// Parent left tracking; children remain.
	live := m.Jobs()
	for _, hh := range live {
		if hh.ID() == parent.ID() {
			t.Error("terminal parent still tracked by Monitor.Jobs()")
		}
	}

	child1.Cancel()
	child2.Cancel()
	if err := child1.Wait(context.Background()); !errors.Is(err, context.Canceled) {
		t.Errorf("child1 Wait = %v", err)
	}
	if err := child2.Wait(context.Background()); !errors.Is(err, context.Canceled) {
		t.Errorf("child2 Wait = %v", err)
	}
	if got := len(m.JobsInGroup(parent.ID())); got != 0 {
		t.Errorf("JobsInGroup after child cancellation = %d, want 0", got)
	}
}

// ---------------------------------------------------------------------------
// 9. stress
// ---------------------------------------------------------------------------

func TestStressConcurrentJobs(t *testing.T) {
	m := New()
	defer m.Close()

	const n = 50
	handles := make([]*Handle, n)
	for i := range n {
		handles[i] = m.Submit(Def{
			Name:  fmt.Sprintf("stress-%02d", i),
			Group: fmt.Sprintf("g%d", i%3),
			Run: func(rc *RunContext) error {
				for k := 0; k < 25; k++ {
					if err := rc.WaitIfPaused(rc.Ctx()); err != nil {
						return err
					}
					select {
					case <-rc.Ctx().Done():
						return rc.Ctx().Err()
					default:
					}
					rc.ReportBytes(int64(k+1)*40, 1000)
					if i%7 == 0 && k == 24 {
						return fmt.Errorf("stress failure %d", i)
					}
				}
				return nil
			},
		})
	}

	var wg sync.WaitGroup
	for i, h := range handles {
		switch {
		case i%2 == 0: // actively draining subscriber
			wg.Go(func() {
				for range h.Events() {
				}
			})
		default: // stalled subscriber, never read
			_ = h.Events()
		}
		wg.Go(func() { // concurrent lifecycle pokes
			switch i % 5 {
			case 0:
				h.Pause()
				time.Sleep(time.Millisecond)
				h.Resume()
			case 2:
				h.Pause()
				h.Resume()
				h.Pause()
				h.Resume()
			case 3:
				time.Sleep(2 * time.Millisecond)
				h.Cancel()
			case 4:
				_ = h.Status()
				_ = h.Events() // late subscriber (may replay-or-close)
			}
		})
	}

	wctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	for _, h := range handles {
		if err := h.Wait(wctx); wctx.Err() != nil {
			t.Fatalf("timed out waiting for %s (err=%v) — deadlock?", h.Name(), err)
		}
	}
	wg.Wait()

	for _, h := range handles {
		if st := h.Status(); !st.Terminal() {
			t.Errorf("%s: Status() = %v, want terminal", h.Name(), st)
		}
		// Handles stay usable after terminal: Wait must return instantly.
		if err := h.Wait(context.Background()); err != nil &&
			!errors.Is(err, context.Canceled) && h.Status() != StatusFailed {
			t.Errorf("%s: post-terminal Wait = %v", h.Name(), err)
		}
	}
	if got := len(m.Jobs()); got != 0 {
		t.Errorf("Monitor.Jobs() = %d after all jobs terminal, want 0", got)
	}
	for g := range 3 {
		if got := len(m.JobsInGroup(fmt.Sprintf("g%d", g))); got != 0 {
			t.Errorf("JobsInGroup(g%d) = %d after drain, want 0", g, got)
		}
	}
}

// ---------------------------------------------------------------------------
// 10. Wait-context semantics
// ---------------------------------------------------------------------------

// TestWaitContextIsIndependent documents and verifies the chosen semantic:
// cancelling the context passed to Wait aborts the WAIT (returning
// ctx.Err()) while the job itself keeps running; only Handle.Cancel stops
// the job.
func TestWaitContextIsIndependent(t *testing.T) {
	m := New()
	defer m.Close()

	started := make(chan struct{})
	h := m.Submit(blockingDef("unaffected", started))
	<-started

	wctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	err := h.Wait(wctx)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Wait = %v, want context.DeadlineExceeded", err)
	}
	if st := h.Status(); st != StatusRunning {
		t.Fatalf("job Status = %v after aborted Wait, want still Running", st)
	}

	h.Cancel()
	if err := h.Wait(context.Background()); !errors.Is(err, context.Canceled) {
		t.Fatalf("second Wait = %v, want context.Canceled", err)
	}
	if st := h.Status(); st != StatusCancelled {
		t.Errorf("Status() = %v, want Cancelled", st)
	}
}

// ---------------------------------------------------------------------------
// extras: enum tables, no-ops on terminal, closed monitor, panics
// ---------------------------------------------------------------------------

func TestStatusStringAndTerminal(t *testing.T) {
	tests := []struct {
		status   Status
		wantStr  string
		terminal bool
	}{
		{StatusCreated, "Created", false},
		{StatusRunning, "Running", false},
		{StatusPaused, "Paused", false},
		{StatusCompleted, "Completed", true},
		{StatusCancelled, "Cancelled", true},
		{StatusFailed, "Failed", true},
		{Status(42), "Status(42)", false},
	}
	for _, tc := range tests {
		if got := tc.status.String(); got != tc.wantStr {
			t.Errorf("Status(%d).String() = %q, want %q", int(tc.status), got, tc.wantStr)
		}
		if got := tc.status.Terminal(); got != tc.terminal {
			t.Errorf("%v.Terminal() = %v, want %v", tc.status, got, tc.terminal)
		}
	}
}

func TestPauseResumeCancelNoopOnTerminal(t *testing.T) {
	m := New()
	defer m.Close()

	for _, tc := range []struct {
		name string
		def  Def
		want Status
	}{
		{"completed", Def{Name: "c", Run: func(*RunContext) error { return nil }}, StatusCompleted},
		{"failed", Def{Name: "f", Run: func(*RunContext) error { return errors.New("x") }}, StatusFailed},
	} {
		h := m.Submit(tc.def)
		if err := h.Wait(context.Background()); err != nil && tc.want != StatusFailed {
			t.Fatalf("%s: Wait = %v", tc.name, err)
		}
		h.Pause()
		h.Resume()
		h.Pause()
		h.Cancel()
		if st := h.Status(); st != tc.want {
			t.Errorf("%s: Status() = %v after Pause/Resume/Cancel, want %v", tc.name, st, tc.want)
		}
		// The terminal event must not be duplicated or superseded.
		evs := drainClosed(t, h.Events())
		if len(evs) != 1 || evs[0].Status != tc.want {
			t.Errorf("%s: replay = %v, want single %v event", tc.name, evs, tc.want)
		}
	}
}

func TestSubmitAfterClose(t *testing.T) {
	m := New()

	ran := false
	live := m.Submit(blockingDef("live", nil))
	m.Close()
	m.Close() // idempotent

	h := m.Submit(Def{Name: "too-late", Run: func(*RunContext) error {
		ran = true
		return nil
	}})
	if ran {
		t.Error("Run executed on a closed Monitor")
	}
	if st := h.Status(); st != StatusCancelled {
		t.Errorf("Status() = %v, want Cancelled", st)
	}
	if err := h.Wait(context.Background()); !errors.Is(err, context.Canceled) {
		t.Errorf("Wait = %v, want context.Canceled", err)
	}
	evs := drainClosed(t, h.Events())
	if len(evs) != 1 || evs[0].Status != StatusCancelled {
		t.Errorf("replay = %v, want single Cancelled event", evs)
	}
	// Close cancelled the pre-existing live job; waiting for it also
	// guarantees its untracking has completed.
	if err := live.Wait(context.Background()); !errors.Is(err, context.Canceled) {
		t.Errorf("live job Wait = %v after Close, want context.Canceled", err)
	}
	if got := len(m.Jobs()); got != 0 {
		t.Errorf("Jobs() = %d after Close, want 0", got)
	}
}

func TestPanicFailsJob(t *testing.T) {
	m := New()
	defer m.Close()

	h := m.Submit(Def{Name: "panicky", Run: func(*RunContext) error {
		panic("kaboom")
	}})
	err := h.Wait(context.Background())
	if err == nil {
		t.Fatal("Wait = nil after panic, want error")
	}
	if st := h.Status(); st != StatusFailed {
		t.Errorf("Status() = %v, want Failed", st)
	}
	evs := drainClosed(t, h.Events())
	if len(evs) == 0 || evs[len(evs)-1].Status != StatusFailed || evs[len(evs)-1].Err == nil {
		t.Errorf("terminal event = %+v, want Failed with Err set", evs)
	}
}

func TestMultipleSubscribersAllSeeTerminal(t *testing.T) {
	m := New()
	defer m.Close()

	release := make(chan struct{})
	h := m.Submit(Def{Name: "multi", Run: func(*RunContext) error {
		<-release
		return nil
	}})
	const subs = 5
	chans := make([]<-chan Event, subs)
	for i := range chans {
		chans[i] = h.Events()
	}
	close(release)
	if err := h.Wait(context.Background()); err != nil {
		t.Fatalf("Wait = %v", err)
	}
	for i, ch := range chans {
		evs := drainClosed(t, ch)
		last := evs[len(evs)-1]
		if last.Status != StatusCompleted {
			t.Errorf("subscriber %d: last event = %v, want Completed", i, last.Status)
		}
	}
}

func TestUniqueIDs(t *testing.T) {
	m := New()
	defer m.Close()
	seen := map[string]bool{}
	for range 100 {
		h := m.Submit(Def{Name: "id", Run: func(*RunContext) error { return nil }})
		if seen[h.ID()] {
			t.Fatalf("duplicate job ID %q", h.ID())
		}
		seen[h.ID()] = true
		_ = h.Wait(context.Background())
	}
}
