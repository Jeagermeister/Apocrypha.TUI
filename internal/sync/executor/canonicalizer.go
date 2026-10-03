// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package executor

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// caseCanonicalizer rewrites the DIRECTORY segments of declared paths to the
// casing that already exists on disk — the CaseCanonicalizer port
// (CaseCanonicalizer.cs:26-130, plugged into ExtractToDisk ONLY,
// MAIN:865-877).
//
// Why: two mods declaring `Data/F4SE/Plugins` and `Data/F4SE/plugins` are one
// key in the case-insensitive sync tree, but a case-sensitive (Linux)
// filesystem would materialize two real directories — one silently inert
// (spec doc: CaseCanonicalizer.cs:10-25). Rules, faithful to the C#:
//   - only directory segments are canonicalized; the file name keeps its
//     declared casing (:77-80);
//   - per-parent case-insensitive child listings are built once, ordinal-
//     sorted so a pre-existing case collision resolves deterministically —
//     first kept, the other's files stay inert with a warning (:93-109);
//   - nothing on disk yet ⇒ the first extraction fixes the casing for
//     everyone after it (:126-129);
//   - wanted ≠ actual ⇒ remap, counted (RemappedCount semantics — the C#
//     unit test CountsOnlyThePathsItActuallyRewrote).
//
// Safety: casing rewrites cannot desync the applied state — joins fold case
// (CaseCanonicalizer.cs:20-24 note; applied_state stores lowercase paths).
//
// Not goroutine-safe by design: one instance per extract phase (C# creates
// one per ActionExtractToDisk call, MAIN:865).
type caseCanonicalizer struct {
	listings map[string]map[string]string // parent abs dir → lower(name) → actual name
	warnings []string
	remapped int
}

func newCaseCanonicalizer() *caseCanonicalizer {
	return &caseCanonicalizer{listings: map[string]map[string]string{}}
}

// Remapped counts the directory segments actually rewritten (wanted ≠
// on-disk spelling).
func (c *caseCanonicalizer) Remapped() int { return c.remapped }

// resolve maps a declared slash-relative path onto disk-cased directory
// segments under root. The returned path keeps the declared file-name
// casing.
func (c *caseCanonicalizer) resolve(root, rel string) string {
	parts := strings.Split(rel, "/")
	cur := root
	for i := 0; i < len(parts)-1; i++ { // directories only (:77-80)
		want := parts[i]
		listing := c.listingFor(cur)
		if actual, ok := listing[strings.ToLower(want)]; ok {
			if actual != want {
				c.remapped++
			}
			parts[i] = actual
		} else {
			// nothing on disk: first creator fixes the casing
			// (:126-129) — record the choice so later extracts agree
			listing[strings.ToLower(want)] = want
		}
		cur = filepath.Join(cur, parts[i])
	}
	return strings.Join(parts, "/")
}

// listingFor returns (and caches) the case-insensitive directory listing of
// one parent. Ordinal sort first: on a pre-existing case collision the first
// spelling wins deterministically and the other is reported inert
// (:93-109). A missing/unreadable parent yields an empty (mutable) listing —
// extraction will create it with the wanted casing.
func (c *caseCanonicalizer) listingFor(dir string) map[string]string {
	if m, ok := c.listings[dir]; ok {
		return m
	}
	m := map[string]string{}
	if entries, err := os.ReadDir(dir); err == nil {
		names := make([]string, 0, len(entries))
		for _, e := range entries {
			if e.IsDir() {
				names = append(names, e.Name())
			}
		}
		sort.Strings(names) // ordinal (byte-wise) — :93-98
		for _, n := range names {
			lower := strings.ToLower(n)
			if kept, dup := m[lower]; dup {
				c.warnings = append(c.warnings,
					"directory "+dir+" already contains both "+kept+" and "+n+
						" — keeping "+kept+"; files in the other are inert (spec: CaseCanonicalizer.cs:102-109)")
				continue
			}
			m[lower] = n
		}
	}
	c.listings[dir] = m
	return m
}
