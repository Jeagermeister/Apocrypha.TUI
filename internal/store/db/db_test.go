// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package db

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

const goldenPath = "testdata/schema_fingerprint.golden"

func openTemp(t *testing.T) (*DB, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "store", "apocrypha.db")
	d, err := Open(context.Background(), path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = d.Close() })
	return d, path
}

func TestOpenMigratesFreshDatabase(t *testing.T) {
	d, _ := openTemp(t)
	migs, err := loadMigrations()
	if err != nil {
		t.Fatal(err)
	}
	want := migs[len(migs)-1].version
	if d.SchemaVersion() != want {
		t.Errorf("SchemaVersion = %q, want %q (highest embedded migration)", d.SchemaVersion(), want)
	}
	for _, table := range []string{"revisions", "journal", "cas_refs", "disk_state", "schema_migrations"} {
		var n int
		err := d.SQL().QueryRow(
			`SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name=?`, table).Scan(&n)
		if err != nil || n != 1 {
			t.Errorf("table %s missing (n=%d err=%v)", table, n, err)
		}
	}
	// The DB file actually exists on disk where we asked.
	if _, err := os.Stat(d.Path()); err != nil {
		t.Errorf("db file: %v", err)
	}
}

func TestOpenIsIdempotent(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "apocrypha.db")
	d1, err := Open(ctx, path)
	if err != nil {
		t.Fatalf("first Open: %v", err)
	}
	v1 := d1.SchemaVersion()
	var applied1 int
	if err := d1.SQL().QueryRow(`SELECT COUNT(*) FROM schema_migrations`).Scan(&applied1); err != nil {
		t.Fatal(err)
	}
	_ = d1.Close()
	d2, err := Open(ctx, path)
	if err != nil {
		t.Fatalf("second Open: %v", err)
	}
	defer d2.Close()
	if d2.SchemaVersion() != v1 {
		t.Errorf("version changed across reopens: %q vs %q", v1, d2.SchemaVersion())
	}
	var applied int
	if err := d2.SQL().QueryRow(`SELECT COUNT(*) FROM schema_migrations`).Scan(&applied); err != nil {
		t.Fatal(err)
	}
	if applied != applied1 {
		t.Errorf("schema_migrations rows = %d after reopen, want %d (migration re-applied?)", applied, applied1)
	}
}

func TestPragmas(t *testing.T) {
	d, _ := openTemp(t)
	var mode, fk string
	if err := d.SQL().QueryRow(`PRAGMA journal_mode`).Scan(&mode); err != nil {
		t.Fatal(err)
	}
	if !strings.EqualFold(mode, "wal") {
		t.Errorf("journal_mode = %q, want wal", mode)
	}
	if err := d.SQL().QueryRow(`PRAGMA foreign_keys`).Scan(&fk); err != nil {
		t.Fatal(err)
	}
	if fk != "1" {
		t.Errorf("foreign_keys = %q, want 1", fk)
	}
}

// TestFingerprintGolden is the schema-drift alarm (spec: C# SchemaFailsafes
// discipline, Analysis 07 §1). If this test fails, either a migration was
// edited after the fact (FORBIDDEN — add a new migration) or a new migration
// landed and the golden must be updated deliberately:
//
//	GOLDEN_UPDATE=1 go test ./internal/store/db/
func TestFingerprintGolden(t *testing.T) {
	d, _ := openTemp(t)
	got, err := d.Fingerprint(context.Background())
	if err != nil {
		t.Fatalf("Fingerprint: %v", err)
	}
	if got == "" {
		t.Fatal("fingerprint is empty")
	}

	if os.Getenv("GOLDEN_UPDATE") == "1" {
		if err := os.MkdirAll(filepath.Dir(goldenPath), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(goldenPath, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		t.Logf("golden updated: %s", goldenPath)
		return
	}

	want, err := os.ReadFile(goldenPath)
	if err != nil {
		t.Fatalf("read golden (generate with GOLDEN_UPDATE=1): %v", err)
	}
	if string(want) != got {
		t.Errorf("schema fingerprint drifted.\n--- golden ---\n%s\n--- got ---\n%s", string(want), got)
	}
}

func TestConcurrentReadersWithWriter(t *testing.T) {
	d, _ := openTemp(t)
	ctx := context.Background()

	// Seed one revision row via the writer.
	if _, err := d.SQL().ExecContext(ctx,
		`INSERT INTO revisions (label, created_at) VALUES ('seed', '2026-09-28T00:00:00Z')`); err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	errs := make(chan error, 32)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			for j := 0; j < 25; j++ {
				if i%2 == 0 {
					// Readers.
					var n int
					if err := d.SQL().QueryRowContext(ctx, `SELECT COUNT(*) FROM revisions`).Scan(&n); err != nil {
						errs <- err
						return
					}
				} else {
					// Writers (contend; busy_timeout must absorb it).
					if _, err := d.SQL().ExecContext(ctx,
						`INSERT INTO revisions (label, created_at) VALUES (?, '2026-09-28T00:00:00Z')`,
						"concurrent"); err != nil {
						errs <- err
						return
					}
				}
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Errorf("concurrent access: %v", err)
	}
}

func TestOpenRejectsEmptyPath(t *testing.T) {
	if _, err := Open(context.Background(), ""); err == nil {
		t.Error("Open(\"\") must fail")
	}
}
