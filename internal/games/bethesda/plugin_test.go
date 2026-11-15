// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package bethesda

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math"
	"testing"
)

// ---- crafted TES4 fixtures (no real plugins are checked in; the real-mod
// cross-validation runs against the Mutagen golden for Honeystrand Grove,
// mod 158433 file 662320 — see Work/01-Analysis 07 for the procedure).

type field struct {
	sig  string
	body []byte
}

func fstr(sig, s string) field {
	return field{sig: sig, body: append([]byte(s), 0)}
}

func fhedr(version float32, records, nextID uint32) field {
	b := make([]byte, 12)
	binary.LittleEndian.PutUint32(b[0:4], math.Float32bits(version))
	binary.LittleEndian.PutUint32(b[4:8], records)
	binary.LittleEndian.PutUint32(b[8:12], nextID)
	return field{sig: "HEDR", body: b}
}

func fdata(size uint64) field {
	b := make([]byte, 8)
	binary.LittleEndian.PutUint64(b, size)
	return field{sig: "DATA", body: b}
}

// buildPlugin crafts a minimal valid plugin per the grounded layout
// (UESP "Skyrim Mod:Mod File Format": 24-byte record header, 6-byte fields).
func buildPlugin(t *testing.T, flags uint32, fields []field) []byte {
	t.Helper()
	var data bytes.Buffer
	for _, f := range fields {
		data.WriteString(f.sig)
		var sz [2]byte
		binary.LittleEndian.PutUint16(sz[:], uint16(len(f.body)))
		data.Write(sz[:])
		data.Write(f.body)
	}
	head := make([]byte, recordHeaderSize)
	copy(head[0:4], "TES4")
	binary.LittleEndian.PutUint32(head[4:8], uint32(data.Len()))
	binary.LittleEndian.PutUint32(head[8:12], flags)
	binary.LittleEndian.PutUint16(head[20:22], 44) // Skyrim SE form version
	return append(head, data.Bytes()...)
}

func TestParsePluginHeader(t *testing.T) {
	raw := buildPlugin(t, 0, []field{
		fhedr(1.71, 42, 0x800),
		fstr("CNAM", "Gumsk"),
		fstr("SNAM", "test plugin"),
		fstr("MAST", "Skyrim.esm"),
		fdata(123),
		fstr("MAST", "Update.esm"),
		fdata(456),
		fstr("ONAM", "ignored"),
	})
	got, err := ParsePluginHeader("Test.esp", bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if got.Version != 1.71 || got.NumRecords != 42 || got.NextObjectID != 0x800 {
		t.Errorf("HEDR = %v/%d/%#x", got.Version, got.NumRecords, got.NextObjectID)
	}
	if got.Author != "Gumsk" || got.Description != "test plugin" {
		t.Errorf("CNAM/SNAM = %q/%q", got.Author, got.Description)
	}
	if got.Kind != PluginRegular {
		t.Errorf("kind = %v, want Regular", got.Kind)
	}
	if len(got.Masters) != 2 ||
		got.Masters[0] != (MasterRef{Name: "Skyrim.esm", Size: 123}) ||
		got.Masters[1] != (MasterRef{Name: "Update.esm", Size: 456}) {
		t.Errorf("masters = %+v, want MAST order preserved", got.Masters)
	}
}

func TestClassifyFlagsPrimary(t *testing.T) {
	cases := []struct {
		name string
		file string
		flag uint32
		want PluginKind
	}{
		{"plain esp", "Mod.esp", 0, PluginRegular},
		{"esm-flagged esp is master (the C# limitation)", "Mod.esp", flagMaster, PluginMaster},
		{"esl-flagged esp is light", "Mod.esp", flagLight, PluginLight},
		{"esm extension fallback", "Mod.esm", 0, PluginMaster},
		{"esl extension fallback", "Mod.esl", 0, PluginLight},
		{"light flag beats esm extension", "Mod.esm", flagLight, PluginLight},
		{"master flag beats esl extension", "Mod.esl", flagMaster, PluginMaster},
	}
	for _, c := range cases {
		if got := Classify(c.file, c.flag); got != c.want {
			t.Errorf("%s: Classify(%q, %#x) = %v, want %v", c.name, c.file, c.flag, got, c.want)
		}
	}
}

func TestParseSkipsBigField(t *testing.T) {
	// UESP XXXX case: the marker carries the next field's real size, whose
	// own size field reads 0. The parser must skip it safely.
	big := make([]byte, 300)
	copy(big, "navmesh payload")
	xxxx := make([]byte, 4)
	binary.LittleEndian.PutUint32(xxxx, uint32(len(big)))
	raw := buildPlugin(t, 0, []field{
		fhedr(1.7, 1, 1),
		{sig: "XXXX", body: xxxx},
		{sig: "NVNM", body: big}, // crafted below with size 0 — see rawFixup
	})
	// Rebuild the NVNM field header with size 0 (the XXXX convention).
	marker := bytes.Index(raw, []byte("NVNM"))
	binary.LittleEndian.PutUint16(raw[marker+4:marker+6], 0)

	got, err := ParsePluginHeader("Big.esp", bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("parse with big field: %v", err)
	}
	if got.NumRecords != 1 {
		t.Errorf("HEDR after big field = %d", got.NumRecords)
	}
}

func TestParseErrors(t *testing.T) {
	if _, err := ParsePluginHeader("Fake.esp", bytes.NewReader([]byte("NOPE123456789012345678901234"))); !errors.Is(err, ErrNotPlugin) {
		t.Errorf("bad magic: err = %v, want ErrNotPlugin", err)
	}
	raw := buildPlugin(t, 0, []field{fhedr(1.7, 1, 1), fstr("CNAM", "x")})
	if _, err := ParsePluginHeader("Cut.esp", bytes.NewReader(raw[:len(raw)-3])); err == nil {
		t.Error("truncated field data must error")
	}
}
