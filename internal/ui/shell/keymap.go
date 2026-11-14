// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package shell

// Hint is one `key action` pair shown in the command bar (D-UI-8: the
// contextual bar reads `key action · key action · …`).
type Hint struct {
	Key    string
	Action string
}

// GlobalHints are the permanent command-bar trio (D-UI-11 discoverability
// rule) that never yields to contextual hints.
var GlobalHints = []Hint{
	{"F1", "help"},
	{"ctrl+P", "palette"},
	{"q", "quit"},
}

// Keymap resolves key strings to stable action ids. Screens contribute their
// bindings; the shell consults globals first so chrome keys always work.
type Keymap struct {
	actions map[string]string
}

// NewKeymap returns an empty keymap.
func NewKeymap() *Keymap { return &Keymap{actions: map[string]string{}} }

// Bind maps a key string (Bubble Tea's KeyPressMsg.String(), e.g. "F2",
// "ctrl+p") to an action id. Rebinding a key replaces the previous action.
func (k *Keymap) Bind(key, action string) { k.actions[key] = action }

// Lookup returns the action bound to key.
func (k *Keymap) Lookup(key string) (string, bool) {
	a, ok := k.actions[key]
	return a, ok
}

// GlobalActions are the chrome-level actions the shell handles itself,
// independent of the active screen.
const (
	ActionQuit             = "quit"
	ActionHelp             = "help"
	ActionPalette          = "palette"
	ActionJobs             = "jobs"
	ActionMessages         = "messages"
	ActionBack             = "back"
	ActionSidebar          = "sidebar"
	ActionAbout            = "about"
	ActionLibrary          = "library"
	ActionDownloads        = "downloads"
	ActionSettings         = "settings"
	ActionWelcome          = "welcome"
	ActionApplyDiff        = "apply-diff"
	ActionHealthCheck      = "health-check"
	ActionLibraryUpdates   = "library-updates"
	ActionLibraryUpdateAll = "library-update-all"
	ActionNexusLogin       = "nexus-login"
	ActionNexusLogout      = "nexus-logout"
)

// globalKeymap is the shell's own binding table (the keys of 00-Shell-Chrome
// §Global keys).
func globalKeymap() *Keymap {
	k := NewKeymap()
	k.Bind("q", ActionQuit)
	k.Bind("ctrl+c", ActionQuit)
	k.Bind("f1", ActionHelp)
	k.Bind("F1", ActionHelp)
	k.Bind("?", ActionHelp)
	k.Bind("ctrl+p", ActionPalette)
	k.Bind("ctrl+j", ActionJobs)
	k.Bind("ctrl+l", ActionMessages)
	k.Bind("esc", ActionBack)
	k.Bind("ctrl+b", ActionSidebar)
	return k
}
