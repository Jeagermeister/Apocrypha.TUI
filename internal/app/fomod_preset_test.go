// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package app

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/domain/library"
	fomodengine "github.com/Jeagermeister/Apocrypha.TUI/internal/games/fomod"
)

const presetFomodXML = `<config><moduleName>Preset FOMOD</moduleName>
  <installSteps><installStep name="Step 1"><optionalFileGroups>
    <group name="Choice" type="SelectExactlyOne"><plugins>
      <plugin name="A"><files><file source="a.esp" destination="A.esp"/></files><typeDescriptor><type name="Optional"/></typeDescriptor></plugin>
      <plugin name="B"><files><file source="b.esp" destination="B.esp"/></files><typeDescriptor><type name="Optional"/></typeDescriptor></plugin>
    </plugins></group>
  </optionalFileGroups></installStep></installSteps>
</config>`

// installedTargets returns the target paths installed for (loadout, item).
func installedTargets(t *testing.T, svc *Services, loadoutID, itemID int64) map[string]bool {
	t.Helper()
	ctx := context.Background()
	usages, err := svc.Library.Usages(ctx, []int64{itemID})
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]bool{}
	for _, u := range usages {
		if u.LoadoutID != loadoutID {
			continue
		}
		items, err := svc.Loadouts.Items(ctx, u.GroupID)
		if err != nil {
			t.Fatal(err)
		}
		for _, it := range items {
			files, err := svc.Loadouts.ItemFiles(ctx, it.ID)
			if err != nil {
				t.Fatal(err)
			}
			for _, f := range files {
				out[f.TargetPath] = true
			}
		}
	}
	return out
}

// TestFomodPrefixFallsBackToModuleRoots — a FOMOD selection on a
// module-folder game installs under the module destination ("Modules"), not
// flat at the game root.
func TestFomodPrefixFallsBackToModuleRoots(t *testing.T) {
	ctx := context.Background()
	svc, _, instID := launchFixtureGame(t, 261550)
	l, err := svc.Loadouts.Create(ctx, instID, "Bannerlord FOMOD")
	if err != nil {
		t.Fatal(err)
	}
	src := makeModZip(t, map[string][]byte{
		"fomod/ModuleConfig.xml": []byte(presetFomodXML),
		"a.esp":                  []byte("a"),
		"b.esp":                  []byte("b"),
	})
	item, err := svc.AddLibraryFile(ctx, src, library.AddOptions{})
	if err != nil {
		t.Fatal(err)
	}
	cfg, _, err := svc.FomodConfig(ctx, item.ID, l.ID)
	if err != nil || cfg == nil {
		t.Fatalf("fomod config = %v/%v", cfg, err)
	}
	sel := cfg.DefaultSelection()
	if _, err := svc.InstallLibraryItemWithFomod(ctx, l.ID, item.ID, &sel); err != nil {
		t.Fatalf("install: %v", err)
	}
	targets := installedTargets(t, svc, l.ID, item.ID)
	if !targets["Modules/A.esp"] {
		t.Fatalf("install = %v, want the selection under Modules/", targets)
	}
	for p := range targets {
		if !strings.HasPrefix(p, "Modules/") {
			t.Fatalf("target %s escaped the Modules prefix", p)
		}
	}
}

// TestFomodPresetSaveAndReinstall — a wizard install records its choices; a
// reinstall replays them instead of silently using FOMOD defaults (4.4).
func TestFomodPresetSaveAndReinstall(t *testing.T) {
	ctx := context.Background()
	svc, _, instID := launchFixture(t)
	l, err := svc.Loadouts.Create(ctx, instID, "Preset Loadout")
	if err != nil {
		t.Fatal(err)
	}
	src := makeModZip(t, map[string][]byte{
		"fomod/ModuleConfig.xml": []byte(presetFomodXML),
		"a.esp":                  []byte("a"),
		"b.esp":                  []byte("b"),
	})
	item, err := svc.AddLibraryFile(ctx, src, library.AddOptions{})
	if err != nil {
		t.Fatal(err)
	}

	cfg, preset, err := svc.FomodConfig(ctx, item.ID, l.ID)
	if err != nil || cfg == nil || preset != nil {
		t.Fatalf("initial config = %+v/%v/%v, want config and no preset", cfg, preset, err)
	}
	// Choose B explicitly (defaults pick A).
	sel := cfg.DefaultSelection()
	sel.Steps[0].Groups[0].Options[0] = false
	sel.Steps[0].Groups[0].Options[1] = true
	if err := cfg.Validate(sel); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.InstallLibraryItemWithFomod(ctx, l.ID, item.ID, &sel); err != nil {
		t.Fatalf("install: %v", err)
	}
	if targets := installedTargets(t, svc, l.ID, item.ID); !targets["Data/B.esp"] || targets["Data/A.esp"] {
		t.Fatalf("initial install = %v, want B", targets)
	}

	// The preset was persisted for this loadout and replays B.
	row, ok, err := svc.FomodChoices.Get(ctx, item.ID, l.ID)
	if err != nil || !ok {
		t.Fatalf("preset row = %v/%v/%v", row, ok, err)
	}
	var saved fomodengine.Preset
	if err := json.Unmarshal([]byte(row.ChoicesJSON), &saved); err != nil {
		t.Fatal(err)
	}
	if len(saved.Options) != 1 || len(saved.Options[0].Groups) != 1 ||
		len(saved.Options[0].Groups[0].Choices) != 1 ||
		saved.Options[0].Groups[0].Choices[0].Name != "B" {
		t.Fatalf("saved preset = %+v", saved)
	}
	gotCfg, gotPreset, err := svc.FomodConfig(ctx, item.ID, l.ID)
	if err != nil || gotCfg == nil || gotPreset == nil {
		t.Fatalf("FomodConfig preset = %v/%v/%v", gotCfg, gotPreset, err)
	}

	// Reinstall (no explicit selection) must use the preset, not defaults.
	if _, err := svc.ReinstallLibraryItem(ctx, l.ID, item.ID); err != nil {
		t.Fatalf("reinstall: %v", err)
	}
	if targets := installedTargets(t, svc, l.ID, item.ID); !targets["Data/B.esp"] || targets["Data/A.esp"] {
		t.Fatalf("reinstall used the wrong variant: %v", targets)
	}

	// A different loadout has its own scope → no preset; its wizard opens on
	// defaults (A) rather than inheriting the first loadout's B.
	l2, err := svc.Loadouts.Create(ctx, instID, "Other Loadout")
	if err != nil {
		t.Fatal(err)
	}
	cfg2, preset2, err := svc.FomodConfig(ctx, item.ID, l2.ID)
	if err != nil || cfg2 == nil || preset2 != nil {
		t.Fatalf("second loadout preset leaked: %+v/%v/%v", cfg2, preset2, err)
	}
	sel2 := cfg2.DefaultSelection()
	if _, err := svc.InstallLibraryItemWithFomod(ctx, l2.ID, item.ID, &sel2); err != nil {
		t.Fatalf("second loadout install: %v", err)
	}
	if targets := installedTargets(t, svc, l2.ID, item.ID); !targets["Data/A.esp"] || targets["Data/B.esp"] {
		t.Fatalf("second loadout did not use defaults: %v", targets)
	}

	// A FOMOD reinstall with no recorded preset is still refused (no guessing).
	l3, err := svc.Loadouts.Create(ctx, instID, "No Preset")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.InstallLibraryItem(ctx, l3.ID, item.ID); err == nil {
		t.Fatal("FOMOD install without a wizard/preset must be refused")
	}
}
