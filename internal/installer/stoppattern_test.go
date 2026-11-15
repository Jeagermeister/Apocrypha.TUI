// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package installer

// The stop-pattern install shapes, expectations pinned to the C# verified
// tables (LibraryArchiveInstallerTests.CanInstallMod_*.verified.md): the raw
// BSA/ESP archive of "Vanilla Purity Patch", the engine-file routing of
// "SKSE (Steam)", the skse-folder root of "Exit Sneak On Sprint", and the
// case-insensitive "data" of "Nordic Chair".

import (
	"context"
	"testing"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/domain/game"
)

func skyrimStop() *StopPattern {
	return NewStopPattern(game.StopPatternConfig{
		DataFolderName: "Data",
		GameAliases:    []string{"Skyrim Special Edition", "SkyrimSE", "SSE"},
		TopLevelDirs:   game.CommonTopLevelFolders,
		StopPatterns:   []string{"(^|/)skse(/|$)"},
		EngineFiles:    []string{`skse64_loader\.exe`, `skse64_.*\.dll`},
	})
}

func TestStopPatternRoutesGoldenShapes(t *testing.T) {
	cases := []struct {
		name  string
		paths []string
		want  map[string]string
	}{
		{
			name:  "Vanilla Purity Patch: raw BSA/ESP → Data",
			paths: []string{"Vanilla Purity Patch - Textures.bsa", "Vanilla Purity Patch.bsa", "Vanilla Purity Patch.esp"},
			want: map[string]string{
				"Vanilla Purity Patch - Textures.bsa": "Data/Vanilla Purity Patch - Textures.bsa",
				"Vanilla Purity Patch.bsa":            "Data/Vanilla Purity Patch.bsa",
				"Vanilla Purity Patch.esp":            "Data/Vanilla Purity Patch.esp",
			},
		},
		{
			name:  "SKSE (Steam): engine files at the game root, trees under Data",
			paths: []string{"skse64_loader.exe", "skse64_1_6_1170.dll", "Data/Scripts/actor.pex", "src/skse64/main.cpp"},
			want: map[string]string{
				"skse64_loader.exe":      "skse64_loader.exe",
				"skse64_1_6_1170.dll":    "skse64_1_6_1170.dll",
				"Data/Scripts/actor.pex": "Data/Scripts/actor.pex",
				"src/skse64/main.cpp":    "Data/src/skse64/main.cpp",
			},
		},
		{
			name:  "Exit Sneak On Sprint: a SKSE folder in the root → Data/SKSE",
			paths: []string{"SKSE/Plugins/SprintCancelsSneak.dll"},
			want: map[string]string{
				"SKSE/Plugins/SprintCancelsSneak.dll": "Data/SKSE/Plugins/SprintCancelsSneak.dll",
			},
		},
		{
			name:  "Nordic Chair: lowercase data is still Data",
			paths: []string{"data/Meshes/chair.nif", "data/Textures/chair.dds"},
			want: map[string]string{
				"data/Meshes/chair.nif":   "Data/Meshes/chair.nif",
				"data/Textures/chair.dds": "Data/Textures/chair.dds",
			},
		},
		{
			name:  "JContainers: a lone Data root rebases",
			paths: []string{"Data/SKSE/Plugins/JContainers64.dll", "Data/Scripts/script.pex"},
			want: map[string]string{
				"Data/SKSE/Plugins/JContainers64.dll": "Data/SKSE/Plugins/JContainers64.dll",
				"Data/Scripts/script.pex":             "Data/Scripts/script.pex",
			},
		},
		{
			name:  "game-alias root rebases",
			paths: []string{"Skyrim Special Edition/Data/x.esp"},
			want: map[string]string{
				"Skyrim Special Edition/Data/x.esp": "Data/x.esp",
			},
		},
		{
			name:  "generic wrapper with stop patterns below rebases",
			paths: []string{"MyMod/Meshes/a.nif", "MyMod/cool.esp"},
			want: map[string]string{
				"MyMod/Meshes/a.nif": "Data/Meshes/a.nif",
				"MyMod/cool.esp":     "Data/cool.esp",
			},
		},
		{
			name:  "a lone top-level data folder is content",
			paths: []string{"meshes/a.nif"},
			want: map[string]string{
				"meshes/a.nif": "Data/meshes/a.nif",
			},
		},
		{
			name:  "engine files route out of the wrapper too",
			paths: []string{"MyMod/skse64_loader.exe", "MyMod/Meshes/a.nif"},
			want: map[string]string{
				"MyMod/skse64_loader.exe": "skse64_loader.exe",
				"MyMod/Meshes/a.nif":      "Data/Meshes/a.nif",
			},
		},
	}
	s := skyrimStop()
	for _, c := range cases {
		got := s.Plan(c.paths)
		if len(got) != len(c.want) {
			t.Errorf("%s: plan = %v, want %v", c.name, got, c.want)
			continue
		}
		for k, v := range c.want {
			if got[k] != v {
				t.Errorf("%s: %s → %q, want %q", c.name, k, got[k], v)
			}
		}
	}
}

func TestStopPatternSkipsOutsideRoot(t *testing.T) {
	s := skyrimStop()
	// No stop pattern fires under Data/ → the root IS Data and siblings
	// outside it are skipped (:174-176). (The inverse is pinned by the SKSE
	// golden: once a stop fires under Data, the root opens up and archive
	// src/ trees rebase to Data/src/….)
	got := s.Plan([]string{"Data/notes.ini", "Elsewhere/readme.txt"})
	if _, ok := got["Elsewhere/readme.txt"]; ok {
		t.Errorf("file outside the computed root installed: %v", got)
	}
	if got["Data/notes.ini"] != "Data/notes.ini" {
		t.Errorf("Data file = %q", got["Data/notes.ini"])
	}
}

// TestStopPatternChainInstallsRootFiles pins the reference's root-file
// semantics at chain level ("Vanilla Purity Patch", "Lightened Skyrim
// _SWAP.ini", "Creation Club Item Descriptions"): root-level files install
// under Data/ (or at the game root for engine files).
func TestStopPatternChainInstallsRootFiles(t *testing.T) {
	f := newFixtureFor(t, 489830)
	item, root := addItem(t, f, map[string][]byte{
		"Data/example.esp":          []byte("esp"),
		"Lightened_Skyrim_SWAP.ini": []byte("swap"),
		"skse64_loader.exe":         []byte("loader"),
	})
	res, err := Install(context.Background(), f.lo, f.load.ID, item, root, ChainForGame(&f.game))
	if err != nil || !res.Supported {
		t.Fatalf("result = %+v, err = %v", res, err)
	}
	files := installFiles(t, f, res.GroupID)
	want := map[string]string{
		"Data/example.esp":               "",
		"Data/Lightened_Skyrim_SWAP.ini": "",
		"skse64_loader.exe":              "",
	}
	if len(files) != len(want) {
		t.Fatalf("files = %v, want %v", files, want)
	}
	for p := range want {
		if files[p] == "" {
			t.Fatalf("missing %s in %v", p, files)
		}
	}
}
