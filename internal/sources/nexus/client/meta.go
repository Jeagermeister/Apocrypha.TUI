// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package client

import (
	"net/http"
	"strconv"
	"strings"
	"time"
)

// ParseMetadata extracts the Nexus rate-budget headers (ResponseMetadata.cs).
func ParseMetadata(h http.Header) Metadata {
	m := Metadata{DailyRemaining: -1, HourlyRemaining: -1}
	parseInt := func(name string) int {
		if v := strings.TrimSpace(h.Get(name)); v != "" {
			if n, err := strconv.Atoi(v); err == nil {
				m.Seen = true
				return n
			}
		}
		return 0
	}
	parseTime := func(name string) time.Time {
		v := strings.TrimSpace(h.Get(name))
		if v == "" {
			return time.Time{}
		}
		m.Seen = true
		for _, layout := range []string{time.RFC3339, time.RFC1123, time.RFC1123Z, http.TimeFormat} {
			if t, err := time.Parse(layout, v); err == nil {
				return t
			}
		}
		return time.Time{}
	}
	m.DailyLimit = parseInt("x-rl-daily-limit")
	if h.Get("x-rl-daily-remaining") != "" {
		m.DailyRemaining = parseInt("x-rl-daily-remaining")
	}
	m.DailyReset = parseTime("x-rl-daily-reset")
	m.HourlyLimit = parseInt("x-rl-hourly-limit")
	if h.Get("x-rl-hourly-remaining") != "" {
		m.HourlyRemaining = parseInt("x-rl-hourly-remaining")
	}
	m.HourlyReset = parseTime("x-rl-hourly-reset")
	if v := strings.TrimSpace(h.Get("x-runtime")); v != "" {
		m.Seen = true
		m.Runtime, _ = strconv.ParseFloat(v, 64)
	}
	return m
}
