// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package jobs

import (
	"context"
	"sync"
)

// Monitor submits and tracks live jobs. It is the IJobMonitor analog: the
// C# implementation is a DynamicData SourceCache<IJob, JobId> that removes
// finished jobs (spec: Sdk/Jobs/IJobMonitor.cs, Backend/Jobs/JobMonitor.cs,
// Analysis 02 §6; removal of finished jobs per Analysis 02 §3,
// DownloadsService). A Monitor is safe for concurrent use and usable at its
// zero-check-free constructor form only: create it with New.
type Monitor struct {
	mu     sync.Mutex
	jobs   map[string]*Handle
	closed bool
}

// New returns an empty, running Monitor.
func New() *Monitor {
	return &Monitor{jobs: make(map[string]*Handle)}
}

// Submit registers def and starts its job goroutine immediately, returning
// its Handle. The job is tracked by Jobs/JobsInGroup until it goes
// terminal; the Handle stays usable afterwards (see the package doc).
//
// If the Monitor is closed, def.Run is not executed: the returned Handle is
// already terminal with status Cancelled (and Wait reports
// context.Canceled), so callers can treat closed-monitor submits uniformly.
func (m *Monitor) Submit(def Def) *Handle {
	j := newJob(def, m)
	h := &Handle{job: j}

	m.mu.Lock()
	closed := m.closed
	if !closed {
		m.jobs[j.id] = h
	}
	m.mu.Unlock()

	if closed {
		// j is not shared yet: mark cancellation directly and record the
		// terminal state without ever calling def.Run.
		j.cancelRequested = true
		j.cancel()
		j.finalize(context.Canceled)
		return h
	}
	j.start()
	return h
}

// Jobs returns a snapshot of the live (not-yet-terminal) handles in no
// particular order. Terminal jobs are removed from tracking, mirroring the
// C# JobMonitor (Analysis 02 §3); their Handles remain fully usable.
func (m *Monitor) Jobs() []*Handle {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]*Handle, 0, len(m.jobs))
	for _, h := range m.jobs {
		out = append(out, h)
	}
	return out
}

// JobsInGroup returns a snapshot of the live handles whose Def.Group equals
// group (literal match, including ""). Phase 6 collection installs will
// pass the collection parent job's Handle.ID to find its child install jobs
// (spec: IJobMonitor group cancellation, Sdk/Jobs/IJobGroup.cs,
// Analysis 02 §3 "Cancellation/pause", §4).
func (m *Monitor) JobsInGroup(group string) []*Handle {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []*Handle
	for _, h := range m.jobs {
		if h.job.group == group {
			out = append(out, h)
		}
	}
	return out
}

// Close cancels all live jobs and refuses future ones (Submit on a closed
// Monitor returns an immediately-Cancelled Handle). It is the
// IJobMonitor.Cancel-all analog (Analysis 02 §3 "Cancellation/pause").
// Close is idempotent and does not wait for job goroutines to exit — use
// the Handles' Wait for that.
func (m *Monitor) Close() {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return
	}
	m.closed = true
	live := make([]*Handle, 0, len(m.jobs))
	for _, h := range m.jobs {
		live = append(live, h)
	}
	m.mu.Unlock()

	for _, h := range live {
		h.Cancel()
	}
}

// remove drops a terminal job from tracking. Called from jobState.finalize
// while the job's mutex is held — hence the lock order job.mu → Monitor.mu,
// which is never taken in reverse (no Monitor.mu holder touches job state).
func (m *Monitor) remove(j *jobState) {
	m.mu.Lock()
	delete(m.jobs, j.id)
	m.mu.Unlock()
}
