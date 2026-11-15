// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package bethesda

// The four CreationEngine templates pinned in the C# test harness format
// (ALoadoutDiagnosticEmitterTest.VerifyDiagnostic):
//
//	[Id] {DiagnosticId}
//	[Title] {Title}
//	[Summary] {FormatSummary(writer)}   ← PlainText
//	[Details]
//	{FormatDetails(writer)}             ← Markdown
//
// The literals are transcriptions of Diagnostics.cs:14-127; these goldens pin
// the rendered output (the text is user-facing prose and must not drift).

import (
	"strings"
	"testing"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/diagnosis"
)

// harnessBlock renders one diagnostic in the C# VerifyDiagnostic format.
func harnessBlock(t *testing.T, tmpl diagnosis.Template, data diagnosis.MessageData) string {
	t.Helper()
	summary, err := diagnosis.Render(tmpl.Summary, data, diagnosis.ModePlainText)
	if err != nil {
		t.Fatal(err)
	}
	details, err := diagnosis.Render(tmpl.Details, data, diagnosis.ModeMarkdown)
	if err != nil {
		t.Fatal(err)
	}
	return "[Id] " + tmpl.ID + "\n[Title] " + tmpl.Title + "\n[Summary] " + summary + "\n[Details]\n" + details + "\n"
}

func TestCreationEngineTemplatesPin(t *testing.T) {
	cases := []struct {
		tmpl    diagnosis.Template
		id      string
		title   string
		sev     diagnosis.Severity
		summary string
		data    diagnosis.MessageData
	}{
		{templateMissingMaster, "Apocrypha.Games.CreationEngine: 1", "Missing Master", diagnosis.Error,
			"A.esp requires B.esm which is not installed",
			createMissingMaster("Cool Mod", "A.esp", "B.esm")},
		{templateMissingMasterIsDisabled, "Apocrypha.Games.CreationEngine: 2", "Disabled Master", diagnosis.Error,
			"A.esp requires B.esm which is installed in Cool Mod but is disabled",
			createMissingMasterIsDisabled("Other Mod", "A.esp", "B.esm", "Cool Mod")},
		{templateSaveBreaking, "Apocrypha.Games.CreationEngine: 3", "Load order change will break existing saves", diagnosis.Warn,
			"12 existing save(s) were made with a different set of plugins (2 added, 1 removed)",
			createSaveBreaking(12, 2, 1, "A.esp, B.esp", "C.esp")},
		{templateTooManyArchives, "Apocrypha.Games.CreationEngine: 4", "Too many archives for the engine", diagnosis.Warn,
			"334 archives are loaded by enabled plugins, above the engine's limit of 256",
			createTooManyArchives(334, 256, "no mitigation found")},
	}
	for _, c := range cases {
		got, err := c.tmpl.Instantiate(c.data)
		if err != nil {
			t.Fatalf("%s: %v", c.id, err)
		}
		if got.ID != c.id || got.Title != c.summary || got.Severity != c.sev {
			t.Errorf("%s: id/title/sev = %q/%q/%v, want %q/%q/%v",
				c.id, got.ID, got.Title, got.Severity, c.id, c.summary, c.sev)
		}
		if got.Source != "Apocrypha.Games.CreationEngine" {
			t.Errorf("%s: source = %q", c.id, got.Source)
		}
	}
}

func TestMissingMasterHarnessGolden(t *testing.T) {
	got := harnessBlock(t, templateMissingMaster, createMissingMaster("Cool Mod", "A.esp", "B.esm"))
	want := `[Id] Apocrypha.Games.CreationEngine: 1
[Title] Missing Master
[Summary] A.esp requires B.esm which is not installed
[Details]
The mod **A.esp** requires **B.esm** to function, but **B.esm** is not provided by any mods.

This means the plugin can’t find one of its required “master files.” Masters contain important data that other mods depend on—without them, the plugin is left pointing to records that don’t exist.

If you try to launch the game in this state, it won’t start. Bethesda games stop loading when a master is missing to prevent crashes, broken saves, or corrupted load orders.
To fix this, you’ll need to install the missing master before playing.
`
	if got != want {
		t.Errorf("harness block mismatch:\n got %q\nwant %q", got, want)
	}
}

func TestSaveBreakingHarnessGolden(t *testing.T) {
	got := harnessBlock(t, templateSaveBreaking, createSaveBreaking(3, 2, 1, "A.esp, B.esp", "C.esp"))
	want := `[Id] Apocrypha.Games.CreationEngine: 3
[Title] Load order change will break existing saves
[Summary] 3 existing save(s) were made with a different set of plugins (2 added, 1 removed)
[Details]
Applying this loadout changes which plugins are loaded, and you have **3** save(s) for this game.

Added: A.esp, B.esp

Removed: C.esp

A Creation Engine save stores every object it knows about by *load order position*, not by name. Adding
or removing a plugin shifts the positions of the plugins after it, so a save written before the change
resolves its objects to the wrong plugins. In practice the game either refuses to load the save or
crashes shortly after you select it.

New games started after applying are unaffected. If you want to keep playing an existing save, restore
the previous set of plugins first — matching the plugins the save was made with is what matters, not
the mods' content.
`
	if got != want {
		t.Errorf("harness block mismatch:\n got %q\nwant %q", got, want)
	}
}

func TestTooManyArchivesGolden(t *testing.T) {
	got := harnessBlock(t, templateTooManyArchives, createTooManyArchives(334, 256, "Buffout 4 is not installed"))
	// The full block is pinned here in pieces (the text cites TOML keys in
	// `code` style, which a raw string cannot hold).
	want := strings.Join([]string{
		"[Id] Apocrypha.Games.CreationEngine: 4",
		"[Title] Too many archives for the engine",
		"[Summary] 334 archives are loaded by enabled plugins, above the engine's limit of 256",
		"[Details]",
		"Enabled plugins load **334** archives, but this engine can only handle **256** at once.",
		"",
		"The game will still launch — the failures happen later and look unrelated: purple or garbage textures, missing meshes and sounds, or a crash at the main menu with an access violation deep in texture code. Nothing in the game reports the real cause.",
		"",
		"Current state: Buffout 4 is not installed",
		"",
		"The most effective fix is **Buffout 4** with both of these set in " + bt + "Data/F4SE/Plugins/Buffout4/config.toml" + bt + ":",
		"",
		"- " + bt + "ArchiveLimit = true" + bt + " — bypasses the archive ceiling",
		"- " + bt + "MaxStdIO = 2048" + bt + " — raises the C-runtime's file-handle cap from its 512 default (2048 is the maximum the old runtime accepts; **larger values crash the game silently on startup**)",
		"",
		"Alternatively, disable enough archive-loading mods to get under the limit.",
		"",
		"Once both Buffout settings are in place, this warning goes away on its own.",
		"",
	}, "\n")
	if got != want {
		t.Errorf("harness block mismatch:\n got %q\nwant %q", got, want)
	}
}
