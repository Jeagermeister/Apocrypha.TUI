// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package shell

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
)

func loginFixture() *LoginOverlay {
	return NewLoginOverlay(LoginView{
		URL:       "https://users.nexusmods.com/oauth/authorize?client_id=nma&state=abc",
		ExpiresAt: time.Now().Add(2 * time.Minute),
	})
}

func TestLoginStartAndIntents(t *testing.T) {
	o := loginFixture()
	if o.Phase() != LoginStart {
		t.Fatalf("phase = %v", o.Phase())
	}
	v := o.View(118, 30)
	for _, want := range []string{"Nexus login", "OPEN THE AUTHORIZATION PAGE", "Paste callback", "remaining"} {
		if !strings.Contains(v, want) {
			t.Fatalf("view missing %q:\n%s", want, v)
		}
	}
	if _, cmd := o.Update(tea.KeyPressMsg{Text: "o", Code: 'o'}); cmd == nil {
		t.Fatal("o returned no command")
	} else if msg, ok := cmd().(LoginIntentMsg); !ok || msg.Intent != LoginOpenURL {
		t.Fatalf("o = %#v", cmd())
	}
	if _, cmd := o.Update(tea.KeyPressMsg{Text: "c", Code: 'c'}); cmd == nil {
		t.Fatal("c returned no command")
	} else if msg, ok := cmd().(LoginIntentMsg); !ok || msg.Intent != LoginCopyURL {
		t.Fatalf("c = %#v", cmd())
	}
}

func TestLoginPasteState(t *testing.T) {
	o := loginFixture()
	o.Update(tea.KeyPressMsg{Code: tea.KeyTab})
	o.Update(tea.KeyPressMsg{Code: tea.KeyTab})
	if _, cmd := o.Update(tea.KeyPressMsg{Code: tea.KeyEnter}); cmd != nil {
		t.Fatal("opening paste state returned a command")
	}
	if o.Phase() != LoginPaste {
		t.Fatalf("phase = %v", o.Phase())
	}
	if o.Input() != "nxm://oauth/callback?" {
		t.Fatalf("prefill = %q", o.Input())
	}
	// A bracketed paste replaces the prefill, not appends to it.
	o.Update(tea.PasteMsg{Content: "nxm://oauth/callback?code=c&state=abc"})
	if o.Input() != "nxm://oauth/callback?code=c&state=abc" {
		t.Fatalf("input = %q", o.Input())
	}
	_, cmd := o.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("submit returned no command")
	}
	msg, ok := cmd().(LoginIntentMsg)
	if !ok || msg.Intent != LoginSubmitCallback || !strings.Contains(msg.Value, "code=c") {
		t.Fatalf("submit = %#v", cmd())
	}
}

func TestLoginAPIKeyValidation(t *testing.T) {
	o := loginFixture()
	o.Update(tea.KeyPressMsg{Code: tea.KeyTab}) // sel 1
	o.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if o.Phase() != LoginAPIKey {
		t.Fatalf("phase = %v", o.Phase())
	}
	o.Update(tea.KeyPressMsg{Text: "short", Code: 's'})
	if _, cmd := o.Update(tea.KeyPressMsg{Code: tea.KeyEnter}); cmd != nil {
		t.Fatal("short key submitted")
	}
	if !strings.Contains(o.Error(), "too short") {
		t.Fatalf("error = %q", o.Error())
	}
	for _, r := range "12345678" {
		o.Update(tea.KeyPressMsg{Text: string(r), Code: r})
	}
	_, cmd := o.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("valid key returned no command")
	}
	msg, ok := cmd().(LoginIntentMsg)
	if !ok || msg.Intent != LoginSubmitAPIKey || msg.Value != "short12345678" {
		t.Fatalf("submit = %#v", cmd())
	}
}

func TestLoginSuccessCloses(t *testing.T) {
	o := loginFixture()
	o.SetSuccess()
	if o.Phase() != LoginSuccess {
		t.Fatalf("phase = %v", o.Phase())
	}
	if !strings.Contains(o.View(80, 20), "Nexus login complete") {
		t.Fatalf("success view:\n%s", o.View(80, 20))
	}
	_, cmd := o.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("close returned no command")
	}
	if msg, ok := cmd().(LoginIntentMsg); !ok || msg.Intent != LoginClose {
		t.Fatalf("close = %#v", cmd())
	}
}

func TestLoginAlreadyLoggedInOpensSuccess(t *testing.T) {
	o := NewLoginOverlay(LoginView{LoggedIn: true})
	if o.Phase() != LoginSuccess {
		t.Fatalf("phase = %v", o.Phase())
	}
	o = NewLoginOverlay(LoginView{APIKeySet: true, APIKeyStored: true})
	if o.Phase() != LoginSuccess || !strings.Contains(o.View(80, 20), "API key") {
		t.Fatalf("api-key success: %v\n%s", o.Phase(), o.View(80, 20))
	}
}
