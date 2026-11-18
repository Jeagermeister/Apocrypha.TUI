// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

// Package bannerlord reads Mount & Blade II: Bannerlord module manifests
// (SubModule.xml) for load order and diagnostics.
//
// The manifest model ports the BUTR Bannerlord.ModuleManager shape that the
// C# module consumes (spec: Apocrypha.Games.MountAndBlade2Bannerlord —
// BannerlordDiagnosticEmitter.cs uses ModuleUtilities.ValidateModuleEx over
// ModuleInfoExtended). Load order rules: DependedModules load before the
// module, DependedModuleMetadatas carry order hints, and
// ModulesToLoadAfterThis pins followers.
package bannerlord

import (
	"bytes"
	"encoding/binary"
	"encoding/xml"
	"errors"
	"fmt"
	"strings"
	"unicode/utf16"
)

// Requirement is one <DependedModule>: a module that must load first.
// Version is the minimum version the dependency must have ("" = any).
type Requirement struct {
	ID       string
	Version  string
	Optional bool
}

// LoadHint is one <DependedModuleMetadata>: an order rule about another
// module. Order is "LoadBeforeThis" (ID loads before this module) or
// "LoadAfterThis" (ID loads after this module). Version constrains ID
// ("v1.0.0.*" wildcards the trailing part).
type LoadHint struct {
	ID       string
	Order    string
	Version  string
	Optional bool
}

// Module is one parsed SubModule.xml.
type Module struct {
	ID      string
	Name    string
	Version string
	// DependsOn are the hard and optional requirements (DependedModules).
	DependsOn []Requirement
	// LoadHints are the order rules for other modules
	// (DependedModuleMetadatas).
	LoadHints []LoadHint
	// LoadAfter lists modules this module wants after itself
	// (ModulesToLoadAfterThis).
	LoadAfter []string
	// Incompatible lists modules that must not be enabled together
	// (IncompatibleModules).
	Incompatible []string
}

// order attribute values of DependedModuleMetadata.
const (
	OrderLoadBeforeThis = "LoadBeforeThis"
	OrderLoadAfterThis  = "LoadAfterThis"
)

// Parse decodes and validates a SubModule.xml document. Hand-written
// manifests are UTF-8; Windows editors emit UTF-16 with a BOM
// (the fomod/parse.go decodeXML pattern).
func Parse(data []byte) (*Module, error) {
	data, err := decodeManifestXML(data)
	if err != nil {
		return nil, err
	}
	var doc struct {
		ID      xmlValue   `xml:"Id"`
		Name    xmlValue   `xml:"Name"`
		Version xmlValue   `xml:"Version"`
		Deps    xmlDepList `xml:"DependedModules"`
		After   xmlIDList  `xml:"ModulesToLoadAfterThis"`
		Bad     xmlIDList  `xml:"IncompatibleModules"`
		Hints   xmlHint    `xml:"DependedModuleMetadatas"`
	}
	if err := xml.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("bannerlord: parse SubModule.xml: %w", err)
	}
	m := &Module{
		ID:           strings.TrimSpace(doc.ID.Value),
		Name:         strings.TrimSpace(doc.Name.Value),
		Version:      strings.TrimSpace(doc.Version.Value),
		Incompatible: doc.Bad.ids(),
		LoadAfter:    doc.After.ids(),
	}
	if m.ID == "" {
		return nil, errors.New("bannerlord: SubModule.xml has no <Id value=…/>")
	}
	for _, d := range doc.Deps.Items {
		id := strings.TrimSpace(d.ID)
		if id == "" {
			return nil, errors.New("bannerlord: a <DependedModule> has no Id")
		}
		m.DependsOn = append(m.DependsOn, Requirement{
			ID:       id,
			Version:  strings.TrimSpace(d.Version),
			Optional: strings.EqualFold(strings.TrimSpace(d.Optional), "true"),
		})
	}
	for _, h := range doc.Hints.Items {
		id := strings.TrimSpace(h.ID)
		if id == "" {
			return nil, errors.New("bannerlord: a <DependedModuleMetadata> has no id")
		}
		m.LoadHints = append(m.LoadHints, LoadHint{
			ID:       id,
			Order:    strings.TrimSpace(h.Order),
			Version:  strings.TrimSpace(h.Version),
			Optional: strings.EqualFold(strings.TrimSpace(h.Optional), "true"),
		})
	}
	return m, nil
}

// xmlValue reads the <Tag value="…"/> shape of the manifest's scalar fields.
type xmlValue struct {
	Value string `xml:"value,attr"`
}

type xmlDep struct {
	ID       string `xml:"Id,attr"`
	Version  string `xml:"DependentVersion,attr"`
	Optional string `xml:"Optional,attr"`
}

type xmlDepList struct {
	Items []xmlDep `xml:"DependedModule"`
}

type xmlID struct {
	ID string `xml:"Id,attr"`
}

type xmlIDList struct {
	Items []xmlID `xml:"Module"`
}

func (l xmlIDList) ids() []string {
	out := make([]string, 0, len(l.Items))
	for _, it := range l.Items {
		if id := strings.TrimSpace(it.ID); id != "" {
			out = append(out, id)
		}
	}
	return out
}

type xmlHintEntry struct {
	ID       string `xml:"id,attr"`
	Order    string `xml:"order,attr"`
	Version  string `xml:"version,attr"`
	Optional string `xml:"optional,attr"`
}

type xmlHint struct {
	Items []xmlHintEntry `xml:"DependedModuleMetadata"`
}

// decodeManifestXML normalizes manifest text: UTF-8 with or without a BOM,
// or UTF-16 with a BOM in either byte order.
func decodeManifestXML(data []byte) ([]byte, error) {
	switch {
	case len(data) >= 2 && data[0] == 0xFF && data[1] == 0xFE:
		return decodeUTF16Manifest(data[2:], binary.LittleEndian)
	case len(data) >= 2 && data[0] == 0xFE && data[1] == 0xFF:
		return decodeUTF16Manifest(data[2:], binary.BigEndian)
	}
	return bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF}), nil
}

func decodeUTF16Manifest(data []byte, order binary.ByteOrder) ([]byte, error) {
	if len(data)%2 != 0 {
		return nil, errors.New("bannerlord: parse error: odd-length UTF-16")
	}
	u := make([]uint16, len(data)/2)
	for i := range u {
		u[i] = order.Uint16(data[i*2:])
	}
	return []byte(string(utf16.Decode(u))), nil
}
