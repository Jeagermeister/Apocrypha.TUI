// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package diagnosis

// Diagnostic templates (backlog 4.5) — the runtime equivalent of the C#
// "generator-emitted shapes". The reference builds templates at COMPILE time
// (DiagnosticTemplateIncrementalSourceGenerator emits Create* factories and
// message-data structs per [DiagnosticTemplate] field); Go needs no
// generator, so the same contract is data + functions here:
//
//   - Template = id / title / severity / summary / details text
//     (DiagnosticTemplateBuilder.cs:16-133),
//   - MessageData = the typed placeholder values (the generated
//     {Name}MessageData struct fields),
//   - Render = the generated Format method's placeholder scan
//     (DiagnosticTemplateIncrementalSourceGeneratorTests...g.verified.cs:44-91):
//     `{Name}` matched Ordinal against the data, no escaping, an unknown
//     placeholder is an error (the C# throws NotImplementedException).
//
// Rendering modes mirror DiagnosticWriterMode: Summary renders PlainText,
// Details renders Markdown (Diagnostic.FormatSummary/FormatDetails
// defaults). Values format per type like the C# IValueFormatter<T> chain:
// strings verbatim, ints decimal, NamedLink bare-URI in PlainText and
// [Name](Uri) in Markdown (NamedLinkFormatter.cs:12-17).

import (
	"fmt"
	"strconv"
	"strings"
)

// Mode is DiagnosticWriterMode (PlainText = 0, Markdown = 1).
type Mode int

// Modes.
const (
	ModePlainText Mode = iota
	ModeMarkdown
)

// Value is one typed placeholder value.
type Value interface {
	Format(mode Mode) string
}

// Text is a verbatim string value (mod key names, group names, phrases).
type Text string

// Format implements Value.
func (v Text) Format(Mode) string { return string(v) }

// Int is a count or limit value.
type Int int

// Format implements Value.
func (v Int) Format(Mode) string { return strconv.Itoa(int(v)) }

// NamedLink is a hyperlink placeholder (Values/NamedLink.cs).
type NamedLink struct {
	Name string
	URI  string
}

// Link wraps a NamedLink as a placeholder value.
type Link NamedLink

// Format implements Value: bare URI in PlainText, [Name](Uri) in Markdown
// (NamedLinkFormatter.cs:12-17).
func (v Link) Format(mode Mode) string {
	if mode == ModeMarkdown {
		return "[" + v.Name + "](" + v.URI + ")"
	}
	return v.URI
}

// MessageData is one template's typed placeholder values, keyed by the
// placeholder name (the generated message-data struct's fields).
type MessageData map[string]Value

// Template is one diagnostic definition (the [DiagnosticTemplate] field's
// builder chain, flattened).
type Template struct {
	// ID is DiagnosticId.ToString(): "{Source}: {Number}"
	// (DiagnosticId.cs:38), e.g. "Apocrypha.Games.CreationEngine: 1".
	ID string
	// Title is the fixed category line; it carries no placeholders
	// (Diagnostic.cs:27).
	Title    string
	Severity Severity
	// Summary and Details are placeholder templates. Details is empty for
	// a WithoutDetails template.
	Summary string
	Details string
}

// Source is the ID's source half ("{Source}: {Number}").
func (t Template) Source() string {
	if i := strings.Index(t.ID, ":"); i >= 0 {
		return t.ID[:i]
	}
	return t.ID
}

// Render fills the template's {Name} placeholders (the generated Format
// semantics; see the file header). Text outside placeholders is verbatim;
// an unclosed `{` and its remainder stay literal. (The generated C# loop
// re-writes the text before an unclosed brace — an unhit quirk; the port
// keeps one copy. D49.)
func Render(tmpl string, data MessageData, mode Mode) (string, error) {
	var b strings.Builder
	for i := 0; i < len(tmpl); {
		if tmpl[i] != '{' {
			b.WriteByte(tmpl[i])
			i++
			continue
		}
		end := strings.IndexByte(tmpl[i:], '}')
		if end < 0 {
			b.WriteString(tmpl[i:])
			break
		}
		name := tmpl[i+1 : i+end]
		v, ok := data[name]
		if !ok {
			return "", fmt.Errorf("diagnosis: unknown placeholder %q in template text", name)
		}
		b.WriteString(v.Format(mode))
		i += end + 1
	}
	return b.String(), nil
}

// Instantiate renders the template into one report entry (the C#
// Diagnostic<TMessageData> + its writers): the row title is the rendered
// Summary in PlainText (FormatSummary), and the detail body is the title
// category with its id plus the rendered Details in Markdown
// (FormatDetails).
func (t Template) Instantiate(data MessageData) (Diagnostic, error) {
	summary, err := Render(t.Summary, data, ModePlainText)
	if err != nil {
		return Diagnostic{}, err
	}
	details, err := Render(t.Details, data, ModeMarkdown)
	if err != nil {
		return Diagnostic{}, err
	}
	head := t.Title + " (" + t.ID + ")"
	body := head
	if details != "" {
		body = head + "\n\n" + details
	}
	return Diagnostic{
		ID:       t.ID,
		Severity: t.Severity,
		Title:    summary,
		Source:   t.Source(),
		Detail:   body,
	}, nil
}
