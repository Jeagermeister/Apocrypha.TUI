// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package bannerlord

import (
	"strings"
	"testing"
	"unicode/utf16"
)

// utf16LE renders s as UTF-16LE text with a BOM — the shape Windows editors
// emit for manifests.
func utf16LE(s string) []byte {
	u := utf16.Encode([]rune(s))
	out := []byte{0xFF, 0xFE}
	for _, c := range u {
		out = append(out, byte(c), byte(c>>8))
	}
	return out
}

// arenaOverhaulManifest is the manifest shape of the real Arena Overhaul v1.5.9
// file on this machine: eight requirements and order metadata.
const arenaOverhaulManifest = `<?xml version="1.0" encoding="UTF-8"?>
<Module>
	<Id value="ArenaOverhaul" />
	<Name value="Arena Overhaul" />
	<Version value="v1.5.9" />
	<DependedModules>
		<DependedModule Id="Bannerlord.Harmony" DependentVersion="v2.3.3" />
		<DependedModule Id="Bannerlord.ButterLib" DependentVersion="v2.9.18" />
		<DependedModule Id="Native" DependentVersion="vv1.4.5" />
		<DependedModule Id="StoryMode" DependentVersion="vv1.4.5" />
	</DependedModules>
	<DependedModuleMetadatas>
		<DependedModuleMetadata id="Bannerlord.Harmony" order="LoadBeforeThis" version="v2.3.3" />
		<DependedModuleMetadata id="CustomBattle" order="LoadBeforeThis" version="vv1.4.5.*" optional="true" />
	</DependedModuleMetadatas>
</Module>`

// butterLibManifest is the real ButterLib v2.11.0 shape: LoadAfterThis hints
// and ModulesToLoadAfterThis followers.
const butterLibManifest = `<?xml version="1.0" encoding="UTF-8"?>
<Module>
  <Id value="Bannerlord.ButterLib" />
  <Name value="ButterLib" />
  <Version value="v2.11.0" />
  <DependedModules>
    <DependedModule Id="Bannerlord.Harmony" DependentVersion="v2.2.2" />
  </DependedModules>
  <ModulesToLoadAfterThis>
    <Module Id="Native" />
    <Module Id="SandBoxCore" />
  </ModulesToLoadAfterThis>
  <DependedModuleMetadatas>
    <DependedModuleMetadata id="Native" order="LoadAfterThis" version="v1.0.0.*" />
    <DependedModuleMetadata id="BetterExceptionWindow" order="LoadBeforeThis" optional="true" />
  </DependedModuleMetadatas>
</Module>`

func TestParseArenaOverhaulShape(t *testing.T) {
	m, err := Parse([]byte(arenaOverhaulManifest))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if m.ID != "ArenaOverhaul" || m.Name != "Arena Overhaul" || m.Version != "v1.5.9" {
		t.Fatalf("module = %+v", m)
	}
	if len(m.DependsOn) != 4 {
		t.Fatalf("DependsOn = %+v, want 4", m.DependsOn)
	}
	if h := m.DependsOn[0]; h.ID != "Bannerlord.Harmony" || h.Version != "v2.3.3" || h.Optional {
		t.Errorf("first requirement = %+v", h)
	}
	if v := m.DependsOn[2].Version; v != "vv1.4.5" {
		t.Errorf("odd version spelling lost: %q", v)
	}
	if len(m.LoadHints) != 2 {
		t.Fatalf("LoadHints = %+v, want 2", m.LoadHints)
	}
	if got := m.LoadHints[1]; got.ID != "CustomBattle" || got.Order != OrderLoadBeforeThis ||
		got.Version != "vv1.4.5.*" || !got.Optional {
		t.Errorf("hint = %+v", got)
	}
}

func TestParseButterLibShape(t *testing.T) {
	m, err := Parse([]byte(butterLibManifest))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(m.LoadAfter) != 2 || m.LoadAfter[0] != "Native" || m.LoadAfter[1] != "SandBoxCore" {
		t.Fatalf("LoadAfter = %v", m.LoadAfter)
	}
	if got := m.LoadHints[0]; got.ID != "Native" || got.Order != OrderLoadAfterThis || got.Version != "v1.0.0.*" {
		t.Errorf("hint = %+v", got)
	}
	if got := m.LoadHints[1]; !got.Optional {
		t.Errorf("optional hint = %+v", got)
	}
	if len(m.DependsOn) != 1 || m.DependsOn[0].ID != "Bannerlord.Harmony" {
		t.Errorf("DependsOn = %+v", m.DependsOn)
	}
}

func TestParseOptionalRequirement(t *testing.T) {
	m, err := Parse([]byte(`<Module><Id value="WPS_AttributePerLevel"/>
	  <DependedModules>
	    <DependedModule Id="StoryMode" DependentVersion="v1.4.5" Optional="true" />
	  </DependedModules></Module>`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(m.DependsOn) != 1 || !m.DependsOn[0].Optional {
		t.Fatalf("DependsOn = %+v", m.DependsOn)
	}
}

func TestParseIncompatibleModule(t *testing.T) {
	m, err := Parse([]byte(`<Module><Id value="X"/>
	  <IncompatibleModules><Module Id="FooBarModule"/></IncompatibleModules></Module>`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(m.Incompatible) != 1 || m.Incompatible[0] != "FooBarModule" {
		t.Fatalf("Incompatible = %v", m.Incompatible)
	}
}

func TestParseEncodings(t *testing.T) {
	plain := `<Module><Id value="Mod"/></Module>`
	for _, c := range []struct {
		name string
		data []byte
	}{
		{"utf-8", []byte(plain)},
		{"utf-8 bom", append([]byte{0xEF, 0xBB, 0xBF}, plain...)},
		{"utf-16le bom", utf16LE(plain)},
	} {
		t.Run(c.name, func(t *testing.T) {
			m, err := Parse(c.data)
			if err != nil {
				t.Fatalf("Parse: %v", err)
			}
			if m.ID != "Mod" {
				t.Fatalf("ID = %q", m.ID)
			}
		})
	}
}

func TestParseErrors(t *testing.T) {
	cases := []struct {
		name    string
		data    string
		wantErr string
	}{
		{"missing id", `<Module><Name value="X"/></Module>`, "no <Id"},
		{"dep without id", `<Module><Id value="M"/><DependedModules><DependedModule Id=""/></DependedModules></Module>`, "no Id"},
		{"hint without id", `<Module><Id value="M"/><DependedModuleMetadatas><DependedModuleMetadata order="LoadBeforeThis"/></DependedModuleMetadatas></Module>`, "no id"},
		{"not xml", "garbage", "parse SubModule.xml"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := Parse([]byte(c.data))
			if err == nil || !strings.Contains(err.Error(), c.wantErr) {
				t.Fatalf("Parse error = %v, want it to contain %q", err, c.wantErr)
			}
		})
	}
}
