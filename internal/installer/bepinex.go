// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package installer

import (
	"context"
	"strings"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/domain/library"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/domain/loadout"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/store/journal"
)

// BepInExLoader installs the BepInEx loader pack at the game root. Plugin
// archives continue through Generic (BepInEx/plugins); this candidate only
// claims archives that actually contain the Doorstop/winhttp loader layout.
type BepInExLoader struct{}

// Name implements Installer.
func (b *BepInExLoader) Name() string { return "bepinex-loader" }

// Supports implements Installer.
func (b *BepInExLoader) Supports(item library.Item, root *library.TreeNode) bool {
	return item.IsArchive && root != nil && hasBepInExLoader(root)
}

// Execute implements Installer.
func (b *BepInExLoader) Execute(ctx context.Context, jtx *journal.Tx, item library.Item, root *library.TreeNode, group loadout.Group) (Result, error) {
	var files []loadout.NewFile
	var walk func(*library.TreeNode, string)
	walk = func(n *library.TreeNode, rel string) {
		for _, c := range n.Children {
			cr := c.Name
			if rel != "" {
				cr = rel + "/" + c.Name
			}
			if c.File == nil {
				walk(c, cr)
				continue
			}
			if discardedPath(cr, []string{"fomod", "Fomod", "__MACOSX"}) {
				continue
			}
			if !safeTarget(cr) {
				continue
			}
			files = append(files, loadout.NewFile{TargetPath: cr, SHA256: c.File.SHA256, Size: c.File.Size})
		}
	}
	walk(root, "")
	if len(files) == 0 {
		return NotSupported("BepInEx loader pack contained no files"), nil
	}
	if _, err := loadout.CreateItemWithFilesTx(ctx, jtx, group.ID, item.Name, files); err != nil {
		return Result{}, err
	}
	return Success(group.ID), nil
}

// hasBepInExLoader recognizes the Tobey/Official BepInEx pack layout:
// winhttp.dll + doorstop_config.ini at the root and BepInEx/core/BepInEx.Preloader.dll.
func hasBepInExLoader(root *library.TreeNode) bool {
	var winhttp, doorstop, preloader bool
	var walk func(*library.TreeNode, string)
	walk = func(n *library.TreeNode, rel string) {
		for _, c := range n.Children {
			cr := c.Name
			if rel != "" {
				cr = rel + "/" + c.Name
			}
			if c.File != nil {
				if rel == "" && strings.EqualFold(c.Name, "winhttp.dll") {
					winhttp = true
				}
				if rel == "" && strings.EqualFold(c.Name, "doorstop_config.ini") {
					doorstop = true
				}
				if strings.EqualFold(cr, "BepInEx/core/BepInEx.Preloader.dll") {
					preloader = true
				}
				continue
			}
			walk(c, cr)
		}
	}
	walk(root, "")
	return winhttp && doorstop && preloader
}
