// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package download

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/jobs"
)

func serveContent(t *testing.T, body string) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var gets atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("ETag", `"v1"`)
		w.Header().Set("Accept-Ranges", "bytes")
		if r.Method == http.MethodHead {
			w.Header().Set("Content-Length", strconv.Itoa(len(body)))
			return
		}
		gets.Add(1)
		start := int64(0)
		if h := r.Header.Get("Range"); strings.HasPrefix(h, "bytes=") {
			start, _ = strconv.ParseInt(strings.TrimSuffix(strings.TrimPrefix(h, "bytes="), "-"), 10, 64)
			if start > 0 {
				w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, len(body)-1, len(body)))
				w.Header().Set("Content-Length", strconv.Itoa(len(body)-int(start)))
				w.WriteHeader(http.StatusPartialContent)
				_, _ = w.Write([]byte(body[start:]))
				return
			}
		}
		w.Header().Set("Content-Length", strconv.Itoa(len(body)))
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv, &gets
}

func TestFullDownload(t *testing.T) {
	srv, _ := serveContent(t, "hello download")
	dest := filepath.Join(t.TempDir(), "file.bin")
	res, err := NewDownloader(srv.Client()).Download(context.Background(),
		Request{URL: srv.URL + "/file", Destination: dest}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Bytes != 14 || res.Resumed {
		t.Fatalf("result = %+v", res)
	}
	got, _ := os.ReadFile(dest)
	if string(got) != "hello download" {
		t.Fatalf("content = %q", got)
	}
	if _, err := os.Stat(statePath(dest)); !os.IsNotExist(err) {
		t.Fatal("state file survived a complete download")
	}
}

func TestRangeResume(t *testing.T) {
	body := "0123456789abcdefghij"
	srv, _ := serveContent(t, body)
	dest := filepath.Join(t.TempDir(), "file.bin")
	if err := os.WriteFile(dest, []byte(body[:8]), 0o600); err != nil {
		t.Fatal(err)
	}
	saveState(dest, diskState{URL: srv.URL + "/file", ETag: `"v1"`, Total: int64(len(body)), Offset: 8, AcceptRanges: true})
	res, err := NewDownloader(srv.Client()).Download(context.Background(),
		Request{URL: srv.URL + "/file", Destination: dest}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Resumed {
		t.Fatalf("result = %+v, want resumed", res)
	}
	got, _ := os.ReadFile(dest)
	if string(got) != body {
		t.Fatalf("content = %q, want %q", got, body)
	}
}

func Test200AfterPartialResets(t *testing.T) {
	body := "fresh-full-body"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodHead {
			w.Header().Set("Content-Length", strconv.Itoa(len(body)))
			return
		}
		// Deliberately ignore Range and return the whole body with 200.
		w.Header().Set("Content-Length", strconv.Itoa(len(body)))
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()
	dest := filepath.Join(t.TempDir(), "file.bin")
	if err := os.WriteFile(dest, []byte("stale-prefix"), 0o600); err != nil {
		t.Fatal(err)
	}
	saveState(dest, diskState{URL: srv.URL + "/file", Offset: 5, Total: 20, AcceptRanges: true})
	_, err := NewDownloader(srv.Client()).Download(context.Background(),
		Request{URL: srv.URL + "/file", Destination: dest}, nil)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(dest)
	if string(got) != body {
		t.Fatalf("content = %q, want %q (stale prefix survived)", got, body)
	}
}

func TestShortBodyRetries(t *testing.T) {
	body := "complete-body"
	var gets atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodHead {
			w.Header().Set("Content-Length", strconv.Itoa(len(body)))
			w.Header().Set("Accept-Ranges", "bytes")
			return
		}
		n := gets.Add(1)
		w.Header().Set("Content-Length", strconv.Itoa(len(body)))
		if n == 1 {
			_, _ = w.Write([]byte(body[:4])) // short body
			return
		}
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()
	dest := filepath.Join(t.TempDir(), "file.bin")
	d := NewDownloader(srv.Client())
	d.RetryDelay = time.Millisecond
	d.MaxRetries = 2
	res, err := d.Download(context.Background(), Request{URL: srv.URL + "/file", Destination: dest}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Retries == 0 {
		t.Fatalf("result = %+v, want a retry", res)
	}
	got, _ := os.ReadFile(dest)
	if string(got) != body {
		t.Fatalf("content = %q, want %q", got, body)
	}
}

func TestManagerTracksCompleted(t *testing.T) {
	srv, _ := serveContent(t, "manager-body")
	m := NewManager(jobs.New())
	defer m.Close()
	h := m.Start(Request{URL: srv.URL + "/file", Destination: filepath.Join(t.TempDir(), "file.bin"), Name: "Manager file", Game: "Test Game"})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := h.Wait(ctx); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for {
		rows := m.List()
		if len(rows) == 1 && rows[0].Status == "completed" {
			if rows[0].Name != "Manager file" || rows[0].Progress != 1 {
				t.Fatalf("row = %+v", rows[0])
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("rows = %+v", rows)
		}
		time.Sleep(10 * time.Millisecond)
	}
	if games := m.Games(); len(games) != 1 || games[0] != "Test Game" {
		t.Fatalf("games = %v", games)
	}
}
