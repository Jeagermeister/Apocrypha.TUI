// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package tui

import (
	"strings"
	"testing"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/sync/executor"
)

// TestDiffLines — the pending-apply preview: wireframe-12 summary, sorted
// marker lines, and the empty state.
func TestDiffLines(t *testing.T) {
	entries := []executor.DiffEntry{
		{Path: "Data/z.esp", Change: executor.ChangeAdded, Size: 2048},
		{Path: "Data/a.esp", Change: executor.ChangeModified, Size: 3072},
		{Path: "Data/m.esp", Change: executor.ChangeRemoved, Size: 3072},
		{Path: "Data/same.esp", Change: executor.ChangeNone, Size: 999},
	}
	lines := diffLines(entries)
	if len(lines) != 5 {
		t.Fatalf("lines = %d, want summary+blank+3:\n%s", len(lines), strings.Join(lines, "\n"))
	}
	if lines[0] != "+1 −1 ~1 files · 8 KB" {
		t.Fatalf("summary = %q", lines[0])
	}
	if lines[1] != "" {
		t.Fatalf("line 1 = %q, want blank", lines[1])
	}
	wantOrder := []string{"~ Data/a.esp", "- Data/m.esp", "+ Data/z.esp"}
	for i, want := range wantOrder {
		if lines[i+2] != want {
			t.Fatalf("line %d = %q, want %q", i+2, lines[i+2], want)
		}
	}
	if entries[0].Path != "Data/z.esp" {
		t.Fatal("diffLines mutated its input")
	}

	if got := diffLines(nil); len(got) != 1 || got[0] != "(no pending changes)" {
		t.Fatalf("empty = %v", got)
	}
}

// TestHumanSize — B/KB/MB/GB summary units.
func TestHumanSize(t *testing.T) {
	cases := []struct {
		n    int64
		want string
	}{
		{0, "0 B"},
		{1023, "1023 B"},
		{1024, "1 KB"},
		{8 * 1024, "8 KB"},
		{8*1024*1024 + 300*1024, "8.3 MB"},
		{3 * 1024 * 1024 * 1024, "3.0 GB"},
	}
	for _, c := range cases {
		if got := humanSize(c.n); got != c.want {
			t.Errorf("humanSize(%d) = %q, want %q", c.n, got, c.want)
		}
	}
}
