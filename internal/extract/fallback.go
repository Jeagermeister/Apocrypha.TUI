// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package extract

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"strings"
)

// Fallback extracts an archive with an external tool when the pure-Go
// readers fail (unsupported codec, exotic container, damaged-but-recoverable
// header).
//
// spec: Analysis 02 §2 / backlog 0.6 — the reference implementation's
// SevenZipExtractor path with the `UseSystemExtractor` setting: shell out to
// a 7-Zip binary instead of giving up on a mod archive.
type Fallback interface {
	Extract(ctx context.Context, archivePath, destDir string) error
}

// ErrNoSevenZipBinary is reported (wrapped) when no 7-Zip binary was given
// and neither "7zz" nor "7z" resolves from PATH.
var ErrNoSevenZipBinary = errors.New("extract: no 7-Zip binary available")

// FallbackError reports a failed external extraction, including a trimmed
// excerpt of the tool's stderr for user-presentable diagnostics.
type FallbackError struct {
	Binary  string
	Archive string
	Stderr  string
	Err     error
}

func (e *FallbackError) Error() string {
	msg := fmt.Sprintf("extract: 7-Zip fallback failed (%s x %s): %v", e.Binary, e.Archive, e.Err)
	if e.Stderr != "" {
		msg += ": " + e.Stderr
	}
	return msg
}

func (e *FallbackError) Unwrap() error { return e.Err }

// sevenZipFallback runs `<bin> x -y -o<destDir> <archivePath>`.
type sevenZipFallback struct {
	binary string // "" → resolve 7zz, then 7z, from PATH at Extract time
}

// NewSevenZipFallback returns a [Fallback] driven by a 7-Zip command-line
// binary. When binary is "", "7zz" is resolved from PATH first, then "7z"
// (spec: backlog 0.6 bundled-binary resolution order); if neither exists,
// Extract fails with a typed error wrapping [ErrNoSevenZipBinary].
func NewSevenZipFallback(binary string) Fallback {
	return &sevenZipFallback{binary: binary}
}

func (s *sevenZipFallback) Extract(ctx context.Context, archivePath, destDir string) error {
	bin := s.binary
	if bin == "" {
		resolved, err := resolveSevenZipBinary()
		if err != nil {
			return err
		}
		bin = resolved
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return fmt.Errorf("extract: fallback destination: %w", err)
	}

	cmd := exec.CommandContext(ctx, bin, "x", "-y", "-o"+destDir, archivePath)
	var stderr bytes.Buffer
	cmd.Stdout = io.Discard
	cmd.Stderr = &stderr
	err := cmd.Run()
	if cerr := ctx.Err(); cerr != nil {
		return fmt.Errorf("extract: 7-Zip fallback canceled: %w", cerr)
	}
	if err != nil {
		return &FallbackError{
			Binary:  bin,
			Archive: archivePath,
			Stderr:  trimForMessage(stderr.String()),
			Err:     err,
		}
	}
	return nil
}

// resolveSevenZipBinary finds "7zz" then "7z" in PATH.
func resolveSevenZipBinary() (string, error) {
	for _, name := range []string{"7zz", "7z"} {
		if p, err := exec.LookPath(name); err == nil {
			return p, nil
		}
	}
	return "", fmt.Errorf("%w: searched PATH for 7zz, 7z", ErrNoSevenZipBinary)
}

func trimForMessage(s string) string {
	s = strings.TrimSpace(s)
	const max = 512
	if len(s) > max {
		return s[:max] + "…"
	}
	return s
}

// OpenWithFallback opens path with the pure-Go readers ([Open]) and, when
// that fails and a fallback + temp manager are provided, extracts the whole
// archive with fb into a scratch directory and returns an os.DirFS over it.
//
// Lifecycle: the caller MUST call the returned cleanup function when done
// with the FS — it removes the scratch dir (fallback path) or closes the
// open file handle (pure-Go path). On fallback the Format is whatever the
// sniff saw before the reader failed (FormatUnknown when the sniff itself
// failed); the extraction itself is done by the external tool.
//
// Typical composition:
//
//	tmp, _ := extract.NewTempManager(extract.DefaultBaseDir())
//	fsys, format, cleanup, err := extract.OpenWithFallback(path, fb, tmp)
//	defer cleanup()
func OpenWithFallback(path string, fb Fallback, tmp *TempManager) (fs.FS, Format, func(), error) {
	fsys, format, err := Open(path)
	if err == nil {
		return fsys, format, func() { _ = CloseFS(fsys) }, nil
	}
	if fb == nil || tmp == nil {
		return nil, FormatUnknown, nil, err
	}

	dir, cleanup, terr := tmp.New()
	if terr != nil {
		return nil, FormatUnknown, nil, errors.Join(err, terr)
	}
	// No ctx in the signature (mirrors Open); the fallback runs to completion
	// or fails — callers needing cancellation should use fb.Extract directly.
	if ferr := fb.Extract(context.Background(), path, dir); ferr != nil {
		cleanup()
		return nil, FormatUnknown, nil, fmt.Errorf("%w (7-Zip fallback also failed: %v)", err, ferr)
	}
	return os.DirFS(dir), FormatUnknown, cleanup, nil
}
