// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

// Package extract provides content-based archive format detection, a unified
// read-only fs.FS view over the container formats Apocrypha ingests (zip, 7z,
// rar v4/v5, tar, tar.gz, standalone gzip), and guarded extraction to disk.
//
// spec: Analysis 02 §2 (Library & install pipeline). Archive detection follows
// the reference implementation's IFileExtractor.CanExtract / SignatureChecker
// semantics: the format is decided by header magic bytes, never by file
// extension (`.fomod` files are plain zip/7z/rar archives by convention).
//
// # Design
//
//   - [Sniff] classifies a byte source by magic bytes and returns a typed
//     [UnknownFormatError] (with a hex preview) when nothing matches.
//   - [Open] dispatches on the sniffed format and returns a read-only fs.FS
//     that exposes only regular files and directories with slash-separated
//     relative paths. Symlinks, hardlinks and other irregular entries are
//     filtered at this layer and recorded (see [SkippedEntry]); entries whose
//     names fail path normalization (traversal, absolute, drive letters) are
//     hidden from the tree and reported through an internal audit interface so
//     [ExtractAll] can refuse the whole archive with [ErrUnsafePath].
//   - Formats with random access (zip central directory, 7z header) keep the
//     file handle open and decode entries on demand. Sequential formats (rar,
//     tar, tar.gz) are indexed with one full scan and each file read rescans
//     the stream from the start — see the cost notes in rarfs.go / tarfs.go.
//     If the returned fs.FS implements io.Closer (or via [CloseFS]), the
//     caller must close it when done.
//   - [ExtractAll] writes an fs.FS to disk, refusing entries that escape the
//     destination, skipping links, preserving unix modes when the format
//     carries them, and checking ctx between files.
//
// # Partial extraction
//
// [ExtractAll] does not roll back: on error or cancellation the files already
// written stay on disk (the returned [Report] accounts for them). Callers must
// extract into a scratch directory (see [TempManager]) and discard it on
// failure — the same discipline the reference implementation uses for its
// extract-to-temp ingest path (Analysis 02 §2).
package extract

// Format identifies a container format recognized by [Sniff]. RAR v4 and v5
// share one Format because readers dispatch internally on the header version.
type Format int

// Supported formats. FormatUnknown is the zero value and also what [Open]
// returns alongside an error.
const (
	FormatUnknown Format = iota
	FormatZip
	FormatSevenZip
	FormatRar
	FormatGzip
	FormatTar
)

// String returns the canonical short name used in logs and golden manifests.
func (f Format) String() string {
	switch f {
	case FormatZip:
		return "zip"
	case FormatSevenZip:
		return "7z"
	case FormatRar:
		return "rar"
	case FormatGzip:
		return "gzip"
	case FormatTar:
		return "tar"
	default:
		return "unknown"
	}
}
