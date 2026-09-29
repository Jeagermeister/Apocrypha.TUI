// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package jobs

import "time"

// rateWindowAge is the trailing window over which ReportBytes averages the
// byte rate (~2s per Backlog 0.5; the C# StreamProgressWrapper samples over
// 1s — spec: Sdk/Jobs/StreamProgressWrapper.cs, Analysis 02 §3).
const rateWindowAge = 2 * time.Second

// rateSample is one (time, cumulative-bytes) observation.
type rateSample struct {
	at    time.Time
	bytes int64
}

// rateWindow computes a bytes/sec moving average over a trailing time
// window. Not goroutine-safe on its own; callers hold the job mutex.
type rateWindow struct {
	samples []rateSample
}

func newRateWindow() *rateWindow { return &rateWindow{} }

// update records the cumulative byte count observed at now and returns the
// average rate over the trailing window, or 0 while it cannot be computed
// (fewer than two usable samples, or zero elapsed time).
//
// The newest sample older than the window is kept as the rate baseline, so
// the average spans (at least) the full window even at low sample rates.
func (w *rateWindow) update(now time.Time, done int64) float64 {
	if n := len(w.samples); n > 0 && done < w.samples[n-1].bytes {
		// Cumulative counter went backwards (e.g. a restarted transfer):
		// drop the history rather than report a nonsense rate.
		w.samples = w.samples[:0]
	}
	w.samples = append(w.samples, rateSample{at: now, bytes: done})

	cutoff := now.Add(-rateWindowAge)
	keep := 0
	for keep+1 < len(w.samples) && w.samples[keep+1].at.Before(cutoff) {
		keep++
	}
	if keep > 0 {
		w.samples = append(w.samples[:0], w.samples[keep:]...)
	}

	if len(w.samples) < 2 {
		return 0
	}
	oldest := w.samples[0]
	newest := w.samples[len(w.samples)-1]
	dt := newest.at.Sub(oldest.at).Seconds()
	if dt <= 0 {
		return 0
	}
	rate := float64(newest.bytes-oldest.bytes) / dt
	if rate < 0 {
		return 0
	}
	return rate
}
