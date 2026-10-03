// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package executor

import (
	"context"
	"testing"
	"time"
)

func TestGCRunnerCoalescing(t *testing.T) {
	// GarbageCollectorRunner.cs:35-48: skip inside the window, claim the
	// slot BEFORE running
	now := time.Now()
	calls := 0
	g := newGCRunner(time.Minute, func(context.Context) error { calls++; return nil })
	g.now = func() time.Time { return now }

	if err := g.runCoalesced(context.Background()); err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Fatalf("first run must execute: calls = %d", calls)
	}

	now = now.Add(30 * time.Second) // inside the window
	_ = g.runCoalesced(context.Background())
	_ = g.runCoalesced(context.Background())
	if calls != 1 {
		t.Errorf("runs inside the coalescing window must be skipped: calls = %d", calls)
	}

	now = now.Add(time.Minute) // window elapsed
	_ = g.runCoalesced(context.Background())
	if calls != 2 {
		t.Errorf("run after the window must execute: calls = %d", calls)
	}
}

func TestGCRunnerNilFn(t *testing.T) {
	g := newGCRunner(0, nil) // default interval, no wiring — silent no-op
	if err := g.runCoalesced(context.Background()); err != nil {
		t.Errorf("nil GC fn must be a no-op, got %v", err)
	}
	if g.interval != DefaultGCInterval {
		t.Errorf("interval default = %v, want %v", g.interval, DefaultGCInterval)
	}
}
