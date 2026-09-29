// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package extract

import (
	"archive/tar"
	"compress/gzip"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// tarArchive adapts tar (optionally gzip-wrapped) to the unified listFS.
//
// # Design and cost (sequential streams)
//
// tar is sequential like rar: the same two-phase approach applies. One full
// scan at Open records the headers (tar.Reader steps over file data with a
// seek when the underlying file allows it); each file read re-opens the
// stream, rescans headers up to the target ordinal and streams its data.
// For tar.gz every rescan additionally re-runs gzip decompression from byte
// zero — O(compressed prefix) per file, O(n·size) worst case for a full
// extraction. That is acceptable for the ingest use-case (Analysis 02 §2:
// inspect a few files, extract once); callers needing bulk throughput extract
// in one WalkDir pass, which touches each entry exactly once.
type tarArchive struct {
	path string
	gz   bool
}

// openTarLike indexes a tar (gz=false) or tar.gz (gz=true) and builds the
// unified FS. No handle is retained: scans and materializations re-open by
// path, so the FS needs no Close.
func openTarLike(p string, gz bool) (fs.FS, error) {
	arc := &tarArchive{path: p, gz: gz}
	r, cl, err := arc.openStream()
	if err != nil {
		return nil, fmt.Errorf("extract: %s: %w", p, err)
	}
	defer func() { _ = cl.Close() }()

	tr := tar.NewReader(r)
	var cands []candidate
	var skipped []SkippedEntry
	ordinal := 0
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("extract: %s: tar scan: %w", p, err)
		}
		cur := ordinal
		ordinal++
		switch hdr.Typeflag {
		case tar.TypeDir:
			cands = append(cands, candidate{
				raw:     hdr.Name,
				isDir:   true,
				perm:    tarPerm(hdr, 0o755),
				modTime: hdr.ModTime,
			})
		case tar.TypeReg:
			cands = append(cands, candidate{
				raw:     hdr.Name,
				size:    hdr.Size,
				perm:    tarPerm(hdr, 0o644),
				modTime: hdr.ModTime,
				open: func() (io.ReadCloser, error) {
					return arc.openAt(cur)
				},
			})
		case tar.TypeSymlink:
			skipped = append(skipped, SkippedEntry{Path: hdr.Name, Reason: "symlink"})
		case tar.TypeLink:
			skipped = append(skipped, SkippedEntry{
				Path:   hdr.Name,
				Reason: fmt.Sprintf("hardlink to %q (never materialized)", hdr.Linkname),
			})
		default:
			skipped = append(skipped, SkippedEntry{
				Path:   hdr.Name,
				Reason: fmt.Sprintf("irregular entry (typeflag %q)", rune(hdr.Typeflag)),
			})
		}
	}
	return newListFS(cands, skipped, nil), nil
}

// openStream returns a fresh reader over the tar payload plus its closer.
func (a *tarArchive) openStream() (io.Reader, io.Closer, error) {
	f, err := os.Open(a.path)
	if err != nil {
		return nil, nil, err
	}
	if !a.gz {
		return f, f, nil
	}
	gz, err := gzip.NewReader(f)
	if err != nil {
		_ = f.Close()
		return nil, nil, err
	}
	return gz, &multiCloser{closers: []io.Closer{gz, f}}, nil
}

// openAt rescans the stream and returns a reader positioned at the data of
// the entry with the given raw ordinal. tar.Reader bounds Read to the entry's
// size, so the returned reader hits io.EOF at end of file.
func (a *tarArchive) openAt(ordinal int) (io.ReadCloser, error) {
	r, cl, err := a.openStream()
	if err != nil {
		return nil, fmt.Errorf("extract: %s: %w", a.path, err)
	}
	tr := tar.NewReader(r)
	for k := 0; k <= ordinal; k++ {
		if _, err := tr.Next(); err != nil {
			_ = cl.Close()
			return nil, fmt.Errorf("extract: %s: tar rescan to entry %d: %w", a.path, ordinal, err)
		}
	}
	return &tarFile{tr: tr, cl: cl}, nil
}

// tarFile streams one entry out of a rescan session.
type tarFile struct {
	tr *tar.Reader
	cl io.Closer
}

func (f *tarFile) Read(p []byte) (int, error) { return f.tr.Read(p) }
func (f *tarFile) Close() error               { return f.cl.Close() }

// tarPerm preserves the header mode (tar always carries unix bits); zero
// (unspecified) falls back to the default.
func tarPerm(hdr *tar.Header, def fs.FileMode) fs.FileMode {
	if p := fs.FileMode(hdr.Mode & 0o7777); p != 0 { //nolint:gosec // masked to 12 bits
		return p
	}
	return def
}

// openGzipSingle builds a one-file FS for a standalone gzip payload (not
// tar-inside-gzip, which Open routes to openTarLike).
//
// Name: the gzip FNAME header field when present and safe, else the archive's
// base name with ".gz" stripped, else "content". Size: the gzip ISIZE trailer
// (uncompressed size modulo 2^32, per RFC 1952) — informational only; reads
// are exact and multi-member streams are concatenated transparently.
func openGzipSingle(p string, size int64) (fs.FS, error) {
	name := gzipEntryName(p)
	usize := gzipISIZE(p, size)

	cand := candidate{
		raw:  name,
		size: usize,
		perm: 0o644,
		open: func() (io.ReadCloser, error) {
			f, err := os.Open(p)
			if err != nil {
				return nil, err
			}
			gz, err := gzip.NewReader(f)
			if err != nil {
				_ = f.Close()
				return nil, err
			}
			return &multiCloser{r: gz, closers: []io.Closer{gz, f}}, nil
		},
	}
	return newListFS([]candidate{cand}, nil, nil), nil
}

// gzipEntryName derives the exposed file name for a standalone gzip payload.
func gzipEntryName(p string) string {
	if f, err := os.Open(p); err == nil {
		if gz, gerr := gzip.NewReader(f); gerr == nil {
			if fn := gz.Name; fn != "" {
				_ = gz.Close()
				_ = f.Close()
				if base := path.Base(filepath.ToSlash(fn)); base != "" && base != "." && base != "/" {
					if cleaned, nerr := normalizeEntryPath(base); nerr == nil {
						return cleaned
					}
				}
			}
			_ = gz.Close()
		}
		_ = f.Close()
	}
	base := filepath.Base(p)
	if trimmed := strings.TrimSuffix(base, ".gz"); trimmed != base && trimmed != "" {
		base = trimmed
	} else if trimmed := strings.TrimSuffix(base, ".tgz"); trimmed != base && trimmed != "" {
		base = trimmed
	}
	if cleaned, err := normalizeEntryPath(base); err == nil {
		return cleaned
	}
	return "content"
}

// gzipISIZE reads the RFC 1952 trailer size field. Returns 0 when the file
// is too small to carry one.
func gzipISIZE(p string, size int64) int64 {
	const minGzip = 18
	if size < minGzip {
		return 0
	}
	f, err := os.Open(p)
	if err != nil {
		return 0
	}
	defer func() { _ = f.Close() }()
	var tail [4]byte
	if _, err := f.ReadAt(tail[:], size-4); err != nil {
		return 0
	}
	return int64(binary.LittleEndian.Uint32(tail[:])) //nolint:gosec // uint32 → int64 is lossless
}

// multiCloser closes several resources in order; it doubles as the
// io.ReadCloser for gzip streams when r is set.
type multiCloser struct {
	r       io.Reader
	closers []io.Closer
}

func (m *multiCloser) Read(p []byte) (int, error) { return m.r.Read(p) }
func (m *multiCloser) Close() error {
	var errs []error
	for _, c := range m.closers {
		if err := c.Close(); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}
