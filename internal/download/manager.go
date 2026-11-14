// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package download

import (
	"context"
	"log/slog"
	"os"
	"sort"
	"sync"
	"time"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/jobs"
)

// Info is the downloads-table row (DownloadInfo.cs field-for-field subset).
type Info struct {
	ID              string
	Name            string
	Game            string
	Destination     string
	PageURL         string
	FileSize        int64
	DownloadedBytes int64
	Progress        float64
	Rate            float64
	Status          string // queued, running, paused, completed, failed, cancelled
	Error           string
	CompletedAt     time.Time
}

// Manager submits download jobs to its own job monitor and retains completed
// rows. The TUI Downloads screen reads List; changes are coalesced through
// Changes.
type Manager struct {
	Jobs *jobs.Monitor
	DL   *Downloader

	mu      sync.Mutex
	infos   map[string]*Info
	handles map[string]*jobs.Handle
	order   []string
	changes chan struct{}
}

// NewManager builds a manager with a default downloader.
func NewManager(hcJobs *jobs.Monitor) *Manager {
	if hcJobs == nil {
		hcJobs = jobs.New()
	}
	return &Manager{
		Jobs: hcJobs, DL: NewDownloader(nil),
		infos: map[string]*Info{}, handles: map[string]*jobs.Handle{},
		changes: make(chan struct{}, 1),
	}
}

// Changes signals that List changed (coalesced; never blocks).
func (m *Manager) Changes() <-chan struct{} { return m.changes }

func (m *Manager) notify() {
	select {
	case m.changes <- struct{}{}:
	default:
	}
}

// Start submits one download and begins tracking its job events.
func (m *Manager) Start(req Request) *jobs.Handle {
	info := &Info{
		Name: req.Name, Game: req.Game, Destination: req.Destination,
		PageURL: req.PageURL, FileSize: req.ExpectedSize, Status: "queued",
	}
	// The job ID is assigned at Submit; the watch goroutine fills it.
	h := m.Jobs.Submit(jobs.Def{
		Name: req.Name, Kind: "download",
		Run: func(rc *jobs.RunContext) error {
			res, err := m.DL.Download(rc.Ctx(), req, rc)
			if err == nil && req.After != nil {
				err = req.After(rc.Ctx(), res.Path)
			}
			if err != nil && req.CleanupOnFailure {
				_ = os.Remove(req.Destination)
				_ = os.Remove(statePath(req.Destination))
			}
			return err
		},
	})
	m.mu.Lock()
	info.ID = h.ID()
	m.infos[info.ID] = info
	m.handles[info.ID] = h
	m.order = append(m.order, info.ID)
	m.mu.Unlock()
	m.notify()
	go m.watch(h)
	return h
}

// watch bridges job events into the row. A failure is also written to the
// application log: the Downloads screen's message log is in-memory, so a
// restart would otherwise be the only record of why a transfer died.
func (m *Manager) watch(h *jobs.Handle) {
	for ev := range h.Events() {
		m.mu.Lock()
		if info := m.infos[h.ID()]; info != nil {
			info.Status = statusLabel(ev.Status)
			info.Progress = ev.Percent
			info.Rate = ev.Rate
			info.DownloadedBytes = ev.Done
			if ev.Total > 0 {
				info.FileSize = ev.Total
			}
			if ev.Err != nil {
				info.Error = ev.Err.Error()
			}
			if ev.Status.Terminal() {
				info.CompletedAt = time.Now()
				if ev.Status == jobs.StatusCompleted && info.FileSize > 0 {
					info.DownloadedBytes = info.FileSize
					info.Progress = 1
				}
			}
			if ev.Status == jobs.StatusFailed {
				slog.Error("download failed", "name", info.Name, "game", info.Game,
					"destination", info.Destination, "error", info.Error)
			}
		}
		m.mu.Unlock()
		m.notify()
	}
}

func statusLabel(s jobs.Status) string {
	switch s {
	case jobs.StatusCreated:
		return "queued"
	case jobs.StatusRunning:
		return "running"
	case jobs.StatusPaused:
		return "paused"
	case jobs.StatusCompleted:
		return "completed"
	case jobs.StatusFailed:
		return "failed"
	case jobs.StatusCancelled:
		return "cancelled"
	default:
		return "unknown"
	}
}

// List returns rows in submission order.
func (m *Manager) List() []Info {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Info, 0, len(m.order))
	for _, id := range m.order {
		if info := m.infos[id]; info != nil {
			out = append(out, *info)
		}
	}
	return out
}

// Get returns one row.
func (m *Manager) Get(id string) (Info, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	info, ok := m.infos[id]
	if !ok {
		return Info{}, false
	}
	return *info, true
}

// Pause pauses one job.
func (m *Manager) Pause(id string) {
	if h := m.handle(id); h != nil {
		h.Pause()
	}
}

// Resume resumes one job.
func (m *Manager) Resume(id string) {
	if h := m.handle(id); h != nil {
		h.Resume()
	}
}

// Cancel cancels one job.
func (m *Manager) Cancel(id string) {
	if h := m.handle(id); h != nil {
		h.Cancel()
	}
}

// PauseAll pauses every live row (optionally one game; "" = all).
func (m *Manager) PauseAll(game string) {
	for _, h := range m.live(game) {
		h.Pause()
	}
}

// ResumeAll resumes every paused row.
func (m *Manager) ResumeAll(game string) {
	for _, h := range m.live(game) {
		h.Resume()
	}
}

// CancelAll cancels every live row.
func (m *Manager) CancelAll(game string) {
	for _, h := range m.live(game) {
		h.Cancel()
	}
}

func (m *Manager) live(game string) []*jobs.Handle {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []*jobs.Handle
	for _, id := range m.order {
		info, h := m.infos[id], m.handles[id]
		if info == nil || h == nil || h.Status().Terminal() {
			continue
		}
		if game != "" && info.Game != game {
			continue
		}
		out = append(out, h)
	}
	return out
}

func (m *Manager) handle(id string) *jobs.Handle {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.handles[id]
}

// Close cancels all live downloads and waits briefly for their goroutines to
// exit before the process/DB closes.
func (m *Manager) Close() {
	m.Jobs.Close()
	m.mu.Lock()
	handles := make([]*jobs.Handle, 0, len(m.handles))
	for _, h := range m.handles {
		handles = append(handles, h)
	}
	m.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for _, h := range handles {
		_ = h.Wait(ctx)
	}
}

// Games lists the distinct games represented by current rows (for the screen's
// per-game filter).
func (m *Manager) Games() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	set := map[string]bool{}
	for _, info := range m.infos {
		if info.Game != "" {
			set[info.Game] = true
		}
	}
	out := make([]string, 0, len(set))
	for g := range set {
		out = append(out, g)
	}
	sort.Strings(out)
	return out
}
