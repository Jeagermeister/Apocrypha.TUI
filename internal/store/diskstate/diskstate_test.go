// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package diskstate

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/store/db"
)

func openDB(t *testing.T) *db.DB {
	t.Helper()
	d, err := db.Open(context.Background(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	t.Cleanup(func() { _ = d.Close() })
	return d
}

func rows() []Row {
	return []Row{
		{Path: "dir/b.txt", SHA256: "bbbb", Size: 2, MtimeNs: 200, ScannedRev: 7},
		{Path: "a.txt", SHA256: "aaaa", Size: 1, MtimeNs: 100, ScannedRev: 7},
		{Path: "dir/sub/c.txt", SHA256: "cccc", Size: 3, MtimeNs: 300, ScannedRev: 7},
	}
}

func TestSaveLoadRoundtrip(t *testing.T) {
	ctx := context.Background()
	s := New(openDB(t).SQL())
	if err := s.SaveReplace(ctx, 1, rows()); err != nil {
		t.Fatalf("SaveReplace: %v", err)
	}
	got, err := s.Load(ctx, 1)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("loaded %d rows, want 3", len(got))
	}
	// Load is sorted by path (merge-join friendly), unlike the input order
	wantOrder := []string{"a.txt", "dir/b.txt", "dir/sub/c.txt"}
	for i, w := range wantOrder {
		if got[i].Path != w {
			t.Errorf("row %d = %q, want %q", i, got[i].Path, w)
		}
	}
	if got[1].SHA256 != "bbbb" || got[1].Size != 2 || got[1].MtimeNs != 200 || got[1].ScannedRev != 7 {
		t.Errorf("field roundtrip: %+v", got[1])
	}
}

func TestSaveReplaceSemantics(t *testing.T) {
	ctx := context.Background()
	s := New(openDB(t).SQL())
	if err := s.SaveReplace(ctx, 1, rows()); err != nil {
		t.Fatal(err)
	}
	// a later scan with fewer files must drop the stale rows wholesale
	if err := s.SaveReplace(ctx, 1, []Row{{Path: "a.txt", SHA256: "aaaa2", Size: 9, MtimeNs: 900, ScannedRev: 8}}); err != nil {
		t.Fatal(err)
	}
	got, err := s.Load(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].SHA256 != "aaaa2" || got[0].ScannedRev != 8 {
		t.Fatalf("after replace: %+v", got)
	}
	// empty save clears (unmanage path)
	if err := s.SaveReplace(ctx, 1, nil); err != nil {
		t.Fatal(err)
	}
	if n, err := s.Count(ctx, 1); err != nil || n != 0 {
		t.Fatalf("count after clear = %d, %v", n, err)
	}
}

func TestInstallationsIsolated(t *testing.T) {
	ctx := context.Background()
	s := New(openDB(t).SQL())
	if err := s.SaveReplace(ctx, 1, rows()); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveReplace(ctx, 2, []Row{{Path: "other.bin", SHA256: "dddd", Size: 4, MtimeNs: 400}}); err != nil {
		t.Fatal(err)
	}
	n1, err := s.Count(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	n2, err := s.Count(ctx, 2)
	if err != nil {
		t.Fatal(err)
	}
	if n1 != 3 || n2 != 1 {
		t.Errorf("counts = %d/%d, want 3/1 (installations must not see each other's rows)", n1, n2)
	}
	got, _ := s.Load(ctx, 2)
	if len(got) != 1 || got[0].Path != "other.bin" {
		t.Errorf("installation 2 load = %+v", got)
	}
}

func TestLoadEmpty(t *testing.T) {
	ctx := context.Background()
	s := New(openDB(t).SQL())
	got, err := s.Load(ctx, 42)
	if err != nil {
		t.Fatalf("Load on unknown installation: %v", err)
	}
	if len(got) != 0 {
		t.Errorf("got %+v, want empty", got)
	}
}

func TestBatchInsert(t *testing.T) {
	// > 500 rows exercises the batched-insert path
	ctx := context.Background()
	s := New(openDB(t).SQL())
	big := make([]Row, 1201)
	for i := range big {
		big[i] = Row{Path: fmt.Sprintf("dir%02d/f%04d.bin", i/100, i), SHA256: "x", Size: int64(i), MtimeNs: int64(i)}
	}
	if err := s.SaveReplace(ctx, 9, big); err != nil {
		t.Fatalf("SaveReplace(1201 rows): %v", err)
	}
	n, err := s.Count(ctx, 9)
	if err != nil {
		t.Fatal(err)
	}
	if n != int64(len(big)) {
		// duplicate generated paths would collapse via the PK — make the
		// generator collision-free instead of tolerating loss
		t.Errorf("count = %d, want %d (generator must produce unique paths)", n, len(big))
	}
}
