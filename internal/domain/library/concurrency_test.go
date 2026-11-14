// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package library

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

// TestConcurrentIngestKeepsWriteLockShort is the regression test for the
// "100% + failed" download rows: AddFromPath used to hold SQLite's single
// write transaction across the whole archive walk (hash + zstd + fsync per
// entry), so a multi-thousand-entry modpack parked the lock for tens of
// seconds and every concurrent DB write — another download's ingest, a Nexus
// metadata upsert — died on busy_timeout with SQLITE_BUSY.
//
// The stage-then-insert split keeps the locked window to the inserts, so a
// second ingest runs alongside the first instead of failing after 5 s.
// Run it with TMPDIR on a real disk (not tmpfs) to feel the original timing.
func TestConcurrentIngestKeepsWriteLockShort(t *testing.T) {
	if testing.Short() {
		t.Skip("walks thousands of entries")
	}
	ctx := context.Background()
	s, _, _ := testStore(t)

	dir := t.TempDir()
	files := map[string][]byte{}
	body := make([]byte, 2048)
	for i := 0; i < 6000; i++ {
		for j := range body {
			body[j] = byte(i*j + i)
		}
		files[fmt.Sprintf("nested/dir%d/file%04d.bin", i%50, i)] = append([]byte(nil), body...)
	}
	big := filepath.Join(dir, "modpack.zip")
	writeZip(t, big, files)

	small := filepath.Join(dir, "small.txt")
	if err := os.WriteFile(small, []byte("tiny mod"), 0o600); err != nil {
		t.Fatal(err)
	}

	var (
		wg      sync.WaitGroup
		errBig  error
		elapsed time.Duration
	)
	wg.Add(1)
	go func() {
		defer wg.Done()
		start := time.Now()
		_, errBig = s.AddFromPath(ctx, big, AddOptions{Name: "Modpack"})
		elapsed = time.Since(start)
	}()

	time.Sleep(300 * time.Millisecond) // the big ingest is mid-walk by now

	start := time.Now()
	_, errSmall := s.AddFromPath(ctx, small, AddOptions{Name: "Small mod"})
	elapsedSmall := time.Since(start)
	wg.Wait()

	t.Logf("big ingest: err=%v after %v", errBig, elapsed)
	t.Logf("small ingest: err=%v after %v", errSmall, elapsedSmall)

	if errBig != nil {
		t.Fatalf("big ingest: %v", errBig)
	}
	if errSmall != nil {
		t.Fatalf("concurrent ingest must not be blocked by the archive walk, got: %v", errSmall)
	}
}
