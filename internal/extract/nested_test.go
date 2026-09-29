// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package extract

import "testing"

// TestShouldRecurse covers the nested-container recursion policy.
// spec: AddLibraryFileJob.AnalyzeFile (Analysis 02 §2) — .zip/.7z/.rar/.dat,
// case-insensitive.
func TestShouldRecurse(t *testing.T) {
	cases := []struct {
		name string
		want bool
	}{
		{"mod.zip", true},
		{"MOD.ZIP", true},
		{"Mod.Zip", true},
		{"archive.7z", true},
		{"ARCHIVE.7Z", true},
		{"packed.rar", true},
		{"Packed.RaR", true},
		{"textures.dat", true}, // Bethesda BSA-style container in the reference impl
		{"Skyrim - Assets.DAT", true},
		{"dir/nested/inner.7z", true},
		{`dir\nested\inner.zip`, true}, // windows-authored separators
		{".zip", true},                 // extension-only names still match
		{"mod.tar.gz", false},
		{"readme.txt", false},
		{"plugin.esp", false},
		{"noext", false},
		{"", false},
		{"zip", false},
		{"fake.zip.exe", false},
		{"archive.tar", false},
		{"data.date", false},
	}
	for _, tc := range cases {
		if got := ShouldRecurse(tc.name); got != tc.want {
			t.Errorf("ShouldRecurse(%q) = %v, want %v", tc.name, got, tc.want)
		}
	}
}
