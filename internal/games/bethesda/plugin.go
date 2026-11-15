// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

// Package bethesda is the Creation Engine game module's static core (backlog
// 4.4): TES4 plugin header parsing, load-order sorting, and the
// plugins.txt / DLCList intrinsics.
//
// This file is the Go reimplementation of the surface the C# consumes from
// Mutagen.Bethesda (ICreationEngineGame.ParsePlugin → IMod.MasterReferences):
// a filename-derived mod key, the ordered MAST master list, and a plugin
// kind. The C# has no first-party parser (documented in the port map); the
// byte layouts come from UESP "Skyrim Mod:Mod File Format" (record header 24
// bytes, field header 6 bytes with the XXXX big-field case) and the
// HEDR/CNAM/SNAM/MAST/DATA definitions (xEdit wbHEDR; reverseengineering.wiki
// Format:Bethesda plugin; fo4docs.org ESM/ESP Format).
package bethesda

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"path"
	"strings"
)

// TES4 record-header flag bits (UESP "Records" table).
const (
	flagMaster uint32 = 0x00000001 // (TES4) Master (ESM) file
	flagLight  uint32 = 0x00000200 // (TES4) Light Master (ESL) file
)

// ErrNotPlugin marks a file whose first record is not TES4 (not a plugin).
var ErrNotPlugin = errors.New("bethesda: not a TES4 plugin")

// PluginKind classifies a plugin for load-order purposes (4.4: flags are the
// primary signal — the C# extension-only classification misorders an
// ESM-flagged .esp (docs/CODE_REVIEW.md:379); extension is the fallback, per
// UESP "the position in the load order depends on the file extension").
type PluginKind uint8

const (
	PluginRegular PluginKind = iota // plain ESP
	PluginMaster                    // ESM flag or .esm — loads first
	PluginLight                     // ESL flag or .esl — loads between the two
)

// String renders the kind like the C# golden tables ("Master"/"Light"/"Regular").
func (k PluginKind) String() string {
	switch k {
	case PluginMaster:
		return "Master"
	case PluginLight:
		return "Light"
	default:
		return "Regular"
	}
}

// MasterRef is one MAST/DATA master reference (master file name + its
// recorded on-disk size).
type MasterRef struct {
	Name string
	Size uint64
}

// PluginHeader is the parsed TES4 record — everything the C# call sites
// consume from Mutagen's IMod plus the HEDR metadata.
type PluginHeader struct {
	FileName     string
	Flags        uint32
	Kind         PluginKind
	Version      float32 // HEDR: 1.7 (LE) / 1.71 (SE)
	NumRecords   uint32  // HEDR
	NextObjectID uint32  // HEDR
	Author       string  // CNAM
	Description  string  // SNAM
	Masters      []MasterRef
}

// Classify applies the 4.4 flag-primary rule: TES4 flags win (0x1 pins to the
// load-order top even as .esp; 0x200 is the light master), extension is the
// fallback.
func Classify(fileName string, flags uint32) PluginKind {
	switch {
	case flags&flagMaster != 0:
		return PluginMaster
	case flags&flagLight != 0:
		return PluginLight
	}
	switch strings.ToLower(path.Ext(fileName)) {
	case ".esm":
		return PluginMaster
	case ".esl":
		return PluginLight
	default:
		return PluginRegular
	}
}

// recordHeaderSize is the Creation Engine record header (UESP "Records"):
// type[4] data[4] flags[4] formid[4] timestamp[2] vcinfo[2] version[2] pad[2].
const recordHeaderSize = 24

// ParsePluginHeader reads the TES4 header record of a plugin file. Only the
// header record is parsed — groups never are (the EmptyGroupMask semantics of
// the C# CreateFromBinary call).
func ParsePluginHeader(fileName string, r io.Reader) (PluginHeader, error) {
	head := make([]byte, recordHeaderSize)
	if _, err := io.ReadFull(r, head); err != nil {
		return PluginHeader{}, fmt.Errorf("bethesda: read TES4 header of %s: %w", fileName, err)
	}
	if string(head[0:4]) != "TES4" {
		return PluginHeader{}, fmt.Errorf("%w: %s starts %q", ErrNotPlugin, fileName, head[0:4])
	}
	dataSize := binary.LittleEndian.Uint32(head[4:8])
	hdr := PluginHeader{
		FileName: fileName,
		Flags:    binary.LittleEndian.Uint32(head[8:12]),
	}
	hdr.Kind = Classify(fileName, hdr.Flags)

	data := make([]byte, dataSize)
	if _, err := io.ReadFull(r, data); err != nil {
		return PluginHeader{}, fmt.Errorf("bethesda: read TES4 fields of %s: %w", fileName, err)
	}
	var pendingMaster string
	bigSize := -1
	for off := 0; off < len(data); {
		if len(data)-off < 6 {
			return PluginHeader{}, fmt.Errorf("bethesda: truncated field header in %s at %d", fileName, off)
		}
		sig := string(data[off : off+4])
		size := int(binary.LittleEndian.Uint16(data[off+4 : off+6]))
		off += 6
		if bigSize >= 0 {
			// UESP: the field after XXXX reads size 0; XXXX holds the truth.
			size = bigSize
			bigSize = -1
		}
		if size > len(data)-off {
			return PluginHeader{}, fmt.Errorf("bethesda: field %s overruns TES4 data in %s", sig, fileName)
		}
		body := data[off : off+size]
		off += size

		switch sig {
		case "XXXX":
			// Big-field marker: its body is the NEXT field's real size.
			// ponytail: parsed only to skip safely — no other use needed.
			if size >= 4 {
				bigSize = int(binary.LittleEndian.Uint32(body))
			}
		case "HEDR":
			if size < 12 {
				return PluginHeader{}, fmt.Errorf("bethesda: HEDR of %s is %d bytes, want 12", fileName, size)
			}
			hdr.Version = math.Float32frombits(binary.LittleEndian.Uint32(body[0:4]))
			hdr.NumRecords = binary.LittleEndian.Uint32(body[4:8])
			hdr.NextObjectID = binary.LittleEndian.Uint32(body[8:12])
		case "CNAM":
			hdr.Author = zstring(body)
		case "SNAM":
			hdr.Description = zstring(body)
		case "MAST":
			pendingMaster = zstring(body)
		case "DATA":
			if pendingMaster != "" {
				var size uint64
				if len(body) >= 8 {
					size = binary.LittleEndian.Uint64(body[:8])
				}
				hdr.Masters = append(hdr.Masters, MasterRef{Name: pendingMaster, Size: size})
				pendingMaster = ""
			}
		default:
			// ONAM/INTV/INCC/DELE/… — not consumed (parity with the C#
			// surface), skipped.
		}
	}
	return hdr, nil
}

// zstring trims a NUL-terminated field body to its string.
func zstring(b []byte) string {
	if i := strings.IndexByte(string(b), 0); i >= 0 {
		return string(b[:i])
	}
	return string(b)
}
