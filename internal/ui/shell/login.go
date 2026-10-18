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

// LoginIntent is a login-overlay request the root executes (the overlay is a
// pure view: it never touches the auth manager).
type LoginIntent int

const (
	// LoginOpen is emitted by the palette command.
	LoginOpen LoginIntent = iota
	LoginOpenURL
	LoginCopyURL
	LoginSubmitCallback
	LoginSubmitAPIKey
	LoginCancel
	LoginClose
	LoginLogout
)

// LoginIntentMsg carries one overlay request to the root.
type LoginIntentMsg struct {
	Intent LoginIntent
	Value  string
}

// LoginView is the token-free view data for the overlay.
type LoginView struct {
	URL          string
	ExpiresAt    time.Time
	LoggedIn     bool
	Expired      bool
	APIKeySet    bool
	APIKeyStored bool
	APIKeyEnv    bool
}

// LoginPhase is the overlay state machine (wireframe 17: start | paste |
// apikey | success; error is rendered inline in the active state).
type LoginPhase int

const (
	LoginStart LoginPhase = iota
	LoginPaste
	LoginAPIKey
	LoginSuccess
)

// LoginOverlay is the Nexus OAuth2 + PKCE wizard. It displays the authorize
// URL, supports xdg-open/copy, accepts a pasted callback URL, and falls back to
// an API key. The root performs all network/OS work and calls SetSuccess/
// SetError when it completes.
type LoginOverlay struct {
	view       LoginView
	phase      LoginPhase
	input      string
	sel        int
	err        string
	submitting bool
	done       bool
	theme      *theme.Theme
}

// NewLoginOverlay builds the overlay. If the session is already live it opens
// on the success state.
func NewLoginOverlay(v LoginView) *LoginOverlay {
	o := &LoginOverlay{view: v}
	if v.LoggedIn && !v.Expired || v.APIKeySet {
		o.phase = LoginSuccess
	}
	return o
}

// SetTheme opts the login wizard into the design system.
func (o *LoginOverlay) SetTheme(th *theme.Theme) { o.theme = th }

// Title implements Overlay.
func (o *LoginOverlay) Title() string { return "Nexus login" }

// Done implements Overlay.
func (o *LoginOverlay) Done() bool { return o.done }

// Phase returns the current state (tests).
func (o *LoginOverlay) Phase() LoginPhase { return o.phase }

// Input returns the current field text (tests).
func (o *LoginOverlay) Input() string { return o.input }

// Error returns the inline error (tests).
func (o *LoginOverlay) Error() string { return o.err }

// SetView refreshes the session data (e.g. after a status reload).
func (o *LoginOverlay) SetView(v LoginView) {
	o.view = v
	if v.LoggedIn && !v.Expired || v.APIKeySet {
		o.phase = LoginSuccess
		o.err = ""
	}
}

// SetSuccess closes the wizard into the success state.
func (o *LoginOverlay) SetSuccess() {
	o.phase = LoginSuccess
	o.err = ""
	o.submitting = false
	o.input = ""
}

// SetError shows an inline error and keeps the current input state.
func (o *LoginOverlay) SetError(msg string) {
	o.err = msg
	o.submitting = false
}

// LoginTickCmd schedules the 1-second countdown refresh.
func LoginTickCmd() tea.Cmd {
	return tea.Tick(time.Second, func(time.Time) tea.Msg { return loginTickMsg{} })
}

type loginTickMsg struct{}

// Update implements Overlay.
func (o *LoginOverlay) Update(msg tea.Msg) (Overlay, tea.Cmd) {
	switch m := msg.(type) {
	case loginTickMsg:
		if o.phase == LoginSuccess || o.done {
			return o, nil
		}
		return o, LoginTickCmd()
	case tea.PasteMsg:
		if o.phase == LoginPaste || o.phase == LoginAPIKey {
			if o.phase == LoginPaste && o.input == "nxm://oauth/callback?" {
				o.input = m.Content // replace the prefill with the pasted URL
			} else {
				o.input += m.Content
			}
		}
		return o, nil
	}

	key, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return o, nil
	}
	if o.phase == LoginSuccess {
		switch key.String() {
		case "esc", "enter", "space", "q":
			return o, func() tea.Msg { return LoginIntentMsg{Intent: LoginClose} }
		}
		return o, nil
	}

	switch o.phase {
	case LoginStart:
		return o.updateStart(key)
	case LoginPaste:
		return o.updatePaste(key)
	case LoginAPIKey:
		return o.updateAPIKey(key)
	}
	return o, nil
}

func (o *LoginOverlay) updateStart(key tea.KeyPressMsg) (Overlay, tea.Cmd) {
	switch key.String() {
	case "esc":
		return o, intent(LoginCancel, "")
	case "o":
		return o, intent(LoginOpenURL, "")
	case "c":
		return o, intent(LoginCopyURL, "")
	case "left", "up", "shift+tab":
		o.sel = (o.sel + 2) % 3
	case "right", "down", "tab":
		o.sel = (o.sel + 1) % 3
	case "enter":
		switch o.sel {
		case 0:
			return o, intent(LoginCancel, "")
		case 1:
			o.phase, o.input, o.sel, o.err = LoginAPIKey, "", 1, ""
		case 2:
			o.phase, o.input, o.sel, o.err = LoginPaste, "nxm://oauth/callback?", 1, ""
		}
	}
	return o, nil
}

func (o *LoginOverlay) updatePaste(key tea.KeyPressMsg) (Overlay, tea.Cmd) {
	if o.submitting {
		return o, nil
	}
	switch key.String() {
	case "esc":
		o.phase, o.sel, o.err = LoginStart, 0, ""
	case "tab", "left", "right", "up", "down":
		o.sel = (o.sel + 1) % 2
	case "ctrl+u":
		o.input = ""
	case "backspace":
		o.input = dropLastRune(o.input)
	case "enter":
		if o.sel == 0 {
			return o, intent(LoginCancel, "")
		}
		if !strings.Contains(o.input, "code=") {
			o.err = "✗ callback URL has no ?code= parameter — copy the full nxm:// URL"
			return o, nil
		}
		o.err, o.submitting = "", true
		return o, intent(LoginSubmitCallback, o.input)
	default:
		if key.Text != "" {
			o.input += key.Text
		}
	}
	return o, nil
}

func (o *LoginOverlay) updateAPIKey(key tea.KeyPressMsg) (Overlay, tea.Cmd) {
	if o.submitting {
		return o, nil
	}
	switch key.String() {
	case "esc":
		o.phase, o.sel, o.err = LoginStart, 0, ""
	case "tab", "left", "right", "up", "down":
		o.sel = (o.sel + 1) % 2
	case "ctrl+u":
		o.input = ""
	case "backspace":
		o.input = dropLastRune(o.input)
	case "enter":
		if o.sel == 0 {
			return o, intent(LoginCancel, "")
		}
		if len(strings.TrimSpace(o.input)) < 8 {
			o.err = "✗ key too short — expected the full API key string"
			return o, nil
		}
		o.err, o.submitting = "", true
		return o, intent(LoginSubmitAPIKey, strings.TrimSpace(o.input))
	default:
		if key.Text != "" {
			o.input += key.Text
		}
	}
	return o, nil
}

func intent(kind LoginIntent, value string) tea.Cmd {
	return func() tea.Msg { return LoginIntentMsg{Intent: kind, Value: value} }
}

// View implements Overlay.
func (o *LoginOverlay) View(width, height int) string {
	title := styleOverlayTitle.Render("Nexus login — OAuth2 + PKCE")
	if o.theme != nil {
		title = o.theme.HeadingText("Nexus login — OAuth2 + PKCE")
	}
	lines := []string{title, ""}
	switch o.phase {
	case LoginSuccess:
		lines = append(lines, o.successLines(width)...)
	case LoginPaste:
		lines = append(lines, o.pasteLines(width)...)
	case LoginAPIKey:
		lines = append(lines, o.apiKeyLines(width)...)
	default:
		lines = append(lines, o.startLines(width)...)
	}
	return padFrame(lines, width, height)
}

func (o *LoginOverlay) startLines(width int) []string {
	lines := []string{
		"  1 · OPEN THE AUTHORIZATION PAGE",
		"    " + clip(o.view.URL, maxInt(10, width-6)),
		"    o opens it via xdg-open · c copies it · full URL in ctrl+L",
		"",
		"  2 · AUTHORIZE, THEN PASTE THE CALLBACK",
		"    Nexus redirects to nxm://oauth/callback — the desktop handler",
		"    forwards it here automatically; paste it manually if needed.",
		"",
	}
	if rem := o.remaining(); rem != "" {
		lines = append(lines, "    ⏱ "+rem)
		lines = append(lines, "")
	}
	if o.err != "" {
		lines = append(lines, "    "+o.err, "")
	}
	lines = append(lines,
		o.renderLoginButtons([]string{"Cancel", "Use API key", "Paste callback…"}, o.sel),
		"",
		"  ←→ button · enter confirm · o open browser · esc cancel",
	)
	return lines
}

func (o *LoginOverlay) pasteLines(width int) []string {
	lines := []string{
		"  Paste the full nxm://oauth/callback?code=…&state=… URL",
		"  the browser showed after authorizing:",
		"",
		"  [ " + clip(o.input+"█", maxInt(6, width-8)) + " ]",
		"",
	}
	if o.submitting {
		lines = append(lines, "    authorizing…", "")
	}
	if o.err != "" {
		lines = append(lines, "    "+o.err, "")
	}
	lines = append(lines,
		o.renderLoginButtons([]string{"Cancel", "Submit"}, o.sel),
		"",
		"  type · enter submit · esc back",
	)
	return lines
}

func (o *LoginOverlay) apiKeyLines(width int) []string {
	masked := strings.Repeat("•", len([]rune(o.input)))
	lines := []string{
		"  Paste a Nexus API key (nexusmods.com → account → API):",
		"",
		"  [ " + clip(masked+"█", maxInt(6, width-8)) + " ]",
		"",
	}
	if o.submitting {
		lines = append(lines, "    storing…", "")
	}
	if o.err != "" {
		lines = append(lines, "    "+o.err, "")
	}
	lines = append(lines,
		o.renderLoginButtons([]string{"Cancel", "Submit"}, o.sel),
		"",
		"  type · enter submit · esc back",
	)
	return lines
}

func (o *LoginOverlay) successLines(width int) []string {
	var what string
	switch {
	case o.view.APIKeySet:
		src := "stored"
		if !o.view.APIKeyStored && o.view.APIKeyEnv {
			src = "from NEXUS_API_KEY"
		}
		what = "✓ API key configured (" + src + ") — takes precedence over OAuth"
	case o.view.LoggedIn:
		what = "✓ Logged in to Nexus Mods"
		if !o.view.ExpiresAt.IsZero() {
			what += " — token expires " + o.view.ExpiresAt.Local().Format("2006-01-02 15:04")
		}
	default:
		what = "✓ Nexus login complete"
	}
	lines := []string{
		"  " + clip(what, maxInt(10, width-4)),
		"",
		"  Tokens persist in the app datastore; refresh is handled under the hood.",
		"",
	}
	if o.err != "" {
		lines = append(lines, "  "+o.err, "")
	}
	lines = append(lines, o.renderLoginButtons([]string{"Close"}, 0), "", "  enter/esc close")
	return lines
}

func (o *LoginOverlay) remaining() string {
	if o.view.ExpiresAt.IsZero() {
		return ""
	}
	left := time.Until(o.view.ExpiresAt)
	if left <= 0 {
		return "callback window closed — esc to cancel and start again"
	}
	secs := int(left.Seconds())
	return fmt.Sprintf("waiting for callback · %d:%02d remaining (3-min window)", secs/60, secs%60)
}

func (o *LoginOverlay) renderLoginButtons(labels []string, sel int) string {
	parts := make([]string, len(labels))
	for i, l := range labels {
		if i == sel {
			if o.theme != nil {
				parts[i] = o.theme.SelectedStyle.Render("[" + l + "]")
			} else {
				parts[i] = styleSelected.Render("[" + l + "]")
			}
		} else {
			parts[i] = "[" + l + "]"
		}
	}
	return "  " + strings.Join(parts, "  ")
}
