// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package cas

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/store/db"
)

func setup(t *testing.T) (*Store, string) {
	t.Helper()
	ctx := context.Background()
	root := t.TempDir()
	d, err := db.Open(ctx, filepath.Join(root, "meta", "store.db"))
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	t.Cleanup(func() { _ = d.Close() })
	s, err := Open(filepath.Join(root, "cas"), d.SQL())
	if err != nil {
		t.Fatalf("cas.Open: %v", err)
	}
	return s, root
}

func ingestBytes(t *testing.T, s *Store, content []byte) Hash {
	t.Helper()
	h, n, err := s.Ingest(context.Background(), bytes.NewReader(content))
	if err != nil {
		t.Fatalf("Ingest: %v", err)
	}
	if int(n) != len(content) {
		t.Errorf("logical size = %d, want %d", n, len(content))
	}
	if want := HashBytes(content); h != want {
		t.Errorf("hash = %s, want %s", h, want)
	}
	return h
}

func blobFiles(t *testing.T, s *Store) []string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(filepath.Join(s.Root(), "blobs"), func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			out = append(out, p)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestIngestRoundTrip(t *testing.T) {
	ctx := context.Background()
	s, _ := setup(t)

	content := make([]byte, 5<<20) // 5 MiB of incompressible noise
	if _, err := rand.Read(content); err != nil {
		t.Fatal(err)
	}
	h := ingestBytes(t, s, content)

	if !s.Exists(h) {
		t.Fatal("Exists = false right after ingest")
	}
	rc, err := s.OpenBlob(ctx, h)
	if err != nil {
		t.Fatalf("OpenBlob: %v", err)
	}
	got, err := io.ReadAll(rc)
	if err != nil {
		t.Fatalf("read blob: %v", err)
	}
	if err := rc.Close(); err != nil {
		t.Errorf("close: %v", err)
	}
	if !bytes.Equal(got, content) {
		t.Error("blob content mismatch")
	}

	dest := filepath.Join(t.TempDir(), "sub", "dir", "out.bin")
	if err := s.ExportTo(ctx, h, dest); err != nil {
		t.Fatalf("ExportTo: %v", err)
	}
	exported, err := os.ReadFile(dest)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(exported, content) {
		t.Error("exported content mismatch")
	}
	if err := s.Verify(ctx, h); err != nil {
		t.Errorf("Verify: %v", err)
	}
}

func TestIngestDedup(t *testing.T) {
	s, _ := setup(t)
	content := []byte("the same mod file, twice")
	h1 := ingestBytes(t, s, content)
	h2 := ingestBytes(t, s, content)
	if h1 != h2 {
		t.Fatalf("hashes differ: %s vs %s", h1, h2)
	}
	if files := blobFiles(t, s); len(files) != 1 {
		t.Errorf("blob files = %d, want 1 (dedup failed)", len(files))
	}
}

func TestIngestEmpty(t *testing.T) {
	ctx := context.Background()
	s, _ := setup(t)
	h := ingestBytes(t, s, nil)
	if err := s.Verify(ctx, h); err != nil {
		t.Errorf("Verify(empty): %v", err)
	}
	rc, err := s.OpenBlob(ctx, h)
	if err != nil {
		t.Fatal(err)
	}
	defer rc.Close()
	got, _ := io.ReadAll(rc)
	if len(got) != 0 {
		t.Errorf("empty blob read back %d bytes", len(got))
	}
}

func TestVerifyDetectsCorruption(t *testing.T) {
	ctx := context.Background()
	s, _ := setup(t)
	h := ingestBytes(t, s, []byte("integrity matters"))

	path, err := s.BlobPath(h)
	if err != nil {
		t.Fatal(err)
	}
	blob, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	blob[len(blob)/2] ^= 0xFF // flip bits mid-frame
	if err := os.WriteFile(path, blob, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := s.Verify(ctx, h); !errors.Is(err, ErrCorrupt) {
		t.Errorf("Verify = %v, want ErrCorrupt", err)
	}
}

func TestNotFound(t *testing.T) {
	ctx := context.Background()
	s, _ := setup(t)
	missing := HashBytes([]byte("never ingested"))
	if s.Exists(missing) {
		t.Error("Exists = true for missing blob")
	}
	if _, err := s.OpenBlob(ctx, missing); !errors.Is(err, ErrNotFound) {
		t.Errorf("OpenBlob = %v, want ErrNotFound", err)
	}
	if err := s.ExportTo(ctx, missing, filepath.Join(t.TempDir(), "x")); !errors.Is(err, ErrNotFound) {
		t.Errorf("ExportTo = %v, want ErrNotFound", err)
	}
	if err := s.Verify(ctx, missing); !errors.Is(err, ErrNotFound) {
		t.Errorf("Verify = %v, want ErrNotFound", err)
	}
	if err := s.AddRef(ctx, missing, "library", "item-1"); !errors.Is(err, ErrNotFound) {
		t.Errorf("AddRef(missing) = %v, want ErrNotFound (no dangling refs)", err)
	}
}

func TestRefLifecycle(t *testing.T) {
	ctx := context.Background()
	s, _ := setup(t)
	h := ingestBytes(t, s, []byte("refcounted"))

	if err := s.AddRef(ctx, h, "library", "archive-1"); err != nil {
		t.Fatal(err)
	}
	if err := s.AddRef(ctx, h, "library", "archive-1"); err != nil { // idempotent
		t.Fatal(err)
	}
	if err := s.AddRef(ctx, h, "backup", "install-7"); err != nil {
		t.Fatal(err)
	}
	if n, err := s.RefCount(ctx, h); err != nil || n != 2 {
		t.Errorf("RefCount = %d/%v, want 2", n, err)
	}
	released, err := s.ReleaseRef(ctx, h, "library", "archive-1")
	if err != nil || !released {
		t.Errorf("ReleaseRef = %v/%v, want true", released, err)
	}
	released, err = s.ReleaseRef(ctx, h, "library", "archive-1")
	if err != nil || released {
		t.Errorf("double ReleaseRef = %v/%v, want false", released, err)
	}
	if n, _ := s.RefCount(ctx, h); n != 1 {
		t.Errorf("RefCount after release = %d, want 1", n)
	}
	if err := s.AddRef(ctx, h, "", "x"); err == nil {
		t.Error("empty kind must be rejected")
	}
}

func TestGCRules(t *testing.T) {
	ctx := context.Background()
	s, _ := setup(t)

	referenced := ingestBytes(t, s, []byte("keep me: referenced"))
	young := ingestBytes(t, s, []byte("keep me: too young"))
	old := ingestBytes(t, s, []byte("collect me: old and unreferenced"))

	if err := s.AddRef(ctx, referenced, "library", "a"); err != nil {
		t.Fatal(err)
	}
	// Age the unreferenced blobs: old → 2h ago, young stays fresh.
	oldPath, _ := s.BlobPath(old)
	past := time.Now().Add(-2 * time.Hour)
	if err := os.Chtimes(oldPath, past, past); err != nil {
		t.Fatal(err)
	}
	// Stale ingest temporary from a crashed run.
	tmpFile := filepath.Join(s.Root(), "tmp", "ingest-crashed-xyz")
	if err := os.WriteFile(tmpFile, []byte("garbage"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(tmpFile, past, past); err != nil {
		t.Fatal(err)
	}

	rep, err := s.GC(ctx, time.Hour)
	if err != nil {
		t.Fatalf("GC: %v", err)
	}
	if rep.Deleted != 1 || rep.SkippedReferenced != 1 || rep.SkippedTooYoung != 1 || rep.TmpSwept != 1 {
		t.Errorf("GC report = %+v, want 1 deleted / 1 referenced / 1 young / 1 tmp", rep)
	}
	if rep.BytesReclaimed <= 0 {
		t.Errorf("BytesReclaimed = %d, want > 0", rep.BytesReclaimed)
	}
	if !s.Exists(referenced) || !s.Exists(young) {
		t.Error("GC deleted a blob it must keep")
	}
	if s.Exists(old) {
		t.Error("GC kept the old unreferenced blob")
	}
	if _, err := os.Stat(tmpFile); !errors.Is(err, os.ErrNotExist) {
		t.Error("stale tmp file survived GC")
	}

	// With minAge=0 the young blob goes too; releasing the ref frees the last one.
	if rep, err := s.GC(ctx, 0); err != nil || rep.Deleted != 1 {
		t.Errorf("GC(0) = %+v/%v, want 1 deleted", rep, err)
	}
	if _, err := s.ReleaseRef(ctx, referenced, "library", "a"); err != nil {
		t.Fatal(err)
	}
	if rep, err := s.GC(ctx, 0); err != nil || rep.Deleted != 1 {
		t.Errorf("final GC = %+v/%v, want 1 deleted", rep, err)
	}
	if files := blobFiles(t, s); len(files) != 0 {
		t.Errorf("blobs left = %d, want 0 (shard dirs pruned, no files)", len(files))
	}
}

func TestGCDoesNotTouchForeignFiles(t *testing.T) {
	ctx := context.Background()
	s, _ := setup(t)
	foreign := filepath.Join(s.Root(), "blobs", "aa", "bb", "not-a-hash-name")
	if err := os.MkdirAll(filepath.Dir(foreign), 0o700); err != nil {
		t.Fatal(err)
	}
	past := time.Now().Add(-48 * time.Hour)
	if err := os.WriteFile(foreign, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(foreign, past, past); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GC(ctx, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(foreign); err != nil {
		t.Error("GC removed a file whose name is not a valid hash")
	}
}

func TestConcurrentSameContentIngest(t *testing.T) {
	s, _ := setup(t)
	content := make([]byte, 1<<20)
	if _, err := rand.Read(content); err != nil {
		t.Fatal(err)
	}
	want := HashBytes(content)

	var wg sync.WaitGroup
	errs := make(chan error, 8)
	hashes := make(chan Hash, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			h, _, err := s.Ingest(context.Background(), bytes.NewReader(content))
			if err != nil {
				errs <- err
				return
			}
			hashes <- h
		}()
	}
	wg.Wait()
	close(errs)
	close(hashes)
	for err := range errs {
		t.Errorf("concurrent ingest: %v", err)
	}
	for h := range hashes {
		if h != want {
			t.Errorf("hash = %s, want %s", h, want)
		}
	}
	if files := blobFiles(t, s); len(files) != 1 {
		t.Errorf("blob files = %d, want exactly 1", len(files))
	}
	if err := s.Verify(context.Background(), want); err != nil {
		t.Errorf("Verify after race: %v", err)
	}
}

func TestHashValidation(t *testing.T) {
	s, _ := setup(t)
	for _, bad := range []string{"", "deadbeef", strings.Repeat("z", 64), strings.Repeat("ab", 63)} {
		if _, err := ParseHash(bad); err == nil {
			t.Errorf("ParseHash(%q) must fail", bad)
		}
		if _, err := s.BlobPath(Hash(bad)); err == nil {
			t.Errorf("BlobPath(%q) must fail", bad)
		}
	}
	// Uppercase normalizes.
	h, err := ParseHash(strings.ToUpper(string(HashBytes([]byte("x")))))
	if err != nil || h != HashBytes([]byte("x")) {
		t.Errorf("ParseHash uppercase = %s/%v", h, err)
	}
}

func TestExportToReplacesExisting(t *testing.T) {
	ctx := context.Background()
	s, _ := setup(t)
	h := ingestBytes(t, s, []byte("second version"))
	dest := filepath.Join(t.TempDir(), "file.txt")
	if err := os.WriteFile(dest, []byte("first version, longer than the second"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := s.ExportTo(ctx, h, dest); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(dest)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "second version" {
		t.Errorf("dest = %q", got)
	}
	entries, _ := os.ReadDir(filepath.Dir(dest))
	if len(entries) != 1 {
		t.Errorf("temp files left in dest dir: %d entries", len(entries))
	}
}

func TestOpenRejectsBadArgs(t *testing.T) {
	if _, err := Open("", nil); err == nil {
		t.Error("empty root must fail")
	}
	s, _ := setup(t)
	if _, err := Open(filepath.Join(s.Root(), "x"), nil); err == nil {
		t.Error("nil db must fail")
	}
}

func TestGcRootsProtect(t *testing.T) {
	// roots = the C# live-LoadoutFile-hash root set
	// (DataStoreReferenceMarker.cs:96-119): unreferenced blobs the caller
	// declares live survive even with minAge=0; unrooted floaters do not
	ctx := context.Background()
	s, _ := setup(t)
	rooted := ingestBytes(t, s, []byte("live loadout content"))
	floater := ingestBytes(t, s, []byte("staged, never referenced"))

	rep, err := s.GC(ctx, 0, rooted)
	if err != nil {
		t.Fatalf("GC: %v", err)
	}
	if !s.Exists(rooted) {
		t.Error("rooted blob was collected — roots must protect regardless of refcount/minAge")
	}
	if s.Exists(floater) {
		t.Error("unrooted zero-ref blob must be collected at minAge=0")
	}
	if rep.SkippedRooted != 1 || rep.Deleted != 1 {
		t.Errorf("report = %+v, want SkippedRooted=1 Deleted=1", rep)
	}
}
