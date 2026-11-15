// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package tui

import (
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/screens"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/shell"
)

// TestRootF5DiagnosticsFlow — F5 from Mods runs the health check asynchronously
// and pushes Diagnostics; enter opens the plaintext detail dialog; esc pops.
func TestRootInstallDialogShowsTriage(t *testing.T) {
	snap := revisionsSnap()
	fa := &fakeActions{snap: snap, triageLines: []string{
		"triage: .mbin ×736 (2.4 MB), .dds ×966 (2.4 GB)",
		"! 736 pre-compiled .MBIN (2.4 MB) carry no readable compiler header — drift vs your build can hard-fail",
	}}
	r := New(snap, Options{Actions: fa})
	r.Update(tea.WindowSizeMsg{Width: 118, Height: 30})
	openMods(r)

	feed(r, screens.InstallLibraryItemMsg{ItemID: 7, Name: "Ships of Moar"})
	if !r.Shell().DialogActive() {
		t.Fatal("install confirm dialog did not open")
	}
	if fa.triageItem != 7 {
		t.Fatalf("triage item = %d, want 7", fa.triageItem)
	}
	frame := ansi.Strip(r.View().Content)
	for _, want := range []string{"SHIPS OF MOAR?", "triage:", "pre-compiled"} {
		if !strings.Contains(frame, want) {
			t.Fatalf("dialog missing %q:\n%s", want, frame)
		}
	}
}

func TestRootInstallDialogTriageFailureIsVisible(t *testing.T) {
	snap := revisionsSnap()
	fa := &fakeActions{snap: snap, triageErr: errors.New("blob missing")}
	r := New(snap, Options{Actions: fa})
	r.Update(tea.WindowSizeMsg{Width: 118, Height: 30})
	openMods(r)

	feed(r, screens.InstallLibraryItemMsg{ItemID: 7, Name: "Ships of Moar"})
	if !r.Shell().DialogActive() {
		t.Fatal("triage failure must not block the confirm dialog")
	}
	frame := ansi.Strip(r.View().Content)
	if !strings.Contains(frame, "triage unavailable") {
		t.Fatalf("dialog hides the triage failure:\n%s", frame)
	}
}

func TestRootF5DiagnosticsFlow(t *testing.T) {
	snap := revisionsSnap()
	r := New(snap, Options{Actions: &fakeActions{snap: snap}})
	r.Update(tea.WindowSizeMsg{Width: 118, Height: 30})
	openMods(r)

	feed(r, tea.KeyPressMsg{Code: tea.KeyF5})
	if got := r.Shell().Stack().Top().Title(); got != "Diagnostics" {
		t.Fatalf("F5 top = %q, want Diagnostics", got)
	}
	frame := ansi.Strip(r.View().Content)
	for _, want := range []string{"Diagnostics — Subnautica · Loadout A", "1 error · 1 warn · 1 info", "BepInEx loader"} {
		if !strings.Contains(frame, want) {
			t.Fatalf("diagnostics frame missing %q:\n%s", want, frame)
		}
	}

	feed(r, tea.KeyPressMsg{Code: tea.KeyEnter})
	if !r.Shell().DialogActive() {
		t.Fatal("enter did not open the detail dialog")
	}
	dlg := ansi.Strip(r.View().Content)
	for _, want := range []string{"severity: error · source: Subnautica", "winhttp.dll"} {
		if !strings.Contains(dlg, want) {
			t.Fatalf("detail dialog missing %q:\n%s", want, dlg)
		}
	}
	feed(r, tea.KeyPressMsg{Code: tea.KeyEscape})
	if r.Shell().DialogActive() {
		t.Fatal("esc did not close the detail dialog")
	}
	feed(r, tea.KeyPressMsg{Code: tea.KeyEscape})
	if got := r.Shell().Stack().Top().Title(); got != "Loadout A" {
		t.Fatalf("esc pop = %q, want Loadout A", got)
	}
}

// TestRootHealthCheckPalette — the palette action resolves the last-opened
// loadout and runs the same path.
func TestRootHealthCheckPalette(t *testing.T) {
	snap := revisionsSnap()
	r := New(snap, Options{Actions: &fakeActions{snap: snap}})
	r.Update(tea.WindowSizeMsg{Width: 118, Height: 30})
	openMods(r)
	feed(r, shell.HealthCheckMsg{})
	if got := r.Shell().Stack().Top().Title(); got != "Diagnostics" {
		t.Fatalf("palette health check top = %q", got)
	}
}
