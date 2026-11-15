// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package installer

// StopPattern routes Creation Engine archive files (backlog 4.4) — the port
// of StopPatternInstaller.cs:37-292. Semantics are pinned to the C# verified
// install tables (LibraryArchiveInstallerTests.CanInstallMod_*.verified.md):
//
//   - root-level files always install (engine-file regexes → game root,
//     everything else → Data/): "Vanilla Purity Patch" (raw .bsa/.esp → Data/)
//     and "SKSE (Steam)" (skse64_loader.exe/.dll → the game root),
//   - folder trees rebase past a lone Data/ folder ("JContainers"), a lone
//     game-alias folder, or a generic wrapper folder whose children hit stop
//     patterns (ComputeEffectiveRootPrefix, :209-256),
//   - a lone top-level data folder (meshes/…) is content, not a wrapper,
//   - "data" casing is irrelevant ("Nordic Chair"; RelativePath folds case),
//   - files outside the computed root prefix are skipped (:174-176).
//
// NOTE: the C# TopParent semantics for bare files are invisible in the
// goldens; the root-file rule above reproduces all three pinned tables.
// Re-validate against the 11 real archives at G4.
//
// One deliberate deviation (:122-149): the C# builds the plugin-ext stop
// pattern as `\{ext}$` (a stray escape that also matches "awesm"); the port
// uses `\.ext$` uniformly like the archive branch — strictly narrower.

import (
	"context"
	"fmt"
	"path"
	"regexp"
	"strings"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/domain/game"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/domain/library"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/domain/loadout"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/store/journal"
)

// boundary extensions mark the data root (StopPatternInstaller.cs:98-105
// defaults; no game overrides them).
var (
	pluginLikeExt  = []string{".esm", ".esp", ".esl"}
	archiveLikeExt = []string{".bsa", ".ba2"}
)

// StopPattern is one built stop-pattern installer (the C# Build() product).
type StopPattern struct {
	cfg    game.StopPatternConfig
	stop   *regexp.Regexp
	engine *regexp.Regexp
}

// NewStopPattern compiles the config (the C# Build(), :122-159).
func NewStopPattern(cfg game.StopPatternConfig) *StopPattern {
	s := &StopPattern{cfg: cfg}
	patterns := make([]string, 0, 8)
	for _, ext := range pluginLikeExt {
		patterns = append(patterns, regexp.QuoteMeta(ext)+`$`)
	}
	for _, ext := range archiveLikeExt {
		patterns = append(patterns, regexp.QuoteMeta(ext)+`$`)
	}
	for _, dir := range cfg.TopLevelDirs {
		patterns = append(patterns, `(^|/)(`+regexp.QuoteMeta(dir)+`)(/|$)`)
	}
	patterns = append(patterns, cfg.StopPatterns...)
	s.stop = regexp.MustCompile(`(?i)` + strings.Join(wrapAll(patterns), "|"))
	s.engine = regexp.MustCompile(`(?i)` + strings.Join(wrapAll(cfg.EngineFiles), "|"))
	return s
}

func wrapAll(patterns []string) []string {
	out := make([]string, 0, len(patterns))
	for _, p := range patterns {
		out = append(out, "(?:"+p+")")
	}
	return out
}

// Name implements Installer.
func (s *StopPattern) Name() string { return "bethesda-stop-pattern" }

// Supports implements Installer.
func (s *StopPattern) Supports(item library.Item, root *library.TreeNode) bool {
	return item.IsArchive && root != nil && s.cfg.DataFolderName != ""
}

// Execute implements Installer (the C# ExecuteAsync, :163-207).
func (s *StopPattern) Execute(ctx context.Context, jtx *journal.Tx, item library.Item, root *library.TreeNode, group loadout.Group) (Result, error) {
	if !s.Supports(item, root) {
		return NotSupported("stop-pattern installer needs an archive tree and a configured Data folder"), nil
	}
	if hasFomod(root) {
		// Same safety as Generic (D43): a FOMOD archive contains mutually
		// exclusive variants and must go through the wizard — never blind
		// stop-pattern copying.
		return NotSupported("FOMOD installer required — this archive has a fomod/ModuleConfig.xml with selectable variants; open it through the FOMOD wizard"), nil
	}
	var files []installFile
	var walk func(n *library.TreeNode, rel string)
	walk = func(n *library.TreeNode, rel string) {
		for _, c := range n.Children {
			childRel := c.Name
			if rel != "" {
				childRel = rel + "/" + c.Name
			}
			if c.File != nil {
				files = append(files, installFile{rel: childRel, node: c})
				continue
			}
			walk(c, childRel)
		}
	}
	walk(root, "")
	if len(files) == 0 {
		return NotSupported("the provided library archive has no files"), nil
	}
	paths := make([]string, 0, len(files))
	for _, f := range files {
		paths = append(paths, f.rel)
	}
	targets := s.Plan(paths)
	if len(targets) == 0 {
		return NotSupported("no archive files fall under the computed root prefix"), nil
	}
	var newFiles []loadout.NewFile
	for _, f := range files {
		dst, ok := targets[f.rel]
		if !ok {
			continue
		}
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

// Plan maps archive-relative paths to game-root-relative targets ("" base =
// the game root; everything else lands under Data/). Pure — the installer
// wraps it.
func (s *StopPattern) Plan(paths []string) map[string]string {
	root := s.effectiveRoot(paths)
	out := map[string]string{}
	for _, p := range paths {
		if !isRootFile(p) && !belowFold(p, root) {
			continue // outside the computed root prefix (:174-176)
		}
		rel := p
		if !isRootFile(p) {
			rel = relToFold(p, root)
		}
		rel = stripLeadingFold(rel, s.cfg.DataFolderName) // StripLeadingData (:287-292)
		if s.engine.MatchString(rel) {
			out[p] = rel // EnginePath = the game root (:184)
		} else {
			out[p] = path.Join(s.cfg.DataFolderName, rel) // DataPath
		}
	}
	return out
}

// effectiveRoot is ComputeEffectiveRootPrefix (:209-256) over folder segments
// (root-level files never act as prefixes — they always install).
func (s *StopPattern) effectiveRoot(paths []string) string {
	var first []string
	seen := map[string]bool{}
	for _, p := range paths {
		if isRootFile(p) {
			continue
		}
		top := topSegment(p)
		key := strings.ToLower(top)
		if !seen[key] {
			seen[key] = true
			first = append(first, top)
		}
	}
	dataPrefix := s.cfg.DataFolderName
	switch len(first) {
	case 1:
		top := first[0]
		// Case A: the lone top is Data itself (:221-223)
		if strings.EqualFold(top, dataPrefix) {
			return top
		}
		// Case B: a game-folder alias (:225-228)
		for _, alias := range s.cfg.GameAliases {
			if strings.EqualFold(top, alias) {
				return top
			}
		}
		// A lone top-level data folder is content, not a wrapper (:230-232)
		for _, dir := range s.cfg.TopLevelDirs {
			if strings.EqualFold(top, dir) {
				return ""
			}
		}
		// Case C: generic wrapper whose children hit stop patterns (:234-239)
		if s.folderLikelyWrapper(paths, top) {
			return top
		}
		return ""
	default:
		// Stop patterns at root / under Data → install as-is (:243-247)
		if s.hasStopPatternAtOrBelow(paths, dataPrefix) {
			return ""
		}
		if len(first) == 0 {
			return ""
		}
		for _, top := range first { // Data folder at top level (:249-252)
			if strings.EqualFold(top, dataPrefix) {
				return top
			}
		}
		for _, top := range first { // game folder at top level (:254-257)
			for _, alias := range s.cfg.GameAliases {
				if strings.EqualFold(top, alias) {
					return top
				}
			}
		}
		return ""
	}
}

// folderLikelyWrapper (:261-271): any file below prefix whose relative part
// matches a stop pattern.
func (s *StopPattern) folderLikelyWrapper(paths []string, prefix string) bool {
	for _, p := range paths {
		if isRootFile(p) {
			continue
		}
		if below := relToFold(p, prefix); below != p && s.stop.MatchString(below) {
			return true
		}
	}
	return false
}

// hasStopPatternAtOrBelow (:273-285): root-level files count as "at root".
func (s *StopPattern) hasStopPatternAtOrBelow(paths []string, prefix string) bool {
	for _, p := range paths {
		if isRootFile(p) {
			if s.stop.MatchString(p) {
				return true
			}
			continue
		}
		if belowFold(p, prefix) && s.stop.MatchString(p) {
			return true
		}
	}
	return false
}

func isRootFile(p string) bool { return !strings.Contains(p, "/") }

func topSegment(p string) string {
	if i := strings.IndexByte(p, '/'); i >= 0 {
		return p[:i]
	}
	return p
}

// belowFold reports whether p sits under prefix (case-folded; "" = everything).
func belowFold(p, prefix string) bool {
	if prefix == "" {
		return true
	}
	return len(p) > len(prefix) && strings.EqualFold(p[:len(prefix)], prefix) && p[len(prefix)] == '/'
}

// relToFold strips one leading prefix segment (case-folded).
func relToFold(p, prefix string) string {
	if prefix == "" {
		return p
	}
	if belowFold(p, prefix) {
		return p[len(prefix)+1:]
	}
	return p
}

// stripLeadingFold removes one leading Data segment (StripLeadingData).
func stripLeadingFold(p, segment string) string {
	if top := topSegment(p); strings.EqualFold(top, segment) && len(p) > len(top) {
		return p[len(top)+1:]
	}
	return p
}
