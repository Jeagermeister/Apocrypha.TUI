// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package jobs

import "context"

// Reporter is the progress/pause surface a long operation can discover from
// its context. *RunContext implements it, so a job body can hand its context
// to domain code (executor phases, downloads) without importing the UI:
//
//	ctx = jobs.WithReporter(rc.Ctx(), rc)
//	...
//	jobs.Report(ctx, 0.4, "backing up")
//	if err := jobs.WaitIfPaused(ctx); err != nil { return err }
//
// With no reporter in the context both helpers are cheap no-ops, which keeps
// the CLI and unit tests unchanged.
type Reporter interface {
	Report(percent float64, message string)
	WaitIfPaused(ctx context.Context) error
}

type reporterKey struct{}

// WithReporter returns a context carrying r. A nil r leaves ctx unchanged.
func WithReporter(ctx context.Context, r Reporter) context.Context {
	if r == nil {
		return ctx
	}
	return context.WithValue(ctx, reporterKey{}, r)
}

func reporterFrom(ctx context.Context) (Reporter, bool) {
	if ctx == nil {
		return nil, false
	}
	r, ok := ctx.Value(reporterKey{}).(Reporter)
	return r, ok
}

// Report publishes a phase/progress update if ctx carries a Reporter.
func Report(ctx context.Context, percent float64, message string) {
	if r, ok := reporterFrom(ctx); ok {
		r.Report(percent, message)
	}
}

// ReportBytes publishes byte progress if ctx carries a Reporter that supports
// it (the job RunContext does; lightweight test reporters may not).
func ReportBytes(ctx context.Context, done, total int64) {
	if r, ok := reporterFrom(ctx); ok {
		if br, ok := r.(interface{ ReportBytes(int64, int64) }); ok {
			br.ReportBytes(done, total)
		}
	}
}

// WaitIfPaused blocks while the job is paused if ctx carries a Reporter.
// It returns nil immediately otherwise. Callers should check it at safe
// checkpoints (between work phases), not while holding a database write
// transaction.
func WaitIfPaused(ctx context.Context) error {
	if r, ok := reporterFrom(ctx); ok {
		return r.WaitIfPaused(ctx)
	}
	return nil
}

// Compile-time proof the job-side context satisfies the reporter contract.
var _ Reporter = (*RunContext)(nil)
