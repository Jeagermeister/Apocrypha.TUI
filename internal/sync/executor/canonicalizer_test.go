// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package executor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Port of CaseCanonicalizerTests (tests/Apocrypha.DataModel.Synchronizer.Tests/
// CaseCanonicalizerTests.cs:42,:54,:67,:78) against a temp root.

func mkDir(t *testing.T, root, rel string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(root, filepath.FromSlash(rel)), 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestCanonicalizerDeploysIntoExistingCasing(t *testing.T) {
	// DeploysIntoTheDirectoryCasingThatAlreadyExists (:42)
	root := t.TempDir()
	mkDir(t, root, "Plugins")
	c := newCaseCanonicalizer()
	got := c.resolve(root, "plugins/f4se/plugin.dll")
	if got != "Plugins/f4se/plugin.dll" {
		t.Errorf("resolve = %q, want the on-disk Plugins/ casing", got)
	}
	if c.Remapped() != 1 {
		t.Errorf("Remapped = %d, want 1", c.Remapped())
	}
}

func TestCanonicalizerFirstCreatorFixesCasing(t *testing.T) {
	// FoldsLaterModsIntoTheCasingChosenByTheFirst (:54): nothing on disk —
	// the first resolve records its spelling, the second folds into it
	root := t.TempDir()
	c := newCaseCanonicalizer()
	first := c.resolve(root, "Data/Meshes/a.nif")
	// simulate the extraction having created the directories
	mkDir(t, root, "Data/Meshes")
	second := c.resolve(root, "data/meshes/b.nif")
	if first != "Data/Meshes/a.nif" {
		t.Errorf("first resolve = %q, want declared casing", first)
	}
	if second != "Data/Meshes/b.nif" {
		t.Errorf("second resolve = %q, want the FIRST mod's casing", second)
	}
	if c.Remapped() != 2 { // "data"→"Data" and "meshes"→"Meshes"
		t.Errorf("Remapped = %d, want 2", c.Remapped())
	}
}

func TestCanonicalizerPreservesFileNameCasing(t *testing.T) {
	// PreservesTheCasingOfTheFileNameItself (:67): directories fold, the
	// file name never does
	root := t.TempDir()
	mkDir(t, root, "plugins")
	c := newCaseCanonicalizer()
	got := c.resolve(root, "PLUGINS/MyMod.DLL")
	if got != "plugins/MyMod.DLL" {
		t.Errorf("resolve = %q, want dir folded + file name untouched", got)
	}
}

func TestCanonicalizerCountsOnlyRewrittenPaths(t *testing.T) {
	// CountsOnlyThePathsItActuallyRewrote (:78): a resolve that changes
	// nothing does not count
	root := t.TempDir()
	mkDir(t, root, "exact/case")
	c := newCaseCanonicalizer()
	if got := c.resolve(root, "exact/case/file.txt"); got != "exact/case/file.txt" {
		t.Errorf("resolve = %q", got)
	}
	if c.Remapped() != 0 {
		t.Errorf("Remapped = %d, want 0 (nothing rewritten)", c.Remapped())
	}
}

func TestCanonicalizerPreexistingCollisionDeterministic(t *testing.T) {
	// both spellings exist: ordinal sort keeps the first, warns the other
	// inert (CaseCanonicalizer.cs:93-109)
	root := t.TempDir()
	mkDir(t, root, "Data")
	mkDir(t, root, "data")
	c := newCaseCanonicalizer()
	got := c.resolve(root, "DATA/x.esp")
	if got != "Data/x.esp" {
		t.Errorf("resolve = %q, want the ordinal-first Data/", got)
	}
	if len(c.warnings) != 1 || !strings.Contains(c.warnings[0], "inert") {
		t.Errorf("collision must warn: %v", c.warnings)
	}
}
