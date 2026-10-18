// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

// Package cas implements the content-addressed file store (Plan 01 D6):
// sha256-identified, zstd-compressed, one blob per file. Replacing the C#
// app's Nx packfiles with per-file blobs is what deletes the archive-repacking
// GC problem: unreferenced blobs are simply deleted files.
//
// Layout under the store root:
//
//	blobs/<h0:h2>/<h2:h4>/<hex-sha256>   zstd frame of the file content
//	tmp/                                  in-flight ingest temporaries
//
// Reference counting lives in SQLite (cas_refs, migration 0001): one row per
// (blob, kind, referrer). GC deletes blobs with zero rows, subject to a
// minimum age so freshly-ingested-but-not-yet-referenced blobs survive
// (the C# RunGarbageCollector TOCTOU discipline, spec: Analysis 02 §GC).
//
// Durability: ingests fsync the temporary file before rename and fsync the
// containing directory after, so a crash yields either no blob or a complete
// one — never a torn blob at its final path.
package cas

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/klauspost/compress/zstd"
)

// ErrNotFound is returned when a blob does not exist in the store.
var ErrNotFound = errors.New("cas: blob not found")

// ErrCorrupt is returned by Verify when a blob's content no longer matches
// its hash (bit rot, truncated write, tampering).
var ErrCorrupt = errors.New("cas: blob corrupt")

// Hash is a lowercase-hex sha256 content identity.
type Hash string

// HashBytes computes the Hash of content (convenience for tests/callers
// that already hold bytes).
func HashBytes(b []byte) Hash {
	sum := sha256.Sum256(b)
	return Hash(hex.EncodeToString(sum[:]))
}

// ParseHash validates and normalizes a hex string into a Hash.
func ParseHash(s string) (Hash, error) {
	if len(s) != 2*sha256.Size {
		return "", fmt.Errorf("cas: hash %q has length %d, want %d", s, len(s), 2*sha256.Size)
	}
	raw, err := hex.DecodeString(s)
	if err != nil {
		return "", fmt.Errorf("cas: hash %q is not hex: %w", s, err)
	}
	return Hash(hex.EncodeToString(raw)), nil // normalize case
}

// Valid reports whether h is a well-formed hash.
func (h Hash) Valid() bool {
	_, err := ParseHash(string(h))
	return err == nil
}

func (h Hash) String() string { return string(h) }

// Store is an open CAS rooted at a directory, with refcounts in db.
type Store struct {
	root string
	db   *sql.DB
}

// Open prepares the store rooted at root (created 0700 if absent) using db
// for the cas_refs table (schema owned by store/db migration 0001).
func Open(root string, db *sql.DB) (*Store, error) {
	if root == "" {
		return nil, errors.New("cas: empty root")
	}
	if db == nil {
		return nil, errors.New("cas: nil db")
	}
	for _, dir := range []string{filepath.Join(root, "blobs"), filepath.Join(root, "tmp")} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return nil, fmt.Errorf("cas: create %s: %w", dir, err)
		}
	}
	return &Store{root: root, db: db}, nil
}

// Root is the store's base directory.
func (s *Store) Root() string { return s.root }

// BlobPath returns the on-disk location of h (whether or not it exists).
// Hash validation makes path traversal through h impossible.
func (s *Store) BlobPath(h Hash) (string, error) {
	hh, err := ParseHash(string(h))
	if err != nil {
		return "", err
	}
	return filepath.Join(s.root, "blobs", string(hh[0:2]), string(hh[2:4]), string(hh)), nil
}

// Ingest streams r into the store and returns its hash and logical (uncompressed)
// size. Ingesting identical content twice is a no-op the second time (dedup):
// the existing blob wins. The blob is durable when Ingest returns.
func (s *Store) Ingest(ctx context.Context, r io.Reader) (Hash, int64, error) {
	if err := ctx.Err(); err != nil {
		return "", 0, err
	}

	tmpName := filepath.Join(s.root, "tmp", fmt.Sprintf("ingest-%d-%x", os.Getpid(), randToken()))
	tmp, err := os.OpenFile(tmpName, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return "", 0, fmt.Errorf("cas: create temp: %w", err)
	}
	defer func() {
		_ = tmp.Close()
		_ = os.Remove(tmpName) // no-op after successful rename
	}()

	hasher := sha256.New()
	zw, err := zstd.NewWriter(tmp)
	if err != nil {
		return "", 0, fmt.Errorf("cas: zstd writer: %w", err)
	}
	n, err := io.Copy(io.MultiWriter(hasher, zw), r)
	if err != nil {
		_ = zw.Close()
		return "", 0, fmt.Errorf("cas: ingest copy: %w", err)
	}
	if err := zw.Close(); err != nil { // flushes the zstd frame
		return "", 0, fmt.Errorf("cas: zstd close: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		return "", 0, fmt.Errorf("cas: fsync temp: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return "", 0, fmt.Errorf("cas: close temp: %w", err)
	}

	h := Hash(hex.EncodeToString(hasher.Sum(nil)))
	if err := ctx.Err(); err != nil {
		return "", 0, err
	}

	final, err := s.BlobPath(h)
	if err != nil {
		return "", 0, err
	}
	if _, err := os.Stat(final); err == nil {
		return h, n, nil // dedup: identical content already stored
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", 0, fmt.Errorf("cas: stat blob: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(final), 0o700); err != nil {
		return "", 0, fmt.Errorf("cas: create shard dir: %w", err)
	}
	if err := os.Rename(tmpName, final); err != nil {
		return "", 0, fmt.Errorf("cas: rename into place: %w", err)
	}
	if err := syncDir(filepath.Dir(final)); err != nil {
		return h, n, fmt.Errorf("cas: fsync shard dir: %w", err)
	}
	return h, n, nil
}

// IngestFile is Ingest for a file on disk.
func (s *Store) IngestFile(ctx context.Context, path string) (Hash, int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", 0, fmt.Errorf("cas: open %s: %w", path, err)
	}
	defer func() { _ = f.Close() }()
	return s.Ingest(ctx, f)
}

// Exists reports whether the blob is present on disk.
func (s *Store) Exists(h Hash) bool {
	path, err := s.BlobPath(h)
	if err != nil {
		return false
	}
	_, err = os.Stat(path)
	return err == nil
}

// OpenBlob returns a reader of the decompressed content. The caller must
// close it. Returns ErrNotFound when absent, ErrCorrupt when the zstd frame
// is undecodable.
func (s *Store) OpenBlob(ctx context.Context, h Hash) (io.ReadCloser, error) {
	path, err := s.BlobPath(h)
	if err != nil {
		return nil, err
	}
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("%w: %s", ErrNotFound, h)
	}
	if err != nil {
		return nil, fmt.Errorf("cas: open blob: %w", err)
	}
	zr, err := zstd.NewReader(f)
	if err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("%w: %s: %v", ErrCorrupt, h, err)
	}
	return &blobReader{zr: zr, f: f}, nil
}

type blobReader struct {
	zr *zstd.Decoder
	f  *os.File
}

func (b *blobReader) Read(p []byte) (int, error) { return b.zr.Read(p) }
func (b *blobReader) Close() error {
	b.zr.Close() // releases decoder goroutines; no error by API
	return b.f.Close()
}

// ExportTo writes the decompressed content to destPath atomically (temp file
// in the destination directory + rename), replacing any existing file.
func (s *Store) ExportTo(ctx context.Context, h Hash, destPath string) error {
	rc, err := s.OpenBlob(ctx, h)
	if err != nil {
		return err
	}
	defer func() { _ = rc.Close() }()

	dir := filepath.Dir(destPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("cas: create dest dir: %w", err)
	}
	tmp, err := os.CreateTemp(dir, ".cas-export-*")
	if err != nil {
		return fmt.Errorf("cas: create export temp: %w", err)
	}
	defer func() {
		_ = tmp.Close()
		_ = os.Remove(tmp.Name())
	}()
	if _, err := io.Copy(tmp, rc); err != nil {
		return fmt.Errorf("cas: export copy: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		return fmt.Errorf("cas: export sync: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("cas: export close: %w", err)
	}
	if err := os.Rename(tmp.Name(), destPath); err != nil {
		return fmt.Errorf("cas: export rename: %w", err)
	}
	return syncDir(dir)
}

// Verify recomputes the blob's hash from its decompressed content. Returns
// nil when intact, ErrNotFound when absent, ErrCorrupt on any mismatch or
// decode failure.
func (s *Store) Verify(ctx context.Context, h Hash) error {
	hh, err := ParseHash(string(h))
	if err != nil {
		return err
	}
	rc, err := s.OpenBlob(ctx, hh)
	if err != nil {
		return err
	}
	defer func() { _ = rc.Close() }()
	hasher := sha256.New()
	if _, err := io.Copy(hasher, rc); err != nil {
		return fmt.Errorf("%w: %s: decode: %v", ErrCorrupt, hh, err)
	}
	if got := Hash(hex.EncodeToString(hasher.Sum(nil))); got != hh {
		return fmt.Errorf("%w: %s: recomputed %s", ErrCorrupt, hh, got)
	}
	return nil
}

// AddRef records that (kind, refID) references blob h. Idempotent. The blob
// must exist — dangling refs are rejected so GC can trust refcounts alone.
func (s *Store) AddRef(ctx context.Context, h Hash, kind, refID string) error {
	return s.AddRefTx(ctx, nil, h, kind, refID)
}

// AddRefTx is AddRef inside a caller-owned transaction — the synchronizer
// pins game backups atomically with its apply revision (and SQLite's single
// writer forbids a second connection mid-transaction).
func (s *Store) AddRefTx(ctx context.Context, tx *sql.Tx, h Hash, kind, refID string) error {
	hh, err := ParseHash(string(h))
	if err != nil {
		return err
	}
	if kind == "" || refID == "" {
		return errors.New("cas: empty ref kind or id")
	}
	if !s.Exists(hh) {
		return fmt.Errorf("%w: cannot reference %s", ErrNotFound, hh)
	}
	var err2 error
	if tx != nil {
		_, err2 = tx.ExecContext(ctx,
			`INSERT OR IGNORE INTO cas_refs (sha256, kind, ref_id) VALUES (?, ?, ?)`,
			string(hh), kind, refID)
	} else {
		_, err2 = s.db.ExecContext(ctx,
			`INSERT OR IGNORE INTO cas_refs (sha256, kind, ref_id) VALUES (?, ?, ?)`,
			string(hh), kind, refID)
	}
	if err2 != nil {
		return fmt.Errorf("cas: add ref: %w", err2)
	}
	return nil
}

// ReleaseRef removes one reference; reports whether a row was deleted.
func (s *Store) ReleaseRef(ctx context.Context, h Hash, kind, refID string) (bool, error) {
	hh, err := ParseHash(string(h))
	if err != nil {
		return false, err
	}
	res, err := s.db.ExecContext(ctx,
		`DELETE FROM cas_refs WHERE sha256 = ? AND kind = ? AND ref_id = ?`,
		string(hh), kind, refID)
	if err != nil {
		return false, fmt.Errorf("cas: release ref: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("cas: release rows: %w", err)
	}
	return n > 0, nil
}

// ReleaseAllRefs removes every reference with the given (kind, refID) — the
// bulk UnManage retraction of GameBackedUpFile pins (LoadoutManager.cs
// :355-364). Returns the number of rows removed.
func (s *Store) ReleaseAllRefs(ctx context.Context, kind, refID string) (int64, error) {
	return s.ReleaseAllRefsTx(ctx, nil, kind, refID)
}

// ReleaseAllRefsTx is ReleaseAllRefs inside a caller-owned transaction, so a
// library delete can drop its rows and pins atomically (same discipline as
// AddRefTx).
func (s *Store) ReleaseAllRefsTx(ctx context.Context, tx *sql.Tx, kind, refID string) (int64, error) {
	var (
		res sql.Result
		err error
	)
	if tx != nil {
		res, err = tx.ExecContext(ctx,
			`DELETE FROM cas_refs WHERE kind = ? AND ref_id = ?`, kind, refID)
	} else {
		res, err = s.db.ExecContext(ctx,
			`DELETE FROM cas_refs WHERE kind = ? AND ref_id = ?`, kind, refID)
	}
	if err != nil {
		return 0, fmt.Errorf("cas: release all refs: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("cas: release all refs rows: %w", err)
	}
	return n, nil
}

// RefCount is the number of live references to h.
func (s *Store) RefCount(ctx context.Context, h Hash) (int, error) {
	hh, err := ParseHash(string(h))
	if err != nil {
		return 0, err
	}
	var n int
	if err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM cas_refs WHERE sha256 = ?`, string(hh)).Scan(&n); err != nil {
		return 0, fmt.Errorf("cas: refcount: %w", err)
	}
	return n, nil
}

// GCReport summarizes a garbage-collection sweep.
type GCReport struct {
	Deleted           int   // blobs removed
	BytesReclaimed    int64 // on-disk bytes of removed blobs
	SkippedReferenced int
	SkippedRooted     int // protected via the roots set (live loadout content)
	SkippedTooYoung   int
	TmpSwept          int // stale ingest temporaries removed
}

// GC deletes unreferenced blobs whose mtime is older than minAge, plus stale
// files in tmp/ (crashed ingests) under the same age rule. Referenced blobs
// are never touched; the refcount is re-checked immediately before each
// deletion to shrink the TOCTOU window (spec: RunGarbageCollector semantics,
// Analysis 02 §GC). Empty shard directories are pruned.
//
// roots are additional hashes to protect regardless of refcount — the C#
// GC root set "all not-deleted LoadoutFile hashes" (DataStoreReferenceMarker
// .cs:96-119): live loadout content carries no per-write ref (the refs table
// pins backups/pending downloads), so the composition root passes the live
// hashes at collection time, exactly like the C# marker enumeration.
func (s *Store) GC(ctx context.Context, minAge time.Duration, roots ...Hash) (GCReport, error) {
	var rep GCReport
	rootSet := make(map[Hash]bool, len(roots))
	for _, r := range roots {
		rootSet[r] = true
	}
	cutoff := time.Now().Add(-minAge)

	blobsRoot := filepath.Join(s.root, "blobs")
	err := filepath.WalkDir(blobsRoot, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if d.IsDir() || path == blobsRoot {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil // raced away; fine
		}
		h, perr := ParseHash(d.Name())
		if perr != nil {
			return nil // not a blob (foreign file) — leave alone
		}
		if rootSet[h] {
			rep.SkippedRooted++
			return nil
		}
		n, err := s.RefCount(ctx, h)
		if err != nil {
			return err
		}
		if n > 0 {
			rep.SkippedReferenced++
			return nil
		}
		if info.ModTime().After(cutoff) {
			rep.SkippedTooYoung++
			return nil
		}
		// Re-check immediately before unlink (a concurrent AddRef may have landed).
		if n, err := s.RefCount(ctx, h); err != nil {
			return err
		} else if n > 0 {
			rep.SkippedReferenced++
			return nil
		}
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("cas: gc remove %s: %w", path, err)
		}
		rep.Deleted++
		rep.BytesReclaimed += info.Size()
		return nil
	})
	if err != nil {
		return rep, fmt.Errorf("cas: gc walk: %w", err)
	}

	// Stale ingest temporaries.
	tmpDir := filepath.Join(s.root, "tmp")
	entries, err := os.ReadDir(tmpDir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return rep, fmt.Errorf("cas: gc read tmp: %w", err)
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		info, err := e.Info()
		if err != nil || info.ModTime().After(cutoff) {
			continue
		}
		if err := os.Remove(filepath.Join(tmpDir, e.Name())); err == nil {
			rep.TmpSwept++
		}
	}

	s.pruneEmptyDirs(blobsRoot)
	return rep, ctx.Err()
}

// pruneEmptyDirs removes empty shard directories bottom-up (cosmetic).
func (s *Store) pruneEmptyDirs(blobsRoot string) {
	dirs := map[string]bool{}
	_ = filepath.WalkDir(blobsRoot, func(path string, d os.DirEntry, err error) error {
		if err == nil && d.IsDir() && path != blobsRoot {
			dirs[path] = true
		}
		return nil
	})
	// Deepest first: shard layout is fixed-depth, so sort by length desc.
	all := make([]string, 0, len(dirs))
	for p := range dirs {
		all = append(all, p)
	}
	for i := 0; i < len(all); i++ {
		for j := i + 1; j < len(all); j++ {
			if len(all[j]) > len(all[i]) {
				all[i], all[j] = all[j], all[i]
			}
		}
	}
	for _, p := range all {
		_ = os.Remove(p) // succeeds only when empty
	}
}

func syncDir(dir string) error {
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer func() { _ = d.Close() }()
	return d.Sync()
}

func randToken() []byte {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		// crypto/rand failed — fall back to time-based token; the temp name
		// only needs uniqueness within this process's tmp dir.
		t := time.Now().UnixNano()
		for i := range b {
			b[i] = byte(t >> (8 * i))
		}
	}
	return b
}
