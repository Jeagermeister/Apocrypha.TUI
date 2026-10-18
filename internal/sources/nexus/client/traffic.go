// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package client

import (
	"net/http"
	"net/url"
	"strings"
	"sync"
)

// LowBudgetThreshold mirrors HttpTrafficMonitor.cs (25 remaining).
const LowBudgetThreshold = 25

// Traffic is the per-process HTTP/rate-budget monitor. Counting is
// low-cardinality: numeric ids and hashes collapse into placeholders, so a
// storm of download-link calls shows up as one endpoint.
type Traffic struct {
	mu       sync.Mutex
	total    int64
	counts   map[string]int64
	meta     Metadata
	seen     bool
	lowWarn  bool
	rateWarn bool

	// OnLowBudget fires once per drop below LowBudgetThreshold.
	OnLowBudget func(Metadata)
	// OnRateLimited fires once per 429 storm.
	OnRateLimited func(endpoint string, meta Metadata)
}

// NewTraffic returns an empty monitor.
func NewTraffic() *Traffic { return &Traffic{counts: map[string]int64{}} }

// Snapshot is a point-in-time monitor view (TUI status line/tests).
type Snapshot struct {
	Total           int64
	Counts          map[string]int64
	DailyLimit      int
	DailyRemaining  int
	HourlyLimit     int
	HourlyRemaining int
	Seen            bool
}

// Record accounts one request/response.
func (t *Traffic) Record(endpoint string, meta Metadata, status int) {
	if t == nil {
		return
	}
	t.mu.Lock()
	t.total++
	if endpoint == "" {
		endpoint = "(unknown)"
	}
	t.counts[endpoint]++
	if meta.Seen {
		t.meta = meta
		t.seen = true
	}
	low := t.meta.Seen && ((t.meta.HourlyRemaining >= 0 && t.meta.HourlyRemaining < LowBudgetThreshold) ||
		(t.meta.DailyRemaining >= 0 && t.meta.DailyRemaining < LowBudgetThreshold))
	fireLow := false
	if low {
		if !t.lowWarn {
			t.lowWarn = true
			fireLow = true
		}
	} else {
		t.lowWarn = false
	}
	fire429 := false
	if status == http.StatusTooManyRequests {
		if !t.rateWarn {
			t.rateWarn = true
			fire429 = true
		}
	} else {
		t.rateWarn = false
	}
	lowFn, rateFn := t.OnLowBudget, t.OnRateLimited
	cur := t.meta
	t.mu.Unlock()

	if fireLow && lowFn != nil {
		lowFn(cur)
	}
	if fire429 && rateFn != nil {
		rateFn(endpoint, cur)
	}
}

// Snapshot returns the current counters/budget.
func (t *Traffic) Snapshot() Snapshot {
	if t == nil {
		return Snapshot{}
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	out := Snapshot{
		Total: t.total, Counts: make(map[string]int64, len(t.counts)),
		DailyLimit: t.meta.DailyLimit, DailyRemaining: t.meta.DailyRemaining,
		HourlyLimit: t.meta.HourlyLimit, HourlyRemaining: t.meta.HourlyRemaining,
		Seen: t.seen,
	}
	for k, v := range t.counts {
		out.Counts[k] = v
	}
	return out
}

// ClassifyEndpoint reduces a URL to host/path-template (numeric ids, GUIDs and
// long hex hashes become placeholders).
func ClassifyEndpoint(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return "(no-uri)"
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	for i, p := range parts {
		parts[i] = classifySegment(p)
	}
	return u.Host + "/" + strings.Join(parts, "/")
}

func classifySegment(seg string) string {
	suffix := ""
	base := seg
	if strings.HasSuffix(strings.ToLower(base), ".json") {
		base, suffix = base[:len(base)-5], ".json"
	}
	if base != "" && allDigits(base) {
		return "{id}" + suffix
	}
	if len(base) >= 32 && allHex(base) {
		return "{hash}" + suffix
	}
	if isUUID(base) {
		return "{guid}" + suffix
	}
	return seg
}

func allDigits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return s != ""
}

func allHex(s string) bool {
	for _, r := range s {
		if !isHexRune(r) {
			return false
		}
	}
	return s != ""
}

func isHexRune(r rune) bool {
	return (r >= '0' && r <= '9') || (r >= 'a' && r <= 'f') || (r >= 'A' && r <= 'F')
}

func isUUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i, r := range s {
		if i == 8 || i == 13 || i == 18 || i == 23 {
			if r != '-' {
				return false
			}
			continue
		}
		if !isHexRune(r) {
			return false
		}
	}
	return true
}
