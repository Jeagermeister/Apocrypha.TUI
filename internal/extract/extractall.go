// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package extract

import (
	"context"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

// Report summarizes one ExtractAll run.
type Report struct {
	FilesExtracted int            // regular files fully written to destDir
	BytesWritten   int64          // sum of written file bytes
	Skipped        []SkippedEntry // entries deliberately not materialized
}

// ExtractAll writes every regular file of fsys under destDir, creating
// directories as needed, and reports what it did.
//
// # Security (spec-ported guard)
//
// spec: Analysis 02 §1–2 (library ingest extract-to-temp / ActionExtractToDisk):
// extraction must never write outside its destination. Before anything
// touches the disk, every raw entry name of an archive-backed FS (Open's
// output) is audited: names with ".." traversal, absolute paths, backslash
// variants ("..\evil"), drive letters or NUL bytes abort the whole extraction
// with *[UnsafePathError] wrapping [ErrUnsafePath]. Nothing is written in
// that case. Walked paths additionally pass safeJoin's containment check
// (defense in depth for arbitrary fs.FS inputs such as os.DirFS).
//
// # Links and irregular entries
//
// Symlinks, hardlinks and device/FIFO entries are never created and never
// followed; they are recorded in Report.Skipped (archive-backed FSes already
// filter them at Open, and this layer catches them again for raw fs.FS
// inputs).
//
// # Modes
//
// Unix permission bits carried by the format are preserved (zip unix external
// attributes, 7z POSIX attributes, tar header mode, rar unix hosts); entries
// without them get 0644 (files) / 0755 (directories). Modification times are
// not restored.
//
// # Cancellation and partial extraction
//
// ctx is checked between files; a canceled context aborts the walk. On any
// error or cancellation the files already written stay on disk (no rollback)
// and the partial Report is returned alongside the error — callers must
// extract into a scratch directory (TempManager) and discard it on failure.
func ExtractAll(ctx context.Context, fsys fs.FS, destDir string) (*Report, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	report := &Report{}

	// Audit raw entry names before creating anything (archive-backed FSes).
	if audit, ok := fsys.(archiveAudit); ok {
		if unsafeNames := audit.unsafeEntries(); len(unsafeNames) > 0 {
			return report, &UnsafePathError{
				Entry:  unsafeNames[0],
				reason: "path escapes the destination directory (traversal/absolute/drive-letter entry)",
			}
		}
		report.Skipped = append(report.Skipped, audit.skippedEntries()...)
	}

	dest, err := filepath.Abs(destDir)
	if err != nil {
		return report, fmt.Errorf("extract: destination: %w", err)
	}
	dest = filepath.Clean(dest)
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return report, fmt.Errorf("extract: destination: %w", err)
	}

	walkErr := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if p == "." {
			return nil
		}
		target, err := safeJoin(dest, p)
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}

		switch {
		case d.IsDir():
			if cerr := ctx.Err(); cerr != nil {
				return cancelErr(report, cerr)
			}
			perm := info.Mode().Perm()
			if perm == 0 {
				perm = 0o755
			}
			if err := os.MkdirAll(target, 0o700); err != nil {
				return fmt.Errorf("extract: %s: %w", p, err)
			}
			if err := os.Chmod(target, perm); err != nil {
				return fmt.Errorf("extract: %s: %w", p, err)
			}
			return nil

		case info.Mode()&fs.ModeSymlink != 0:
			report.Skipped = append(report.Skipped, SkippedEntry{
				Path:   p,
				Reason: "symlink (never created, never followed)",
			})
			return nil

		case !info.Mode().IsRegular():
			report.Skipped = append(report.Skipped, SkippedEntry{
				Path:   p,
				Reason: fmt.Sprintf("irregular entry (mode %v)", info.Mode().Type()),
			})
			return nil
		}

		if cerr := ctx.Err(); cerr != nil {
			return cancelErr(report, cerr)
		}

		perm := info.Mode().Perm()
		if perm == 0 {
			perm = 0o644
		}
		src, err := fsys.Open(p)
		if err != nil {
			return err
		}
		defer func() { _ = src.Close() }()

		// 0600 during write, exact mode afterwards: no umask interference and
		// no window where a mode like 0777 is live on a partial file.
		out, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
		if err != nil {
			return fmt.Errorf("extract: %s: %w", p, err)
		}
		n, copyErr := io.Copy(out, src)
		closeErr := out.Close()
		report.BytesWritten += n
		if copyErr != nil {
			return fmt.Errorf("extract: %s: %w", p, copyErr)
		}
		if closeErr != nil {
			return fmt.Errorf("extract: %s: %w", p, closeErr)
		}
		report.FilesExtracted++
		if err := os.Chmod(target, perm); err != nil {
			return fmt.Errorf("extract: %s: %w", p, err)
		}
		return nil
	})
	if walkErr != nil {
		return report, walkErr
	}
	return report, nil
}

func cancelErr(report *Report, ctxErr error) error {
	return fmt.Errorf("extract: canceled after %d file(s): %w", report.FilesExtracted, ctxErr)
}
