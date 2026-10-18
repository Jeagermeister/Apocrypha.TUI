// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package games

import (
	"strings"
	"testing"

	"charm.land/lipgloss/v2"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/screens"
)

func TestGamesBody(t *testing.T) {
	s := New(screens.Snapshot{
		Managed: []screens.ManagedGame{{Name: "Subnautica", StoreID: "264710", Path: "/games/Subnautica"}},
		Detected: []screens.DetectedGame{
			{Name: "Subnautica", StoreID: "264710", Path: "/games/Subnautica", Supported: true, Managed: true},
			{Name: "Bannerlord", StoreID: "261550", Path: "/games/Bannerlord", Supported: true},
			{Name: "Steamworks Shared", StoreID: "228980", Path: "/games/shared"},
		},
	})
	body := s.Body(140, 20)
	lines := strings.Split(body, "\n")
	if len(lines) != 20 {
		t.Fatalf("body has %d rows, want 20", len(lines))
	}
	for i, l := range lines {
		if got := lipgloss.Width(l); got > 140 {
			t.Fatalf("row %d is %d cells (max 140)", i, got)
		}
	}
	for _, want := range []string{"GAMES", "steam:264710", "managed", "supported", "detected"} {
		if !strings.Contains(body, want) {
			t.Fatalf("games body missing %q:\n%s", want, body)
		}
	}
	if sum := s.Summary(); !strings.Contains(sum, "3 detected") || !strings.Contains(sum, "1 managed") {
		t.Fatalf("summary = %q", sum)
	}
}

func TestGamesEmpty(t *testing.T) {
	s := New(screens.Snapshot{})
	body := s.Body(80, 24)
	if !strings.Contains(body, "No store installations detected") {
		t.Fatalf("missing empty state:\n%s", body)
	}
}
