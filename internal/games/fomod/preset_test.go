// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package fomod

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/extract"
)

func presetConfig() *Config {
	return &Config{
		ModuleName: "Preset Test",
		Steps: []Step{
			{Name: "Step 1", Groups: []Group{
				{Name: "Speed", Type: SelectExactlyOne, Options: []Option{
					{Name: "1 Sec.", Type: TypeOptional},
					{Name: "Instant", Type: TypeOptional},
				}},
				{Name: "Extras", Type: SelectAny, Options: []Option{
					{Name: "X", Type: TypeOptional},
					{Name: "Y", Type: TypePreSelected},
				}},
			}},
			{Name: "Step 2", Groups: []Group{
				{Name: "Required", Type: SelectAtLeastOne, Options: []Option{
					{Name: "R", Type: TypeRequired},
				}},
			}},
		},
	}
}

func TestPresetRoundTrip(t *testing.T) {
	cfg := presetConfig()
	sel := cfg.DefaultSelection()
	preset := cfg.PresetFromSelection(sel)

	applied, rep := cfg.ApplyPreset(preset)
	if !rep.Clean() {
		t.Fatalf("round-trip report not clean: %+v", rep)
	}
	if !reflect.DeepEqual(applied, sel) {
		t.Fatalf("round-trip selection mismatch:\n got %+v\nwant %+v", applied, sel)
	}
	if err := cfg.Validate(applied); err != nil {
		t.Fatalf("applied selection invalid: %v", err)
	}
	if rep.Summary() != "preset restored (3 choice(s))" {
		t.Fatalf("summary = %q", rep.Summary())
	}

	// The JSON shape matches the collection Choices contract.
	data, err := json.Marshal(preset)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"type":"fomod"`, `"options":[`, `"groups":[`, `"choices":[`, `"idx":0`} {
		if !strings.Contains(string(data), want) {
			t.Fatalf("preset JSON missing %q:\n%s", want, data)
		}
	}
	var decoded Preset
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	again, rep := cfg.ApplyPreset(decoded)
	if !rep.Clean() || !reflect.DeepEqual(again, sel) {
		t.Fatalf("JSON round-trip failed: %+v / %+v", rep, again)
	}
}

func TestPresetEmptyUsesDefaults(t *testing.T) {
	cfg := presetConfig()
	sel, rep := cfg.ApplyPreset(Preset{Type: "fomod"})
	if !rep.UsedDefaults || rep.Summary() != "defaults used (no preset)" {
		t.Fatalf("report = %+v", rep)
	}
	if !reflect.DeepEqual(sel, cfg.DefaultSelection()) {
		t.Fatal("empty preset did not yield the model defaults")
	}
}

func TestPresetDriftMissingGroupRepairs(t *testing.T) {
	cfg := presetConfig()
	preset := cfg.PresetFromSelection(cfg.DefaultSelection())
	// Rename the exactly-one group: the choice cannot be applied, so the
	// repair must fill a valid option and report it.
	cfg.Steps[0].Groups[0].Name = "Pace"
	sel, rep := cfg.ApplyPreset(preset)
	if len(rep.MissingGroups) != 1 || !strings.Contains(rep.MissingGroups[0], "Speed") {
		t.Fatalf("missing groups = %v", rep.MissingGroups)
	}
	if len(rep.Repaired) == 0 {
		t.Fatalf("repair not reported: %+v", rep)
	}
	if err := cfg.Validate(sel); err != nil {
		t.Fatalf("repaired selection invalid: %v", err)
	}
	if !sel.Steps[0].Groups[0].Options[0] && !sel.Steps[0].Groups[0].Options[1] {
		t.Fatal("exactly-one group left empty after repair")
	}
}

func TestPresetDriftMissingOptionAndStep(t *testing.T) {
	cfg := presetConfig()
	preset := cfg.PresetFromSelection(cfg.DefaultSelection())
	// Rename an optional option: reported, no invalid state.
	cfg.Steps[0].Groups[1].Options[1].Name = "Y2"
	// Append a whole new step: reported as "step not in preset".
	cfg.Steps = append(cfg.Steps, Step{Name: "Step 3", Groups: []Group{
		{Name: "New", Type: SelectAny, Options: []Option{{Name: "N", Type: TypeOptional}}},
	}})
	_, rep := cfg.ApplyPreset(preset)
	foundOption, foundStep := false, false
	for _, m := range rep.MissingOptions {
		if strings.Contains(m, "/Y") {
			foundOption = true
		}
	}
	for _, m := range rep.MissingGroups {
		if strings.Contains(m, "Step 3/New") {
			foundStep = true
		}
	}
	if !foundOption || !foundStep {
		t.Fatalf("drift report = %+v", rep)
	}
	if rep.Clean() {
		t.Fatal("drift report claims clean")
	}
}

func TestPresetStepIndexFallback(t *testing.T) {
	cfg := presetConfig()
	preset := cfg.PresetFromSelection(cfg.DefaultSelection())
	// Rename the first step but keep its position; the fallback must remap
	// and surface it.
	cfg.Steps[0].Name = "Renamed Step"
	sel, rep := cfg.ApplyPreset(preset)
	if len(rep.RemappedSteps) != 1 || !strings.Contains(rep.RemappedSteps[0], "Renamed Step") {
		t.Fatalf("remaps = %v", rep.RemappedSteps)
	}
	if err := cfg.Validate(sel); err != nil {
		t.Fatalf("remapped selection invalid: %v", err)
	}
	if !sel.Steps[0].Groups[0].Options[0] { // "1 Sec." from the recorded defaults
		t.Fatal("remapped step did not carry the recorded choice")
	}
}

func TestPresetDuplicateNamesUseIdx(t *testing.T) {
	cfg := &Config{Steps: []Step{{Name: "S", Groups: []Group{{
		Name: "Dupes", Type: SelectAny,
		Options: []Option{
			{Name: "Same", Type: TypeOptional},
			{Name: "Same", Type: TypeOptional},
		},
	}}}}}
	preset := Preset{Type: "fomod", Options: []PresetStep{{Name: "S", Groups: []PresetGroup{{
		Name: "Dupes", Choices: []PresetChoice{{Name: "Same", Idx: 1}},
	}}}}}
	sel, rep := cfg.ApplyPreset(preset)
	if !sel.Steps[0].Groups[0].Options[1] || sel.Steps[0].Groups[0].Options[0] {
		t.Fatalf("idx disambiguation failed: %+v", sel)
	}
	if !rep.Clean() {
		t.Fatalf("report = %+v", rep)
	}
}

func TestPresetTrimsExactlyOne(t *testing.T) {
	cfg := presetConfig()
	preset := Preset{Type: "fomod", Options: []PresetStep{{
		Name: "Step 1",
		Groups: []PresetGroup{
			{Name: "Speed", Choices: []PresetChoice{{Name: "1 Sec.", Idx: 0}, {Name: "Instant", Idx: 1}}},
			{Name: "Extras", Choices: []PresetChoice{{Name: "X", Idx: 0}}},
		},
	}}}
	sel, rep := cfg.ApplyPreset(preset)
	if !sel.Steps[0].Groups[0].Options[0] || sel.Steps[0].Groups[0].Options[1] {
		t.Fatalf("exactly-one trim kept the wrong option: %+v", sel)
	}
	if len(rep.Repaired) == 0 {
		t.Fatal("trim not reported")
	}
	if err := cfg.Validate(sel); err != nil {
		t.Fatalf("trimmed selection invalid: %v", err)
	}
}

// TestPresetRoundTripCorpus replays a recorded default selection through every
// packed real-world config.
func TestPresetRoundTripCorpus(t *testing.T) {
	dir := filepath.Join("..", "..", "..", "testdata", "fomod", "packed")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".fomod") ||
			strings.HasPrefix(strings.ToLower(e.Name()), "broken-") {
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
			if found == "" {
				t.Skip("not a FOMOD archive")
			}
			data, err := fs.ReadFile(fsys, found)
			if err != nil {
				t.Fatal(err)
			}
			cfg, err := Parse(data)
			if err != nil {
				t.Fatal(err)
			}
			sel := cfg.DefaultSelection()
			applied, rep := cfg.ApplyPreset(cfg.PresetFromSelection(sel))
			if !rep.Clean() {
				t.Fatalf("round-trip not clean: %+v", rep)
			}
			if !reflect.DeepEqual(applied, sel) {
				t.Fatalf("selection mismatch after round-trip")
			}
			if _, err := cfg.Instructions(applied); err != nil {
				t.Fatalf("instructions: %v", err)
			}
		})
	}
}
