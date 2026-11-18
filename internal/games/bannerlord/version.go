// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package bannerlord

import (
	"encoding/xml"
	"strings"
)

// ParseGameVersion reads the game's own bin/Win64_Shipping_Client/Version.xml
// and returns the singleplayer version ("1.5.7"). It returns "" when the file
// carries no usable version.
//
// The file is small and machine written:
//
//	<Version>
//		<Singleplayer Value="v1.5.7"/>
//	</Version>
//
// Mod binaries name their game target after this scheme
// (ArenaOverhaul.1.4.5.dll, Bannerlord.MBOptionScreen.v1.5.5.dll), which is
// what the game-target check compares.
func ParseGameVersion(data []byte) string {
	data, err := decodeManifestXML(data)
	if err != nil {
		return ""
	}
	var doc struct {
		Singleplayer struct {
			Value string `xml:"Value,attr"`
		} `xml:"Singleplayer"`
	}
	if err := xml.Unmarshal(data, &doc); err != nil {
		return ""
	}
	return strings.TrimLeft(strings.TrimSpace(doc.Singleplayer.Value), "vV")
}
