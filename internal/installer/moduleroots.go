// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package installer

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/xml"
	"errors"
	"fmt"
	"path"
	"strings"
	"unicode/utf16"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/domain/game"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/domain/library"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/domain/loadout"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/store/journal"
)

// moduleDiscards are installer metadata dropped from module content (the
// same fomod/__MACOSX drops as the Creation Engine "Data" target).
var moduleDiscards = []string{"fomod", "Fomod", "__MACOSX"}

// ModuleRoots installs module-folder mods (Bannerlord): each mod is a folder
// rooted at a manifest file and installs under Destination/<folder>. One
// loadout item per module (spec: BannerlordModInstaller.cs:45-65,179-204).
type ModuleRoots struct {
	Config game.ModuleRootConfig
	// ReadFile reads one library file's content from CAS — the manifest
	// parse for root-level modules needs it. Same contract as Fomod.ReadFile.
	// Nil keeps the repack refusal for root-level manifests.
	ReadFile func(context.Context, library.File) ([]byte, error)
}

// Name implements Installer.
func (m *ModuleRoots) Name() string { return "module-roots" }

// Supports implements Installer.
func (m *ModuleRoots) Supports(item library.Item, root *library.TreeNode) bool {
	return item.IsArchive && root != nil && m.Config.Manifest != ""
}

// Execute implements Installer. A module in a folder keeps its folder name;
// a root-level module takes its name from the manifest <Id> (spec:
// LauncherManager InstallModuleFiles — destination Modules/<Id>). Files
// outside every module root are archive material and never reach the game.
func (m *ModuleRoots) Execute(ctx context.Context, jtx *journal.Tx, item library.Item, root *library.TreeNode, group loadout.Group) (Result, error) {
	if hasFomod(root) {
		// A FOMOD archive has mutually exclusive variants; never guess them.
		return NotSupported("FOMOD installer required — this archive has a fomod/ModuleConfig.xml with selectable variants; open it through the FOMOD wizard"), nil
	}
	roots := findModuleRoots(root, m.Config.Manifest)
	rootModule := hasManifest(root, m.Config.Manifest)
	if len(roots) == 0 && !rootModule {
		return NotSupported(fmt.Sprintf("found no %s in the archive — this does not look like a module mod", m.Config.Manifest)), nil
	}
	if rootModule && len(roots) > 0 {
		return NotSupported(fmt.Sprintf("the archive mixes a root-level %s with module folders — repack it into one module folder per module", m.Config.Manifest)), nil
	}

	type mod struct {
		name string
		node *library.TreeNode
	}
	mods := make([]mod, 0, len(roots)+1)
	if rootModule {
		name, reason, err := m.rootModuleName(ctx, root)
		if err != nil {
			return Result{}, err
		}
		if reason != "" {
			return NotSupported(reason), nil
		}
		mods = append(mods, mod{name: name, node: root})
	}
	for _, mr := range roots {
		mods = append(mods, mod{name: mr.Name, node: mr})
	}

	seen := map[string]bool{}
	for _, mr := range mods {
		if seen[mr.name] {
			return NotSupported(fmt.Sprintf("found two modules named %q — split the archive so each module has its own folder", mr.name)), nil
		}
		seen[mr.name] = true
		target := game.InstallTarget{
			Destination:       path.Join(m.Config.Destination, mr.name),
			SubPathsToDiscard: moduleDiscards,
		}
		files, dropped := collectInstallFiles(mr.node, target)
		if reason := installRefusal(target, files, dropped); reason != "" {
			return NotSupported(reason), nil
		}
		newFiles := make([]loadout.NewFile, 0, len(files))
		for _, f := range files {
			dst := path.Join(target.Destination, f.rel)
			if !safeTarget(dst) {
				return Result{}, fmt.Errorf("installer: unsafe target path %q", dst)
			}
			newFiles = append(newFiles, loadout.NewFile{
				TargetPath: dst,
				SHA256:     f.node.File.SHA256,
				Size:       f.node.File.Size,
			})
		}
		if _, err := loadout.CreateItemWithFilesTx(ctx, jtx, group.ID, mr.name, newFiles); err != nil {
			return Result{}, err
		}
	}
	return Success(group.ID), nil
}

// rootModuleName resolves the folder name of a root-level module from its
// manifest <Id>. reason is the user-actionable refusal (""); err is an
// infrastructure failure worth aborting the chain.
func (m *ModuleRoots) rootModuleName(ctx context.Context, root *library.TreeNode) (name, reason string, err error) {
	node := manifestNode(root, m.Config.Manifest)
	if node == nil || node.File == nil {
		return "", fmt.Sprintf("found %s at the archive root — repack the mod into one module folder per module", m.Config.Manifest), nil
	}
	if m.ReadFile == nil {
		// No CAS reader: naming a root module needs its <Id>, so the only
		// honest answer is the repack refusal.
		return "", fmt.Sprintf("found %s at the archive root — repack the mod into one module folder per module", m.Config.Manifest), nil
	}
	data, readErr := m.ReadFile(ctx, *node.File)
	if readErr != nil {
		return "", "", fmt.Errorf("installer: read %s: %w", m.Config.Manifest, readErr)
	}
	id, parseErr := parseModuleID(data)
	if parseErr != nil {
		return "", fmt.Sprintf("%s at the archive root: %v", m.Config.Manifest, parseErr), nil
	}
	return id, "", nil
}

// findModuleRoots returns the folders that hold Manifest at their root. The
// walk stops at a found root, so a stray nested manifest (VillageFarming
// ships ModuleData/SubModule.xml) cannot spawn a second module.
func findModuleRoots(root *library.TreeNode, manifest string) []*library.TreeNode {
	var out []*library.TreeNode
	var visit func(n *library.TreeNode)
	visit = func(n *library.TreeNode) {
		if hasManifest(n, manifest) {
			out = append(out, n)
			return
		}
		for _, c := range n.Children {
			if c.File != nil {
				continue // a nested archive is not a module carrier
			}
			visit(c)
		}
	}
	for _, c := range root.Children {
		if c.File != nil {
			continue
		}
		visit(c)
	}
	return out
}

// manifestNode returns n's direct manifest child, or nil.
func manifestNode(n *library.TreeNode, manifest string) *library.TreeNode {
	for _, c := range n.Children {
		if c.File != nil && strings.EqualFold(c.Name, manifest) {
			return c
		}
	}
	return nil
}

// hasManifest reports whether n's direct children include the module marker.
func hasManifest(n *library.TreeNode, manifest string) bool {
	return manifestNode(n, manifest) != nil
}

// parseModuleID extracts the module <Id value="…"/> from a SubModule.xml
// document and checks it names one folder. The decode mirrors the
// fomod/parse.go decodeXML pattern (kept local like humanBytes): hand-written
// manifests are UTF-8, Windows editors emit UTF-16 with a BOM.
func parseModuleID(data []byte) (string, error) {
	data, err := decodeManifestXML(data)
	if err != nil {
		return "", err
	}
	var doc struct {
		ID struct {
			Value string `xml:"value,attr"`
		} `xml:"Id"`
	}
	if err := xml.Unmarshal(data, &doc); err != nil {
		return "", fmt.Errorf("parse error: %w", err)
	}
	id := strings.TrimSpace(doc.ID.Value)
	switch {
	case id == "":
		return "", errors.New("has no <Id value=…/> — repack the mod with a named module folder")
	case id == "." || id == ".." || strings.ContainsAny(id, `/\`):
		return "", fmt.Errorf("<Id> %q is not a usable folder name", id)
	}
	return id, nil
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
		return nil, errors.New("parse error: odd-length UTF-16")
	}
	u := make([]uint16, len(data)/2)
	for i := range u {
		u[i] = order.Uint16(data[i*2:])
	}
	return []byte(string(utf16.Decode(u))), nil
}
