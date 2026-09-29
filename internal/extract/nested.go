// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package extract

import (
	"path"
	"slices"
	"strings"
)

// nestedContainerExts are the extensions the library ingest treats as
// containers worth opening again.
//
// spec: AddLibraryFileJob.AnalyzeFile (Analysis 02 §2) — nested containers
// inside mod archives get recursively ingested; the reference implementation
// recurses into .zip/.7z/.rar and .dat (Bethesda BSA-style archives).
var nestedContainerExts = []string{".zip", ".7z", ".rar", ".dat"}

// ShouldRecurse reports whether an archive entry name (path or base name,
// any separator style) has a nested-container extension, case-insensitively.
// It decides recursion only; whether the payload actually is a container is
// up to Sniff on the extracted bytes.
func ShouldRecurse(name string) bool {
	ext := strings.ToLower(path.Ext(strings.ReplaceAll(name, "\\", "/")))
	return slices.Contains(nestedContainerExts, ext)
}
