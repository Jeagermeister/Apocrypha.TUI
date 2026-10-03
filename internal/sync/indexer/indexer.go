// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

// Package indexer walks a game installation and produces its disk state:
// sha256 + size + mtime for every indexed file (Plan 02 §3 `indexDisk`,
// §5 `disk_state` — the DiskStateEntry analog, Analysis 02 §1).
//
// Semantics ported from the C# reference (GameLocationsService.IndexGame,
// GameLocationsService.cs:31-101):
//   - two-phase scan: sequential metadata walk (discovery), then bounded
//     parallel hashing — discovery is stat-bound, hashing is CPU/IO-bound,
//     so parallelism pays where it matters (backlog 1.2 "parallel walk
//     (bounded)");
//   - incremental re-index: a file whose (size, mtime) pair matches the
//     previous scan reuses its previous hash without being read
//     (spec: HasFileChanged, GameLocationsService.cs:82-88);
//   - per-game skip rules exclude paths from the index entirely
//     (spec: GamePathFilter — IGameLocationsService.cs:41-50, applied at
//     GameLocationsService.cs:50; NOT IsIgnoredBackupPath, which is a
//     classification-time concern — see skip.go's two-filter note);
//   - sha256 everywhere (D6); the perf note recorded by the benchmarks and
//     the live lane feeds the D6 xxhash64 fallback decision;
//   - 1 MiB hash buffers (spec: LocalFileHasher, Analysis 04 §6).
//
// Files that vanish or fail to read mid-scan are reported via Stats.Errors
// and left out of the result — a partial index must never look complete, so
// callers should treat Errors > 0 as "retry or surface", never as success
// (the synchronizer's vanished-file failsafes depend on index honesty).
package indexer

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/store/cas"
)

// Entry is one indexed file (DiskStateEntry analog — Analysis 02 §1).
type Entry struct {
	// Path is slash-relative to the scanned root (GamePath analog).
	Path string
	// Hash is the lowercase-hex sha256 content identity (same domain as the
	// CAS — D6: a backup of this file ingests under the same hash).
	Hash cas.Hash
	// Size in bytes.
	Size int64
	// ModTime as reported by the filesystem (ns precision on Linux);
	// together with Size it is the incremental re-index key.
	ModTime time.Time
}

// Stats reports what a scan did — the numbers behind the D6 perf note.
type Stats struct {
	Dirs        int
	Files       int // indexed (files - skipped - errors)
	Skipped     int // excluded by the skip rule
	Symlinks    int // not followed, not indexed
	Missing     int // vanished/unreadable during the scan (see Stats.Errors)
	Hashed      int // read + hashed this scan
	Reused      int // hash reused from Previous (size+mtime unchanged)
	Bytes       int64
	BytesHashed int64 // only the bytes actually read (0 for reused)
	Elapsed     time.Duration
}

// GBPerSec is the hashing throughput over the bytes actually read — the
// metric the D6 fallback decision cares about ("multi-GB/s realistic" with
// SHA-NI; if a real game dir indexes poorly, xxhash64 becomes the plan).
func (s Stats) GBPerSec() float64 {
	if s.Elapsed <= 0 || s.BytesHashed == 0 {
		return 0
	}
	return float64(s.BytesHashed) / s.Elapsed.Seconds() / 1e9
}

// Errors is the list of per-file problems (vanished, permission) — empty on
// a clean scan.
type Errors []FileError

// FileError is one file that could not be indexed.
type FileError struct {
	Path string
	Err  error
}

func (e FileError) Error() string { return e.Path + ": " + e.Err.Error() }

// Options configures a scan. Zero value = sane defaults.
type Options struct {
	// Concurrency bounds the hashing workers (default runtime.NumCPU()).
	Concurrency int
	// Skip excludes paths from the index (GamePathFilter analog — see
	// skip.go's two-filter note; IsIgnoredBackupPath is NOT an index-time
	// skip). Nil = index everything.
	Skip SkipRule
	// Previous is the last scan's state keyed by Path; entries with matching
	// (size, mtime) reuse their hash without re-reading the file
	// (spec: GameLocationsService.cs:52-58).
	Previous map[string]Entry
	// Progress, if set, is called after each file finishes hashing with
	// (done, total) — the seam the jobs bridge (task 2.3) plugs into.
	Progress func(done, total int64)
	// BufSize is the per-worker hash buffer (default 1 MiB,
	// spec: LocalFileHasher, Analysis 04 §6).
	BufSize int
}

// Result is a complete scan outcome.
type Result struct {
	Entries []Entry // sorted by Path
	Stats   Stats
	Errors  Errors
}

// PreviousMap converts entries into the Options.Previous shape (used when
// feeding a persisted disk_state load back into an incremental scan).
func PreviousMap(entries []Entry) map[string]Entry {
	m := make(map[string]Entry, len(entries))
	for _, e := range entries {
		m[e.Path] = e
	}
	return m
}

// Index scans root. Symlinked directories are not followed; only regular
// files are indexed. The root itself must exist.
func Index(ctx context.Context, root string, opts Options) (*Result, error) {
	start := time.Now()
	rootInfo, err := os.Stat(root)
	if err != nil {
		return nil, fmt.Errorf("indexer: root %s: %w", root, err)
	}
	if !rootInfo.IsDir() {
		return nil, fmt.Errorf("indexer: root %s is not a directory", root)
	}

	// ---- phase 1: discovery (sequential, metadata-only) ----
	type job struct {
		abs  string
		rel  string
		size int64
		mod  time.Time
	}
	var jobs []job
	res := &Result{}
	walkErr := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			// a directory we cannot even stat: record and prune
			res.Errors = append(res.Errors, FileError{Path: path, Err: err})
			if d != nil && d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if d.IsDir() {
			if path != root {
				res.Stats.Dirs++
			}
			return nil
		}
		switch {
		case d.Type()&fs.ModeSymlink != 0:
			res.Stats.Symlinks++ // never followed, never indexed
			return nil
		case !d.Type().IsRegular():
			res.Stats.Symlinks++ // fifo/socket/device: same treatment
			return nil
		}
		rel, relErr := filepath.Rel(root, path)
		if relErr != nil {
			return relErr
		}
		rel = filepath.ToSlash(rel)
		if opts.Skip != nil && opts.Skip(rel) {
			res.Stats.Skipped++
			return nil
		}
		info, infoErr := d.Info()
		if infoErr != nil {
			res.Errors = append(res.Errors, FileError{Path: rel, Err: infoErr})
			res.Stats.Missing++
			return nil
		}
		jobs = append(jobs, job{abs: path, rel: rel, size: info.Size(), mod: info.ModTime()})
		return nil
	})
	if walkErr != nil {
		return nil, fmt.Errorf("indexer: walk %s: %w", root, walkErr)
	}

	// ---- phase 2: bounded parallel hashing ----
	if opts.Concurrency <= 0 {
		opts.Concurrency = runtime.NumCPU()
	}
	bufSize := opts.BufSize
	if bufSize <= 0 {
		bufSize = 1 << 20 // 1 MiB — spec: LocalFileHasher (Analysis 04 §6)
	}
	entries := make([]Entry, len(jobs))
	errs := make([]FileError, len(jobs)) // sparse; compacted afterwards
	var done, hashed, reused, bytesHashed int64
	var wg sync.WaitGroup
	sem := make(chan struct{}, opts.Concurrency)
	// Progress is serialized so consumers (jobs bridge, tests) need no locking
	var progMu sync.Mutex
	progress := func() {
		if opts.Progress != nil {
			progMu.Lock()
			opts.Progress(atomic.LoadInt64(&done), int64(len(jobs)))
			progMu.Unlock()
		}
	}
	for i := range jobs {
		if ctx.Err() != nil {
			break
		}
		wg.Add(1)
		sem <- struct{}{}
		go func(i int) {
			defer wg.Done()
			defer func() { <-sem }()
			j := jobs[i]
			e := Entry{Path: j.rel, Size: j.size, ModTime: j.mod}
			if prev, ok := opts.Previous[j.rel]; ok &&
				prev.Size == j.size && prev.ModTime.Equal(j.mod) {
				// incremental reuse (spec: HasFileChanged, GameLocationsService.cs:82-88)
				e.Hash = prev.Hash
				atomic.AddInt64(&reused, 1)
			} else {
				h, err := hashFile(j.abs, bufSize)
				if err != nil {
					errs[i] = FileError{Path: j.rel, Err: err}
					atomic.AddInt64(&done, 1)
					progress()
					return
				}
				e.Hash = h
				atomic.AddInt64(&hashed, 1)
				atomic.AddInt64(&bytesHashed, j.size)
			}
			entries[i] = e
			atomic.AddInt64(&done, 1)
			progress()
		}(i)
	}
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("indexer: %w", err)
	}

	// ---- compact results ----
	// entries/errs slots are written exactly once per index — no races.
	for i := range jobs {
		if errs[i].Err != nil {
			res.Errors = append(res.Errors, errs[i])
			res.Stats.Missing++
			slog.Warn("indexer: file unreadable, excluded from disk state",
				"path", errs[i].Path, "err", errs[i].Err)
			continue
		}
		if entries[i].Path != "" {
			res.Entries = append(res.Entries, entries[i])
		}
	}
	sort.Slice(res.Entries, func(a, b int) bool { return res.Entries[a].Path < res.Entries[b].Path })

	res.Stats.Files = len(res.Entries)
	res.Stats.Hashed = int(hashed)
	res.Stats.Reused = int(reused)
	res.Stats.BytesHashed = bytesHashed
	for _, e := range res.Entries {
		res.Stats.Bytes += e.Size
	}
	res.Stats.Elapsed = time.Since(start)
	return res, nil
}

// hashFile streams a file through sha256 with a reusable buffer.
func hashFile(path string, bufSize int) (cas.Hash, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }() // read-only handle
	h := sha256.New()
	buf := make([]byte, bufSize)
	if _, err := io.CopyBuffer(h, f, buf); err != nil {
		return "", err
	}
	return cas.Hash(hex.EncodeToString(h.Sum(nil))), nil
}
