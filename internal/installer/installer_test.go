// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package installer

import (
	"archive/zip"
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/domain/game"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/domain/library"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/domain/loadout"
	fomodengine "github.com/Jeagermeister/Apocrypha.TUI/internal/games/fomod"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/store/cas"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/store/db"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/store/journal"
)

type fixture struct {
	db   *db.DB
	cas  *cas.Store
	lib  *library.Store
	lo   *loadout.Store
	load *loadout.Loadout
	game game.Game
}

func newFixture(t *testing.T) *fixture { return newFixtureFor(t, 489830) }

func newFixtureFor(t *testing.T, appid int) *fixture {
	t.Helper()
	ctx := context.Background()
	d, err := db.Open(ctx, filepath.Join(t.TempDir(), "apocrypha.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })
	c, err := cas.Open(filepath.Join(t.TempDir(), "cas"), d.SQL())
	if err != nil {
		t.Fatal(err)
	}
	lib, err := library.New(d.SQL(), c, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	j, err := journal.New(d.SQL(), loadout.Codecs()...)
	if err != nil {
		t.Fatal(err)
	}
	los := loadout.NewStore(d.SQL(), j)

	g := game.BySteamAppID(appid)
	if g == nil {
		t.Fatalf("appid %d not in registry", appid)
	}
	repo := game.NewRepo(d.SQL())
	instID, err := repo.Manage(ctx, game.Installation{
		Game: g, Store: game.StoreSteam, StoreID: strconv.Itoa(appid), Name: g.DisplayName,
		Path: t.TempDir(), TargetOS: game.OSLinux,
	}, g)
	if err != nil {
		t.Fatal(err)
	}
	lo, err := los.Create(ctx, instID, "")
	if err != nil {
		t.Fatal(err)
	}
	return &fixture{db: d, cas: c, lib: lib, lo: los, load: &lo, game: *g}
}

func writeZip(t *testing.T, files map[string][]byte) string {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(body); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(t.TempDir(), "mod.zip")
	if err := os.WriteFile(src, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return src
}

func addItem(t *testing.T, f *fixture, files map[string][]byte) (library.Item, *library.TreeNode) {
	t.Helper()
	ctx := context.Background()
	src := writeZip(t, files)
	item, err := f.lib.AddFromPath(ctx, src, library.AddOptions{Name: "Test Mod", Version: "1.0"})
	if err != nil {
		t.Fatal(err)
	}
	root, err := f.lib.Tree(ctx, item.ID)
	if err != nil {
		t.Fatal(err)
	}
	return item, root
}

func installFiles(t *testing.T, f *fixture, groupID int64) map[string]string {
	t.Helper()
	items, err := f.lo.Items(context.Background(), groupID)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, it := range items {
		files, err := f.lo.ItemFiles(context.Background(), it.ID)
		if err != nil {
			t.Fatal(err)
		}
		for _, file := range files {
			out[file.TargetPath] = file.SHA256
		}
	}
	return out
}

func TestBepInExLoaderInstallsAtGameRoot(t *testing.T) {
	f := newFixtureFor(t, 264710)
	item, root := addItem(t, f, map[string][]byte{
		"winhttp.dll":                        []byte("loader"),
		"doorstop_config.ini":                []byte("[General]"),
		"BepInEx/core/BepInEx.Preloader.dll": []byte("core"),
		"BepInEx/plugins/readme.txt":         []byte("placeholder"),
	})
	res, err := Install(context.Background(), f.lo, f.load.ID, item, root, ChainForGame(&f.game, ChainOptions{BepInEx: &BepInExLoader{}}))
	if err != nil {
		t.Fatalf("install: %v", err)
	}
	if !res.Supported || res.Installer != "bepinex-loader" {
		t.Fatalf("result = %+v", res)
	}
	files := installFiles(t, f, res.GroupID)
	for _, want := range []string{"winhttp.dll", "doorstop_config.ini", "BepInEx/core/BepInEx.Preloader.dll"} {
		if files[want] == "" {
			t.Fatalf("loader file %q not at game root: %+v", want, files)
		}
	}
	if files["BepInEx/plugins/BepInEx/core/BepInEx.Preloader.dll"] != "" {
		t.Fatalf("loader was nested under plugins: %+v", files)
	}

	// Ordinary BepInEx plugins still route through the generic target.
	plugin, pluginRoot := addItem(t, f, map[string][]byte{"EasyCraft/EasyCraft.dll": []byte("plugin")})
	res, err = Install(context.Background(), f.lo, f.load.ID, plugin, pluginRoot, ChainForGame(&f.game, ChainOptions{BepInEx: &BepInExLoader{}}))
	if err != nil {
		t.Fatalf("plugin install: %v", err)
	}
	files = installFiles(t, f, res.GroupID)
	if files["BepInEx/plugins/EasyCraft.dll"] == "" {
		t.Fatalf("plugin did not route to BepInEx/plugins: %+v", files)
	}
}

func TestFomodInstallsSelectedVariant(t *testing.T) {
	f := newFixture(t)
	xml := []byte(`<config><moduleName>Test FOMOD</moduleName>
	  <installSteps><installStep name="Step 1"><optionalFileGroups>
	    <group name="Choice" type="SelectExactlyOne"><plugins>
	      <plugin name="A"><files><file source="a.esp" destination="A.esp"/></files><typeDescriptor><type name="Optional"/></typeDescriptor></plugin>
	      <plugin name="B"><files><file source="b.esp" destination="B.esp"/></files><typeDescriptor><type name="Optional"/></typeDescriptor></plugin>
	    </plugins></group>
	  </optionalFileGroups></installStep></installSteps>
	</config>`)
	item, root := addItem(t, f, map[string][]byte{
		"fomod/ModuleConfig.xml": xml,
		"a.esp":                  []byte("a"),
		"b.esp":                  []byte("b"),
	})
	fmod := &Fomod{
		Prefix: "Data",
		ReadFile: func(ctx context.Context, file library.File) ([]byte, error) {
			var buf bytes.Buffer
			if err := f.lib.CopyBlobTo(ctx, cas.Hash(file.SHA256), &buf); err != nil {
				return nil, err
			}
			return buf.Bytes(), nil
		},
	}
	res, err := Install(context.Background(), f.lo, f.load.ID, item, root, ChainForGame(&f.game, ChainOptions{Fomod: fmod}))
	if err != nil {
		t.Fatalf("install: %v", err)
	}
	if !res.Supported || res.Installer != "fomod-xml" {
		t.Fatalf("result = %+v", res)
	}
	files := installFiles(t, f, res.GroupID)
	if files["Data/A.esp"] == "" || files["Data/B.esp"] != "" {
		t.Fatalf("FOMOD installed the wrong variant: %+v", files)
	}

	// Explicit selection of B replaces A through a fresh install group.
	sel := fomodengineSelection(t, xml, 1)
	res, err = Install(context.Background(), f.lo, f.load.ID, item, root, ChainForGame(&f.game, ChainOptions{Fomod: &Fomod{
		Prefix: "Data", Selection: sel, ReadFile: fmod.ReadFile,
	}}))
	if err != nil {
		t.Fatalf("install B: %v", err)
	}
	files = installFiles(t, f, res.GroupID)
	if files["Data/B.esp"] == "" || files["Data/A.esp"] != "" {
		t.Fatalf("explicit FOMOD selection failed: %+v", files)
	}
}

func fomodengineSelection(t *testing.T, xml []byte, option int) *fomodengine.Selection {
	t.Helper()
	cfg, err := fomodengine.Parse(xml)
	if err != nil {
		t.Fatal(err)
	}
	sel := cfg.DefaultSelection()
	for i := range sel.Steps[0].Groups[0].Options {
		sel.Steps[0].Groups[0].Options[i] = i == option
	}
	return &sel
}

func TestGenericInstallsDataFolder(t *testing.T) {
	f := newFixture(t)
	item, root := addItem(t, f, map[string][]byte{
		"Data/Textures/rock.dds": []byte("dds"),
		"Data/example.esp":       []byte("esp"),
		"readme.txt":             []byte("readme"),
	})
	// Generic directly (this test is about its subtree scope — the chain for
	// Creation Engine games now routes through StopPattern first, which has
	// the reference's root-file semantics; see stoppattern_test.go).
	res, err := Install(context.Background(), f.lo, f.load.ID, item, root, []Installer{&Generic{Targets: f.game.InstallTargets}})
	if err != nil {
		t.Fatalf("install: %v", err)
	}
	if !res.Supported || res.Installer != "generic-pattern-match" {
		t.Fatalf("result = %+v", res)
	}
	groups, err := f.lo.Groups(context.Background(), f.load.ID)
	if err != nil {
		t.Fatal(err)
	}
	var mod *loadout.Group
	for i := range groups {
		if groups[i].ID == res.GroupID {
			mod = &groups[i]
		}
	}
	if mod == nil || mod.LibraryItemID == nil || *mod.LibraryItemID != item.ID {
		t.Fatalf("mod group = %+v", mod)
	}
	files := installFiles(t, f, mod.ID)
	want := []string{"Data/Textures/rock.dds", "Data/example.esp"}
	if len(files) != len(want) {
		t.Fatalf("files = %v, want %v", files, want)
	}
	for _, w := range want {
		if _, ok := files[w]; !ok {
			t.Fatalf("missing %s in %v", w, files)
		}
	}
	if _, ok := files["readme.txt"]; ok {
		t.Fatal("unrelated root file was installed")
	}
}

func TestGenericRebasesKnownSubfolder(t *testing.T) {
	f := newFixture(t)
	item, root := addItem(t, f, map[string][]byte{
		"Textures/rock.dds": []byte("dds"),
		"Meshes/rock.nif":   []byte("nif"),
	})
	res, err := Install(context.Background(), f.lo, f.load.ID, item, root, ChainForGame(&f.game))
	if err != nil {
		t.Fatalf("install: %v", err)
	}
	files := installFiles(t, f, res.GroupID)
	if _, ok := files["Data/Textures/rock.dds"]; !ok {
		t.Fatalf("files = %v", files)
	}
	if _, ok := files["Data/Meshes/rock.nif"]; !ok {
		t.Fatalf("files = %v", files)
	}
}

func TestUnsupportedCandidateLeavesNoGroup(t *testing.T) {
	f := newFixture(t)
	item, root := addItem(t, f, map[string][]byte{"readme.txt": []byte("nothing installable")})
	bad := &Generic{Targets: []game.InstallTarget{{
		Destination: "nowhere", KnownValidFileExtensions: []string{".nope"},
	}}}
	_, err := Install(context.Background(), f.lo, f.load.ID, item, root, []Installer{bad, &Generic{Targets: f.game.InstallTargets}})
	if err == nil {
		t.Fatal("expected no-installer error")
	}
	groups, err := f.lo.Groups(context.Background(), f.load.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(groups) != 1 {
		t.Fatalf("groups = %+v, want only the default collection (savepoint leaked)", groups)
	}
}

func TestSecondCandidateWinsAfterRollback(t *testing.T) {
	f := newFixture(t)
	item, root := addItem(t, f, map[string][]byte{"Data/example.esp": []byte("esp")})
	first := &Generic{Targets: []game.InstallTarget{{
		Destination: "wrong", KnownValidFileExtensions: []string{".nope"},
	}}}
	res, err := Install(context.Background(), f.lo, f.load.ID, item, root, []Installer{first, &Generic{Targets: f.game.InstallTargets}})
	if err != nil {
		t.Fatalf("install: %v", err)
	}
	groups, err := f.lo.Groups(context.Background(), f.load.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(groups) != 2 {
		t.Fatalf("groups = %+v, want default + one mod group", groups)
	}
	files := installFiles(t, f, res.GroupID)
	if _, ok := files["Data/example.esp"]; !ok {
		t.Fatalf("files = %v", files)
	}
}

func TestNestedArchiveIsNotFlattened(t *testing.T) {
	f := newFixture(t)
	inner := writeZip(t, map[string][]byte{"inner.esp": []byte("esp")})
	innerBytes, err := os.ReadFile(inner)
	if err != nil {
		t.Fatal(err)
	}
	item, root := addItem(t, f, map[string][]byte{
		"Data/outer.esp": []byte("outer"),
		"nested.zip":     innerBytes,
	})
	res, err := Install(context.Background(), f.lo, f.load.ID, item, root, ChainForGame(&f.game))
	if err != nil {
		t.Fatalf("install: %v", err)
	}
	files := installFiles(t, f, res.GroupID)
	if _, ok := files["Data/outer.esp"]; !ok {
		t.Fatalf("files = %v", files)
	}
	if _, ok := files["Data/inner.esp"]; ok {
		t.Fatal("nested archive contents were flattened into the install")
	}
}

func TestGenericHandlesWrapperFolder(t *testing.T) {
	f := newFixture(t)
	item, root := addItem(t, f, map[string][]byte{
		"MyMod/Data/Textures/rock.dds": []byte("dds"),
		"MyMod/Data/example.esp":       []byte("esp"),
	})
	res, err := Install(context.Background(), f.lo, f.load.ID, item, root, ChainForGame(&f.game))
	if err != nil {
		t.Fatalf("install: %v", err)
	}
	files := installFiles(t, f, res.GroupID)
	if _, ok := files["Data/Textures/rock.dds"]; !ok {
		t.Fatalf("wrapper path was not rebased: %v", files)
	}
}

func TestPathSuffixMatch(t *testing.T) {
	if !containsPathSuffix([]string{"GAMEDATA/MODS"}, "GAMEDATA/MODS") {
		t.Fatal("exact path did not match")
	}
	if !containsPathSuffix([]string{"GAMEDATA/MODS"}, "Wrapper/GAMEDATA/MODS") {
		t.Fatal("suffix path did not match")
	}
	if containsPathSuffix([]string{"GAMEDATA/MODS"}, "GAMEDATA/MODS2") {
		t.Fatal("non-boundary suffix matched")
	}
}

func TestNMSLooseFileArchivePreservesTree(t *testing.T) {
	f := newFixtureFor(t, 275850)
	item, root := addItem(t, f, map[string][]byte{
		"BetterRewardsCombined/BetterRewards.lua":                        []byte("lua"),
		"BetterRewardsCombined/METADATA/REALITY/TABLES/REWARDTABLE.EXML": []byte("exml"),
		"BetterRewardsCombined/GLOBALS/GCGAMEPLAYGLOBALS.GLOBAL.EXML":    []byte("global"),
		"BetterRewardsCombined/AMUMSS_v5.6.2.0w.txt":                     []byte("readme"),
		"BetterRewardsCombined/METADATA/REALITY/TABLES/REWARDTABLE.MBIN": []byte("mbin"),
	})
	res, err := Install(context.Background(), f.lo, f.load.ID, item, root, ChainForGame(&f.game))
	if err != nil {
		t.Fatalf("install: %v", err)
	}
	files := installFiles(t, f, res.GroupID)
	for _, want := range []string{
		"GAMEDATA/MODS/BetterRewardsCombined/METADATA/REALITY/TABLES/REWARDTABLE.EXML",
		"GAMEDATA/MODS/BetterRewardsCombined/GLOBALS/GCGAMEPLAYGLOBALS.GLOBAL.EXML",
		"GAMEDATA/MODS/BetterRewardsCombined/METADATA/REALITY/TABLES/REWARDTABLE.MBIN",
	} {
		if _, ok := files[want]; !ok {
			t.Fatalf("missing %s in %v", want, files)
		}
	}
	for path := range files {
		if strings.HasSuffix(strings.ToLower(path), ".lua") || strings.HasSuffix(strings.ToLower(path), ".txt") {
			t.Fatalf("non-game file installed: %s", path)
		}
	}
}

// assetModTarget is a synthetic NMS-style whole-archive target (the real rule
// is wired the same way in game.go D38).
func assetModTarget() game.InstallTarget {
	return game.InstallTarget{
		Destination:              "GAMEDATA/MODS",
		WholeArchive:             true,
		KnownValidFileExtensions: []string{".exml", ".mbin", ".mxml"},
		SubPathsToDiscard:        []string{"__MACOSX"},
		FileExtensionsToDiscard:  []string{".lua", ".txt", ".md", ".png", ".jpg", ".jpeg"},
		ObsoleteFileExtensions: map[string]string{
			".pak": "obsolete pre-5.50 format: No Man's Sky dropped .pak support in the 2025 Worlds update",
		},
	}
}

func installGeneric(t *testing.T, f *fixture, item library.Item, root *library.TreeNode, targets ...game.InstallTarget) (ChainResult, error) {
	t.Helper()
	return Install(context.Background(), f.lo, f.load.ID, item, root,
		[]Installer{&Generic{Targets: targets}})
}

func noLeakedGroups(t *testing.T, f *fixture) {
	t.Helper()
	groups, err := f.lo.Groups(context.Background(), f.load.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(groups) != 1 {
		t.Fatalf("groups = %+v, want only the default collection (savepoint leaked)", groups)
	}
}

func TestWholeArchiveInstallsAssetModWhole(t *testing.T) {
	f := newFixtureFor(t, 275850)
	item, root := addItem(t, f, map[string][]byte{
		"ShipsOfMoar/CUSTOMMODELS/AWING/AWING.SCENE.MBIN": []byte("scene"),
		"ShipsOfMoar/CUSTOMMODELS/AWING/MAT_BODY.MBIN":    []byte("material"),
		"ShipsOfMoar/TEXTURES/BODY.DDS":                   []byte("dds"),
		"ShipsOfMoar/MODELS/BODY.PC":                      []byte("pc"),
		"ShipsOfMoar/readme.txt":                          []byte("readme"),
	})
	res, err := installGeneric(t, f, item, root, assetModTarget())
	if err != nil || !res.Supported {
		t.Fatalf("result = %+v, err = %v", res, err)
	}
	files := installFiles(t, f, res.GroupID)
	want := []string{
		"GAMEDATA/MODS/ShipsOfMoar/CUSTOMMODELS/AWING/AWING.SCENE.MBIN",
		"GAMEDATA/MODS/ShipsOfMoar/CUSTOMMODELS/AWING/MAT_BODY.MBIN",
		"GAMEDATA/MODS/ShipsOfMoar/TEXTURES/BODY.DDS",
		"GAMEDATA/MODS/ShipsOfMoar/MODELS/BODY.PC",
	}
	if len(files) != len(want) {
		t.Fatalf("files = %v, want exactly %v", files, want)
	}
	for _, w := range want {
		if files[w] == "" {
			t.Fatalf("missing %s in %v", w, files)
		}
	}
}

func TestPakOnlyArchiveRefusesActionably(t *testing.T) {
	f := newFixtureFor(t, 275850)
	item, root := addItem(t, f, map[string][]byte{
		"gShip/GSHIP.PAK": []byte(strings.Repeat("x", 4096)),
		"gShip/GSHIP.LUA": []byte("script"),
	})
	_, err := installGeneric(t, f, item, root, assetModTarget())
	if err == nil {
		t.Fatal("expected refusal")
	}
	msg := err.Error()
	for _, want := range []string{"found no installable files", ".pak", "4 KB", "obsolete pre-5.50 format"} {
		if !strings.Contains(msg, want) {
			t.Fatalf("reason %q missing %q", msg, want)
		}
	}
	noLeakedGroups(t, f)
}

func TestMixedPakAndDataRefusesWholeArchive(t *testing.T) {
	f := newFixtureFor(t, 275850)
	item, root := addItem(t, f, map[string][]byte{
		"gShip/GSHIP.SCENE.MBIN": []byte("scene"),
		"gShip/GSHIP.PAK":        []byte("pak"),
	})
	res, err := installGeneric(t, f, item, root, assetModTarget())
	if err == nil || res.Supported {
		t.Fatalf("half-install: result = %+v, err = %v", res, err)
	}
	msg := err.Error()
	for _, want := range []string{"refusing to half-install", ".pak", "obsolete pre-5.50 format"} {
		if !strings.Contains(msg, want) {
			t.Fatalf("reason %q missing %q", msg, want)
		}
	}
	noLeakedGroups(t, f)
}

func TestOnlyArchiveMaterialRefusesNamingDrops(t *testing.T) {
	f := newFixtureFor(t, 275850)
	item, root := addItem(t, f, map[string][]byte{
		"MyMod/readme.txt": []byte("readme"),
		"MyMod/shot.png":   []byte("png"),
	})
	_, err := installGeneric(t, f, item, root, assetModTarget())
	if err == nil {
		t.Fatal("expected refusal")
	}
	msg := err.Error()
	for _, want := range []string{"found no installable files", ".txt", ".png"} {
		if !strings.Contains(msg, want) {
			t.Fatalf("reason %q missing %q", msg, want)
		}
	}
	noLeakedGroups(t, f)
}

func TestFomodArchiveIsRefused(t *testing.T) {
	f := newFixtureFor(t, 275850)
	item, root := addItem(t, f, map[string][]byte{
		"Mod/fomod/ModuleConfig.xml":     []byte("<config/>"),
		"Mod/VariantA/GLOBALS/TEST.EXML": []byte("a"),
		"Mod/VariantB/GLOBALS/TEST.EXML": []byte("b"),
	})
	if _, err := Install(context.Background(), f.lo, f.load.ID, item, root, ChainForGame(&f.game)); err == nil ||
		!strings.Contains(err.Error(), "FOMOD installer required") {
		t.Fatalf("err = %v", err)
	}
	groups, _ := f.lo.Groups(context.Background(), f.load.ID)
	if len(groups) != 1 {
		t.Fatalf("fomod refusal leaked a group: %+v", groups)
	}
}

func TestSafeTarget(t *testing.T) {
	for _, bad := range []string{"../evil", "/abs", "", ".", "a/../.."} {
		if safeTarget(bad) {
			t.Errorf("safeTarget(%q) = true", bad)
		}
	}
	for _, good := range []string{"Data/foo.esp", "GAMEDATA/MODS/a.pak"} {
		if !safeTarget(good) {
			t.Errorf("safeTarget(%q) = false", good)
		}
	}
}
