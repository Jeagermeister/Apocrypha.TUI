// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

// Package shell is the TUI chrome and navigation layer (Plan 03 task 2.2;
// Plan 02 §4: "Shell = screen stack + persistent chrome"). It owns the screen
// stack, the keymap + command bar, the status line, the in-app event bus, and
// the two modal primitives (dialog + overlay host, D-UI-2) — everything except
// the screens themselves (2.4) and the theme/paint pass.
//
// It is the only package besides widgets/screens below the internal/ui
// boundary that touches Bubble Tea.
package shell

import (
	"sync"
	"time"
)

// Level classifies an event for the message log and toasts.
type Level int

// Event levels, ordered by increasing severity.
const (
	LevelInfo Level = iota
	LevelSuccess
	LevelWarn
	LevelError
)

// Event is one message on the bus — the Go analog of the C# CliMessages /
// OAuthMessages feeds (Plan 02 §4).
type Event struct {
	Kind  string // e.g. "sync", "download", "auth", "ui"
	Level Level
	Text  string
	At    time.Time
}

// Bus is the in-app event hub. Publish never blocks the publisher: a
// subscriber whose buffer is full loses its oldest buffered event (the log is a
// convenience feed, not a durable queue). Subscribers are removed by the
// returned cancel func; channels are never closed, so a late Publish can never
// panic on a cancelled subscriber.
type Bus struct {
	mu   sync.Mutex
	subs map[int]chan Event
	next int
	cap  int
	Drop int // total events dropped across all subscribers (diagnostic)
}

// NewBus builds a bus whose per-subscriber buffers hold capacity events
// (default 256).
func NewBus(capacity int) *Bus {
	if capacity <= 0 {
		capacity = 256
	}
	return &Bus{subs: map[int]chan Event{}, cap: capacity}
}

// Subscribe registers a subscriber and returns its channel plus the cancel
// func that removes it.
func (b *Bus) Subscribe() (chan Event, func()) {
	b.mu.Lock()
	id := b.next
	b.next++
	ch := make(chan Event, b.cap)
	b.subs[id] = ch
	b.mu.Unlock()
	return ch, func() {
		b.mu.Lock()
		delete(b.subs, id)
		b.mu.Unlock()
	}
}

// Publish delivers e to every subscriber without blocking.
func (b *Bus) Publish(e Event) {
	if e.At.IsZero() {
		e.At = time.Now()
	}
	b.mu.Lock()
	subs := make([]chan Event, 0, len(b.subs))
	for _, ch := range b.subs {
		subs = append(subs, ch)
	}
	dropped := 0
	for _, ch := range subs {
		evicted, delivered := sendEvict(ch, e)
		if evicted {
			dropped++
		}
		if !delivered {
			dropped++
		}
	}
	if dropped > 0 {
		b.Drop += dropped
	}
	b.mu.Unlock()
}

// sendEvict tries a non-blocking send; on a full buffer it evicts the oldest
// event and retries once. Reports whether an event was evicted and whether e
// landed.
func sendEvict(ch chan Event, e Event) (evicted, delivered bool) {
	select {
	case ch <- e:
		return false, true
	default:
	}
	select { // drop oldest
	case <-ch:
		evicted = true
	default:
	}
	select {
	case ch <- e:
		return evicted, true
	default:
		return evicted, false
	}
}
