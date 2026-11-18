// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

// Package installer runs the LibraryItem → LoadoutItem conversion chain.
//
// It ports the contract of ILibraryItemInstaller + InstallLoadoutItemJob
// .ExecuteInstallersAsync (Analysis 04 §1, Analysis 02 §2):
//
//   - each installer does only surface checks in Supports and may return
//     NotSupported(reason) from Execute;
//   - a candidate runs inside a sub-transaction, so a NotSupported candidate
//     leaves no group/items/files behind (SQLite SAVEPOINT inside the one
//     journal revision);
//   - the first Success wins and its group is linked to the library item.
//
// Wave 1 ships the Generic pattern-match installer (Games.Generic
// GenericPatternMatchInstaller + InstallFolderTarget). The FOMOD and
// advanced (manual) installers plug into the same chain later.
package installer

import (
	"context"
	"fmt"
	"path"
	"sort"
	"strings"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/domain/game"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/domain/library"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/domain/loadout"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/store/journal"
)

// Result is the C# InstallerResult union: Success or NotSupported(reason).
type Result struct {
	Supported bool
	Reason    string
	GroupID   int64
}

// Success returns a supported result.
func Success(groupID int64) Result { return Result{Supported: true, GroupID: groupID} }

// NotSupported returns the unsupported arm with a human-readable reason.
func NotSupported(reason string) Result { return Result{Reason: reason} }

// Installer is one candidate in the chain.
type Installer interface {
	// Name is used in diagnostics.
	Name() string
	// Supports is the surface check (only the item/tree, no writes).
	Supports(item library.Item, root *library.TreeNode) bool
	// Execute installs into group. It must return NotSupported when it cannot
	// handle the item; the chain rolls the savepoint back. A returned error
	// aborts the chain and the whole revision.
	Execute(ctx context.Context, jtx *journal.Tx, item library.Item, root *library.TreeNode, group loadout.Group) (Result, error)
}

// ChainResult is the outcome of one install attempt.
type ChainResult struct {
	Installer string
	Result
}

// Install runs the chain inside a NEW journal revision and links the winning
// group to the library item.
func Install(ctx context.Context, store *loadout.Store, loadoutID int64, item library.Item, root *library.TreeNode, chain []Installer) (ChainResult, error) {
	var out ChainResult
	if len(chain) == 0 {
		return out, fmt.Errorf("installer: no installers configured for this game")
	}
	label := fmt.Sprintf("library: install %q (loadout %d)", item.Name, loadoutID)
	_, err := store.Revise(ctx, label, func(jtx *journal.Tx) error {
		res, err := runChain(ctx, jtx, loadoutID, item, root, chain)
		out = res
		return err
	})
	return out, err
}

// runChain executes the candidate list inside the caller's revision.
func runChain(ctx context.Context, jtx *journal.Tx, loadoutID int64, item library.Item, root *library.TreeNode, chain []Installer) (ChainResult, error) {
	var lastReason string
	for idx, inst := range chain {
		if !inst.Supports(item, root) {
			continue
		}
		sp := fmt.Sprintf("installer_%d", idx)
		if _, err := jtx.SQL().ExecContext(ctx, "SAVEPOINT "+sp); err != nil {
			return ChainResult{}, fmt.Errorf("installer: savepoint: %w", err)
		}
		// The group is created inside the savepoint, exactly like the C#
		// chain's sub-transaction (InstallLoadoutItemJob :118-142).
		itemID := item.ID
		group, err := loadout.AddModGroupTx(ctx, jtx, loadoutID, item.Name, &itemID)
		if err != nil {
			return ChainResult{}, rollbackSavepoint(ctx, jtx, sp, err)
		}
		res, execErr := inst.Execute(ctx, jtx, item, root, group)
		if execErr != nil {
			return ChainResult{}, rollbackSavepoint(ctx, jtx, sp, execErr)
		}
		if !res.Supported {
			lastReason = res.Reason
			if err := rollbackOnly(ctx, jtx, sp); err != nil {
				return ChainResult{}, err
			}
			continue
		}
		if _, err := jtx.SQL().ExecContext(ctx, "RELEASE "+sp); err != nil {
			return ChainResult{}, fmt.Errorf("installer: release savepoint: %w", err)
		}
		res.GroupID = group.ID
		return ChainResult{Installer: inst.Name(), Result: res}, nil
	}
	if lastReason != "" {
		return ChainResult{}, fmt.Errorf("installer: no installer supports %q: %s", item.Name, lastReason)
	}
	return ChainResult{}, fmt.Errorf("installer: no installer supports %q", item.Name)
}

func rollbackSavepoint(ctx context.Context, jtx *journal.Tx, sp string, cause error) error {
	if err := rollbackOnly(ctx, jtx, sp); err != nil {
		return err
	}
	return cause
}

func rollbackOnly(ctx context.Context, jtx *journal.Tx, sp string) error {
	if _, err := jtx.SQL().ExecContext(ctx, "ROLLBACK TO "+sp); err != nil {
		return fmt.Errorf("installer: rollback savepoint: %w", err)
	}
	if _, err := jtx.SQL().ExecContext(ctx, "RELEASE "+sp); err != nil {
		return fmt.Errorf("installer: release savepoint after rollback: %w", err)
	}
	return nil
}

// ---- Generic pattern-match installer ----

// Generic is the port of GenericPatternMatchInstaller: it matches the
// archive tree against declarative game.InstallTargets and rebases the
// matched subtree under the target destination.
type Generic struct {
	Targets []game.InstallTarget
}

// Name implements Installer.
func (g *Generic) Name() string { return "generic-pattern-match" }

// Supports implements Installer.
func (g *Generic) Supports(item library.Item, root *library.TreeNode) bool {
	return item.IsArchive && root != nil && len(g.Targets) > 0
}

// Execute implements Installer.
func (g *Generic) Execute(ctx context.Context, jtx *journal.Tx, item library.Item, root *library.TreeNode, group loadout.Group) (Result, error) {
	if len(g.Targets) == 0 {
		return NotSupported("found no targets to match against"), nil
	}
	if hasFomod(root) {
		// A FOMOD archive must not fall through to whole-archive/pak-style
		// installation: it contains multiple mutually exclusive variants.
		return NotSupported("FOMOD installer required — this archive has a fomod/ModuleConfig.xml with selectable variants; open it through the FOMOD wizard"), nil
	}
	for _, target := range g.Targets {
		var (
			files   []installFile
			dropped []droppedFile
		)
		if target.WholeArchive {
			// NMS 5.50+ loose-file tree: preserve every path under the
			// destination. Install is deny-list — everything the target does
			// not discard ships, so asset mods (.dds/.pc/…) install whole
			// instead of being silently half-installed (backlog 3.8).
			files, dropped = collectInstallFiles(root, target)
		} else {
			match := findMatch(root, target)
			if match == nil {
				continue
			}
			files, dropped = collectInstallFiles(match, target)
		}
		if reason := installRefusal(target, files, dropped); reason != "" {
			return NotSupported(reason), nil
		}
		var newFiles []loadout.NewFile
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
		if _, err := loadout.CreateItemWithFilesTx(ctx, jtx, group.ID, item.Name, newFiles); err != nil {
			return Result{}, err
		}
		return Success(group.ID), nil
	}
	reason := "found no matching targets"
	if len(g.Targets) > 0 {
		t := g.Targets[0]
		reason = fmt.Sprintf("found no matching targets (wanted %s under %s)",
			strings.Join(t.KnownValidFileExtensions, "/"), t.Destination)
	}
	return NotSupported(reason), nil
}

// findMatch is TryInstallForTarget + TryGetMatch: BFS over the tree looking
// for a folder/file shape the target recognizes. It returns the subtree to
// install (the matched folder, or the parent of a recognized file/subfolder).
func findMatch(root *library.TreeNode, target game.InstallTarget) *library.TreeNode {
	type qitem struct {
		node   *library.TreeNode
		parent *library.TreeNode
		rel    string // path from the archive root, for suffix matching
	}
	queue := make([]qitem, 0, len(root.Children))
	for _, c := range root.Children {
		queue = append(queue, qitem{node: c, parent: root, rel: c.Name})
	}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		n := cur.node
		if n.File != nil {
			ext := strings.ToLower(path.Ext(n.Name))
			if containsFold(target.KnownValidFileExtensions, ext) {
				return cur.parent
			}
			continue // do not descend into nested archive children
		}
		// Improved over the C# single-segment compare: a wrapper folder
		// ("MyMod/Data") and multi-segment targets ("GAMEDATA/MODS") both
		// resolve. The reference only compared node.Key().Name.
		if containsPathSuffix(target.KnownSourceFolderNames, cur.rel) {
			return n
		}
		if containsFold(target.Names, n.Name) {
			return cur.parent
		}
		for _, c := range n.Children {
			rel := cur.rel + "/" + c.Name
			queue = append(queue, qitem{node: c, parent: n, rel: rel})
		}
	}
	return nil
}

// containsPathSuffix reports whether rel equals a target path or ends with it
// on a path boundary (case-insensitive). This is deliberately more forgiving
// than the reference's single-segment match: archives commonly wrap content
// in a top-level "MyMod/" folder.
func containsPathSuffix(targets []string, rel string) bool {
	rel = strings.ToLower(strings.Trim(rel, "/"))
	for _, t := range targets {
		t = strings.ToLower(strings.Trim(path.Clean(t), "/"))
		if t == "" {
			continue
		}
		if rel == t || strings.HasSuffix(rel, "/"+t) {
			return true
		}
	}
	return false
}

type installFile struct {
	rel  string
	node *library.TreeNode
}

// droppedFile records one extension filtered out of an install: how many
// files and bytes of that type never reach the game.
type droppedFile struct {
	ext   string
	count int
	bytes int64
}

// collectInstallFiles walks the matched subtree and returns the files to
// install (paths relative to the match — the C# DropFirst(dropDepth) rebase)
// plus every file the target's discard rules dropped. Nothing is dropped
// silently: installRefusal turns the drop record into a refusal reason.
func collectInstallFiles(match *library.TreeNode, target game.InstallTarget) (kept []installFile, dropped []droppedFile) {
	dropIdx := map[string]int{}
	var walk func(n *library.TreeNode, rel string)
	walk = func(n *library.TreeNode, rel string) {
		for _, c := range n.Children {
			childRel := c.Name
			if rel != "" {
				childRel = rel + "/" + c.Name
			}
			if c.File != nil {
				if discardedPath(childRel, target.SubPathsToDiscard) {
					continue
				}
				ext := strings.ToLower(path.Ext(c.Name))
				if containsFold(target.FileExtensionsToDiscard, ext) || target.ObsoleteFileExtensions[ext] != "" {
					if i, ok := dropIdx[ext]; ok {
						dropped[i].count++
						dropped[i].bytes += c.File.Size
					} else {
						dropIdx[ext] = len(dropped)
						dropped = append(dropped, droppedFile{ext: ext, count: 1, bytes: c.File.Size})
					}
					continue
				}
				kept = append(kept, installFile{rel: childRel, node: c})
				continue // a file may be a nested archive; its children are not part of this archive
			}
			walk(c, childRel)
		}
	}
	walk(match, "")
	return kept, dropped
}

// hasFomod reports whether the archive contains the conventional FOMOD marker.
func hasFomod(root *library.TreeNode) bool {
	var walk func(*library.TreeNode) bool
	walk = func(n *library.TreeNode) bool {
		for _, c := range n.Children {
			if c.File != nil {
				continue
			}
			if strings.EqualFold(c.Name, "fomod") {
				for _, cc := range c.Children {
					if strings.EqualFold(cc.Name, "ModuleConfig.xml") {
						return true
					}
				}
			}
			if walk(c) {
				return true
			}
		}
		return false
	}
	return walk(root)
}

// installRefusal returns the NotSupported reason when the collected files
// must not be installed, or "" to proceed. Backlog 3.8: never half-install —
// an archive shipping an obsolete extension is refused whole, and every
// refusal names the extensions it drops (with counts and sizes).
func installRefusal(target game.InstallTarget, kept []installFile, dropped []droppedFile) string {
	var obsolete []droppedFile
	for _, d := range dropped {
		if target.ObsoleteFileExtensions[d.ext] != "" {
			obsolete = append(obsolete, d)
		}
	}
	if len(obsolete) > 0 {
		notes := make([]string, 0, len(obsolete))
		for _, d := range obsolete {
			notes = append(notes, fmt.Sprintf("%s: %s", d.ext, target.ObsoleteFileExtensions[d.ext]))
		}
		if len(kept) > 0 {
			return fmt.Sprintf("refusing to half-install: %d file(s) would install but the archive also ships %s — %s",
				len(kept), summarizeDrops(obsolete), strings.Join(notes, "; "))
		}
		return fmt.Sprintf("found no installable files: dropped %s — %s",
			summarizeDrops(dropped), strings.Join(notes, "; "))
	}
	if len(kept) == 0 {
		if len(dropped) > 0 {
			return fmt.Sprintf("found no installable files: dropped %s", summarizeDrops(dropped))
		}
		return "matched the archive shape but found no installable files"
	}
	return ""
}

// summarizeDrops renders drop records as ".lua (1 file, 30 KB), .pak (1 file, 251.4 MB)".
func summarizeDrops(dropped []droppedFile) string {
	ds := append([]droppedFile(nil), dropped...)
	sort.Slice(ds, func(i, j int) bool { return ds[i].ext < ds[j].ext })
	parts := make([]string, 0, len(ds))
	for _, d := range ds {
		unit := "files"
		if d.count == 1 {
			unit = "file"
		}
		parts = append(parts, fmt.Sprintf("%s (%d %s, %s)", d.ext, d.count, unit, humanBytes(d.bytes)))
	}
	return strings.Join(parts, ", ")
}

// humanBytes renders a byte count for refusal text. Kept local like the
// copies in internal/app and cmd/apocrypha (no shared util package).
func humanBytes(n int64) string {
	switch {
	case n < 1024:
		return fmt.Sprintf("%d B", n)
	case n < 1024*1024:
		return fmt.Sprintf("%.0f KB", float64(n)/1024)
	case n < 1024*1024*1024:
		return fmt.Sprintf("%.1f MB", float64(n)/(1024*1024))
	default:
		return fmt.Sprintf("%.1f GB", float64(n)/(1024*1024*1024))
	}
}

func discardedPath(rel string, discards []string) bool {
	for _, d := range discards {
		d = strings.Trim(path.Clean(d), "/")
		if d == "" {
			continue
		}
		if strings.EqualFold(rel, d) || strings.HasPrefix(strings.ToLower(rel), strings.ToLower(d)+"/") {
			return true
		}
	}
	return false
}

func safeTarget(p string) bool {
	if p == "" || strings.HasPrefix(p, "/") || path.IsAbs(p) {
		return false
	}
	clean := path.Clean(p)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") {
		return false
	}
	return true
}

func containsFold(list []string, want string) bool {
	for _, s := range list {
		if strings.EqualFold(s, want) {
			return true
		}
	}
	return false
}

// ChainOptions configures optional installers. Fomod is nil unless the caller
// has a CAS-backed config reader and wants FOMOD support in the chain.
// ReadFile reads one library file's content from CAS (the same contract as
// Fomod.ReadFile) and feeds the module-root installer's manifest parse.
type ChainOptions struct {
	Fomod    *Fomod
	BepInEx  *BepInExLoader
	ReadFile func(context.Context, library.File) ([]byte, error)
}

// ChainForGame builds the installer chain from the registry targets. FOMOD is
// deliberately opt-in: the TUI only enables it once the wizard has a selection
// (or the caller explicitly requests defaults).
func ChainForGame(g *game.Game, opts ...ChainOptions) []Installer {
	if g == nil || (len(g.InstallTargets) == 0 && g.ModuleRoots == nil) {
		return nil
	}
	var chain []Installer
	var read func(context.Context, library.File) ([]byte, error)
	if len(opts) > 0 {
		if opts[0].Fomod != nil {
			chain = append(chain, opts[0].Fomod)
		}
		if opts[0].BepInEx != nil {
			chain = append(chain, opts[0].BepInEx)
		}
		read = opts[0].ReadFile
	}
	// Creation Engine games route through the harvested stop-pattern
	// installer (4.4 — SkyrimSE.cs:73-86, Fallout4.cs:73-94) before the flat
	// generic fallback.
	if g.StopPattern != nil {
		chain = append(chain, NewStopPattern(*g.StopPattern))
	}
	// BepInEx-family games use the harvested install rules (5.2) before the
	// flat generic fallback.
	if g.Module == game.ModuleBepInEx && len(g.PluginRoutes) > 0 {
		chain = append(chain, &BepInExPlugin{Routes: g.PluginRoutes})
	}
	// Module-folder games (Bannerlord) install through their manifest-rooted
	// folders (spec: BannerlordModInstaller.cs) before the generic fallback.
	if g.ModuleRoots != nil {
		chain = append(chain, &ModuleRoots{Config: *g.ModuleRoots, ReadFile: read})
	}
	if len(g.InstallTargets) > 0 {
		chain = append(chain, &Generic{Targets: g.InstallTargets})
	}
	return chain
}
