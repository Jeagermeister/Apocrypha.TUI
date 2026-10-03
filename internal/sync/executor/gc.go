// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package executor

import (
	"context"
	"sync"
	"time"
)

// DefaultGCInterval is the coalescing window for post-apply garbage
// collection: "a burst of applies ... coalesces to a single GC" (spec:
// MAIN:53-58 ArchiveGcCoalesceInterval = 2 minutes).
const DefaultGCInterval = 2 * time.Minute

// gcRunner coalesces GC invocations — the GarbageCollectorRunner port
// (GarbageCollectorRunner.cs:35-48): lock, skip when the last run is newer
// than the interval, CLAIM THE SLOT BEFORE RUNNING (so concurrent applies
// during a long GC don't queue a second one).
type gcRunner struct {
	mu       sync.Mutex
	last     time.Time
	interval time.Duration
	fn       func(ctx context.Context) error
	now      func() time.Time // injectable for tests
}

func newGCRunner(interval time.Duration, fn func(ctx context.Context) error) *gcRunner {
	if interval <= 0 {
		interval = DefaultGCInterval
	}
	return &gcRunner{interval: interval, fn: fn, now: time.Now}
}

// runCoalesced executes the GC function unless one ran within the interval.
// A nil function is a silent no-op (GC wiring is optional until the CAS
// refcount sweep lands as a composed default).
func (g *gcRunner) runCoalesced(ctx context.Context) error {
	g.mu.Lock()
	now := g.now()
	if !g.last.IsZero() && now.Sub(g.last) < g.interval {
		g.mu.Unlock()
		return nil // coalesced away
	}
	g.last = now // claim BEFORE running (:37-47)
	g.mu.Unlock()
	if g.fn == nil {
		return nil
	}
	return g.fn(ctx)
}
