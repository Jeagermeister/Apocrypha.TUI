// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package fomod

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/extract"
)

func fixture(t *testing.T, name string) *Config {
	t.Helper()
	path := filepath.Join("..", "..", "..", "testdata", "fomod", "testcases", name, "fomod", "ModuleConfig.xml")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := Parse(data)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return cfg
}

func TestParseFixtures(t *testing.T) {
	simple := fixture(t, "SimpleInstaller")
	if simple.ModuleName != "Sample Module" || len(simple.Steps) != 2 {
		t.Fatalf("simple config = %+v", simple)
	}
	if simple.Steps[0].Name != "Step 1" || simple.Steps[0].Groups[0].Type != SelectExactlyOne {
		t.Fatalf("simple step/group = %+v", simple.Steps[0])
	}
	if got := simple.Steps[0].Groups[0].Options[1].Files[0]; got.Source != "g1p2f1.esp" || got.Destination != "g1p2f1.out.esp" {
		t.Fatalf("simple file = %+v", got)
	}
	if simple.Steps[0].Groups[0].Options[0].Type != TypeOptional {
		t.Fatalf("simple option type = %q", simple.Steps[0].Groups[0].Options[0].Type)
	}

	withImages := fixture(t, "WithImages")
	if withImages.ModuleImage != "fomod/moduleTitle.png" {
		t.Fatalf("module image = %q", withImages.ModuleImage)
	}
	if withImages.Steps[0].Groups[0].Options[1].Image != "fomod/g1p2i1.png" {
		t.Fatalf("option image = %q", withImages.Steps[0].Groups[0].Options[1].Image)
	}
}

// TestParsePackedCorpus opens every harvested archive and exercises the parser
// against the real zip/7z/rar packing variants. Broken-* fixtures are valid
// archives with intentionally broken XML and must fail with a parse/model error.
func TestParsePackedCorpus(t *testing.T) {
	dir := filepath.Join("..", "..", "..", "testdata", "fomod", "packed")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".fomod") {
			continue
		}
		t.Run(e.Name(), func(t *testing.T) {
			fsys, _, err := extract.Open(filepath.Join(dir, e.Name()))
			if err != nil {
				t.Fatal(err)
			}
			var found string
			_ = fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
				if err == nil && !d.IsDir() && strings.EqualFold(filepath.Base(p), "ModuleConfig.xml") {
					found = p
					return fs.SkipAll
				}
				return nil
			})
			broken := strings.HasPrefix(strings.ToLower(e.Name()), "broken-")
			if found == "" {
				if broken {
					t.Fatalf("broken fixture has no ModuleConfig.xml")
				}
				t.Skip("not a FOMOD archive")
			}
			data, err := fs.ReadFile(fsys, found)
			if err != nil {
				t.Fatal(err)
			}
			cfg, err := Parse(data)
			if broken {
				if err == nil {
					t.Fatalf("broken fixture parsed: %+v", cfg)
				}
				return
			}
			if err != nil {
				t.Fatalf("valid fixture: %v", err)
			}
			if cfg.ModuleName == "" || len(cfg.Steps) == 0 {
				t.Fatalf("valid fixture yielded an empty model: %+v", cfg)
			}
			if _, err := cfg.Instructions(cfg.DefaultSelection()); err != nil {
				t.Fatalf("default instructions: %v", err)
			}
		})
	}
}

func TestDefaultSelection(t *testing.T) {
	simple := fixture(t, "SimpleInstaller")
	sel := simple.DefaultSelection()
	if !sel.Steps[0].Groups[0].Options[0] || sel.Steps[0].Groups[0].Options[1] {
		t.Fatalf("simple exactly-one default = %+v", sel.Steps[0].Groups[0].Options)
	}
	if err := simple.Validate(sel); err != nil {
		t.Fatalf("simple default invalid: %v", err)
	}

	complex := fixture(t, "ComplexInstaller")
	sel = complex.DefaultSelection()
	if sel.Steps[0].Groups[0].Options[0] || !sel.Steps[0].Groups[0].Options[1] {
		t.Fatalf("recommended option was not selected: %+v", sel.Steps[0].Groups[0].Options)
	}
	if !sel.Steps[1].Groups[0].Options[0] || !sel.Steps[1].Groups[0].Options[1] {
		t.Fatalf("required SelectAny options not selected: %+v", sel.Steps[1].Groups[0].Options)
	}
	if err := complex.Validate(sel); err != nil {
		t.Fatalf("complex default invalid: %v", err)
	}
}

func TestValidateSelections(t *testing.T) {
	cfg := fixture(t, "SimpleInstaller")
	sel := cfg.DefaultSelection()
	sel.Steps[0].Groups[0].Options[0] = false
	sel.Steps[0].Groups[0].Options[1] = false
	if err := cfg.Validate(sel); err == nil || !strings.Contains(err.Error(), "exactly one") {
		t.Fatalf("empty exactly-one error = %v", err)
	}

	sel = cfg.DefaultSelection()
	sel.Steps[0].Groups[0].Options[0] = true
	sel.Steps[0].Groups[0].Options[1] = true
	if err := cfg.Validate(sel); err == nil || !strings.Contains(err.Error(), "exactly one") {
		t.Fatalf("double exactly-one error = %v", err)
	}

	complex := fixture(t, "ComplexInstaller")
	sel = complex.DefaultSelection()
	sel.Steps[1].Groups[0].Options[0] = false
	if err := complex.Validate(sel); err == nil || !strings.Contains(err.Error(), "required") {
		t.Fatalf("required option error = %v", err)
	}
}

func TestInstructions(t *testing.T) {
	simple := fixture(t, "SimpleInstaller")
	ins, err := simple.Instructions(simple.DefaultSelection())
	if err != nil {
		t.Fatal(err)
	}
	if len(ins) != 2 {
		t.Fatalf("simple instructions = %+v", ins)
	}
	if ins[0].Source != "g1p1f1.esp" || ins[0].Destination != "g1p1f1.out.esp" {
		t.Fatalf("simple first instruction = %+v", ins[0])
	}

	complex := fixture(t, "ComplexInstaller")
	ins, err = complex.Instructions(complex.DefaultSelection())
	if err != nil {
		t.Fatal(err)
	}
	if len(ins) != 3 {
		t.Fatalf("complex instructions = %+v", ins)
	}
	if ins[0].Source != "g1p2f1.esp" {
		t.Fatalf("recommended instruction not first: %+v", ins)
	}
}

func TestConditionalFlags(t *testing.T) {
	xml := []byte(`<config>
	  <moduleName>Conditional</moduleName>
	  <installSteps><installStep name="Step">
	    <optionalFileGroups><group name="G" type="SelectAny"><plugins>
	      <plugin name="P">
	        <files><file source="a.esp" destination="a.out.esp"/></files>
	        <typeDescriptor><type name="Optional"/></typeDescriptor>
	        <conditionFlags><flag name="on">yes</flag></conditionFlags>
	      </plugin>
	    </plugins></group></optionalFileGroups>
	  </installStep></installSteps>
	  <conditionalFileInstalls><patterns><pattern>
	    <dependencies operator="And"><flagDependency flag="on" value="yes"/></dependencies>
	    <files><file source="cond.esp" destination="cond.out.esp"/></files>
	  </pattern></patterns></conditionalFileInstalls>
	</config>`)
	cfg, err := Parse(xml)
	if err != nil {
		t.Fatal(err)
	}
	sel := cfg.DefaultSelection()
	ins, err := cfg.Instructions(sel)
	if err != nil {
		t.Fatal(err)
	}
	if len(ins) != 0 {
		t.Fatalf("conditional installed without selecting P: %+v", ins)
	}
	sel.Steps[0].Groups[0].Options[0] = true
	ins, err = cfg.Instructions(sel)
	if err != nil {
		t.Fatal(err)
	}
	if len(ins) != 2 {
		t.Fatalf("conditional instructions = %+v", ins)
	}
}

func TestParseErrors(t *testing.T) {
	cases := map[string]string{
		"xml":          `<config>`,
		"module name":  `<config><installSteps><installStep name="S"><optionalFileGroups><group name="G" type="SelectAny"><plugins><plugin name="P"/></plugins></group></optionalFileGroups></installStep></installSteps></config>`,
		"no steps":     `<config><moduleName>M</moduleName></config>`,
		"empty step":   `<config><moduleName>M</moduleName><installSteps><installStep name="S"/></installSteps></config>`,
		"empty group":  `<config><moduleName>M</moduleName><installSteps><installStep name="S"><optionalFileGroups><group name="G" type="SelectAny"/></optionalFileGroups></installStep></installSteps></config>`,
		"empty option": `<config><moduleName>M</moduleName><installSteps><installStep name="S"><optionalFileGroups><group name="G" type="SelectAny"><plugins><plugin name=""/></plugins></group></optionalFileGroups></installStep></installSteps></config>`,
	}
	for name, data := range cases {
		if _, err := Parse([]byte(data)); err == nil {
			t.Errorf("%s parsed without error", name)
		}
	}
}

func TestSanitizePath(t *testing.T) {
	ok := map[string]string{
		"data/mods/a.esp":     "data/mods/a.esp",
		"data\\mods\\a.esp":   "data/mods/a.esp",
		"./data/./mods/a.esp": "data/mods/a.esp",
		"data/mods/name. ":    "data/mods/name",
		"GAMEDATA/MODS/thing": "GAMEDATA/MODS/thing",
	}
	for in, want := range ok {
		if got, err := SanitizePath(in); err != nil || got != want {
			t.Errorf("SanitizePath(%q) = %q,%v want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"", "/abs/a.esp", "../a.esp", "data/../../a.esp", `C:\data\a.esp`} {
		if _, err := SanitizePath(in); err == nil {
			t.Errorf("SanitizePath(%q) accepted", in)
		}
	}
	if got, err := InstallPath("a/b.esp", ""); err != nil || got != "a/b.esp" {
		t.Errorf("empty destination = %q,%v", got, err)
	}
}
