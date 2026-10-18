// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package shell

import (
	"fmt"

	tea "charm.land/bubbletea/v2"
)

// BuildInfo is the version/build block the About overlay renders. The TUI root
// fills it from the same values as `apocrypha version`; widgets never import the
// CLI.
type BuildInfo struct {
	Version string
	Go      string
	OSArch  string
	Source  string
	Prefix  string
}

// AboutOverlay is the "Version" surface (groundwork for the 7.5 self-update UI):
// it shows the current build and can run an injected update check. It is opened
// from the command palette ("About Apocrypha…") today, and from Settings later.
type AboutOverlay struct {
	info     BuildInfo
	check    func() (string, error)
	status   string
	checking bool
	done     bool
}

// aboutCheckMsg delivers the result of the async update check.
type aboutCheckMsg struct{ status string }

// setStatus is called on the event loop when the check returns.
func (a *AboutOverlay) setStatus(status string) {
	a.status = status
	a.checking = false
}

// NewAbout builds the overlay. check may be nil; the `u` action then reports
// that this build has no update source.
func NewAbout(info BuildInfo, check func() (string, error)) *AboutOverlay {
	if info.Version == "" {
		info.Version = "dev"
	}
	return &AboutOverlay{info: info, check: check}
}

// Title implements Overlay.
func (a *AboutOverlay) Title() string { return "About Apocrypha" }

// Done implements Overlay.
func (a *AboutOverlay) Done() bool { return a.done }

// Status returns the last update-check result (tests/status line).
func (a *AboutOverlay) Status() string { return a.status }

// Update implements Overlay: `u` checks for updates, esc/q closes.
func (a *AboutOverlay) Update(msg tea.Msg) (Overlay, tea.Cmd) {
	key, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return a, nil
	}
	switch key.String() {
	case "esc", "q":
		a.done = true
	case "u":
		if a.check == nil {
			a.status = "no update source in this build"
			return a, nil
		}
		if a.checking {
			return a, nil
		}
		// git fetch is a network call; never run it on the event loop
		// (P1-8 — an offline fetch froze the whole TUI, ctrl+C included).
		a.checking = true
		a.status = "checking for updates…"
		check := a.check
		return a, func() tea.Msg {
			res, err := check()
			if err != nil {
				return aboutCheckMsg{status: "! " + err.Error()}
			}
			return aboutCheckMsg{status: res}
		}
	}
	return a, nil
}

// View implements Overlay.
func (a *AboutOverlay) View(width, height int) string {
	lines := []string{styleOverlayTitle.Render("About Apocrypha"), ""}
	add := func(k, v string) { lines = append(lines, fmt.Sprintf("  %-9s %s", k, v)) }
	add("version", a.info.Version)
	if a.info.Go != "" {
		add("go", a.info.Go)
	}
	if a.info.OSArch != "" {
		add("platform", a.info.OSArch)
	}
	if a.info.Source != "" {
		add("source", a.info.Source)
	} else {
		add("source", "(release build)")
	}
	if a.info.Prefix != "" {
		add("prefix", a.info.Prefix)
	}
	lines = append(lines, "")
	if a.status != "" {
		lines = append(lines, "  "+a.status)
	} else {
		lines = append(lines, "  press u to check for updates")
	}
	lines = append(lines, "", "  u check for updates · esc close")
	return padFrame(lines, width, height)
}
