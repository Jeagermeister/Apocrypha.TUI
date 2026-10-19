// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package installer

import (
	"context"
	"path"
	"sort"
	"strings"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/domain/game"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/domain/library"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/domain/loadout"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/store/journal"
)

// BepInExPlugin is the BepInEx ecosystem-schema plugin router (5.2 tail): it
// installs ordinary mod archives using the harvested install rules instead of
// a single flat "everything under BepInEx/plugins":
//
//   - an archive that already carries a BepInEx/ tree keeps those paths
//   - plugins/ and root-level .dll files route to the game's default route
//   - .mm.dll files route to BepInEx/monomod when the schema says so
//   - config/, patchers/, monomod/ trees map under BepInEx/ (when BepInEx-rooted)
//   - readme/license/changelog/Thunderstore manifest files are dropped
//   - a single wrapper folder ("MyMod/…") is stripped, preserving subdirs
//
// Loader packs stay with BepInExLoader (this candidate declines them).
type BepInExPlugin struct {
	Routes []game.PluginRoute
}

// Name implements Installer.
func (b *BepInExPlugin) Name() string { return "bepinex-plugin" }

// Supports implements Installer.
func (b *BepInExPlugin) Supports(item library.Item, root *library.TreeNode) bool {
	return item.IsArchive && root != nil && len(b.Routes) > 0 && !hasBepInExLoader(root)
}

// Execute implements Installer.
func (b *BepInExPlugin) Execute(ctx context.Context, jtx *journal.Tx, item library.Item, root *library.TreeNode, group loadout.Group) (Result, error) {
	if hasFomod(root) {
		return NotSupported("FOMOD installer required — this archive has a fomod/ModuleConfig.xml with selectable variants; open it through the FOMOD wizard"), nil
	}
	files, reason := planBepInExFiles(root, b.Routes)
	if len(files) == 0 {
		if reason == "" {
			reason = "BepInEx router found no installable files"
		}
		return NotSupported(reason), nil
	}
	if _, err := loadout.CreateItemWithFilesTx(ctx, jtx, group.ID, item.Name, files); err != nil {
		return Result{}, err
	}
	return Success(group.ID), nil
}

// planBepInExFiles applies the schema routes to every archive file.
func planBepInExFiles(root *library.TreeNode, routes []game.PluginRoute) ([]loadout.NewFile, string) {
	defaultRoute := defaultPluginRoute(routes)
	if defaultRoute.Route == "" {
		return nil, "game has no default BepInEx install route"
	}
	var all []installFile
	var walk func(n *library.TreeNode, rel string)
	walk = func(n *library.TreeNode, rel string) {
		for _, c := range n.Children {
			childRel := c.Name
			if rel != "" {
				childRel = rel + "/" + c.Name
			}
			if c.File != nil {
				all = append(all, installFile{rel: childRel, node: c})
				continue
			}
			walk(c, childRel)
		}
	}
	walk(root, "")
	if len(all) == 0 {
		return nil, "archive has no files"
	}

	wrapper := commonWrapper(all)
	var out []loadout.NewFile
	seen := map[string]bool{}
	for _, f := range all {
		rel := strings.TrimPrefix(f.rel, wrapper+"/")
		if wrapper == "" {
			rel = f.rel
		}
		if skipBepInExDoc(rel) || discardedPath(rel, []string{"__MACOSX", ".git"}) {
			continue
		}
		dest, ok := routeBepInExFile(rel, routes, defaultRoute)
		if !ok {
			continue
		}
		if !safeTarget(dest) {
			return nil, "unsafe target path " + dest
		}
		if seen[dest] {
			return nil, "two archive files map to " + dest
		}
		seen[dest] = true
		out = append(out, loadout.NewFile{TargetPath: dest, SHA256: f.node.File.SHA256, Size: f.node.File.Size})
	}
	return out, ""
}

// routeBepInExFile maps one wrapper-stripped archive path to its game-root
// destination.
func routeBepInExFile(rel string, routes []game.PluginRoute, defaultRoute game.PluginRoute) (string, bool) {
	lrel := strings.ToLower(rel)

	// Explicit route trees keep their paths (BepInEx/config/..., BepInEx/plugins/...).
	ordered := append([]game.PluginRoute(nil), routes...)
	sort.SliceStable(ordered, func(i, j int) bool { return len(ordered[i].Route) > len(ordered[j].Route) })
	for _, r := range ordered {
		route := strings.Trim(r.Route, "/")
		if route == "" {
			continue
		}
		lroute := strings.ToLower(route)
		if lrel == lroute || strings.HasPrefix(lrel, lroute+"/") {
			suffix := strings.TrimPrefix(rel[len(route):], "/")
			return path.Join(r.Route, suffix), true
		}
	}

	// r2modman package conventions: plugins/ is the default route root;
	// config/patchers/monomod map under BepInEx/ for BepInEx games.
	if strings.HasPrefix(lrel, "plugins/") {
		return path.Join(defaultRoute.Route, rel[len("plugins/"):]), true
	}
	if strings.HasPrefix(strings.ToLower(defaultRoute.Route), "bepinex/") {
		for _, dir := range []string{"config", "patchers", "monomod"} {
			if strings.HasPrefix(lrel, dir+"/") {
				return path.Join("BepInEx", dir, rel[len(dir)+1:]), true
			}
		}
	}

	// Extension rule: longest matching suffix wins (.mm.dll before .dll).
	name := strings.ToLower(path.Base(rel))
	var best game.PluginRoute
	bestLen := 0
	for _, r := range routes {
		for _, ext := range r.Extensions {
			e := strings.ToLower(ext)
			if e != "" && strings.HasSuffix(name, e) && len(e) > bestLen {
				best, bestLen = r, len(e)
			}
		}
	}
	if bestLen > 0 {
		return path.Join(best.Route, rel), true
	}
	return path.Join(defaultRoute.Route, rel), true
}

// commonWrapper returns the single top-level folder that wraps every file, or
// "" when the archive is already rooted (or mixed). Route-ish folder names are
// not wrappers.
func commonWrapper(files []installFile) string {
	first := ""
	for _, f := range files {
		parts := strings.SplitN(f.rel, "/", 2)
		if len(parts) < 2 {
			return "" // a root-level file: nothing is safely strippable
		}
		if first == "" {
			first = parts[0]
		} else if !strings.EqualFold(first, parts[0]) {
			return ""
		}
	}
	switch strings.ToLower(first) {
	case "bepinex", "plugins", "config", "patchers", "monomod":
		return ""
	}
	return first
}

// defaultPluginRoute picks the fallback route: the rule flagged default, else
// BepInEx/plugins, else the first rule.
func defaultPluginRoute(routes []game.PluginRoute) game.PluginRoute {
	for _, r := range routes {
		if r.Default {
			return r
		}
	}
	for _, r := range routes {
		if strings.EqualFold(r.Route, "BepInEx/plugins") {
			return r
		}
	}
	if len(routes) > 0 {
		return routes[0]
	}
	return game.PluginRoute{}
}

// skipBepInExDoc drops package documentation and Thunderstore metadata.
func skipBepInExDoc(rel string) bool {
	base := strings.ToLower(path.Base(rel))
	switch {
	case strings.HasPrefix(base, "readme"),
		strings.HasPrefix(base, "license"),
		strings.HasPrefix(base, "changelog"):
		return true
	case !strings.Contains(rel, "/") && (base == "manifest.json" || base == "icon.png"):
		return true // Thunderstore package metadata, not a mod file
	}
	return false
}
