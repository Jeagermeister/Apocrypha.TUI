// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package sync

// The synchronizer scenario suite (task 1.4 — written BEFORE the executor
// per D8; each scenario is a golden test on a temp game dir per roadmap
// 1.4). Ported from the C# verified.md scenario catalogs under
// tests/Apocrypha.DataModel.Synchronizer.Tests/ — cites below use:
//   T/  = that test directory
//   MAIN = ALoadoutSynchronizer.cs
//
// Goldens live in testdata/scenarios/*.golden.md; regenerate deliberately
// with GOLDEN_UPDATE=1 go test ./internal/sync/ after behavior changes.
// Snapshots capture the durable state (game dir contents, disk state,
// applied state, overrides, markers) with 16-hex-char content digests —
// never mtimes or wall clocks, so goldens are stable across machines.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/domain/loadout"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/store/cas"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/store/db"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/store/diskstate"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/store/journal"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/store/syncstate"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/sync/executor"
)

const installationID = int64(1)

// ---------------------------------------------------------------------------
// Fixture
// ---------------------------------------------------------------------------

// fakeIntrinsic is the IIntrinsicFile stand-in (plugins.txt): Write emits
// fixed content; Ingest records what it was handed (AdaptLoadout calls must
// be idempotent — the faithful steady state re-adapts/re-writes intrinsics
// on many syncs; see executor.phaseWriteIntrinsic).
type fakeIntrinsic struct {
	content  string
	ingested []string
	writes   int
}

func (f *fakeIntrinsic) Write(_ context.Context, w io.Writer) error {
	f.writes++
	_, err := io.WriteString(w, f.content)
	return err
}

func (f *fakeIntrinsic) Ingest(_ context.Context, r io.Reader) error {
	b, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	f.ingested = append(f.ingested, string(b))
	return nil
}

type fixture struct {
	t    *testing.T
	ctx  context.Context
	root string // the temp game directory
	d    *db.DB
	cas  *cas.Store
	j    *journal.Journal
	ds   *diskstate.Store
	ss   *syncstate.Store
	los  *loadout.Store // domain store — backs the OverrideStore (D16)
	exec *executor.Executor

	loadouts     map[int64][]executor.DesiredFile
	intrinsics   map[string]*fakeIntrinsic
	gcCalls      int
	versionKnown bool
	seq          int64 // entity-id allocator for desired files
}

func newFixture(t *testing.T, tweak func(*executor.Deps)) *fixture {
	t.Helper()
	ctx := context.Background()
	f := &fixture{
		t:          t,
		ctx:        ctx,
		root:       t.TempDir(),
		loadouts:   map[int64][]executor.DesiredFile{},
		intrinsics: map[string]*fakeIntrinsic{},
	}
	d, err := db.Open(ctx, filepath.Join(t.TempDir(), "apocrypha.db"))
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	t.Cleanup(func() { _ = d.Close() })
	f.d = d
	cs, err := cas.Open(t.TempDir(), d.SQL())
	if err != nil {
		t.Fatalf("cas.Open: %v", err)
	}
	f.cas = cs
	// D16 absorption: the journal carries the loadout-domain codecs — the
	// Overrides group entities the executor writes ARE loadout entities
	j, err := journal.New(d.SQL(), loadout.Codecs()...)
	if err != nil {
		t.Fatalf("journal.New: %v", err)
	}
	f.j = j
	f.ds = diskstate.New(d.SQL())
	f.ss = syncstate.New(d.SQL())
	f.los = loadout.NewStore(d.SQL(), j)
	// FK scaffold: the fixture installation (identity rows are not
	// journaled; scenarios address it as installationID=1)
	if _, err := d.SQL().ExecContext(ctx,
		`INSERT INTO games (id, nexus_game_id, display_name, store_json, module)
		 VALUES ('Test.Game', 0, 'Test Game', '{}', 'generic')`); err != nil {
		t.Fatal(err)
	}
	if _, err := d.SQL().ExecContext(ctx,
		`INSERT INTO installations (id, game_id, store, store_id, name, path, managed_at)
		 VALUES (?, 'Test.Game', 'steam', '1', 'Fixture Game', ?, '2026-01-01T00:00:00Z')`,
		installationID, f.root); err != nil {
		t.Fatal(err)
	}
	f.rebuild(tweak)
	return f
}

// rebuild recreates the executor from the fixture's current intrinsics map
// and deps tweaks (call after adding intrinsics).
func (f *fixture) rebuild(tweak func(*executor.Deps)) {
	intr := make(map[string]executor.IntrinsicFile, len(f.intrinsics))
	for p, fi := range f.intrinsics {
		intr[p] = fi
	}
	deps := executor.Deps{
		InstallationID: installationID,
		Root:           f.root,
		CAS:            f.cas,
		Journal:        f.j,
		DiskState:      f.ds,
		SyncState:      f.ss,
		Overrides:      loadout.NewOverrideStore(f.los), // D16: domain-backed
		Intrinsics:     intr,
		Loadouts:       f.provider,
		GC:             func(context.Context) error { f.gcCalls++; return nil },
		GCInterval:     time.Nanosecond, // run every apply in tests (coalescing has its own unit test)
	}
	if tweak != nil {
		tweak(&deps)
	}
	ex, err := executor.New(deps)
	if err != nil {
		f.t.Fatalf("executor.New: %v", err)
	}
	f.exec = ex
}

func (f *fixture) provider(_ context.Context, loadoutID int64) ([]executor.DesiredFile, error) {
	d, ok := f.loadouts[loadoutID]
	if !ok {
		return nil, fmt.Errorf("%w: %d", executor.ErrNoSuchLoadout, loadoutID)
	}
	return d, nil
}

// ---- desired-state builders ----

// archived ingests content into the CAS and returns its hash (the C#
// AddModAsync helper backs every file into the file store, AIsolatedGameTest
// .cs:292-339 — LoadoutArchived signatures depend on it).
func (f *fixture) archived(content string) cas.Hash {
	f.t.Helper()
	h, _, err := f.cas.Ingest(f.ctx, strings.NewReader(content))
	if err != nil {
		f.t.Fatalf("cas.Ingest: %v", err)
	}
	return h
}

func (f *fixture) mod(path, content string, priority int) executor.DesiredFile {
	f.seq++
	return executor.DesiredFile{
		Path: path, Layer: executor.LayerMod, Priority: priority, Seq: f.seq,
		Hash: f.archived(content), Size: int64(len(content)),
	}
}

func (f *fixture) modWithHash(path string, h cas.Hash, content string, priority int) executor.DesiredFile {
	f.seq++
	return executor.DesiredFile{
		Path: path, Layer: executor.LayerMod, Priority: priority, Seq: f.seq,
		Hash: h, Size: int64(len(content)),
	}
}

func (f *fixture) game(path, content string) executor.DesiredFile {
	f.seq++
	return executor.DesiredFile{
		Path: path, Layer: executor.LayerGame, Seq: f.seq,
		Hash: f.archived(content), Size: int64(len(content)),
	}
}

func (f *fixture) setLoadout(id int64, files ...executor.DesiredFile) {
	f.loadouts[id] = files
	f.ensureLoadoutRow(id)
}

// ensureLoadoutRow scaffolds the loadouts FK target for a scenario loadout
// id. Deliberately a raw insert (not loadout.Store.Create): scenario ids are
// explicit (1, 2, ...) and the scaffold must not add journal revisions the
// goldens count.
func (f *fixture) ensureLoadoutRow(id int64) {
	f.t.Helper()
	var n int
	if err := f.d.SQL().QueryRowContext(f.ctx,
		`SELECT COUNT(*) FROM loadouts WHERE id = ?`, id).Scan(&n); err != nil {
		f.t.Fatal(err)
	}
	if n > 0 {
		return
	}
	if _, err := f.d.SQL().ExecContext(f.ctx,
		`INSERT INTO loadouts (id, installation_id, name, short_name, kind, created_at)
		 VALUES (?, ?, ?, '-', 'default', '2026-01-01T00:00:00Z')`,
		id, installationID, fmt.Sprintf("Scenario Loadout %d", id)); err != nil {
		f.t.Fatal(err)
	}
}

// ---- sync entry points ----

func (f *fixture) request(loadoutID int64) executor.Request {
	return executor.Request{LoadoutID: loadoutID, Desired: f.loadouts[loadoutID], VersionKnown: f.versionKnown}
}

func (f *fixture) sync(loadoutID int64) *executor.Report {
	f.t.Helper()
	rep, err := f.exec.Synchronize(f.ctx, f.request(loadoutID))
	if err != nil {
		f.t.Fatalf("Synchronize(%d): %v", loadoutID, err)
	}
	return rep
}

func (f *fixture) syncErr(loadoutID int64) error {
	f.t.Helper()
	_, err := f.exec.Synchronize(f.ctx, f.request(loadoutID))
	return err
}

func (f *fixture) switchTo(loadoutID int64) *executor.Report {
	f.t.Helper()
	rep, err := f.exec.SwitchTo(f.ctx, f.request(loadoutID))
	if err != nil {
		f.t.Fatalf("SwitchTo(%d): %v", loadoutID, err)
	}
	return rep
}

func (f *fixture) reset(desired ...executor.DesiredFile) *executor.Report {
	f.t.Helper()
	rep, err := f.exec.ResetToVanilla(f.ctx, executor.Request{Desired: desired, VersionKnown: f.versionKnown})
	if err != nil {
		f.t.Fatalf("ResetToVanilla: %v", err)
	}
	return rep
}

// ---- disk + state helpers ----

func (f *fixture) abs(rel string) string { return filepath.Join(f.root, filepath.FromSlash(rel)) }

func (f *fixture) writeDisk(rel, content string) {
	f.t.Helper()
	if err := os.MkdirAll(filepath.Dir(f.abs(rel)), 0o755); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(f.abs(rel), []byte(content), 0o644); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) readDisk(rel string) string {
	f.t.Helper()
	b, err := os.ReadFile(f.abs(rel))
	if err != nil {
		f.t.Fatalf("readDisk(%s): %v", rel, err)
	}
	return string(b)
}

func (f *fixture) diskExists(rel string) bool {
	_, err := os.Stat(f.abs(rel))
	return err == nil
}

func (f *fixture) dirExists(rel string) bool {
	info, err := os.Stat(f.abs(rel))
	return err == nil && info.IsDir()
}

func (f *fixture) mtime(rel string) time.Time {
	f.t.Helper()
	info, err := os.Stat(f.abs(rel))
	if err != nil {
		f.t.Fatalf("mtime(%s): %v", rel, err)
	}
	return info.ModTime()
}

func (f *fixture) perms(rel string) fs.FileMode {
	f.t.Helper()
	info, err := os.Stat(f.abs(rel))
	if err != nil {
		f.t.Fatalf("perms(%s): %v", rel, err)
	}
	return info.Mode().Perm()
}

func (f *fixture) remove(rel string) {
	f.t.Helper()
	if err := os.Remove(f.abs(rel)); err != nil {
		f.t.Fatalf("remove(%s): %v", rel, err)
	}
}

func (f *fixture) overrides(loadoutID int64) []executor.OverrideEntry {
	f.t.Helper()
	ovs, err := loadout.NewOverrideStore(f.los).List(f.ctx, loadoutID)
	if err != nil {
		f.t.Fatalf("OverrideStore.List: %v", err)
	}
	return ovs
}

func (f *fixture) marker() (int64, bool) {
	f.t.Helper()
	st, err := f.ss.Get(f.ctx, installationID)
	if err != nil {
		f.t.Fatalf("syncstate.Get: %v", err)
	}
	if st.SwitchInProgressLoadoutID == nil {
		return 0, false
	}
	return *st.SwitchInProgressLoadoutID, true
}

func (f *fixture) lastSynced() (int64, bool) {
	f.t.Helper()
	st, err := f.ss.Get(f.ctx, installationID)
	if err != nil {
		f.t.Fatalf("syncstate.Get: %v", err)
	}
	if st.LastSyncedLoadoutID == nil {
		return 0, false
	}
	return *st.LastSyncedLoadoutID, true
}

func (f *fixture) appliedPaths() []string {
	f.t.Helper()
	rows, err := f.ss.LoadApplied(f.ctx, installationID)
	if err != nil {
		f.t.Fatalf("LoadApplied: %v", err)
	}
	out := make([]string, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.Path)
	}
	return out
}

func (f *fixture) revisions() int64 {
	f.t.Helper()
	var n int64
	if err := f.d.SQL().QueryRow(`SELECT COUNT(*) FROM revisions`).Scan(&n); err != nil {
		f.t.Fatalf("revisions count: %v", err)
	}
	return n
}

func (f *fixture) casHas(content string) bool {
	sum := sha256.Sum256([]byte(content))
	return f.cas.Exists(cas.Hash(hex.EncodeToString(sum[:])))
}

// hashOf is the content hash WITHOUT archiving — for desired files that must
// signature as unarchived (WarnOfConflict / WarnOfUnableToExtract states).
func (f *fixture) hashOf(content string) cas.Hash {
	sum := sha256.Sum256([]byte(content))
	return cas.Hash(hex.EncodeToString(sum[:]))
}

// fakePriorApply fabricates the state a previous apply of loadoutID would
// have left — disk files + disk_state + applied_state + last-synced marker —
// WITHOUT archiving the contents in the CAS. This models archive-store loss:
// the only situation where a to-be-deleted known file is an unarchived
// BackupFile candidate (the backup-cap scenario).
func (f *fixture) fakePriorApply(loadoutID int64, files map[string]string) {
	f.t.Helper()
	paths := make([]string, 0, len(files))
	for rel := range files {
		paths = append(paths, rel)
	}
	sort.Strings(paths)
	rows := make([]diskstate.Row, 0, len(files))
	for _, rel := range paths {
		content := files[rel]
		f.writeDisk(rel, content)
		info, err := os.Stat(f.abs(rel))
		if err != nil {
			f.t.Fatal(err)
		}
		sum := sha256.Sum256([]byte(content))
		rows = append(rows, diskstate.Row{
			Path:    rel,
			SHA256:  hex.EncodeToString(sum[:]),
			Size:    int64(len(content)),
			MtimeNs: info.ModTime().UnixNano(),
		})
	}
	if err := f.ds.SaveReplace(f.ctx, installationID, rows); err != nil {
		f.t.Fatalf("fakePriorApply disk_state: %v", err)
	}
	applied := make([]diskstate.Row, 0, len(rows))
	for _, r := range rows {
		r.Path = strings.ToLower(r.Path) // applied_state stores lowercase paths
		applied = append(applied, r)
	}
	tx, err := f.d.SQL().BeginTx(f.ctx, nil)
	if err != nil {
		f.t.Fatal(err)
	}
	if err := f.ss.CommitSync(f.ctx, tx, installationID, loadoutID, 0, applied); err != nil {
		_ = tx.Rollback()
		f.t.Fatalf("fakePriorApply markers: %v", err)
	}
	if err := tx.Commit(); err != nil {
		f.t.Fatal(err)
	}
}

func quiet(t *testing.T, rep *executor.Report, context string) {
	t.Helper()
	if rep.Ingested != 0 || rep.Extracted != 0 || rep.Deleted != 0 || rep.BackedUp != 0 ||
		rep.Reified != 0 || rep.Adapted != 0 || rep.IntrinsicsWritten != 0 {
		t.Errorf("%s: expected a quiet sync, got %+v", context, rep)
	}
}

// ---- golden snapshots ----

func hash16(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])[:16]
}

func shortSHA(s string) string {
	if len(s) >= 16 {
		return s[:16]
	}
	return s
}

// renderState produces the deterministic markdown snapshot (the LogDiskState
// analog, AIsolatedGameTest.cs:487-550): game dir contents, persisted disk
// state, applied snapshot, overrides, markers.
func (f *fixture) renderState() string {
	var sb strings.Builder

	sb.WriteString("### Game directory\n\n| Path | Content | Size |\n| --- | --- | --- |\n")
	type row struct {
		p, h string
		s    int64
	}
	var rows []row
	err := filepath.WalkDir(f.root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, relErr := filepath.Rel(f.root, path)
		if relErr != nil {
			return relErr
		}
		b, readErr := os.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		rows = append(rows, row{filepath.ToSlash(rel), hash16(b), int64(len(b))})
		return nil
	})
	if err != nil {
		f.t.Fatalf("renderState walk: %v", err)
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].p < rows[j].p })
	for _, r := range rows {
		fmt.Fprintf(&sb, "| %s | %s | %d |\n", r.p, r.h, r.s)
	}

	sb.WriteString("\n### Disk state (last scan)\n\n| Path | Hash | Size |\n| --- | --- | --- |\n")
	diskRows, err := f.ds.Load(f.ctx, installationID)
	if err != nil {
		f.t.Fatalf("renderState disk load: %v", err)
	}
	for _, r := range diskRows {
		fmt.Fprintf(&sb, "| %s | %s | %d |\n", r.Path, shortSHA(r.SHA256), r.Size)
	}

	sb.WriteString("\n### Applied state\n\n| Path | Hash | Size |\n| --- | --- | --- |\n")
	appliedRows, err := f.ss.LoadApplied(f.ctx, installationID)
	if err != nil {
		f.t.Fatalf("renderState applied load: %v", err)
	}
	for _, r := range appliedRows {
		fmt.Fprintf(&sb, "| %s | %s | %d |\n", r.Path, shortSHA(r.SHA256), r.Size)
	}

	sb.WriteString("\n### Overrides\n\n| Loadout | Path | Kind | Hash | Size | Reason |\n| --- | --- | --- | --- | --- | --- |\n")
	// D16: overrides live in the domain tables — files inside "Overrides"
	// groups + deleted_files rows
	ovRows, err := f.d.SQL().Query(
		`SELECT g.loadout_id, f.target_path, 'override', f.sha256, f.size, ''
		   FROM files f
		   JOIN items i ON i.id = f.item_id
		   JOIN groups g ON g.id = i.group_id
		  WHERE g.kind = 'overrides'
		 UNION ALL
		SELECT loadout_id, target_path, 'reified_delete', '', 0, reason
		  FROM deleted_files
		 ORDER BY 1, 2`)
	if err != nil {
		f.t.Fatalf("renderState overrides: %v", err)
	}
	defer func() { _ = ovRows.Close() }()
	for ovRows.Next() {
		var (
			loadoutID   int64
			path, kind  string
			sha, reason string
			size        int64
		)
		if err := ovRows.Scan(&loadoutID, &path, &kind, &sha, &size, &reason); err != nil {
			f.t.Fatalf("renderState overrides scan: %v", err)
		}
		fmt.Fprintf(&sb, "| %d | %s | %s | %s | %d | %s |\n", loadoutID, path, kind, shortSHA(sha), size, reason)
	}
	if err := ovRows.Err(); err != nil {
		f.t.Fatalf("renderState overrides rows: %v", err)
	}

	st, err := f.ss.Get(f.ctx, installationID)
	if err != nil {
		f.t.Fatalf("renderState markers: %v", err)
	}
	optID := func(p *int64) string {
		if p == nil {
			return "-"
		}
		return fmt.Sprintf("%d", *p)
	}
	fmt.Fprintf(&sb, "\n### Sync markers\n\nlast_synced=%s switch_marker=%s revisions=%d gc_calls=%d\n",
		optID(st.LastSyncedLoadoutID), optID(st.SwitchInProgressLoadoutID), f.revisions(), f.gcCalls)

	return sb.String()
}

func (f *fixture) snapshot(name string) {
	f.t.Helper()
	goldenCheck(f.t, name, f.renderState())
}

func goldenCheck(t *testing.T, name, got string) {
	t.Helper()
	path := filepath.Join("testdata", "scenarios", name+".golden.md")
	if os.Getenv("GOLDEN_UPDATE") == "1" {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("golden %s missing — regenerate deliberately with GOLDEN_UPDATE=1 go test ./internal/sync/: %v", path, err)
	}
	if string(want) != got {
		t.Errorf("golden %s mismatch:\n%s", path, firstDiffLine(string(want), got))
	}
}

func firstDiffLine(want, got string) string {
	wl := strings.Split(want, "\n")
	gl := strings.Split(got, "\n")
	for i := 0; i < len(wl) || i < len(gl); i++ {
		var w, g string
		if i < len(wl) {
			w = wl[i]
		}
		if i < len(gl) {
			g = gl[i]
		}
		if w != g {
			return fmt.Sprintf("line %d:\n  want: %s\n  got:  %s", i+1, w, g)
		}
	}
	return "(no line difference found)"
}
