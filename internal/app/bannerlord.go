// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package app

import (
	"context"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/domain/game"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/domain/loadout"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/games/bannerlord"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/store/cas"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/sync/executor"
)

// sortOrderVarietyBannerlord is the sort_orders variety that holds the
// Bannerlord module load order. Positions are module ids, top of the load
// order first (the C# _MODULES_ join order, BannerlordRunGameTool.cs:76-89).
const sortOrderVarietyBannerlord = "bannerlord-modules"

// bannerlordModule is one enabled module of a loadout.
type bannerlordModule struct {
	Dir    string // the Modules/<dir> directory name
	Module *bannerlord.Module
}

// bannerlordModules parses the enabled module manifests of a loadout from
// its desired set (Modules/<dir>/SubModule.xml). When two mods ship one
// module directory, the conflict winner (priority, then sequence) decides.
func (s *Services) bannerlordModules(ctx context.Context, loadoutID int64) ([]bannerlordModule, error) {
	desired, err := s.Loadouts.BuildDesired(ctx, loadoutID, loadout.DesiredHooks{})
	if err != nil {
		return nil, err
	}
	winners := map[string]executor.DesiredFile{}
	for _, d := range desired {
		dir, ok := manifestModuleDir(d.Path)
		if !ok || d.Deleted || d.Hash == "" {
			continue
		}
		if cur, seen := winners[dir]; seen && (cur.Priority > d.Priority ||
			(cur.Priority == d.Priority && cur.Seq >= d.Seq)) {
			continue
		}
		winners[dir] = d
	}
	dirs := make([]string, 0, len(winners))
	for dir := range winners {
		dirs = append(dirs, dir)
	}
	sort.Strings(dirs) // stable parse order
	out := make([]bannerlordModule, 0, len(dirs))
	for _, dir := range dirs {
		d := winners[dir]
		data, err := s.readBlob(ctx, d.Hash)
		if err != nil {
			return nil, fmt.Errorf("app: read %s: %w", d.Path, err)
		}
		mod, err := bannerlord.Parse(data)
		if err != nil {
			return nil, fmt.Errorf("app: %s: %w", d.Path, err)
		}
		out = append(out, bannerlordModule{Dir: dir, Module: mod})
	}
	return out, nil
}

// manifestModuleDir splits "Modules/<dir>/SubModule.xml" into its module
// directory name. Paths outside that shape are not manifests.
func manifestModuleDir(p string) (string, bool) {
	parts := strings.Split(path.Clean(p), "/")
	if len(parts) != 3 || parts[0] != "Modules" ||
		!strings.EqualFold(parts[2], "SubModule.xml") {
		return "", false
	}
	if parts[1] == "" || parts[1] == "." || parts[1] == ".." {
		return "", false
	}
	return parts[1], true
}

// readBlob reads one CAS blob whole.
func (s *Services) readBlob(ctx context.Context, h cas.Hash) ([]byte, error) {
	rc, err := s.app.CAS.OpenBlob(ctx, h)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rc.Close() }()
	return io.ReadAll(rc)
}

// bannerlordLoadOrder returns the module ids of the loadout in load order:
// the saved bannerlord-modules order when it covers the installed set,
// else the dependency auto-sort (saved as the new default).
func (s *Services) bannerlordLoadOrder(ctx context.Context, loadoutID int64) ([]string, error) {
	mods, err := s.bannerlordModules(ctx, loadoutID)
	if err != nil {
		return nil, err
	}
	installed := map[string]bool{}
	parsed := make([]*bannerlord.Module, 0, len(mods))
	for _, m := range mods {
		installed[m.Module.ID] = true
		parsed = append(parsed, m.Module)
	}
	so, ok, err := s.Loadouts.GetSortOrder(ctx, loadoutID, sortOrderVarietyBannerlord)
	if err != nil {
		return nil, err
	}
	if ok && coversInstalledSet(so.Positions, installed) {
		return so.Positions, nil
	}
	order := bannerlord.AutoSort(parsed)
	if err := s.Loadouts.SetSortOrder(ctx, loadoutID, sortOrderVarietyBannerlord, order); err != nil {
		return nil, err
	}
	return order, nil
}

// coversInstalledSet reports whether positions list exactly the installed
// ids once each.
func coversInstalledSet(positions []string, installed map[string]bool) bool {
	if len(positions) != len(installed) {
		return false
	}
	seen := map[string]bool{}
	for _, p := range positions {
		if !installed[p] || seen[p] {
			return false
		}
		seen[p] = true
	}
	return true
}

// bannerlordManifest is the module marker file name (the registry's
// ModuleRoots.Manifest for Bannerlord).
const bannerlordManifest = "SubModule.xml"

// bannerlordCandidates gathers the modules the game can load: the loadout's
// enabled modules, the game-folder modules the loadout does not manage, and
// the Steam Workshop items. The second result is the planned load order.
func (s *Services) bannerlordCandidates(ctx context.Context, inst game.InstallationRecord, loadoutID int64) ([]bannerlord.Candidate, []string, error) {
	mods, err := s.bannerlordModules(ctx, loadoutID)
	if err != nil {
		return nil, nil, err
	}
	out := make([]bannerlord.Candidate, 0, len(mods))
	managed := map[string]bool{}
	for _, m := range mods {
		managed[m.Dir] = true
		out = append(out, bannerlord.Candidate{Module: m.Module, Origin: bannerlord.OriginLoadout})
	}
	scanDir := func(root, origin string) {
		entries, err := os.ReadDir(root)
		if err != nil {
			return // absent directory: nothing beside the loadout
		}
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			if origin == bannerlord.OriginGameDir && managed[e.Name()] {
				continue // the loadout deploys this module directory
			}
			data, err := os.ReadFile(filepath.Join(root, e.Name(), bannerlordManifest))
			if err != nil {
				continue // not a module directory
			}
			mod, err := bannerlord.Parse(data)
			if err != nil {
				continue // a broken third-party manifest is not our content
			}
			out = append(out, bannerlord.Candidate{Module: mod, Origin: origin})
		}
	}
	scanDir(filepath.Join(inst.Path, "Modules"), bannerlord.OriginGameDir)
	if ws := bannerlordWorkshopDir(inst.Path, inst.StoreID); ws != "" {
		scanDir(ws, bannerlord.OriginWorkshop)
	}
	order, err := s.bannerlordLoadOrder(ctx, loadoutID)
	if err != nil {
		return nil, nil, err
	}
	return out, order, nil
}

// bannerlordWorkshopDir derives the Steam Workshop content directory from
// the game path shape <library>/steamapps/common/<game>. Any other shape
// yields "".
func bannerlordWorkshopDir(gamePath, storeID string) string {
	parts := strings.Split(filepath.ToSlash(filepath.Clean(gamePath)), "/")
	n := len(parts)
	if storeID == "" || n < 3 || parts[n-2] != "common" || parts[n-3] != "steamapps" {
		return ""
	}
	return filepath.Join(filepath.Dir(filepath.Dir(gamePath)),
		"workshop", "content", storeID)
}
