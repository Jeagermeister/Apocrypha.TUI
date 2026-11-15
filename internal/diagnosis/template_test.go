// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package diagnosis

// The generated Format semantics (DiagnosticTemplateIncrementalSourceGenerator
// Tests...g.verified.cs:44-91): {Name} matched Ordinal, text outside
// verbatim, no escaping, unknown placeholder is an error. Plus the value
// formatting rules (NamedLinkFormatter.cs:12-17).

import "testing"

func TestRenderPlaceholders(t *testing.T) {
	data := MessageData{
		"Name":  Text("Cool Mod"),
		"Count": Int(7),
		"Link":  Link{Name: "Nexus Mods", URI: "https://www.nexusmods.com"},
	}
	cases := []struct {
		name string
		tmpl string
		mode Mode
		want string
	}{
		{"substitution", "{Name} has {Count} files", ModePlainText, "Cool Mod has 7 files"},
		{"placeholder at both ends", "{Count}-{Name}", ModePlainText, "7-Cool Mod"},
		{"adjacent", "{Name}{Count}", ModePlainText, "Cool Mod7"},
		{"no placeholder", "plain text", ModePlainText, "plain text"},
		{"empty template", "", ModePlainText, ""},
		{"repeated name", "{Name} and {Name}", ModePlainText, "Cool Mod and Cool Mod"},
		{"unclosed brace stays literal", "a {b", ModePlainText, "a {b"},
		{"brace in text after value", "{Name} {oops", ModePlainText, "Cool Mod {oops"},
		{"link plain is the bare URI", "{Link}", ModePlainText, "https://www.nexusmods.com"},
		{"link markdown", "{Link}", ModeMarkdown, "[Nexus Mods](https://www.nexusmods.com)"},
		{"markdown text around a value", "see **{Name}**", ModeMarkdown, "see **Cool Mod**"},
	}
	for _, c := range cases {
		got, err := Render(c.tmpl, data, c.mode)
		if err != nil {
			t.Errorf("%s: Render(%q) error: %v", c.name, c.tmpl, err)
			continue
		}
		if got != c.want {
			t.Errorf("%s: Render(%q) = %q, want %q", c.name, c.tmpl, got, c.want)
		}
	}
}

func TestRenderUnknownPlaceholderErrors(t *testing.T) {
	// The generated Format throws NotImplementedException for an unknown or
	// empty placeholder name — a template/data mismatch is a bug.
	for _, tmpl := range []string{"{Nope}", "{}", "{Name} and {Missing}"} {
		if _, err := Render(tmpl, MessageData{"Name": Text("x")}, ModePlainText); err == nil {
			t.Errorf("Render(%q) must error on an unknown placeholder", tmpl)
		}
	}
}

func TestRenderOrdinalMatching(t *testing.T) {
	// The C# match is StringComparison.Ordinal — case-sensitive.
	data := MessageData{"Name": Text("x")}
	if _, err := Render("{name}", data, ModePlainText); err == nil {
		t.Error("case-mismatched placeholder must error (Ordinal match)")
	}
}

func TestInstantiate(t *testing.T) {
	tmpl := Template{
		ID:       "Apocrypha.Games.CreationEngine: 1",
		Title:    "Missing Master",
		Severity: Error,
		Summary:  "{PluginName} requires {Master} which is not installed",
		Details:  "The mod **{PluginName}** requires **{Master}**.",
	}
	got, err := tmpl.Instantiate(MessageData{"PluginName": Text("A.esp"), "Master": Text("B.esm")})
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != tmpl.ID || got.Source != "Apocrypha.Games.CreationEngine" {
		t.Errorf("id/source = %q/%q", got.ID, got.Source)
	}
	if got.Title != "A.esp requires B.esm which is not installed" {
		t.Errorf("title = %q", got.Title)
	}
	wantDetail := "Missing Master (Apocrypha.Games.CreationEngine: 1)\n\nThe mod **A.esp** requires **B.esm**."
	if got.Detail != wantDetail {
		t.Errorf("detail = %q, want %q", got.Detail, wantDetail)
	}
}

func TestInstantiateWithoutDetails(t *testing.T) {
	tmpl := Template{ID: "X: 2", Title: "T", Severity: Warn, Summary: "s"}
	got, err := tmpl.Instantiate(nil)
	if err != nil {
		t.Fatal(err)
	}
	if got.Detail != "T (X: 2)" {
		t.Errorf("detail = %q, want the bare heading", got.Detail)
	}
}
