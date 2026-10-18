// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package installer

import (
	"context"
	"errors"
	"fmt"
	"path"
	"strings"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/domain/library"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/domain/loadout"
	fomodengine "github.com/Jeagermeister/Apocrypha.TUI/internal/games/fomod"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/store/journal"
)

// ErrNoFomod means the archive has no fomod/ModuleConfig.xml.
var ErrNoFomod = errors.New("installer: no fomod/ModuleConfig.xml")

// Fomod installs a FOMOD ModuleConfig.xml using either the wizard's selection
// or the model's default selection. Prefix is the game-relative install folder
// (e.g. "Data" for CreationEngine, "GAMEDATA/MODS" for NMS).
type Fomod struct {
	Prefix    string
	Selection *fomodengine.Selection
	ReadFile  func(context.Context, library.File) ([]byte, error)
}

// Name implements Installer.
func (f *Fomod) Name() string { return "fomod-xml" }

// Supports implements Installer. It is a surface check only.
func (f *Fomod) Supports(item library.Item, root *library.TreeNode) bool {
	return item.IsArchive && root != nil && f.ReadFile != nil && hasFomod(root)
}

// Execute implements Installer.
func (f *Fomod) Execute(ctx context.Context, jtx *journal.Tx, item library.Item, root *library.TreeNode, group loadout.Group) (Result, error) {
	configNode := findFomodConfigNode(root)
	if configNode == nil || configNode.File == nil {
		return NotSupported("found no fomod/ModuleConfig.xml"), nil
	}
	data, err := f.ReadFile(ctx, *configNode.File)
	if err != nil {
		return Result{}, fmt.Errorf("installer: read FOMOD config: %w", err)
	}
	cfg, err := fomodengine.Parse(data)
	if err != nil {
		return NotSupported("FOMOD config: " + err.Error()), nil
	}
	sel := cfg.DefaultSelection()
	if f.Selection != nil {
		sel = *f.Selection
	}
	instructions, err := cfg.Instructions(sel)
	if err != nil {
		return NotSupported("FOMOD selection: " + err.Error()), nil
	}
	files, err := expandFomod(root, instructions, f.Prefix)
	if err != nil {
		return Result{}, err
	}
	if len(files) == 0 {
		return NotSupported("FOMOD script produced no file copy instructions"), nil
	}
	if _, err := loadout.CreateItemWithFilesTx(ctx, jtx, group.ID, item.Name, files); err != nil {
		return Result{}, err
	}
	return Success(group.ID), nil
}

// ReadFomodConfig parses the ModuleConfig.xml under root using read. It is the
// read-only seam the wizard uses before opening its overlay.
func ReadFomodConfig(ctx context.Context, root *library.TreeNode, read func(context.Context, library.File) ([]byte, error)) (*fomodengine.Config, error) {
	node := findFomodConfigNode(root)
	if node == nil || node.File == nil {
		return nil, ErrNoFomod
	}
	data, err := read(ctx, *node.File)
	if err != nil {
		return nil, fmt.Errorf("installer: read FOMOD config: %w", err)
	}
	return fomodengine.Parse(data)
}

func findFomodConfigNode(root *library.TreeNode) *library.TreeNode {
	if root == nil {
		return nil
	}
	for _, c := range root.Children {
		if c.File == nil && strings.EqualFold(c.Name, "fomod") {
			for _, cc := range c.Children {
				if cc.File != nil && strings.EqualFold(cc.Name, "ModuleConfig.xml") {
					return cc
				}
			}
		}
		if n := findFomodConfigNode(c); n != nil {
			return n
		}
	}
	return nil
}

func expandFomod(root *library.TreeNode, instructions []fomodengine.InstallFile, prefix string) ([]loadout.NewFile, error) {
	nodes := map[string]*library.TreeNode{}
	var walk func(*library.TreeNode, string)
	walk = func(n *library.TreeNode, rel string) {
		for _, c := range n.Children {
			cr := c.Name
			if rel != "" {
				cr = rel + "/" + c.Name
			}
			nodes[strings.ToLower(cr)] = c
			walk(c, cr)
		}
	}
	walk(root, "")

	var out []loadout.NewFile
	seen := map[string]int{}
	add := func(target string, f *library.File) error {
		if !safeTarget(target) {
			return fmt.Errorf("installer: unsafe FOMOD target %q", target)
		}
		nf := loadout.NewFile{TargetPath: target, SHA256: f.SHA256, Size: f.Size}
		if i, ok := seen[target]; ok {
			out[i] = nf
			return nil
		}
		seen[target] = len(out)
		out = append(out, nf)
		return nil
	}
	for _, ins := range instructions {
		node := nodes[strings.ToLower(ins.Source)]
		if node == nil {
			return nil, fmt.Errorf("installer: FOMOD source %q not found in archive", ins.Source)
		}
		if ins.IsFolder {
			if node.File != nil {
				return nil, fmt.Errorf("installer: FOMOD folder source %q is a file", ins.Source)
			}
			var folderFiles func(*library.TreeNode, string) error
			folderFiles = func(n *library.TreeNode, rel string) error {
				for _, c := range n.Children {
					cr := c.Name
					if rel != "" {
						cr = rel + "/" + c.Name
					}
					if c.File != nil {
						target := path.Join(prefix, ins.Destination, cr)
						if err := add(target, c.File); err != nil {
							return err
						}
						continue
					}
					if err := folderFiles(c, cr); err != nil {
						return err
					}
				}
				return nil
			}
			if err := folderFiles(node, ""); err != nil {
				return nil, err
			}
			continue
		}
		if node.File == nil {
			return nil, fmt.Errorf("installer: FOMOD source %q is a folder", ins.Source)
		}
		if err := add(path.Join(prefix, ins.Destination), node.File); err != nil {
			return nil, err
		}
	}
	return out, nil
}
