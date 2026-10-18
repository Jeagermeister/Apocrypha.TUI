// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

// Package instance implements the single-instance contract (D11): a flock on
// a runtime lockfile plus a Unix socket that carries protocol links (nxm://,
// ror2mm://) from a second invocation to the running TUI. There is no daemon:
// the TUI process is the instance, and the OS releases the lock when it exits.
package instance

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"syscall"
	"time"
)

// ErrAlreadyRunning means another process holds the instance lock.
var ErrAlreadyRunning = errors.New("instance: another Apocrypha instance is already running")

// Message is the JSON payload a second invocation sends to the instance.
type Message struct {
	Args []string `json:"args"`
	PID  int      `json:"pid"`
	Cwd  string   `json:"cwd,omitempty"`
}

// Ack is the instance's response to a Message.
type Ack struct {
	OK    bool   `json:"ok"`
	Error string `json:"error,omitempty"`
}

// Options locates the runtime directory. Zero values resolve from the
// environment (XDG_RUNTIME_DIR, falling back to a per-uid temp dir).
type Options struct {
	RuntimeDir string
}

// DefaultOptions resolves the runtime directory from the environment.
func DefaultOptions() Options {
	if d := os.Getenv("XDG_RUNTIME_DIR"); d != "" {
		return Options{RuntimeDir: filepath.Join(d, "apocrypha")}
	}
	return Options{RuntimeDir: filepath.Join(os.TempDir(), "apocrypha-"+strconv.Itoa(os.Getuid()))}
}

// Instance is the acquired singleton: the lock, the socket listener, and the
// message feed consumed by the TUI.
type Instance struct {
	sockPath string
	lock     *os.File
	ln       net.Listener
	messages chan []string
	done     chan struct{}
	once     sync.Once
}

// Acquire takes the instance lock and starts the socket listener. It returns
// ErrAlreadyRunning (wrapped) when another process owns the lock.
func Acquire(opts Options) (*Instance, error) {
	dir, sockPath, err := resolve(opts)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("instance: create runtime dir: %w", err)
	}
	lockPath := filepath.Join(dir, "instance.lock")
	lock, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("instance: open lock: %w", err)
	}
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = lock.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, fmt.Errorf("%w (%s)", ErrAlreadyRunning, lockPath)
		}
		return nil, fmt.Errorf("instance: flock %s: %w", lockPath, err)
	}
	// Record the owner for diagnostics; the lock itself is authoritative.
	_ = lock.Truncate(0)
	_, _ = lock.WriteAt([]byte(strconv.Itoa(os.Getpid())+"\n"), 0)

	// We own the lock: any existing socket is stale (a crashed process).
	_ = os.Remove(sockPath)
	ln, err := net.Listen("unix", sockPath)
	if err != nil {
		releaseLock(lock)
		return nil, fmt.Errorf("instance: listen %s: %w", sockPath, err)
	}
	if err := os.Chmod(sockPath, 0o600); err != nil {
		_ = ln.Close()
		_ = os.Remove(sockPath)
		releaseLock(lock)
		return nil, fmt.Errorf("instance: chmod socket: %w", err)
	}

	i := &Instance{
		sockPath: sockPath,
		lock:     lock, ln: ln,
		messages: make(chan []string, 8),
		done:     make(chan struct{}),
	}
	go i.accept()
	return i, nil
}

func resolve(opts Options) (dir, sockPath string, err error) {
	if opts.RuntimeDir == "" {
		opts = DefaultOptions()
	}
	dir = opts.RuntimeDir
	sockPath = filepath.Join(dir, "apocrypha.sock")
	// AF_UNIX paths are ~108 bytes; fall back to a short per-uid temp dir.
	if len(sockPath) > 100 {
		dir = filepath.Join(os.TempDir(), "apocrypha-"+strconv.Itoa(os.Getuid()))
		sockPath = filepath.Join(dir, "apocrypha.sock")
	}
	return dir, sockPath, nil
}

// SocketPath returns the socket a forwarder must dial.
func (i *Instance) SocketPath() string { return i.sockPath }

// Messages is the protocol-link feed. It is never closed; wait for the TUI
// context instead.
func (i *Instance) Messages() <-chan []string { return i.messages }

func (i *Instance) accept() {
	for {
		conn, err := i.ln.Accept()
		if err != nil {
			select {
			case <-i.done:
				return
			default:
				continue // transient accept error
			}
		}
		go i.handle(conn)
	}
}

func (i *Instance) handle(conn net.Conn) {
	defer func() { _ = conn.Close() }()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	var m Message
	if err := json.NewDecoder(conn).Decode(&m); err != nil {
		_ = json.NewEncoder(conn).Encode(Ack{Error: "bad message: " + err.Error()})
		return
	}
	if len(m.Args) == 0 {
		_ = json.NewEncoder(conn).Encode(Ack{Error: "empty args"})
		return
	}
	select {
	case i.messages <- m.Args:
		_ = json.NewEncoder(conn).Encode(Ack{OK: true})
	case <-i.done:
		_ = json.NewEncoder(conn).Encode(Ack{Error: "instance shutting down"})
	case <-time.After(2 * time.Second):
		_ = json.NewEncoder(conn).Encode(Ack{Error: "instance busy"})
	}
}

// Forward hands args to the running instance. It returns ErrAlreadyRunning
// when no socket is accepting.
func Forward(opts Options, args []string) error {
	_, sockPath, err := resolve(opts)
	if err != nil {
		return err
	}
	conn, err := net.DialTimeout("unix", sockPath, 2*time.Second)
	if err != nil {
		return fmt.Errorf("%w: cannot reach %s: %v", ErrAlreadyRunning, sockPath, err)
	}
	defer func() { _ = conn.Close() }()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	cwd, _ := os.Getwd()
	if err := json.NewEncoder(conn).Encode(Message{Args: args, PID: os.Getpid(), Cwd: cwd}); err != nil {
		return fmt.Errorf("instance: send: %w", err)
	}
	var ack Ack
	if err := json.NewDecoder(conn).Decode(&ack); err != nil {
		return fmt.Errorf("instance: read ack: %w", err)
	}
	if !ack.OK {
		return fmt.Errorf("instance: instance refused the handoff: %s", ack.Error)
	}
	return nil
}

// Close stops the listener, removes the socket, and releases the lock. It is
// idempotent.
func (i *Instance) Close() error {
	var err error
	i.once.Do(func() {
		close(i.done)
		if i.ln != nil {
			_ = i.ln.Close()
		}
		_ = os.Remove(i.sockPath)
		if i.lock != nil {
			releaseLock(i.lock)
		}
	})
	return err
}

func releaseLock(f *os.File) {
	_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
	_ = f.Close()
}
