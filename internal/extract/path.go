// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package extract

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"path/filepath"
	"strings"
)

// ErrUnsafePath is the sentinel reported (wrapped in *[UnsafePathError]) when
// an archive entry would be written outside the destination directory.
//
// spec: extraction path-escape guard (Analysis 02 §1, ActionExtractToDisk /
// library ingest extract-to-temp): traversal entries are rejected, not
// silently rewritten — we port the intent (never write outside the target)
// and abort the whole extraction.
var ErrUnsafePath = errors.New("unsafe archive entry path")

// UnsafePathError names the offending archive entry (exactly as spelled in
// the archive) and why it was refused.
type UnsafePathError struct {
	Entry  string // raw entry name from the archive
	reason string // human-readable refusal reason
}

func (e *UnsafePathError) Error() string {
	return fmt.Sprintf("extract: refusing entry %q: %s", e.Entry, e.reason)
}

// Unwrap makes errors.Is(err, ErrUnsafePath) work.
func (e *UnsafePathError) Unwrap() error { return ErrUnsafePath }

// errRootEntry marks names that refer to the archive root itself ("", ".",
// "./"). They are skipped silently — zip writers commonly emit them — and are
// neither files nor traversal attempts.
var errRootEntry = errors.New("entry refers to the archive root")

// normalizeEntryPath converts a raw archive entry name into a clean,
// slash-separated, relative path satisfying [fs.ValidPath]. It is the single
// security gate for entry names:
//
//   - backslashes are treated as separators (Windows-authored archives use
//     "..\evil" style names),
//   - absolute paths ("/tmp/evil"), drive letters ("C:\evil"), UNC shares
//     ("\\server\share" → "//server/share") are unsafe,
//   - any cleaned path that still starts with ".." escapes the root and is
//     unsafe,
//   - NUL bytes are unsafe (they truncate C-style paths downstream).
//
// Returns [errRootEntry] for root markers and *[UnsafePathError] for
// everything that must never reach the disk.
func normalizeEntryPath(raw string) (string, error) {
	if strings.ContainsRune(raw, 0) {
		return "", &UnsafePathError{Entry: raw, reason: "entry name contains a NUL byte"}
	}
	norm := strings.ReplaceAll(raw, "\\", "/")
	if strings.HasPrefix(norm, "/") {
		return "", &UnsafePathError{Entry: raw, reason: "absolute path"}
	}
	if len(norm) >= 2 && norm[1] == ':' && isASCIILetter(norm[0]) {
		return "", &UnsafePathError{Entry: raw, reason: "drive-letter path"}
	}
	cleaned := path.Clean(norm)
	if cleaned == "." {
		return "", errRootEntry
	}
	if cleaned == ".." || strings.HasPrefix(cleaned, "../") {
		return "", &UnsafePathError{Entry: raw, reason: "path escapes the archive root"}
	}
	if !fs.ValidPath(cleaned) {
		return "", &UnsafePathError{Entry: raw, reason: "not a valid fs.FS path"}
	}
	return cleaned, nil
}

// safeJoin resolves an fs.FS path under destDir and verifies containment.
// destDir must already be absolute and clean. Walked fs.FS paths are valid by
// construction, so this is defense in depth (it also guards non-archive FS
// inputs such as os.DirFS).
func safeJoin(destDir, rel string) (string, error) {
	if !fs.ValidPath(rel) {
		return "", &UnsafePathError{Entry: rel, reason: "not a valid fs.FS path"}
	}
	full := filepath.Join(destDir, filepath.FromSlash(rel))
	if full != destDir && !strings.HasPrefix(full, destDir+string(filepath.Separator)) {
		return "", &UnsafePathError{Entry: rel, reason: "resolved path escapes the destination directory"}
	}
	return full, nil
}

func isASCIILetter(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}
