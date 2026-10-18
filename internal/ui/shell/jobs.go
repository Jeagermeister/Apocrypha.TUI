// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package shell

import (
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/theme"
)

// JobAction is a control intent emitted by the jobs panel.
type JobAction int

const (
	// JobPause requests a cooperative pause.
	JobPause JobAction = iota
	// JobResume undoes a pause.
	JobResume
	// JobCancel cancels the job.
	JobCancel
)

// JobView is the presentation snapshot of one background job. The TUI
// bridges internal/jobs into this shape so the shell stays independent of
// the job monitor.
type JobView struct {
	ID       string
	Name     string
	Kind     string // "sync", "index", "install", "download", "launch", …
	Status   string // "running", "paused", "completed", "failed", "cancelled"
	Percent  float64
	Rate     float64 // bytes/second
	Done     int64
	Total    int64
	Message  string
	Pausable bool
}

// JobsOverlay is the ctrl+J jobs panel (doc 16): every live background job
// with its bar, rate, ETA and state. It is pure presentation over a JobView
// snapshot; the host refreshes it as job events arrive.
type JobsOverlay struct {
	jobs  []JobView
	sel   int
	off   int
	done  bool
	act   func(id string, action JobAction)
	theme *theme.Theme
}

// NewJobsOverlay builds the panel. act may be nil (tests/render-only).
func NewJobsOverlay(jobs []JobView, act func(id string, action JobAction)) *JobsOverlay {
	return &JobsOverlay{jobs: jobs, act: act}
}

// Title implements Overlay.
func (o *JobsOverlay) Title() string { return "Jobs" }

// SetTheme opts the panel into the design system.
func (o *JobsOverlay) SetTheme(th *theme.Theme) { o.theme = th }

// Done implements Overlay.
func (o *JobsOverlay) Done() bool { return o.done }

// SetJobs replaces the snapshot, preserving the selected job by ID when it is
// still present.
func (o *JobsOverlay) SetJobs(jobs []JobView) {
	selID := ""
	if v, ok := o.selected(); ok {
		selID = v.ID
	}
	o.jobs = jobs
	if selID != "" {
		for i, v := range jobs {
			if v.ID == selID {
				o.sel = i
				return
			}
		}
	}
	o.clamp()
}

// Update implements Overlay.
func (o *JobsOverlay) Update(msg tea.Msg) (Overlay, tea.Cmd) {
	key, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return o, nil
	}
	switch key.String() {
	case "esc", "q":
		o.done = true
	case "up", "k":
		o.sel--
		o.clamp()
	case "down", "j":
		o.sel++
		o.clamp()
	case "home", "g":
		o.sel = 0
		o.clamp()
	case "end", "G":
		o.sel = len(o.jobs) - 1
		o.clamp()
	case "space", " ":
		v, ok := o.selected()
		if !ok || !v.Pausable || o.act == nil {
			return o, nil
		}
		switch v.Status {
		case "paused":
			o.act(v.ID, JobResume)
		case "running":
			o.act(v.ID, JobPause)
		}
	case "x":
		if v, ok := o.selected(); ok && o.act != nil {
			o.act(v.ID, JobCancel)
		}
	case "enter":
		// "open Downloads" lands with the Downloads screen (Phase 3).
	}
	return o, nil
}

func (o *JobsOverlay) clamp() {
	if len(o.jobs) == 0 {
		o.sel, o.off = 0, 0
		return
	}
	if o.sel < 0 {
		o.sel = 0
	}
	if o.sel > len(o.jobs)-1 {
		o.sel = len(o.jobs) - 1
	}
}

func (o *JobsOverlay) selected() (JobView, bool) {
	if o.sel < 0 || o.sel >= len(o.jobs) {
		return JobView{}, false
	}
	return o.jobs[o.sel], true
}

// View implements Overlay.
func (o *JobsOverlay) View(width, height int) string {
	running := 0
	for _, v := range o.jobs {
		if v.Status == "running" || v.Status == "paused" {
			running++
		}
	}
	meta := fmt.Sprintf("%d running · %d total", running, len(o.jobs))
	title, divider, dim := styleOverlayTitle.Render("Jobs"),
		styleOverlayDim.Render(strings.Repeat("─", maxInt(0, width))), styleOverlayDim
	if o.theme != nil {
		title = o.theme.HeadingText("Jobs")
		divider = o.theme.Divider(maxInt(0, width))
		dim = o.theme.HintStyle
	}
	body := []string{
		title + dim.Render("  "+meta),
		divider,
	}
	if len(o.jobs) == 0 {
		body = append(body, "  (no active jobs)", "", dim.Render("  esc close"))
		return padFrame(body, width, height)
	}
	detail := ""
	if v, ok := o.selected(); ok && v.Message != "" {
		detail = "  " + v.Message
	}
	footer := "  ↑↓ select · space pause/resume · x cancel · esc close"
	rows := height - len(body) - 1
	if detail != "" {
		rows--
	}
	if rows < 1 {
		rows = 1
	}
	if o.sel < o.off {
		o.off = o.sel
	}
	if o.sel >= o.off+rows {
		o.off = o.sel - rows + 1
	}
	if maxOff := len(o.jobs) - rows; o.off > maxOff {
		o.off = maxOff
	}
	if o.off < 0 {
		o.off = 0
	}
	for i := o.off; i < len(o.jobs) && i < o.off+rows; i++ {
		line := jobRow(width, o.jobs[i])
		if i == o.sel {
			if o.theme != nil {
				line = o.theme.SelectedStyle.Render(padRight(line, width))
			} else {
				line = styleSelected.Render(padRight(line, width))
			}
		}
		body = append(body, line)
	}
	if detail != "" {
		body = append(body, dim.Render(clip(detail, width)))
	}
	body = append(body, dim.Render(clip(footer, width)))
	return padFrame(body, width, height)
}

// jobRow renders kind · name · bar · % · rate · ETA · state.
func jobRow(width int, v JobView) string {
	icon := jobKindIcon(v.Kind)
	bar := jobBar(v.Percent, 10)
	pct := fmt.Sprintf("%3.0f%%", v.Percent*100)
	rate, eta := formatRate(v.Rate), formatETA(v)
	if v.Status == "paused" {
		rate, eta = "—", "—"
	}
	state := v.Status
	if state == "" {
		state = "running"
	}
	// icon(1) + spaces + bar(10) + pct(4) + rate(8) + eta(6) + state(9)
	nameW := width - 1 - 10 - 4 - 8 - 6 - 9 - 8
	if nameW < 10 {
		return fmt.Sprintf("  %s %s  %s %s", icon, clip(v.Name, maxInt(6, width-12)), pct, state)
	}
	return fmt.Sprintf("  %s %-*.*s %s %s  %-8s %-6s %s",
		icon, nameW, nameW, v.Name, bar, pct, rate, eta, state)
}

func jobKindIcon(kind string) string {
	switch kind {
	case "download":
		return "⇣"
	case "sync":
		return "⇄"
	case "index":
		return "▦"
	case "install":
		return "⚙"
	case "launch":
		return "▶"
	default:
		return "⚙"
	}
}

func jobBar(p float64, cells int) string {
	if cells <= 0 {
		return ""
	}
	n := int(p*float64(cells) + 0.5)
	if n < 0 {
		n = 0
	}
	if n > cells {
		n = cells
	}
	return strings.Repeat("█", n) + strings.Repeat("░", cells-n)
}

func formatRate(bps float64) string {
	if bps <= 0 {
		return "—"
	}
	units := []string{"B/s", "KiB/s", "MiB/s", "GiB/s", "TiB/s"}
	i := 0
	for bps >= 1024 && i < len(units)-1 {
		bps /= 1024
		i++
	}
	return fmt.Sprintf("%.1f %s", bps, units[i])
}

func formatETA(v JobView) string {
	if v.Rate <= 0 || v.Total <= 0 || v.Done >= v.Total {
		return "—"
	}
	secs := float64(v.Total-v.Done) / v.Rate
	if secs < 0 || secs > 99*3600 {
		return "—"
	}
	d := time.Duration(secs * float64(time.Second)).Round(time.Second)
	if d < time.Minute {
		return fmt.Sprintf("%ds", int(d.Seconds()))
	}
	if d < time.Hour {
		return fmt.Sprintf("%dm%02ds", int(d.Minutes()), int(d.Seconds())%60)
	}
	return fmt.Sprintf("%dh%02dm", int(d.Hours()), int(d.Minutes())%60)
}
