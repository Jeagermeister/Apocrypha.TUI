// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package extract

import (
	"bytes"
	"errors"
	"fmt"
	"io"
)

// Magic byte sequences, checked in this order. RAR v5 is checked before v4
// because its signature extends the v4 one ("Rar!\x1A\x07\x01\x00" vs
// "Rar!\x1A\x07\x00"); both report FormatRar.
//
// spec: SignatureChecker semantics (Analysis 02 §2) — header-content detection,
// never extension-based.
var (
	magicZipLocal   = []byte("PK\x03\x04") // local file header
	magicZipEmpty   = []byte("PK\x05\x06") // end-of-central-dir only (empty archive)
	magicZipSpanned = []byte("PK\x07\x08") // spanned-archive marker
	magicSevenZip   = []byte("7z\xBC\xAF\x27\x1C")
	magicRar5       = []byte("Rar!\x1A\x07\x01\x00")
	magicRar4       = []byte("Rar!\x1A\x07\x00")
	magicGzip       = []byte("\x1F\x8B")
	magicTarUstar   = []byte(tarMagic) // at offset 257 inside the 512-byte header
)

// tarMagicOffset is the POSIX offset of the "ustar" magic inside a tar header
// block; sniffLen is therefore the number of leading bytes Sniff needs.
const (
	tarMagic       = "ustar"
	tarMagicOffset = 257
	sniffLen       = tarMagicOffset + len(tarMagic) // 262

	// previewBytes is how many leading bytes UnknownFormatError quotes.
	previewBytes = 16
)

// ErrUnknownFormat is the sentinel reported (wrapped in *[UnknownFormatError])
// when the leading bytes match no supported container.
var ErrUnknownFormat = errors.New("unknown archive format")

// UnknownFormatError reports that content could not be classified. Preview
// holds up to [previewBytes] leading bytes for diagnostics; Error renders them
// as hex so a user-facing message never dumps raw binary.
type UnknownFormatError struct {
	Preview []byte
}

func (e *UnknownFormatError) Error() string {
	if len(e.Preview) == 0 {
		return "extract: unknown archive format: input is empty"
	}
	return fmt.Sprintf("extract: unknown archive format: first %d bytes: % x", len(e.Preview), e.Preview)
}

// Unwrap makes errors.Is(err, ErrUnknownFormat) work.
func (e *UnknownFormatError) Unwrap() error { return ErrUnknownFormat }

// Sniff classifies the first bytes of a container. It reads at most
// [sniffLen] bytes at offset 0 (size is the total length of the content).
//
// Detection is purely content-based (spec: SignatureChecker, Analysis 02 §2):
// a ".fomod" that is really a zip sniffs as FormatZip and a mislabeled ".zip"
// that is really 7z sniffs as FormatSevenZip. tar is recognized by the POSIX
// "ustar" magic at offset 257; a gzip payload is reported as [FormatGzip] and
// [Open] transparently detects tar-inside-gzip.
func Sniff(r io.ReaderAt, size int64) (Format, error) {
	if r == nil {
		return FormatUnknown, errors.New("extract: Sniff: nil reader")
	}
	if size < 0 {
		size = 0
	}
	n := int64(sniffLen)
	if size < n {
		n = size
	}
	buf := make([]byte, n)
	if n > 0 {
		read, err := r.ReadAt(buf, 0)
		if err != nil && !errors.Is(err, io.EOF) {
			return FormatUnknown, fmt.Errorf("extract: sniff: %w", err)
		}
		buf = buf[:read]
	}

	switch {
	case hasPrefix(buf, magicSevenZip):
		return FormatSevenZip, nil
	case hasPrefix(buf, magicRar5), hasPrefix(buf, magicRar4):
		return FormatRar, nil
	case hasPrefix(buf, magicZipLocal), hasPrefix(buf, magicZipEmpty), hasPrefix(buf, magicZipSpanned):
		return FormatZip, nil
	case hasPrefix(buf, magicGzip):
		return FormatGzip, nil
	case len(buf) >= tarMagicOffset+len(magicTarUstar) &&
		bytes.Equal(buf[tarMagicOffset:tarMagicOffset+len(magicTarUstar)], magicTarUstar):
		return FormatTar, nil
	}

	preview := buf
	if len(preview) > previewBytes {
		preview = preview[:previewBytes]
	}
	// Copy so the error does not alias the scratch buffer's unused tail.
	return FormatUnknown, &UnknownFormatError{Preview: bytes.Clone(preview)}
}

func hasPrefix(buf, magic []byte) bool {
	return len(buf) >= len(magic) && bytes.Equal(buf[:len(magic)], magic)
}
