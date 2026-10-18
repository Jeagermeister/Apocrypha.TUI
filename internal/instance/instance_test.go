// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package instance

import (
	"errors"
	"os"
	"testing"
	"time"
)

func testOptions(t *testing.T) Options {
	t.Helper()
	return Options{RuntimeDir: t.TempDir()}
}

func TestAcquireIsExclusive(t *testing.T) {
	opts := testOptions(t)
	a, err := Acquire(opts)
	if err != nil {
		t.Fatalf("acquire: %v", err)
	}
	defer func() { _ = a.Close() }()

	if _, err := Acquire(opts); !errors.Is(err, ErrAlreadyRunning) {
		t.Fatalf("second acquire = %v, want ErrAlreadyRunning", err)
	}
}

func TestForwardRoundTrip(t *testing.T) {
	opts := testOptions(t)
	a, err := Acquire(opts)
	if err != nil {
		t.Fatalf("acquire: %v", err)
	}
	defer func() { _ = a.Close() }()

	want := []string{"nxm://no-mans-sky/mods/123/files/456?key=abc"}
	go func() {
		time.Sleep(10 * time.Millisecond)
		_ = Forward(opts, want) // the message assertion below is the real check
	}()

	select {
	case got := <-a.Messages():
		if len(got) != 1 || got[0] != want[0] {
			t.Fatalf("messages = %v, want %v", got, want)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("instance did not receive the handoff")
	}
}

func TestForwardWithoutInstance(t *testing.T) {
	opts := testOptions(t)
	if err := Forward(opts, []string{"nxm://x"}); !errors.Is(err, ErrAlreadyRunning) {
		t.Fatalf("forward without instance = %v, want ErrAlreadyRunning", err)
	}
}

func TestCloseReleasesLock(t *testing.T) {
	opts := testOptions(t)
	a, err := Acquire(opts)
	if err != nil {
		t.Fatalf("acquire: %v", err)
	}
	if err := a.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	if err := a.Close(); err != nil {
		t.Fatalf("second close: %v", err)
	}
	b, err := Acquire(opts)
	if err != nil {
		t.Fatalf("re-acquire after close: %v", err)
	}
	_ = b.Close()
}

func TestStaleSocketIsReplaced(t *testing.T) {
	opts := testOptions(t)
	// A crashed instance leaves a socket file behind; a fresh acquire owns
	// the lock and must replace it.
	a, err := Acquire(opts)
	if err != nil {
		t.Fatalf("acquire: %v", err)
	}
	sock := a.SocketPath()
	_ = a.Close()
	// Recreate a stale file at the same path.
	if err := os.WriteFile(sock, []byte("stale"), 0o600); err != nil {
		t.Fatal(err)
	}
	b, err := Acquire(opts)
	if err != nil {
		t.Fatalf("acquire over stale socket: %v", err)
	}
	_ = b.Close()
}
