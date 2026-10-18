// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

// Package download implements the HTTP transfer engine (Analysis 02 §3):
// HEAD pre-flight, Range/If-Range resume, 200-after-partial reset, short-body
// rejection, bounded exponential-backoff retries, and crash/pause resume state.
//
// The reference HttpDownloadJob streams serially into a destination while a
// job-scoped state object survives pause/resume. Go adds a small sidecar
// (`<destination>.apocrypha-download.json`) so a killed process can resume
// from the bytes already written without trusting a stale file blindly.
package download

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/jobs"
)

// Request is one file transfer.
type Request struct {
	URL         string
	Destination string
	Name        string
	Game        string
	PageURL     string
	// ExpectedSize is an optional source hint used before HEAD.
	ExpectedSize int64
	// After runs after a successful transfer (e.g. ingest to the library).
	// It runs inside the same job, so progress/cancellation still apply.
	After func(ctx context.Context, path string) error
	// CleanupOnFailure removes the destination and sidecar when the transfer
	// or After fails.
	CleanupOnFailure bool
}

// Result describes a completed transfer.
type Result struct {
	Path    string
	Bytes   int64
	Resumed bool
	Retries int
}

// Reporter is the subset of *jobs.RunContext the engine needs.
type Reporter interface {
	Report(percent float64, message string)
	ReportBytes(done, total int64)
	WaitIfPaused(ctx context.Context) error
}

type noopReporter struct{}

func (noopReporter) Report(float64, string)             {}
func (noopReporter) ReportBytes(int64, int64)           {}
func (noopReporter) WaitIfPaused(context.Context) error { return nil }

// Downloader performs one transfer at a time. Safe for concurrent jobs (each
// call has its own file/state).
type Downloader struct {
	HTTP *http.Client
	// RetryDelay is the base delay (3s in the reference); tests use a short
	// value.
	RetryDelay time.Duration
	MaxRetries int
}

// NewDownloader builds a downloader with a no-timeout client (large files must
// not be cut by Client.Timeout; cancellation is context/job based).
func NewDownloader(hc *http.Client) *Downloader {
	if hc == nil {
		hc = &http.Client{}
	}
	return &Downloader{HTTP: hc, RetryDelay: 3 * time.Second, MaxRetries: 3}
}

var (
	errShortBody  = errors.New("download: body ended before Content-Length")
	errRangeReset = errors.New("download: range rejected; restarting")
)

// Download fetches req into Destination and returns when the full advertised
// body is on disk. It honors reporter pause checkpoints and ctx cancellation.
func (d *Downloader) Download(ctx context.Context, req Request, rep Reporter) (Result, error) {
	if rep == nil {
		rep = noopReporter{}
	}
	if req.URL == "" || req.Destination == "" {
		return Result{}, errors.New("download: URL and destination are required")
	}
	if err := os.MkdirAll(filepath.Dir(req.Destination), 0o755); err != nil {
		return Result{}, fmt.Errorf("download: destination dir: %w", err)
	}
	st, _ := loadState(req.Destination, req.URL)
	var last error
	res := Result{Path: req.Destination, Resumed: st.Offset > 0}
	for attempt := 0; attempt <= d.MaxRetries; attempt++ {
		if attempt > 0 {
			res.Retries = attempt
			if err := sleepCtx(ctx, backoff(d.RetryDelay, attempt)); err != nil {
				return res, err
			}
		}
		got, err := d.attempt(ctx, req, rep, &st)
		if err == nil {
			res.Bytes = got
			return res, nil
		}
		last = err
		if ctx.Err() != nil {
			return res, ctx.Err()
		}
		if !retryable(err) {
			return res, err
		}
	}
	return res, fmt.Errorf("download: giving up after %d retries: %w", d.MaxRetries, last)
}

type diskState struct {
	URL          string `json:"url"`
	ETag         string `json:"etag,omitempty"`
	Total        int64  `json:"total,omitempty"`
	Offset       int64  `json:"offset"`
	AcceptRanges bool   `json:"accept_ranges,omitempty"`
}

func statePath(dest string) string { return dest + ".apocrypha-download.json" }

func loadState(dest, rawURL string) (diskState, error) {
	var st diskState
	data, err := os.ReadFile(statePath(dest))
	if err != nil {
		return st, err
	}
	if err := json.Unmarshal(data, &st); err != nil {
		return diskState{}, err
	}
	if st.URL != rawURL {
		return diskState{}, errors.New("download: state belongs to a different URL")
	}
	if info, err := os.Stat(dest); err != nil || !info.Mode().IsRegular() {
		return diskState{}, errors.New("download: no partial file")
	} else if info.Size() < st.Offset {
		st.Offset = info.Size()
	}
	return st, nil
}

func saveState(dest string, st diskState) {
	data, err := json.Marshal(st)
	if err != nil {
		return
	}
	_ = os.WriteFile(statePath(dest), data, 0o600)
}

func (d *Downloader) attempt(ctx context.Context, req Request, rep Reporter, st *diskState) (int64, error) {
	if st.URL == "" {
		st.URL = req.URL
	}
	// HEAD pre-flight: headers are advisory. If a server disallows HEAD or the
	// network hiccups, the GET still proceeds (state may already know more).
	if meta, err := d.head(ctx, req.URL); err == nil {
		if meta.total > 0 {
			st.Total = meta.total
		}
		if meta.etag != "" {
			st.ETag = meta.etag
		}
		st.AcceptRanges = meta.acceptRanges
	}
	if st.Total == 0 && req.ExpectedSize > 0 {
		st.Total = req.ExpectedSize
	}

	if err := rep.WaitIfPaused(ctx); err != nil {
		return st.Offset, err
	}
	if st.Offset > 0 && !st.AcceptRanges {
		// No range support: start from scratch rather than corrupting.
		st.Offset = 0
		_ = os.Truncate(req.Destination, 0)
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, req.URL, nil)
	if err != nil {
		return st.Offset, err
	}
	if st.Offset > 0 {
		httpReq.Header.Set("Range", "bytes="+strconv.FormatInt(st.Offset, 10)+"-")
		if st.ETag != "" {
			httpReq.Header.Set("If-Range", st.ETag)
		}
	} else if st.ETag != "" {
		httpReq.Header.Set("If-Match", st.ETag)
	}
	resp, err := d.HTTP.Do(httpReq)
	if err != nil {
		saveState(req.Destination, *st)
		return st.Offset, err
	}
	defer func() { _ = resp.Body.Close() }()

	switch {
	case resp.StatusCode == http.StatusRequestedRangeNotSatisfiable:
		if st.Total > 0 && st.Offset == st.Total {
			return st.Offset, nil
		}
		st.Offset = 0
		_ = os.Truncate(req.Destination, 0)
		saveState(req.Destination, *st)
		return 0, errRangeReset
	case resp.StatusCode == http.StatusOK:
		// A full body after partial progress: discard the stale prefix.
		if st.Offset > 0 {
			st.Offset = 0
			_ = os.Truncate(req.Destination, 0)
		}
		if st.Total == 0 {
			st.Total = resp.ContentLength
		}
	case resp.StatusCode == http.StatusPartialContent:
		if st.Total == 0 {
			if total := parseContentRangeTotal(resp.Header.Get("Content-Range")); total > 0 {
				st.Total = total
			}
		}
	case resp.StatusCode >= 500 || resp.StatusCode == http.StatusTooManyRequests:
		saveState(req.Destination, *st)
		return st.Offset, &httpStatusError{status: resp.StatusCode}
	default:
		return st.Offset, &httpStatusError{status: resp.StatusCode}
	}

	f, err := os.OpenFile(req.Destination, os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return st.Offset, err
	}
	defer func() { _ = f.Close() }()
	if st.Total > 0 {
		if info, ierr := f.Stat(); ierr == nil && info.Size() > st.Total {
			_ = f.Truncate(st.Total)
		}
	}
	if _, err := f.Seek(st.Offset, io.SeekStart); err != nil {
		return st.Offset, err
	}

	buf := make([]byte, 64*1024)
	lastSave := time.Now()
	written := st.Offset
	for {
		if err := rep.WaitIfPaused(ctx); err != nil {
			saveState(req.Destination, *st)
			return written, err
		}
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if _, werr := f.Write(buf[:n]); werr != nil {
				saveState(req.Destination, *st)
				return written, werr
			}
			written += int64(n)
			st.Offset = written
			rep.ReportBytes(written, st.Total)
			if time.Since(lastSave) >= time.Second || written%(8<<20) < int64(n) {
				saveState(req.Destination, *st)
				lastSave = time.Now()
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			saveState(req.Destination, *st)
			return written, rerr
		}
	}
	if err := f.Sync(); err != nil {
		return written, err
	}
	if st.Total > 0 && written != st.Total {
		// Preallocated/partial file size is not proof of a complete body.
		st.Offset = 0
		_ = os.Truncate(req.Destination, 0)
		saveState(req.Destination, *st)
		return written, fmt.Errorf("%w: got %d of %d", errShortBody, written, st.Total)
	}
	_ = os.Remove(statePath(req.Destination))
	if st.Total > 0 {
		rep.ReportBytes(st.Total, st.Total)
	} else {
		rep.Report(1, "downloaded")
	}
	return written, nil
}

type headMeta struct {
	total        int64
	etag         string
	acceptRanges bool
}

func (d *Downloader) head(ctx context.Context, rawURL string) (headMeta, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, rawURL, nil)
	if err != nil {
		return headMeta{}, err
	}
	resp, err := d.HTTP.Do(req)
	if err != nil {
		return headMeta{}, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return headMeta{}, fmt.Errorf("download: HEAD HTTP %d", resp.StatusCode)
	}
	return headMeta{
		total:        resp.ContentLength,
		etag:         resp.Header.Get("ETag"),
		acceptRanges: strings.Contains(strings.ToLower(resp.Header.Get("Accept-Ranges")), "bytes"),
	}, nil
}

type httpStatusError struct{ status int }

func (e *httpStatusError) Error() string { return fmt.Sprintf("download: HTTP %d", e.status) }

func retryable(err error) bool {
	var se *httpStatusError
	if errors.As(err, &se) {
		return se.status >= 500 || se.status == http.StatusTooManyRequests
	}
	if errors.Is(err, errShortBody) || errors.Is(err, errRangeReset) {
		return true
	}
	var ue *url.Error
	if errors.As(err, &ue) {
		return true
	}
	return errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, io.EOF)
}

func parseContentRangeTotal(v string) int64 {
	// bytes 123-456/789
	if i := strings.LastIndexByte(v, '/'); i >= 0 {
		n, _ := strconv.ParseInt(strings.TrimSpace(v[i+1:]), 10, 64)
		return n
	}
	return 0
}

func backoff(base time.Duration, attempt int) time.Duration {
	if base <= 0 {
		return 0
	}
	delay := base
	for i := 1; i < attempt; i++ {
		delay *= 2
	}
	if delay > 30*time.Second {
		delay = 30 * time.Second
	}
	jitter := time.Duration(rand.Int64N(int64(delay/2 + 1)))
	return delay + jitter
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return nil
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// compile-time proof the jobs context satisfies Reporter.
var _ Reporter = (*jobs.RunContext)(nil)
