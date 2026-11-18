// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package indexer

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/domain/game"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/store/cas"
)

func wantHash(content string) cas.Hash {
	sum := sha256.Sum256([]byte(content))
	return cas.Hash(hex.EncodeToString(sum[:]))
}

// buildTree writes files (slash-relative paths → content) under root.
func buildTree(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for rel, content := range files {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func byPath(entries []Entry) map[string]Entry {
	m := map[string]Entry{}
	for _, e := range entries {
		m[e.Path] = e
	}
	return m
}

func testTree() map[string]string {
	return map[string]string{
		"a.txt":             "hello",
		"dir/b.txt":         "world",
		"dir/sub/c.txt":     "nested",
		"Data/archive.bsa":  "packed archives are NOT indexed",
		"Data/archive2.BA2": "case-insensitive either",
		"Data/skyui.esp":    "plugin",
	}
}

func TestIndexCold(t *testing.T) {
	root := t.TempDir()
	buildTree(t, root, testTree())

	res, err := Index(context.Background(), root, Options{Concurrency: 4, Skip: BethesdaIgnoredBackup()})
	if err != nil {
		t.Fatalf("Index: %v", err)
	}
	if len(res.Errors) != 0 {
		t.Fatalf("unexpected errors: %v", res.Errors)
	}
	want := []string{"Data/skyui.esp", "a.txt", "dir/b.txt", "dir/sub/c.txt"} // sorted
	if len(res.Entries) != len(want) {
		t.Fatalf("entries = %d, want %d: %v", len(res.Entries), len(want), res.Entries)
	}
	for i, w := range want {
		if res.Entries[i].Path != w {
			t.Errorf("entries[%d].Path = %q, want %q (sorted output)", i, res.Entries[i].Path, w)
		}
	}
	m := byPath(res.Entries)
	if m["a.txt"].Hash != wantHash("hello") || m["a.txt"].Size != 5 {
		t.Errorf("a.txt = %+v", m["a.txt"])
	}
	if m["dir/sub/c.txt"].Hash != wantHash("nested") {
		t.Errorf("c.txt hash = %q", m["dir/sub/c.txt"].Hash)
	}
	if st := res.Stats; st.Files != 4 || st.Skipped != 2 || st.Hashed != 4 || st.Reused != 0 || st.Dirs != 3 {
		t.Errorf("stats = %+v, want files 4, skipped 2 (bsa+ba2), hashed 4, dirs 3 (dir, dir/sub, Data)", st)
	}
	if res.Stats.BytesHashed != res.Stats.Bytes {
		t.Errorf("cold scan: BytesHashed %d != Bytes %d", res.Stats.BytesHashed, res.Stats.Bytes)
	}
}

func TestIndexIncrementalReuse(t *testing.T) {
	root := t.TempDir()
	tree := testTree()
	buildTree(t, root, tree)
	ctx := context.Background()

	cold, err := Index(ctx, root, Options{Skip: BethesdaIgnoredBackup()})
	if err != nil {
		t.Fatal(err)
	}

	// change one file's content AND give it a distinctly newer mtime
	// (coarse fs timestamps must not make the test flaky)
	if err := os.WriteFile(filepath.Join(root, "dir/b.txt"), []byte("changed content"), 0o644); err != nil {
		t.Fatal(err)
	}
	future := time.Now().Add(2 * time.Second)
	if err := os.Chtimes(filepath.Join(root, "dir/b.txt"), future, future); err != nil {
		t.Fatal(err)
	}

	warm, err := Index(ctx, root, Options{Skip: BethesdaIgnoredBackup(), Previous: PreviousMap(cold.Entries)})
	if err != nil {
		t.Fatal(err)
	}
	if warm.Stats.Hashed != 1 || warm.Stats.Reused != 3 {
		t.Errorf("stats = %+v, want exactly 1 re-hash and 3 reuses", warm.Stats)
	}
	m := byPath(warm.Entries)
	if m["dir/b.txt"].Hash != wantHash("changed content") {
		t.Errorf("changed file kept a stale hash: %q", m["dir/b.txt"].Hash)
	}
	if m["a.txt"].Hash != wantHash("hello") {
		t.Errorf("unchanged file hash drifted: %q", m["a.txt"].Hash)
	}
	if warm.Stats.BytesHashed != int64(len("changed content")) {
		t.Errorf("BytesHashed = %d, want only the changed file's bytes", warm.Stats.BytesHashed)
	}
}

func TestIndexMtimeOnlyChangeRehashes(t *testing.T) {
	// faithful HasFileChanged semantics: mtime differs ⇒ re-hash even when
	// size and content are identical (spec: GameLocationsService.cs:82-88)
	root := t.TempDir()
	buildTree(t, root, map[string]string{"x.bin": "same"})
	ctx := context.Background()
	cold, err := Index(ctx, root, Options{})
	if err != nil {
		t.Fatal(err)
	}
	future := time.Now().Add(2 * time.Second)
	if err := os.Chtimes(filepath.Join(root, "x.bin"), future, future); err != nil {
		t.Fatal(err)
	}
	warm, err := Index(ctx, root, Options{Previous: PreviousMap(cold.Entries)})
	if err != nil {
		t.Fatal(err)
	}
	if warm.Stats.Hashed != 1 || warm.Stats.Reused != 0 {
		t.Errorf("mtime-only change was not re-hashed: %+v", warm.Stats)
	}
}

func TestIndexDeletedFileGone(t *testing.T) {
	root := t.TempDir()
	buildTree(t, root, map[string]string{"keep.txt": "k", "drop.txt": "d"})
	ctx := context.Background()
	cold, _ := Index(ctx, root, Options{})
	if err := os.Remove(filepath.Join(root, "drop.txt")); err != nil {
		t.Fatal(err)
	}
	res, err := Index(ctx, root, Options{Previous: PreviousMap(cold.Entries)})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Entries) != 1 || res.Entries[0].Path != "keep.txt" {
		t.Errorf("entries = %+v, want only keep.txt", res.Entries)
	}
}

func TestIndexSymlinksNotFollowed(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	buildTree(t, outside, map[string]string{"secret.txt": "outside the root"})
	buildTree(t, root, map[string]string{"real.txt": "r"})
	// file symlink + directory symlink pointing OUT of the root (loop/escape bait)
	if err := os.Symlink(filepath.Join(outside, "secret.txt"), filepath.Join(root, "link.txt")); err != nil {
		t.Skipf("symlinks unsupported: %v", err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "escape")); err != nil {
		t.Fatal(err)
	}
	res, err := Index(context.Background(), root, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Entries) != 1 || res.Entries[0].Path != "real.txt" {
		t.Errorf("entries = %+v, want only real.txt (symlinks never followed)", res.Entries)
	}
	if res.Stats.Symlinks != 2 {
		t.Errorf("Symlinks = %d, want 2 (file + dir)", res.Stats.Symlinks)
	}
}

func TestIndexUnreadableFile(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("running as root — permission bits do not restrict")
	}
	root := t.TempDir()
	buildTree(t, root, map[string]string{"ok.txt": "fine", "locked.txt": "secret"})
	if err := os.Chmod(filepath.Join(root, "locked.txt"), 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(filepath.Join(root, "locked.txt"), 0o644) })
	res, err := Index(context.Background(), root, Options{})
	if err != nil {
		t.Fatalf("one unreadable file must not fail the scan: %v", err)
	}
	if len(res.Entries) != 1 || res.Entries[0].Path != "ok.txt" {
		t.Errorf("entries = %+v", res.Entries)
	}
	if res.Stats.Missing != 1 || len(res.Errors) != 1 || res.Errors[0].Path != "locked.txt" {
		t.Errorf("stats/errors = %+v / %v, want the locked file reported", res.Stats, res.Errors)
	}
}

func TestIndexCancel(t *testing.T) {
	root := t.TempDir()
	buildTree(t, root, map[string]string{"a.txt": "a"})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Index(ctx, root, Options{}); err == nil {
		t.Fatal("cancelled context must abort the scan")
	}
}

func TestIndexProgress(t *testing.T) {
	root := t.TempDir()
	buildTree(t, root, map[string]string{"a": "1", "b": "2", "c": "3"})
	var calls, lastDone, lastTotal int64
	_, err := Index(context.Background(), root, Options{
		Concurrency: 2,
		Progress: func(done, total int64) {
			calls++
			lastDone, lastTotal = done, total
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if calls != 3 || lastDone != 3 || lastTotal != 3 {
		t.Errorf("progress calls=%d last=(%d,%d), want 3 calls ending (3,3)", calls, lastDone, lastTotal)
	}
}

func TestIndexRootErrors(t *testing.T) {
	if _, err := Index(context.Background(), filepath.Join(t.TempDir(), "nope"), Options{}); err == nil {
		t.Error("missing root must error")
	}
	f := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(f, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Index(context.Background(), f, Options{}); err == nil {
		t.Error("non-directory root must error")
	}
}

func TestSkipRules(t *testing.T) {
	// classification-time predicate (IsIgnoredBackupPath analog — the
	// executor's PathIsIgnored input, NOT an index-time skip)
	beth := ModuleIgnoredBackup(game.ModuleBethesda)
	for _, p := range []string{"Data/archive.bsa", "Data/archive.BSA", "x.Ba2", "update.ba2"} {
		if !beth(p) {
			t.Errorf("bethesda ignored-backup(%q) = false, want true (spec: ACreationEngineSynchronizer.cs:41-45)", p)
		}
	}
	for _, p := range []string{"Data/plugin.esp", "bsa.txt", "notbsa", "meshes/x.nif"} {
		if beth(p) {
			t.Errorf("bethesda ignored-backup(%q) = true, want false", p)
		}
	}
	none := ModuleIgnoredBackup(game.ModuleGeneric)
	if none("anything.bsa") {
		t.Error("generic module must not ignore (base-class default false, ALoadoutSynchronizer.cs:1559)")
	}
	if ModuleIgnoredBackup(game.Module("future-module"))("x.bsa") {
		t.Error("unknown module must default to SkipNone")
	}

	// index-time filter (GamePathFilter analog): bethesda's Saves exclusion
	// targets the Preferences location (ACreationEngineSynchronizer.cs:36-37),
	// which the Game-root index never walks — wave-1 filters nothing.
	if ModuleIndexFilter(game.ModuleBethesda)("Saves/save01.ess") {
		t.Error("bethesda index filter must be empty under the Game root (Saves lives in Preferences)")
	}
	if ModuleIndexFilter(game.Module("future-module"))("anything") {
		t.Error("unknown module index filter must default to SkipNone")
	}
}

// TestPathListIgnoredBackup pins the explicit-list rules (spec:
// BannerlordLoadoutSynchronizer.cs:98-125): base folders and runtime files
// skip backup, forced file names always win.
func TestPathListIgnoredBackup(t *testing.T) {
	rule := PathListIgnoredBackup(
		[]string{"Modules/Native", "bin/Win64_Shipping_Client/imgui.ini"},
		[]string{"SubModule.xml"},
	)
	cases := []struct {
		rel  string
		want bool
	}{
		{"Modules/Native/SubModule.xml", false},              // forced name wins
		{"Modules/Native/spnpccharacters/bandits.xml", true}, // base module content
		{"Modules/NativeExtra/x.xml", false},                 // prefix boundary
		{"bin/Win64_Shipping_Client/imgui.ini", true},        // runtime file
		{"Modules/GarrisonDrills/bin/GarrisonDrills.dll", false},
		{"Modules/GarrisonDrills/SubModule.xml", false},
	}
	for _, c := range cases {
		if got := rule(c.rel); got != c.want {
			t.Errorf("PathListIgnoredBackup(%q) = %v, want %v", c.rel, got, c.want)
		}
	}
}

// TestGameIgnoredBackupBannerlord pins the Bannerlord registry lists and the
// module-family composition.
func TestGameIgnoredBackupBannerlord(t *testing.T) {
	bl := game.BySteamAppID(261550)
	if bl == nil {
		t.Fatal("Bannerlord missing")
	}
	rule := GameIgnoredBackup(bl)
	for _, p := range []string{
		"Modules/Native/ModuleData/spcultures.xml",
		"Modules/NavalDLC/ModuleData/x.xml",
		"music/main.ogg",
		"bin/Gaming.Desktop.x64_Shipping_Client/steam_appid.txt",
	} {
		if !rule(p) {
			t.Errorf("GameIgnoredBackup(%q) = false, want true", p)
		}
	}
	for _, p := range []string{
		"Modules/Native/SubModule.xml",
		"Modules/ArenaOverhaul/SubModule.xml",
		"Modules/ArenaOverhaul/bin/ArenaOverhaul.dll",
	} {
		if rule(p) {
			t.Errorf("GameIgnoredBackup(%q) = true, want false", p)
		}
	}
	// The family rule still composes (Creation Engine archives).
	se := game.BySteamAppID(489830)
	if se == nil {
		t.Fatal("SkyrimSE missing")
	}
	if !GameIgnoredBackup(se)("Data/archive.bsa") {
		t.Error("Bethesda family rule lost in the composition")
	}
}

func TestGBPerSec(t *testing.T) {
	// decimal gigabytes (1e9) — disk-throughput convention, matches D6's
	// "multi-GB/s" phrasing
	s := Stats{BytesHashed: 3_000_000_000, Elapsed: 2 * time.Second}
	if got := s.GBPerSec(); got != 1.5 {
		t.Errorf("GBPerSec = %f, want 1.5", got)
	}
	if (Stats{}).GBPerSec() != 0 {
		t.Error("empty stats must report 0, not NaN")
	}
}

// TestLiveGameDir indexes a real game directory — roadmap 1.2 exit criterion
// ("Indexes a real game dir; perf note recorded (GB/s) for D6") on the
// live-environment lane (testdata/README.md discipline):
//
//	APOCRYPHA_INDEX_TARGET=<game-dir> go test -count=1 -v -run TestLiveGameDir ./internal/sync/indexer/
func TestLiveGameDir(t *testing.T) {
	target := os.Getenv("APOCRYPHA_INDEX_TARGET")
	if target == "" {
		t.Skip("set APOCRYPHA_INDEX_TARGET to a real game directory to run the live perf lane")
	}
	ctx := context.Background()
	cold, err := Index(ctx, target, Options{})
	if err != nil {
		t.Fatalf("cold index of %s: %v", target, err)
	}
	t.Logf("live cold : %d files, %.2f GB, %d hashed / %d reused, %v → %.2f GB/s (hashed bytes), errors: %d",
		cold.Stats.Files, float64(cold.Stats.Bytes)/1e9, cold.Stats.Hashed, cold.Stats.Reused,
		cold.Stats.Elapsed.Round(time.Millisecond), cold.Stats.GBPerSec(), len(cold.Errors))
	for _, e := range cold.Errors {
		t.Logf("live cold : unreadable: %s: %v", e.Path, e.Err)
	}
	warm, err := Index(ctx, target, Options{Previous: PreviousMap(cold.Entries)})
	if err != nil {
		t.Fatalf("warm index: %v", err)
	}
	t.Logf("live warm : %d files, %d hashed / %d reused, %v (incremental walk+stat cost)",
		warm.Stats.Files, warm.Stats.Hashed, warm.Stats.Reused, warm.Stats.Elapsed.Round(time.Millisecond))
	if warm.Stats.Hashed != 0 {
		t.Errorf("warm re-index hashed %d files, want 0 (nothing changed between scans)", warm.Stats.Hashed)
	}
}

// ---------- benchmarks (the D6 perf-note harness) ----------

func BenchmarkIndexCold(b *testing.B) {
	const files, size = 64, 1 << 20 // 64 MiB total
	root := b.TempDir()
	payload := make([]byte, size)
	for i := range payload {
		payload[i] = byte(i)
	}
	for i := 0; i < files; i++ {
		p := filepath.Join(root, "f"+string(rune('a'+i%26))+string(rune('a'+i/26))+".bin")
		if err := os.WriteFile(p, payload, 0o644); err != nil {
			b.Fatal(err)
		}
	}
	b.SetBytes(files * size)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := Index(context.Background(), root, Options{}); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkIndexIncremental(b *testing.B) {
	const files, size = 64, 1 << 20
	root := b.TempDir()
	payload := make([]byte, size)
	for i := 0; i < files; i++ {
		p := filepath.Join(root, "f"+string(rune('a'+i%26))+string(rune('a'+i/26))+".bin")
		if err := os.WriteFile(p, payload, 0o644); err != nil {
			b.Fatal(err)
		}
	}
	cold, err := Index(context.Background(), root, Options{})
	if err != nil {
		b.Fatal(err)
	}
	prev := PreviousMap(cold.Entries)
	b.SetBytes(files * size)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		res, err := Index(context.Background(), root, Options{Previous: prev})
		if err != nil {
			b.Fatal(err)
		}
		if res.Stats.Reused != files {
			b.Fatalf("reused = %d, want %d", res.Stats.Reused, files)
		}
	}
}
