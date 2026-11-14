// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package shell

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	fomodengine "github.com/Jeagermeister/Apocrypha.TUI/internal/games/fomod"
)

// realishConfig mirrors Faster Scanning v7.14's ModuleConfig: one step, one
// SelectExactlyOne group, four described options.
func realishConfig() *fomodengine.Config {
	return &fomodengine.Config{
		ModuleName: "Faster Scanning v7.14",
		Steps: []fomodengine.Step{{
			Name: "Step1",
			Groups: []fomodengine.Group{{
				Name: "Scanning Options", Type: fomodengine.SelectExactlyOne,
				Options: []fomodengine.Option{
					{Name: "1 Sec.", Description: "Scan anything in 1 sec.", Type: fomodengine.TypeOptional},
					{Name: "Instant", Description: "Scan anything instantly.", Type: fomodengine.TypeOptional},
					{Name: "1 Sec. + No Delay", Description: "Scan anything in 1 sec without any delay.", Type: fomodengine.TypeOptional},
					{Name: "Instant + No Delay", Description: "Scan anything instantly without any delay.", Type: fomodengine.TypeOptional},
				},
			}},
		}},
	}
}

var spaceKey = tea.KeyPressMsg{Text: " ", Code: ' '}

// press runs one key through the overlay and returns it.
func press(t *testing.T, o *FomodOverlay, msg tea.KeyPressMsg) *FomodOverlay {
	t.Helper()
	next, _ := o.Update(msg)
	ov, ok := next.(*FomodOverlay)
	if !ok {
		t.Fatalf("overlay changed type to %T", next)
	}
	return ov
}

// TestFomodArrowReachesInstall is the reported path: pick a configuration from
// the list, then reach Install the way the confirm dialog taught the user —
// with an arrow key. Enter alone only toggles an option, so ←/→ must land on
// the primary button instead of being swallowed.
func TestFomodArrowReachesInstall(t *testing.T) {
	for _, dir := range []string{"right", "left"} {
		arrow := tea.KeyPressMsg{Code: tea.KeyRight}
		if dir == "left" {
			arrow = tea.KeyPressMsg{Code: tea.KeyLeft}
		}
		o := NewFomodOverlay(realishConfig(), "Faster Scanning v7.14", "Loadout A", nil)

		// Choose the third configuration from the list.
		o = press(t, o, tea.KeyPressMsg{Code: tea.KeyDown})
		o = press(t, o, tea.KeyPressMsg{Code: tea.KeyDown})
		o = press(t, o, spaceKey)

		// Enter with list focus only toggles: nothing installs yet.
		o = press(t, o, tea.KeyPressMsg{Code: tea.KeyEnter})
		if o.Done() {
			t.Fatalf("enter alone must not finish the wizard (%s)", dir)
		}

		// The arrow reaches the button row — and on the primary, not Cancel.
		o = press(t, o, arrow)
		if !o.btns {
			t.Fatalf("%s did not move focus to the buttons", dir)
		}
		if o.btn != 2 {
			t.Fatalf("%s landed on button %d, want 2 (primary)", dir, o.btn)
		}

		// Enter now installs, carrying the chosen configuration.
		next, cmd := o.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
		if !next.Done() {
			t.Fatalf("enter on the primary button did not finish (%s)", dir)
		}
		if cmd == nil {
			t.Fatalf("no result command (%s)", dir)
		}
		res, ok := cmd().(FomodSelectionMsg)
		if !ok {
			t.Fatalf("result = %T, want FomodSelectionMsg", cmd())
		}
		if res.Cancelled {
			t.Fatalf("install reported as cancelled (%s)", dir)
		}
		if !res.Selection.Steps[0].Groups[0].Options[2] {
			t.Fatalf("selection lost: %+v", res.Selection)
		}
	}
}

// TestFomodTabStillReachesButtons keeps the documented tab path intact.
func TestFomodTabStillReachesButtons(t *testing.T) {
	o := NewFomodOverlay(realishConfig(), "Faster Scanning v7.14", "Loadout A", nil)
	o = press(t, o, tea.KeyPressMsg{Code: tea.KeyTab})
	if !o.btns || o.btn != 2 {
		t.Fatalf("tab: btns=%v btn=%d, want true/2", o.btns, o.btn)
	}
	// A second tab returns to the list rather than jumping out of the wizard.
	o = press(t, o, tea.KeyPressMsg{Code: tea.KeyTab})
	if o.btns {
		t.Fatal("second tab must return focus to the option list")
	}
}

// TestFomodArrowInsideButtonsKeepsWalking: ←/→ must still move between the
// three buttons once focus is on that row.
func TestFomodArrowInsideButtonsKeepsWalking(t *testing.T) {
	o := NewFomodOverlay(realishConfig(), "Faster Scanning v7.14", "Loadout A", nil)
	o = press(t, o, tea.KeyPressMsg{Code: tea.KeyRight}) // list -> buttons (primary)
	o = press(t, o, tea.KeyPressMsg{Code: tea.KeyLeft})  // primary -> Back
	if o.btn != 1 {
		t.Fatalf("btn=%d, want 1 (Back)", o.btn)
	}
	o = press(t, o, tea.KeyPressMsg{Code: tea.KeyLeft}) // Back -> Cancel
	if o.btn != 0 {
		t.Fatalf("btn=%d, want 0 (Cancel)", o.btn)
	}
	o = press(t, o, tea.KeyPressMsg{Code: tea.KeyLeft}) // clamped at the row end
	if o.btn != 0 {
		t.Fatalf("btn=%d past the row end", o.btn)
	}
}

// TestFomodButtonsLineAlwaysVisible pins the promise the hint makes: the
// primary button and the hint survive padFrame at the smallest body height.
func TestFomodButtonsLineAlwaysVisible(t *testing.T) {
	o := NewFomodOverlay(realishConfig(), "Faster Scanning v7.14", "Loadout A", nil)
	view := ansi.Strip(o.View(80, 20))
	if !strings.Contains(view, "[ Install ✓ ]") {
		t.Fatalf("Install button clipped:\n%s", view)
	}
	if !strings.Contains(view, "tab/→ buttons") {
		t.Fatalf("hint clipped:\n%s", view)
	}
}
