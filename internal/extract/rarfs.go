// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package extract

import (
	"errors"
	"fmt"
	"io"
	"io/fs"

	"github.com/nwaples/rardecode/v2"
)

// rarArchive adapts rardecode/v2 to the unified listFS.
//
// # Design and cost (sequential streams)
//
// Unlike zip (central directory) and 7z (metadata header), a rar archive is a
// sequential stream: there is no index that allows seeking straight to entry
// k, and reading a later file requires scanning past the earlier ones. The
// adapter therefore works in two phases:
//
//  1. Index (once, at Open): a single sequential scan records every header
//     (name, size, mode, solid flag) in archive order. No file content is
//     decoded — data blocks of skipped entries are stepped over — so this
//     costs one pass over the container structure.
//  2. Materialize (on demand, per Open of a file): reading entry k re-opens
//     the archive and rescans from the start, calling Next() k times, then
//     streams entry k's data. Cost per file: O(k) header skips; extracting
//     all n files in order is O(n²) skips in the worst case. Skipped data is
//     *not* decoded unless the following entry is part of a solid chain
//     (solid rar files share one compressed stream, so every predecessor in
//     the chain must be fully decoded to reconstruct the compressor state).
//
// The alternative — materializing everything into memory or a temp dir at
// Open — was rejected: mod archives can be gigabytes, and the ingest pipeline
// (Analysis 02 §2) frequently inspects a few files (FOMOD XML, images)
// without extracting the payload. Memory stays O(headers); multi-volume
// archives are handled by rardecode's volume manager transparently.
type rarArchive struct {
	path    string
	headers []*rardecode.FileHeader // raw archive order (includes skipped entries)
}

// openRar indexes the archive and builds the unified FS.
func openRar(path string) (fs.FS, error) {
	arc := &rarArchive{path: path}
	if err := arc.index(); err != nil {
		return nil, err
	}

	var cands []candidate
	var skipped []SkippedEntry
	for i, hdr := range arc.headers {
		mode := hdr.Mode()
		switch {
		case hdr.IsDir || mode.IsDir():
			cands = append(cands, candidate{
				raw:     hdr.Name,
				isDir:   true,
				perm:    rarPerm(hdr, mode, 0o755),
				modTime: hdr.ModificationTime,
			})
		case mode&fs.ModeSymlink != 0 || hdr.LinkType != 0:
			reason := "symlink"
			if mode&fs.ModeSymlink == 0 {
				reason = fmt.Sprintf("link entry (type %d)", hdr.LinkType)
			}
			skipped = append(skipped, SkippedEntry{Path: hdr.Name, Reason: reason})
		case !mode.IsRegular():
			skipped = append(skipped, SkippedEntry{Path: hdr.Name, Reason: fmt.Sprintf("irregular entry (mode %v)", mode.Type())})
		default:
			ordinal := i
			cands = append(cands, candidate{
				raw:     hdr.Name,
				size:    hdr.UnPackedSize,
				perm:    rarPerm(hdr, mode, 0o644),
				modTime: hdr.ModificationTime,
				open: func() (io.ReadCloser, error) {
					return arc.openAt(ordinal)
				},
			})
		}
	}
	return newListFS(cands, skipped, nil), nil
}

// index performs the single sequential metadata scan.
func (a *rarArchive) index() error {
	rc, err := rardecode.OpenReader(a.path)
	if err != nil {
		return fmt.Errorf("extract: %s: rar: %w", a.path, err)
	}
	defer func() { _ = rc.Close() }()
	for {
		hdr, err := rc.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("extract: %s: rar index scan: %w", a.path, err)
		}
		a.headers = append(a.headers, hdr)
	}
}

// openAt rescans the archive and returns a reader positioned at the data of
// the entry with the given raw ordinal. The caller owns the returned
// io.ReadCloser (its Close closes the whole rescan session).
func (a *rarArchive) openAt(ordinal int) (io.ReadCloser, error) {
	rc, err := rardecode.OpenReader(a.path)
	if err != nil {
		return nil, fmt.Errorf("extract: %s: rar reopen: %w", a.path, err)
	}
	for k := 0; k <= ordinal; k++ {
		if _, err := rc.Next(); err != nil {
			_ = rc.Close()
			return nil, fmt.Errorf("extract: %s: rar rescan to entry %d: %w", a.path, ordinal, err)
		}
		if k == ordinal {
			return &rarFile{rc: rc}, nil
		}
		// Solid chains share one compressed stream: if the *next* entry
		// continues the chain, this entry's data must be fully decoded
		// (not merely skipped) to keep the dictionary state intact.
		if a.headers[k+1].Solid {
			if _, err := io.Copy(io.Discard, rc); err != nil {
				_ = rc.Close()
				return nil, fmt.Errorf("extract: %s: rar solid-chain decode at entry %d: %w", a.path, k, err)
			}
		}
	}
	_ = rc.Close()
	return nil, fmt.Errorf("extract: %s: rar entry %d vanished during rescan", a.path, ordinal)
}

// rarFile streams the current entry's data out of a rescan session.
type rarFile struct{ rc *rardecode.ReadCloser }

func (f *rarFile) Read(p []byte) (int, error) { return f.rc.Read(p) }
func (f *rarFile) Close() error               { return f.rc.Close() }

// rarPerm preserves permissions for non-Windows host archives (rardecode maps
// their Attributes field to unix bits); Windows-created rars carry DOS
// attributes whose mapping (0666/0777/0444) is not a unix mode → default.
func rarPerm(hdr *rardecode.FileHeader, mode fs.FileMode, def fs.FileMode) fs.FileMode {
	if hdr.HostOS != rardecode.HostOSWindows {
		if p := mode.Perm(); p != 0 {
			return p
		}
	}
	return def
}
