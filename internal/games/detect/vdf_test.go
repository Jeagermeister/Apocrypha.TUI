// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package detect

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fixture paths — harvested real-world captures (testdata/README.md:
// "Phase 1.1 VDF parser fixture (two libraries, 19 apps)").
var vdfFixtures = []struct {
	name   string
	path   string
	golden string
}{
	{"libraryfolders", "../../../testdata/steam/libraryfolders.vdf", "testdata/libraryfolders.golden.json"},
	{"appmanifest_228980", "../../../testdata/steam/appmanifest_228980.acf", "testdata/appmanifest_228980.golden.json"},
	{"appmanifest_1070560", "../../../testdata/steam/appmanifest_1070560.acf", "testdata/appmanifest_1070560.golden.json"},
}

// TestParseGolden parses the harvested fixtures and compares the full node
// tree against golden JSON. Golden-file discipline per Analysis 07 (parsers
// get goldens; drift fails loudly). Regenerate deliberately with:
//
//	GOLDEN_UPDATE=1 go test ./internal/games/detect/
func TestParseGolden(t *testing.T) {
	for _, fx := range vdfFixtures {
		t.Run(fx.name, func(t *testing.T) {
			root, err := ParseFile(fx.path)
			if err != nil {
				t.Fatalf("ParseFile(%s): %v", fx.path, err)
			}
			blob, err := json.MarshalIndent(root, "", "  ")
			if err != nil {
				t.Fatalf("marshal: %v", err)
			}
			got := string(blob) + "\n"

			if os.Getenv("GOLDEN_UPDATE") == "1" {
				if err := os.MkdirAll(filepath.Dir(fx.golden), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(fx.golden, []byte(got), 0o644); err != nil {
					t.Fatal(err)
				}
				t.Logf("golden updated: %s", fx.golden)
				return
			}
			want, err := os.ReadFile(fx.golden)
			if err != nil {
				t.Fatalf("read golden (generate with GOLDEN_UPDATE=1): %v", err)
			}
			if string(want) != got {
				t.Errorf("parse tree drifted from golden.\n--- golden ---\n%s\n--- got ---\n%s", want, got)
			}
		})
	}
}

func TestParseErrors(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string // substring of the error
	}{
		{"empty", "", "unexpected end of file"},
		{"key without value", `"root"\n`, "has no value"},
		{"root not object", `"root" "leaf"`, "must be an object block"},
		{"unterminated object", "\"root\"\n{\n\t\"a\" \"b\"\n", "unterminated object"},
		{"unterminated string", "\"root\"\n{\n\t\"a\n}\n", "unterminated quoted string"},
		{"trailing content", "\"root\" {}\n\"extra\" {}", "trailing content"},
		{"dangling escape", `"root" { "a" "b\`, "unterminated escape"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := Parse(strings.NewReader(strings.ReplaceAll(c.in, `\n`, "\n")))
			if err == nil {
				t.Fatalf("Parse(%q) succeeded, want error containing %q", c.in, c.want)
			}
			if !strings.Contains(err.Error(), c.want) {
				t.Errorf("Parse(%q) error = %q, want it to contain %q", c.in, err, c.want)
			}
			var pe *ParseError
			if !asParseError(err, &pe) {
				t.Errorf("Parse(%q) error is %T, want *ParseError", c.in, err)
			}
		})
	}
}

func asParseError(err error, target **ParseError) bool {
	pe, ok := err.(*ParseError)
	if ok {
		*target = pe
	}
	return ok
}

func TestParseFeatures(t *testing.T) {
	in := "// leading comment\n" +
		`"root"` + "\n" +
		"{\n" +
		"\t// full-line comment\n" +
		"\t\"key\"\t\t\"va\\\"lue\\\\with\\nescapes\"\n" +
		"\tunquoted_key unquoted-value // trailing comment\n" +
		"\t\"obj\"\n" +
		"\t{\n" +
		"\t\t\"nested\" \"1\"\n" +
		"\t}\n" +
		"\t\"empty\" \"\"\n" +
		"}\n"
	root, err := Parse(strings.NewReader(in))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if root.Key != "root" {
		t.Errorf("root key = %q", root.Key)
	}
	if got := root.Str("key", ""); got != "va\"lue\\with\nescapes" {
		t.Errorf("escapes: got %q", got)
	}
	if got := root.Str("unquoted_key", ""); got != "unquoted-value" {
		t.Errorf("unquoted: got %q", got)
	}
	obj := root.Get("obj")
	if obj == nil || !obj.IsObject() || obj.Str("nested", "") != "1" {
		t.Errorf("nested object: %+v", obj)
	}
	// empty leaf exists but Str falls back to the default for empty values
	if root.Get("empty") == nil {
		t.Error("empty-valued key missing")
	}
	if got := root.Str("empty", "def"); got != "def" {
		t.Errorf("empty leaf Str = %q, want default", got)
	}
	if got := root.Str("missing", "def"); got != "def" {
		t.Errorf("missing key Str = %q, want default", got)
	}
	if got := root.Uint("missing"); got != 0 {
		t.Errorf("missing key Uint = %d, want 0", got)
	}
}

func TestParseUintAndLineNumbers(t *testing.T) {
	in := "\"root\"\n{\n\t\"n\" \"42\"\n\t\"bad\" \"x\"\n"
	_, err := Parse(strings.NewReader(in)) // unterminated on purpose
	if err == nil {
		t.Fatal("want error")
	}
	pe, ok := err.(*ParseError)
	if !ok {
		t.Fatalf("error type %T", err)
	}
	if pe.Line != 4 {
		t.Errorf("ParseError.Line = %d, want 4 (EOF hit on line 4)", pe.Line)
	}
	root, err := Parse(strings.NewReader("\"root\"\n{\n\t\"n\" \"42\"\n\t\"big\" \"18446744073709551615\"\n\t\"bad\" \"x\"\n}\n"))
	if err != nil {
		t.Fatal(err)
	}
	if got := root.Uint("n"); got != 42 {
		t.Errorf("Uint(n) = %d", got)
	}
	if got := root.Uint("big"); got != 18446744073709551615 {
		t.Errorf("Uint(big) = %d, want max uint64 (manifest ids are 64-bit)", got)
	}
	if got := root.Uint("bad"); got != 0 {
		t.Errorf("Uint(bad) = %d, want 0 for non-numeric", got)
	}
}
