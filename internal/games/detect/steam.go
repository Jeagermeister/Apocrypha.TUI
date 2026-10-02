// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package detect

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/domain/game"
)

// StateFullyInstalled is the appmanifest StateFlags bit Steam sets for a
// complete install (spec: GameFinder Models/StateFlags.cs — FullyInstalled = 4,
// sourced from lutris/docs/steam.rst).
const StateFullyInstalled uint64 = 4

// steamAppsDir is the per-library directory holding appmanifests, compatdata
// and common/ installs (spec: GameFinder Models/LibraryFolder.cs
// SteamAppsDirectoryName).
const steamAppsDir = "steamapps"

// LibraryFolder is one entry of config/libraryfolders.vdf (spec: GameFinder
// Services/Parsers/LibraryFoldersManifestParser.cs — required "path", optional
// label/totalsize/apps; contentid and the update-tally keys are ignored).
type LibraryFolder struct {
	Path      string
	Label     string
	TotalSize uint64
	// Apps maps appid → bytes on disk as recorded by Steam.
	Apps map[int]uint64
}

// Depot is one InstalledDepots child of an appmanifest (spec: GameFinder
// Services/Parsers/AppManifestParser.cs — required "manifest" + "size",
// optional "dlcappid").
type Depot struct {
	DepotID    uint64
	ManifestID uint64
	Size       uint64
	DLCAppID   uint64
}

// AppManifest is a parsed steamapps/appmanifest_<appid>.acf (spec: GameFinder
// AppManifestParser.cs — root name must be "AppState"; required keys appid,
// name, StateFlags, installdir; the rest optional with zero defaults).
type AppManifest struct {
	AppID           uint64
	Name            string
	StateFlags      uint64
	InstallDir      string
	LastUpdated     uint64 // unix seconds
	SizeOnDisk      uint64
	BuildID         string
	LastOwner       string // SteamID64 of the last account that updated; "0"/"" = none
	InstalledDepots []Depot

	// ManifestPath is the absolute .acf file this was parsed from; its parent
	// is the library's steamapps dir (used to resolve installdir and compatdata).
	ManifestPath string
}

// fullyInstalled reports the StateFlags filter (spec: SteamLocator.cs:52-59 —
// "skip installs Steam doesn't consider fully installed (e.g. a stale 'update
// started' manifest left behind by a failed install or a library move) —
// managing such a ghost folder deploys mods into nothing and the game can't
// launch").
func (m *AppManifest) fullyInstalled() bool {
	return m.StateFlags&StateFullyInstalled != 0
}

// SteamRoots returns valid Steam installation roots in GameFinder's priority
// order (spec: GameFinder Services/SteamLocationFinder.cs
// GetDefaultSteamInstallationPaths; validity = directory exists AND
// config/libraryfolders.vdf exists). Linux-only discovery — the registry
// lookup path is Windows-only upstream and out of scope (D10).
func SteamRoots() []string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		slog.Warn("detect: no home directory; Steam discovery unavailable", "err", err)
		return nil
	}
	xdgData := os.Getenv("XDG_DATA_HOME")
	if xdgData == "" || !filepath.IsAbs(xdgData) {
		// env overrides count only when absolute (same rule as internal/config,
		// spec: KnownPaths / XDG Base Directory Specification)
		xdgData = filepath.Join(home, ".local", "share")
	}
	candidates := []string{
		filepath.Join(xdgData, "Steam"),
		filepath.Join(home, ".steam", "debian-installation"),
		filepath.Join(home, ".var", "app", "com.valvesoftware.Steam", "data", "Steam"),
		filepath.Join(home, ".var", "app", "com.valvesoftware.Steam", ".local", "share", "Steam"),
		filepath.Join(home, "snap", "steam", "common", ".local", "share", "Steam"),
		filepath.Join(home, ".steam", "steam"), // legacy, often a symlink to the real root
		filepath.Join(home, ".steam"),
		filepath.Join(home, ".local", ".steam"),
	}
	var roots []string
	for _, c := range candidates {
		if _, err := os.Stat(filepath.Join(c, "config", "libraryfolders.vdf")); err == nil {
			roots = append(roots, c)
		}
	}
	return roots
}

// Detect discovers games from the first valid Steam root (GameFinder semantics:
// first valid wins — libraryfolders.vdf itself lists every library folder).
// No Steam installation → (nil, nil): absence is a normal state, surfaced by
// the Games screen, not an error.
func Detect() ([]game.Installation, error) {
	roots := SteamRoots()
	if len(roots) == 0 {
		slog.Debug("detect: no valid Steam installation found")
		return nil, nil
	}
	return DetectFromRoot(roots[0])
}

// DetectFromRoot walks one Steam root: config/libraryfolders.vdf → library
// folders → steamapps/appmanifest_*.acf (non-recursive, spec: GameFinder
// SteamHandler.FindAllGames / LibraryFolder.EnumerateAppManifestFilePaths).
//
// Robustness rules ported from GameFinder: a missing library directory is
// skipped; ONE corrupt .acf must not kill the walk (warn + continue);
// installs without StateFlags FullyInstalled are skipped with a warning.
// Detection returns every fully-installed app — supported or not — with
// Game set from the registry when known (see package game doc).
func DetectFromRoot(root string) ([]game.Installation, error) {
	libs, err := LibraryFolders(root)
	if err != nil {
		return nil, fmt.Errorf("detect: steam root %s: %w", root, err)
	}
	depotCache := filepath.Join(root, "depotcache") // spec: SteamLocator.cs:72-74
	var out []game.Installation
	for _, lib := range libs {
		if fi, err := os.Stat(lib.Path); err != nil || !fi.IsDir() {
			slog.Warn("detect: library folder missing, skipping", "path", lib.Path)
			continue
		}
		manifests, err := appManifestPaths(lib.Path)
		if err != nil {
			slog.Warn("detect: cannot enumerate appmanifests, skipping library", "path", lib.Path, "err", err)
			continue
		}
		for _, mp := range manifests {
			am, err := ParseAppManifest(mp)
			if err != nil {
				// one bad manifest must not kill the walk
				// (spec: GameFinder SteamHandler.FindAllGames warn+continue)
				slog.Warn("detect: skipping unparsable appmanifest", "path", mp, "err", err)
				continue
			}
			if !am.fullyInstalled() {
				// spec: SteamLocator.cs:52-59 (fork behavior, logged as warning)
				slog.Warn("detect: skipping game: Steam reports it is not fully installed",
					"game", am.Name, "appid", am.AppID, "stateFlags", am.StateFlags)
				continue
			}
			inst, err := am.installation(depotCache)
			if err != nil {
				slog.Warn("detect: skipping appmanifest", "path", mp, "err", err)
				continue
			}
			out = append(out, inst)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		a, _ := strconv.ParseUint(out[i].StoreID, 10, 64)
		b, _ := strconv.ParseUint(out[j].StoreID, 10, 64)
		return a < b
	})
	return out, nil
}

// LibraryFolders parses <root>/config/libraryfolders.vdf. The root object name
// must be "libraryfolders" (spec: GameFinder LibraryFoldersManifestParser).
func LibraryFolders(root string) ([]LibraryFolder, error) {
	path := filepath.Join(root, "config", "libraryfolders.vdf")
	node, err := ParseFile(path)
	if err != nil {
		return nil, err
	}
	if node.Key != "libraryfolders" {
		return nil, fmt.Errorf("detect: %s: unexpected root object %q, want %q", path, node.Key, "libraryfolders")
	}
	var libs []LibraryFolder
	for _, child := range node.Children {
		// children are numbered "0", "1", …; accept any key with an object body
		p := child.Str("path", "")
		if p == "" {
			return nil, fmt.Errorf("detect: %s: library %q has no path", path, child.Key)
		}
		if !filepath.IsAbs(p) {
			return nil, fmt.Errorf("detect: %s: library %q path is not absolute: %s", path, child.Key, p)
		}
		lib := LibraryFolder{
			Path:      p,
			Label:     child.Str("label", ""),
			TotalSize: child.Uint("totalsize"),
			Apps:      map[int]uint64{},
		}
		if apps := child.Get("apps"); apps != nil {
			for _, a := range apps.Children {
				id, err := strconv.Atoi(a.Key)
				if err != nil {
					continue // non-numeric appid key: ignore, matching upstream leniency
				}
				size, _ := strconv.ParseUint(a.Value, 10, 64)
				lib.Apps[id] = size
			}
		}
		libs = append(libs, lib)
	}
	if len(libs) == 0 {
		return nil, fmt.Errorf("detect: %s: no library folders", path)
	}
	return libs, nil
}

// appManifestPaths lists <library>/steamapps/appmanifest_*.acf non-recursively
// (spec: GameFinder LibraryFolder.EnumerateAppManifestFilePaths —
// EnumerateFiles("*.acf", recursive: false)), sorted by name for determinism.
func appManifestPaths(libraryPath string) ([]string, error) {
	dir := filepath.Join(libraryPath, steamAppsDir)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		n := e.Name()
		if strings.HasPrefix(n, "appmanifest_") && strings.HasSuffix(n, ".acf") {
			out = append(out, filepath.Join(dir, n))
		}
	}
	sort.Strings(out)
	return out, nil
}

// ParseAppManifest parses one appmanifest_*.acf. Empty files and a wrong root
// object name are hard failures per file (spec: GameFinder AppManifestParser —
// "empty file = fail; root name must equal AppState"); required keys are
// appid, name, StateFlags, installdir.
func ParseAppManifest(path string) (*AppManifest, error) {
	fi, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if fi.Size() == 0 {
		return nil, fmt.Errorf("detect: %s: empty appmanifest", path)
	}
	node, err := ParseFile(path)
	if err != nil {
		return nil, err
	}
	if node.Key != "AppState" {
		return nil, fmt.Errorf("detect: %s: unexpected root object %q, want %q", path, node.Key, "AppState")
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		abs = path
	}
	m := &AppManifest{
		AppID:        node.Uint("appid"),
		Name:         node.Str("name", ""),
		StateFlags:   node.Uint("StateFlags"),
		InstallDir:   node.Str("installdir", ""),
		LastUpdated:  node.Uint("LastUpdated"),
		SizeOnDisk:   node.Uint("SizeOnDisk"),
		BuildID:      node.Str("buildid", ""),
		LastOwner:    node.Str("LastOwner", ""),
		ManifestPath: abs,
	}
	if m.AppID == 0 {
		return nil, fmt.Errorf("detect: %s: missing/invalid required key \"appid\"", path)
	}
	if m.Name == "" {
		return nil, fmt.Errorf("detect: %s: missing required key \"name\"", path)
	}
	if node.Get("StateFlags") == nil {
		return nil, fmt.Errorf("detect: %s: missing required key \"StateFlags\"", path)
	}
	if m.InstallDir == "" {
		return nil, fmt.Errorf("detect: %s: missing required key \"installdir\"", path)
	}
	if depots := node.Get("InstalledDepots"); depots != nil {
		for _, d := range depots.Children {
			depotID, err := strconv.ParseUint(d.Key, 10, 64)
			if err != nil {
				continue // non-numeric depot key: ignore
			}
			manifestID := d.Uint("manifest")
			if manifestID == 0 {
				// required per-depot key upstream; tolerate with a warning —
				// a depot without a manifest id just can't identify a version
				slog.Warn("detect: depot without manifest id", "path", path, "depot", depotID)
				continue
			}
			m.InstalledDepots = append(m.InstalledDepots, Depot{
				DepotID:    depotID,
				ManifestID: manifestID,
				Size:       d.Uint("size"),
				DLCAppID:   d.Uint("dlcappid"),
			})
		}
	}
	return m, nil
}

// installation converts a parsed manifest into a domain Installation.
func (m *AppManifest) installation(depotCache string) (game.Installation, error) {
	steamapps := filepath.Dir(m.ManifestPath)
	path, err := resolveInstallDir(steamapps, m.InstallDir)
	if err != nil {
		return game.Installation{}, err
	}
	// Proton prefix: <library>/steamapps/compatdata/<appid> existence gates it;
	// the prefix itself is <compatdata>/pfx (spec: SteamLocator.cs:67-68 +
	// GameFinder AppManifest.GetCompatabilityDataDirectoryPath / GetProtonPrefix).
	var protonPrefix string
	target := game.OSLinux
	compatDir := filepath.Join(steamapps, "compatdata", strconv.FormatUint(m.AppID, 10))
	if fi, err := os.Stat(compatDir); err == nil && fi.IsDir() {
		protonPrefix = filepath.Join(compatDir, "pfx")
		target = game.OSWindows // spec: SteamLocator.cs:70
	}
	locatorIDs := make([]string, 0, len(m.InstalledDepots))
	for _, d := range m.InstalledDepots {
		locatorIDs = append(locatorIDs, strconv.FormatUint(d.ManifestID, 10))
	}
	return game.Installation{
		Game:         game.BySteamAppID(int(m.AppID)),
		Store:        game.StoreSteam,
		StoreID:      strconv.FormatUint(m.AppID, 10),
		Name:         m.Name,
		Path:         path,
		LocatorIDs:   locatorIDs,
		TargetOS:     target,
		ProtonPrefix: protonPrefix,
		DepotCache:   depotCache,
		BuildID:      m.BuildID,
		SizeOnDisk:   m.SizeOnDisk,
	}, nil
}

// resolveInstallDir applies GameFinder's ParseInstallationDirectory rules:
// sanitize; relative → <steamapps>/common/<installdir>; rooted → as-is.
func resolveInstallDir(steamapps, installDir string) (string, error) {
	clean := strings.TrimSpace(installDir)
	if clean == "" || clean == "." || strings.Contains(clean, "..") {
		return "", fmt.Errorf("detect: unsafe installdir %q", installDir)
	}
	if filepath.IsAbs(clean) {
		return filepath.Clean(clean), nil
	}
	return filepath.Join(steamapps, "common", clean), nil
}

// ErrNoSteam is reported by Detect-with-root helpers when no installation exists.
var ErrNoSteam = errors.New("no Steam installation found")

// MustDetect is Detect for CLI verbs (backlog 1.6 `game list`): returns
// ErrNoSteam instead of an empty list so verbs can message distinctly.
func MustDetect() ([]game.Installation, error) {
	insts, err := Detect()
	if err != nil {
		return nil, err
	}
	if len(insts) == 0 {
		return nil, ErrNoSteam
	}
	return insts, nil
}
