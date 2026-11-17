// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package installer

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/domain/library"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/store/cas"
)

const submoduleXML = `<?xml version="1.0" encoding="UTF-8"?><Module><Id value="X"/></Module>`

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

// casReadFile is the ChainOptions.ReadFile test double (the Fomod test's
// reader pattern).
func casReadFile(f *fixture) func(context.Context, library.File) ([]byte, error) {
	return func(ctx context.Context, file library.File) ([]byte, error) {
		var buf bytes.Buffer
		if err := f.lib.CopyBlobTo(ctx, cas.Hash(file.SHA256), &buf); err != nil {
			return nil, err
		}
		return buf.Bytes(), nil
	}
}

func itemNames(t *testing.T, f *fixture, groupID int64) []string {
	t.Helper()
	items, err := f.lo.Items(context.Background(), groupID)
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(items))
	for _, it := range items {
		names = append(names, it.Name)
	}
	return names
}

func TestModuleRootsInstallsModuleFolder(t *testing.T) {
	f := newFixtureFor(t, 261550)
	item, root := addItem(t, f, map[string][]byte{
		"ArenaOverhaul/SubModule.xml":                   []byte(submoduleXML),
		"ArenaOverhaul/bin/Win64_Shipping_Client/x.dll": []byte("dll"),
		"ArenaOverhaul/ModuleData/module_strings.xml":   []byte("xml"),
	})
	res, err := Install(context.Background(), f.lo, f.load.ID, item, root, ChainForGame(&f.game))
	if err != nil {
		t.Fatalf("install: %v", err)
	}
	if !res.Supported || res.Installer != "module-roots" {
		t.Fatalf("result = %+v", res)
	}
	files := installFiles(t, f, res.GroupID)
	for _, want := range []string{
		"Modules/ArenaOverhaul/SubModule.xml",
		"Modules/ArenaOverhaul/bin/Win64_Shipping_Client/x.dll",
		"Modules/ArenaOverhaul/ModuleData/module_strings.xml",
	} {
		if _, ok := files[want]; !ok {
			t.Fatalf("missing %s in %v", want, files)
		}
	}
	if names := itemNames(t, f, res.GroupID); len(names) != 1 || names[0] != "ArenaOverhaul" {
		t.Fatalf("items = %v, want [ArenaOverhaul]", names)
	}
}

func TestModuleRootsStripsWrapperFolders(t *testing.T) {
	f := newFixtureFor(t, 261550)
	item, root := addItem(t, f, map[string][]byte{
		"ArenaOverhaul-1-5-9/Modules/ArenaOverhaul/SubModule.xml": []byte(submoduleXML),
		"ArenaOverhaul-1-5-9/Modules/ArenaOverhaul/bin/x.dll":     []byte("dll"),
	})
	res, err := Install(context.Background(), f.lo, f.load.ID, item, root, ChainForGame(&f.game))
	if err != nil {
		t.Fatalf("install: %v", err)
	}
	files := installFiles(t, f, res.GroupID)
	if _, ok := files["Modules/ArenaOverhaul/SubModule.xml"]; !ok {
		t.Fatalf("wrapper path was not stripped: %v", files)
	}
	for p := range files {
		if strings.Contains(p, "ArenaOverhaul-1-5-9") {
			t.Fatalf("wrapper folder leaked into %s", p)
		}
	}
}

func TestModuleRootsTopmostManifestWins(t *testing.T) {
	f := newFixtureFor(t, 261550)
	// The real VillageFarming package ships a stray manifest in ModuleData;
	// it must not spawn a "ModuleData" module.
	item, root := addItem(t, f, map[string][]byte{
		"VillageFarming/SubModule.xml":            []byte(submoduleXML),
		"VillageFarming/ModuleData/SubModule.xml": []byte(submoduleXML),
		"VillageFarming/bin/VillageFarming.dll":   []byte("dll"),
	})
	res, err := Install(context.Background(), f.lo, f.load.ID, item, root, ChainForGame(&f.game))
	if err != nil {
		t.Fatalf("install: %v", err)
	}
	if names := itemNames(t, f, res.GroupID); len(names) != 1 || names[0] != "VillageFarming" {
		t.Fatalf("items = %v, want [VillageFarming]", names)
	}
	files := installFiles(t, f, res.GroupID)
	if _, ok := files["Modules/VillageFarming/ModuleData/SubModule.xml"]; !ok {
		t.Fatalf("stray manifest not kept as a plain file: %v", files)
	}
	for p := range files {
		if strings.HasPrefix(p, "Modules/ModuleData") {
			t.Fatalf("stray manifest spawned a module: %s", p)
		}
	}
}

func TestModuleRootsMultiModuleArchive(t *testing.T) {
	f := newFixtureFor(t, 261550)
	item, root := addItem(t, f, map[string][]byte{
		"Pack/ArenaOverhaul/SubModule.xml":     []byte(submoduleXML),
		"Pack/ArenaOverhaul/bin/a.dll":         []byte("a"),
		"Pack/BetterBanditsPlus/SubModule.xml": []byte(submoduleXML),
		"Pack/BetterBanditsPlus/bin/b.dll":     []byte("b"),
		"Pack/readme.txt":                      []byte("pack notes"),
	})
	res, err := Install(context.Background(), f.lo, f.load.ID, item, root, ChainForGame(&f.game))
	if err != nil {
		t.Fatalf("install: %v", err)
	}
	names := itemNames(t, f, res.GroupID)
	if len(names) != 2 || names[0] != "ArenaOverhaul" || names[1] != "BetterBanditsPlus" {
		t.Fatalf("items = %v, want both modules", names)
	}
	files := installFiles(t, f, res.GroupID)
	for _, want := range []string{
		"Modules/ArenaOverhaul/bin/a.dll",
		"Modules/BetterBanditsPlus/bin/b.dll",
	} {
		if _, ok := files[want]; !ok {
			t.Fatalf("missing %s in %v", want, files)
		}
	}
	if _, ok := files["Modules/readme.txt"]; ok {
		t.Fatal("pack-level readme was installed into Modules")
	}
}

func TestModuleRootsRefusals(t *testing.T) {
	cases := []struct {
		name    string
		files   map[string][]byte
		wantErr string
	}{
		{
			name: "fomod archive",
			files: map[string][]byte{
				"fomod/ModuleConfig.xml":      []byte("<config/>"),
				"ArenaOverhaul/SubModule.xml": []byte(submoduleXML),
			},
			wantErr: "FOMOD installer required",
		},
		{
			name:    "no manifest",
			files:   map[string][]byte{"readme.txt": []byte("not a module")},
			wantErr: "found no SubModule.xml",
		},
		{
			name: "manifest at archive root",
			files: map[string][]byte{
				"SubModule.xml": []byte(submoduleXML),
				"bin/x.dll":     []byte("dll"),
			},
			wantErr: "repack the mod",
		},
		{
			name: "duplicate module names",
			files: map[string][]byte{
				"Pack1/Mod/SubModule.xml": []byte(submoduleXML),
				"Pack2/Mod/SubModule.xml": []byte(submoduleXML),
			},
			wantErr: `two modules named "Mod"`,
		},
		{
			name: "root manifest mixed with module folders",
			files: map[string][]byte{
				"SubModule.xml":       []byte(submoduleXML),
				"Other/SubModule.xml": []byte(submoduleXML),
			},
			wantErr: "mixes a root-level",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newFixtureFor(t, 261550)
			item, root := addItem(t, f, c.files)
			_, err := Install(context.Background(), f.lo, f.load.ID, item, root, ChainForGame(&f.game))
			if err == nil {
				t.Fatal("expected a refusal")
			}
			if !strings.Contains(err.Error(), c.wantErr) {
				t.Fatalf("error = %q, want it to contain %q", err, c.wantErr)
			}
			groups, err := f.lo.Groups(context.Background(), f.load.ID)
			if err != nil {
				t.Fatal(err)
			}
			if len(groups) != 1 {
				t.Fatalf("groups = %+v, want only the default collection (savepoint leaked)", groups)
			}
		})
	}
}

// TestModuleRootsRootManifestUsesModuleID — a root-level module installs
// under its manifest <Id> (spec: LauncherManager InstallModuleFiles,
// destination Modules/<Id>). The manifest is UTF-16LE with a BOM.
func TestModuleRootsRootManifestUsesModuleID(t *testing.T) {
	f := newFixtureFor(t, 261550)
	item, root := addItem(t, f, map[string][]byte{
		"SubModule.xml": utf16LE(`<?xml version="1.0"?><Module><Id value="RootMod"/></Module>`),
		"bin/x.dll":     []byte("dll"),
	})
	res, err := Install(context.Background(), f.lo, f.load.ID, item, root,
		ChainForGame(&f.game, ChainOptions{ReadFile: casReadFile(f)}))
	if err != nil {
		t.Fatalf("install: %v", err)
	}
	if !res.Supported || res.Installer != "module-roots" {
		t.Fatalf("result = %+v", res)
	}
	files := installFiles(t, f, res.GroupID)
	for _, want := range []string{"Modules/RootMod/SubModule.xml", "Modules/RootMod/bin/x.dll"} {
		if _, ok := files[want]; !ok {
			t.Fatalf("root module not named by <Id>: %v", files)
		}
	}
	if names := itemNames(t, f, res.GroupID); len(names) != 1 || names[0] != "RootMod" {
		t.Fatalf("items = %v, want [RootMod]", names)
	}
}

// TestParseModuleID pins the manifest <Id> parse across encodings and the
// unusable-name refusals.
func TestParseModuleID(t *testing.T) {
	cases := []struct {
		name    string
		data    []byte
		want    string
		wantErr string
	}{
		{"utf-8", []byte(`<Module><Id value="Mod"/></Module>`), "Mod", ""},
		{"utf-8 bom", append([]byte{0xEF, 0xBB, 0xBF}, []byte(`<Module><Id value="Mod"/></Module>`)...), "Mod", ""},
		{"utf-16le bom", utf16LE(`<Module><Id value="Mod"/></Module>`), "Mod", ""},
		{"missing id", []byte(`<Module><Name value="X"/></Module>`), "", "no <Id"},
		{"slash id", []byte(`<Module><Id value="a/b"/></Module>`), "", "not a usable folder name"},
		{"not xml", []byte("garbage"), "", "parse error"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := parseModuleID(c.data)
			if c.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), c.wantErr) {
					t.Fatalf("parseModuleID error = %v, want it to contain %q", err, c.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("parseModuleID: %v", err)
			}
			if got != c.want {
				t.Fatalf("parseModuleID = %q, want %q", got, c.want)
			}
		})
	}
}
