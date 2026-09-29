// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package extract

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

func TestSniff(t *testing.T) {
	// A tar header block: 257 filler bytes, then "ustar" at offset 257.
	tarBlock := make([]byte, 512)
	copy(tarBlock[tarMagicOffset:], magicTarUstar)
	copy(tarBlock[tarMagicOffset+len(magicTarUstar):], []byte("  00"))

	// A minimal gzip header (ID1 ID2 CM FLG + 6 filler bytes).
	gzHeader := []byte{0x1f, 0x8b, 0x08, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0xff}

	cases := []struct {
		name string
		data []byte
		want Format
	}{
		{"zip local file header", append([]byte("PK\x03\x04"), make([]byte, 300)...), FormatZip},
		{"zip empty (EOCD only)", append([]byte("PK\x05\x06"), make([]byte, 300)...), FormatZip},
		{"zip spanned", append([]byte("PK\x07\x08"), make([]byte, 300)...), FormatZip},
		{"7z", append([]byte("7z\xBC\xAF\x27\x1C"), make([]byte, 300)...), FormatSevenZip},
		{"rar4", append([]byte("Rar!\x1A\x07\x00"), make([]byte, 300)...), FormatRar},
		{"rar5", append([]byte("Rar!\x1A\x07\x01\x00"), make([]byte, 300)...), FormatRar},
		{"gzip", append(append([]byte{}, gzHeader...), make([]byte, 300)...), FormatGzip},
		{"tar ustar at 257", tarBlock, FormatTar},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Sniff(bytes.NewReader(tc.data), int64(len(tc.data)))
			if err != nil {
				t.Fatalf("Sniff: %v", err)
			}
			if got != tc.want {
				t.Errorf("Sniff = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestSniffUnknown(t *testing.T) {
	cases := []struct {
		name string
		data []byte
		size int64 // -1 → len(data)
	}{
		{"empty file", []byte{}, 0},
		{"truncated zip magic", []byte("PK\x03"), -1},
		{"truncated 7z magic", []byte("7z\xBC\xAF"), -1},
		{"truncated rar magic", []byte("Rar!\x1A"), -1},
		{"gzip truncated to one byte", []byte{0x1f}, -1},
		{"tar ustar too early", bytes.Repeat([]byte("ustar "), 60), -1},
		{"tar truncated before magic", make([]byte, 260), -1},
		{"random binary", []byte{0xde, 0xad, 0xbe, 0xef, 0x00, 0x11, 0x22, 0x33}, -1},
		{"plain text", []byte("This is not an archive at all, just prose."), -1},
		{"xz", append([]byte{0xfd, '7', 'z', 'X', 'Z', 0x00}, make([]byte, 300)...), -1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			size := tc.size
			if size < 0 {
				size = int64(len(tc.data))
			}
			format, err := Sniff(bytes.NewReader(tc.data), size)
			if format != FormatUnknown {
				t.Errorf("format = %v, want unknown", format)
			}
			if !errors.Is(err, ErrUnknownFormat) {
				t.Fatalf("err = %v, want ErrUnknownFormat", err)
			}
			var ufe *UnknownFormatError
			if !errors.As(err, &ufe) {
				t.Fatalf("err = %v, want *UnknownFormatError", err)
			}
			// The message must carry a hex preview (or the empty-input note).
			msg := ufe.Error()
			if len(tc.data) == 0 {
				if !strings.Contains(msg, "empty") {
					t.Errorf("message %q should mention empty input", msg)
				}
			} else {
				want := []byte{tc.data[0]}
				if !strings.Contains(msg, strings.ToLower(hexOf(want[0]))) &&
					!strings.Contains(msg, hexOf(want[0])) {
					t.Errorf("message %q should contain hex preview starting % x", msg, want)
				}
			}
			if len(ufe.Preview) > previewBytes {
				t.Errorf("preview too long: %d bytes", len(ufe.Preview))
			}
		})
	}
}

func hexOf(b byte) string {
	const digits = "0123456789abcdef"
	return string([]byte{digits[b>>4], digits[b&0xf]})
}

func TestSniffNilReader(t *testing.T) {
	if _, err := Sniff(nil, 10); err == nil {
		t.Fatal("Sniff(nil) should fail")
	}
}

func TestSniffSizeSmallerThanData(t *testing.T) {
	// A lying size (shorter than the buffer) must classify on the prefix only.
	data := append([]byte("PK\x03\x04"), make([]byte, 300)...)
	got, err := Sniff(bytes.NewReader(data), 4)
	if err != nil {
		t.Fatalf("Sniff: %v", err)
	}
	if got != FormatZip {
		t.Errorf("format = %v, want zip", got)
	}
}

func TestFormatString(t *testing.T) {
	cases := map[Format]string{
		FormatUnknown:  "unknown",
		FormatZip:      "zip",
		FormatSevenZip: "7z",
		FormatRar:      "rar",
		FormatGzip:     "gzip",
		FormatTar:      "tar",
		Format(42):     "unknown",
	}
	for f, want := range cases {
		if got := f.String(); got != want {
			t.Errorf("Format(%d).String() = %q, want %q", int(f), got, want)
		}
	}
}
