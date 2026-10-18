// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package shell

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func jobsFixture() []JobView {
	return []JobView{
		{
			ID: "a", Name: "Apply Loadout A", Kind: "sync", Status: "running",
			Percent: 0.5, Rate: 1024 * 1024, Done: 50 << 20, Total: 100 << 20,
			Message: "extracting", Pausable: true,
		},
		{
			ID: "b", Name: "Download Texture Pack", Kind: "download", Status: "paused",
			Percent: 0.25, Done: 25 << 20, Total: 100 << 20, Pausable: true,
		},
	}
}

func TestJobsOverlayRenders(t *testing.T) {
	o := NewJobsOverlay(jobsFixture(), nil)
	view := ansi.Strip(o.View(120, 20))
	for _, want := range []string{
		"Jobs", "2 total", "Apply Loadout A", "Download Texture Pack",
		"50%", "1.0 MiB/s", "50s", "running", "paused", "extracting",
		"space pause/resume", "x cancel",
	} {
		if !strings.Contains(view, want) {
			t.Fatalf("jobs view missing %q:\n%s", want, view)
		}
	}
}

func TestJobsOverlayEmpty(t *testing.T) {
	o := NewJobsOverlay(nil, nil)
	if !strings.Contains(ansi.Strip(o.View(80, 12)), "(no active jobs)") {
		t.Fatal("empty jobs panel lacks the empty state")
	}
}

func TestJobsOverlayControls(t *testing.T) {
	var got []struct {
		id     string
		action JobAction
	}
	o := NewJobsOverlay(jobsFixture(), func(id string, a JobAction) {
		got = append(got, struct {
			id     string
			action JobAction
		}{id, a})
	})

	// space on a running pausable job → Pause
	o.Update(keyRune(' '))
	if len(got) != 1 || got[0].id != "a" || got[0].action != JobPause {
		t.Fatalf("pause action = %+v", got)
	}

	// mark it paused (the host would push this) → space resumes
	paused := jobsFixture()
	paused[0].Status = "paused"
	o.SetJobs(paused)
	o.Update(keyRune(' '))
	if len(got) != 2 || got[1].action != JobResume {
		t.Fatalf("resume action = %+v", got)
	}

	// x cancels the selected job
	o.Update(keyRune('x'))
	if len(got) != 3 || got[2].id != "a" || got[2].action != JobCancel {
		t.Fatalf("cancel action = %+v", got)
	}

	// selection is preserved by ID across snapshots
	o.Update(keyRune('j'))
	o.SetJobs([]JobView{{ID: "b", Name: "Download Texture Pack", Status: "running"}})
	if v, ok := o.selected(); !ok || v.ID != "b" {
		t.Fatalf("selection not preserved: %+v", v)
	}

	// q closes
	o.Update(keyRune('q'))
	if !o.Done() {
		t.Fatal("q did not close the jobs panel")
	}
}

func TestJobsOverlayNotPausableInert(t *testing.T) {
	called := false
	o := NewJobsOverlay([]JobView{{ID: "x", Name: "Launch", Status: "running", Pausable: false}},
		func(string, JobAction) { called = true })
	o.Update(keyRune(' '))
	if called {
		t.Fatal("paused a non-pausable job")
	}
}

func TestFormatRateAndETA(t *testing.T) {
	if got := formatRate(1536); got != "1.5 KiB/s" {
		t.Errorf("formatRate = %q", got)
	}
	if got := formatRate(0); got != "—" {
		t.Errorf("zero rate = %q", got)
	}
	v := JobView{Rate: 1024, Done: 1024, Total: 3 * 1024}
	if got := formatETA(v); got != "2s" {
		t.Errorf("eta = %q", got)
	}
	if got := formatETA(JobView{Rate: 0, Total: 100}); got != "—" {
		t.Errorf("unknown eta = %q", got)
	}
}
