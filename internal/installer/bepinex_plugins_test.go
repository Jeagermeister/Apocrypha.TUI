// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package installer

import (
	"context"
	"testing"
)

// TestBepInExPluginRoutes — the ecosystem-schema plugin router (5.2 tail):
// wrapper stripping, BepInEx trees, monomod/config routing, doc dropping.
func TestBepInExPluginRoutes(t *testing.T) {
	cases := []struct {
		name  string
		files map[string][]byte
		want  map[string]string // target path → source marker
		gone  []string
	}{
		{
			name: "bepinex tree stays rooted",
			files: map[string][]byte{
				"BepInEx/plugins/Mod/Mod.dll": []byte("plugin"),
				"BepInEx/config/mod.cfg":      []byte("cfg"),
				"readme.md":                   []byte("docs"),
			},
			want: map[string]string{
				"BepInEx/plugins/Mod/Mod.dll": "plugin",
				"BepInEx/config/mod.cfg":      "cfg",
			},
			gone: []string{"readme.md"},
		},
		{
			name: "wrapper plus plugins aliases to default route",
			files: map[string][]byte{
				"MyMod/plugins/Mod.dll": []byte("plugin"),
				"MyMod/config/mod.cfg":  []byte("cfg"),
				"MyMod/manifest.json":   []byte("{}"),
				"MyMod/CHANGELOG.md":    []byte("notes"),
				"MyMod/sub/Helper.dll":  []byte("helper"),
				"MyMod/sub/readme.txt":  []byte("docs"),
				"MyMod/sub/License.txt": []byte("license"),
			},
			want: map[string]string{
				"BepInEx/plugins/Mod.dll":        "plugin",
				"BepInEx/config/mod.cfg":         "cfg",
				"BepInEx/plugins/sub/Helper.dll": "helper",
			},
		},
		{
			name: "monomod extension wins over dll",
			files: map[string][]byte{
				"Mod.mm.dll":        []byte("mm"),
				"Mod.dll":           []byte("plugin"),
				"patcher/Mod.patch": []byte("patch"),
			},
			want: map[string]string{
				"BepInEx/monomod/Mod.mm.dll":        "mm",
				"BepInEx/plugins/Mod.dll":           "plugin",
				"BepInEx/plugins/patcher/Mod.patch": "patch",
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixtureFor(t, 264710) // Subnautica (BepInEx routes)
			item, root := addItem(t, f, tc.files)
			res, err := Install(context.Background(), f.lo, f.load.ID, item, root,
				ChainForGame(&f.game, ChainOptions{BepInEx: &BepInExLoader{}}))
			if err != nil {
				t.Fatalf("install: %v", err)
			}
			if !res.Supported || res.Installer != "bepinex-plugin" {
				t.Fatalf("result = %+v, want bepinex-plugin", res)
			}
			got := installFiles(t, f, res.GroupID)
			for path := range tc.want {
				if got[path] == "" {
					t.Errorf("missing target %q; got %v", path, keys(got))
				}
			}
			for _, path := range tc.gone {
				if got[path] != "" {
					t.Errorf("documentation file %q was installed", path)
				}
			}
			// Nothing may be routed under a wrapper folder.
			for path := range got {
				for _, wrapper := range []string{"MyMod/", "patcher/", "plugins/"} {
					if len(path) >= len(wrapper) && path[:len(wrapper)] == wrapper {
						t.Errorf("wrapper %q leaked into target %q", wrapper, path)
					}
				}
			}
		})
	}
}

// TestBepInExPluginDeclinesLoader — loader packs stay with BepInExLoader.
func TestBepInExPluginDeclinesLoader(t *testing.T) {
	f := newFixtureFor(t, 264710)
	item, root := addItem(t, f, map[string][]byte{
		"winhttp.dll":                        []byte("loader"),
		"doorstop_config.ini":                []byte("[General]"),
		"BepInEx/core/BepInEx.Preloader.dll": []byte("core"),
	})
	res, err := Install(context.Background(), f.lo, f.load.ID, item, root,
		ChainForGame(&f.game, ChainOptions{BepInEx: &BepInExLoader{}}))
	if err != nil {
		t.Fatal(err)
	}
	if res.Installer != "bepinex-loader" {
		t.Fatalf("loader pack claimed by %s", res.Installer)
	}
}

func keys(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
