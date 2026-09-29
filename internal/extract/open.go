// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package extract

import (
	"archive/zip"
	"bytes"
	"compress/gzip"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"strings"

	"github.com/bodgit/sevenzip"
)

// Open opens the archive at path and returns a read-only [fs.FS] over its
// contents plus the detected format. The format is decided exclusively by
// [Sniff] (spec: SignatureChecker semantics, Analysis 02 §2), never by the
// file extension.
//
// The returned FS exposes only regular files and directories with
// slash-separated relative paths; symlinks, hardlinks and other irregular
// entries are filtered and recorded (surfaced by [ExtractAll] in
// [Report.Skipped]), and entries with traversal/absolute names are hidden and
// cause [ExtractAll] to refuse the archive with [ErrUnsafePath].
//
// A tar.gz payload reports FormatTar (the gzip layer is transparent); a
// standalone gzip payload reports FormatGzip and exposes exactly one file
// named after the gzip FNAME header field, else after the archive's base name
// with a ".gz" suffix stripped, else "content".
//
// If the returned fs.FS implements io.Closer (zip and 7z hold the file
// handle open), the caller must close it — see [CloseFS].
func Open(path string) (fs.FS, Format, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, FormatUnknown, fmt.Errorf("extract: %w", err)
	}
	st, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, FormatUnknown, fmt.Errorf("extract: %s: %w", path, err)
	}
	size := st.Size()

	format, err := Sniff(f, size)
	if err != nil {
		_ = f.Close()
		return nil, FormatUnknown, fmt.Errorf("extract: %s: %w", path, err)
	}

	switch format {
	case FormatZip:
		fsys, err := openZip(path, f, size)
		if err != nil {
			return nil, FormatUnknown, err
		}
		return fsys, FormatZip, nil

	case FormatSevenZip:
		fsys, err := openSevenZip(path, f, size)
		if err != nil {
			return nil, FormatUnknown, err
		}
		return fsys, FormatSevenZip, nil

	case FormatRar:
		// The rar adapter re-opens the file per materialization; no handle held.
		_ = f.Close()
		fsys, err := openRar(path)
		if err != nil {
			return nil, FormatUnknown, err
		}
		return fsys, FormatRar, nil

	case FormatGzip:
		isTar, herr := gzipPayloadIsTar(f, path)
		_ = f.Close()
		if herr != nil {
			return nil, FormatUnknown, herr
		}
		if isTar {
			fsys, err := openTarLike(path, true)
			if err != nil {
				return nil, FormatUnknown, err
			}
			return fsys, FormatTar, nil
		}
		fsys, err := openGzipSingle(path, size)
		if err != nil {
			return nil, FormatUnknown, err
		}
		return fsys, FormatGzip, nil

	case FormatTar:
		_ = f.Close() // the tar adapter re-opens per scan/materialization
		fsys, err := openTarLike(path, false)
		if err != nil {
			return nil, FormatUnknown, err
		}
		return fsys, FormatTar, nil
	}

	_ = f.Close()
	return nil, FormatUnknown, fmt.Errorf("extract: %s: internal error: unhandled format %v", path, format)
}

// CloseFS closes an fs.FS returned by [Open] / [OpenWithFallback] if it holds
// resources; it is a no-op for filesystems that are not io.Closer (e.g. the
// os.DirFS returned after a 7z-binary fallback).
func CloseFS(fsys fs.FS) error {
	if c, ok := fsys.(io.Closer); ok {
		return c.Close()
	}
	return nil
}

// gzipPayloadIsTar peeks the first bytes of the *decompressed* stream to
// detect a tar inside the gzip container. f is left open (seek position
// undefined) for the caller to close.
func gzipPayloadIsTar(f *os.File, path string) (bool, error) {
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return false, fmt.Errorf("extract: %s: gzip: %w", path, err)
	}
	gz, err := gzip.NewReader(f)
	if err != nil {
		return false, fmt.Errorf("extract: %s: gzip header: %w", path, err)
	}
	defer func() { _ = gz.Close() }()
	head := make([]byte, sniffLen)
	n, err := io.ReadFull(gz, head)
	if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
		return false, fmt.Errorf("extract: %s: gzip payload: %w", path, err)
	}
	head = head[:n]
	return len(head) >= sniffLen && bytes.Equal(head[tarMagicOffset:sniffLen], magicTarUstar), nil
}

// openZip builds the unified FS from a zip central directory (random access;
// entries decode on demand through the open handle held by the FS).
func openZip(path string, f *os.File, size int64) (fs.FS, error) {
	zr, err := zip.NewReader(f, size)
	if err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("extract: %s: zip: %w", path, err)
	}
	var cands []candidate
	var skipped []SkippedEntry
	for _, fh := range zr.File {
		mode := fh.Mode()
		isDir := strings.HasSuffix(fh.Name, "/") || mode.IsDir()
		switch {
		case mode&fs.ModeSymlink != 0:
			skipped = append(skipped, SkippedEntry{Path: fh.Name, Reason: "symlink"})
		case isDir:
			cands = append(cands, candidate{
				raw:     fh.Name,
				isDir:   true,
				perm:    zipPerm(&fh.FileHeader, mode, 0o755),
				modTime: fh.Modified,
			})
		case !mode.IsRegular():
			skipped = append(skipped, SkippedEntry{Path: fh.Name, Reason: fmt.Sprintf("irregular entry (mode %v)", mode.Type())})
		default:
			cands = append(cands, candidate{
				raw:     fh.Name,
				size:    int64(fh.UncompressedSize64),
				perm:    zipPerm(&fh.FileHeader, mode, 0o644),
				modTime: fh.Modified,
				open:    fh.Open,
			})
		}
	}
	return newListFS(cands, skipped, f), nil
}

// zipPerm preserves unix permission bits when the archive actually carries
// them (creator = unix or macOS-X external attributes); DOS/NTFS-created zips
// only carry DOS attributes, whose stdlib mapping (0666/0777) is not a unix
// mode, so the sane default applies instead.
func zipPerm(fh *zip.FileHeader, mode fs.FileMode, def fs.FileMode) fs.FileMode {
	switch fh.CreatorVersion >> 8 {
	case 3, 19: // archive/zip's unexported creatorUnix / creatorMacOSX
		if p := mode.Perm(); p != 0 {
			return p
		}
	}
	return def
}

// openSevenZip builds the unified FS from a 7z header (random access;
// bodgit/sevenzip decodes each entry on demand, codecs self-register).
func openSevenZip(path string, f *os.File, size int64) (fs.FS, error) {
	r, err := sevenzip.NewReader(f, size)
	if err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("extract: %s: 7z: %w", path, err)
	}
	var cands []candidate
	var skipped []SkippedEntry
	for _, sf := range r.File {
		mode := sf.Mode()
		switch {
		case mode&fs.ModeSymlink != 0:
			skipped = append(skipped, SkippedEntry{Path: sf.Name, Reason: "symlink"})
		case mode.IsDir():
			cands = append(cands, candidate{
				raw:     sf.Name,
				isDir:   true,
				perm:    sevenZipPerm(sf, mode, 0o755),
				modTime: sf.Modified,
			})
		case !mode.IsRegular():
			skipped = append(skipped, SkippedEntry{Path: sf.Name, Reason: fmt.Sprintf("irregular entry (mode %v)", mode.Type())})
		default:
			cands = append(cands, candidate{
				raw:     sf.Name,
				size:    sevenZipSize(sf),
				perm:    sevenZipPerm(sf, mode, 0o644),
				modTime: sf.Modified,
				open:    sf.Open,
			})
		}
	}
	return newListFS(cands, skipped, f), nil
}

// sevenZipPerm preserves permissions only when the 7z header stores POSIX
// attributes (high nibble of the 32-bit Attributes word set); Windows-created
// archives carry DOS attributes → default.
func sevenZipPerm(sf *sevenzip.File, mode fs.FileMode, def fs.FileMode) fs.FileMode {
	if sf.Attributes&0xf0000000 != 0 {
		if p := mode.Perm(); p != 0 {
			return p
		}
	}
	return def
}

func sevenZipSize(sf *sevenzip.File) int64 {
	if sf.UncompressedSize > math.MaxInt64 { //nolint:gosec // defensive; no real file is 8 EiB
		return -1
	}
	return int64(sf.UncompressedSize) //nolint:gosec // bounded by the check above
}
