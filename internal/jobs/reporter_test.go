// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package jobs

import (
	"context"
	"testing"
)

type fakeReporter struct {
	percent float64
	message string
	waits   int
}

func (f *fakeReporter) Report(percent float64, message string) {
	f.percent, f.message = percent, message
}

func (f *fakeReporter) WaitIfPaused(ctx context.Context) error {
	f.waits++
	return ctx.Err()
}

func TestContextReporter(t *testing.T) {
	ctx := context.Background()
	// No reporter: both helpers are no-ops.
	Report(ctx, 0.5, "ignored")
	if err := WaitIfPaused(ctx); err != nil {
		t.Fatalf("no-reporter WaitIfPaused = %v", err)
	}

	rep := &fakeReporter{}
	ctx = WithReporter(ctx, rep)
	Report(ctx, 0.4, "backing up")
	if rep.percent != 0.4 || rep.message != "backing up" {
		t.Fatalf("report = %+v", rep)
	}
	if err := WaitIfPaused(ctx); err != nil {
		t.Fatalf("WaitIfPaused = %v", err)
	}
	if rep.waits != 1 {
		t.Fatalf("waits = %d", rep.waits)
	}

	// A nil reporter leaves the context untouched.
	if WithReporter(ctx, nil) != ctx {
		t.Fatal("WithReporter(nil) replaced the context")
	}
}
