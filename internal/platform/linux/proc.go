// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package linux

import (
	"os"
	"path/filepath"
	"strconv"
)

// Proc is one running process, as far as launch tracking cares.
type Proc struct {
	PID  int
	Name string // /proc/<pid>/comm — kernel-truncated to 15 chars
}

// ListProcs snapshots running processes by reading /proc. Linux-only by
// construction (the package is platform/linux); on a non-Linux host the read
// simply fails and callers treat it as "process not found" (launch tracking
// degrades to fire-and-forget, matching the C# silent-abandon semantics).
func ListProcs() ([]Proc, error) {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil, err
	}
	var out []Proc
	for _, e := range entries {
		pid, err := strconv.Atoi(e.Name())
		if err != nil {
			continue // not a process entry
		}
		name, err := procName(pid)
		if err != nil {
			continue // exited between readdir and read — ignore
		}
		out = append(out, Proc{PID: pid, Name: name})
	}
	return out, nil
}

func procName(pid int) (string, error) {
	b, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "comm"))
	if err != nil {
		return "", err
	}
	return string(trimNL(b)), nil
}

func trimNL(b []byte) []byte {
	for len(b) > 0 && (b[len(b)-1] == '\n' || b[len(b)-1] == '\r') {
		b = b[:len(b)-1]
	}
	return b
}
