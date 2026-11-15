// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

// Package diagnosis holds the diagnostic model (wireframe 11): severity-
// classified entries with a plaintext detail body, the report container the
// TUI screen renders, and the filter/count/sort rules shared by every emitter.
//
// Emitters live with the layer that owns the facts (app/diagnostics.go for
// storage/database/installation/loadout/Nexus checks; game packages add their
// own later — Plan 02 §1's IDiagnosticManager analog). This package stays free
// of I/O so screens and tests can build reports directly.
package diagnosis

import (
	"sort"
	"time"
)

// Severity is the wireframe's `✗ error` / `! warn` / `· info` classification.
type Severity int

// Severities, worst first (the sort and filter order).
const (
	Error Severity = iota
	Warn
	Info
)

// String is the lowercase name used in JSON/filters/detail headers.
func (s Severity) String() string {
	switch s {
	case Error:
		return "error"
	case Warn:
		return "warn"
	default:
		return "info"
	}
}

// Label is the 8-cell severity cell text (`✗ error`, `! warn`, `· info`).
func (s Severity) Label() string {
	switch s {
	case Error:
		return "✗ error"
	case Warn:
		return "! warn"
	default:
		return "· info"
	}
}

// Diagnostic is one health-report entry.
type Diagnostic struct {
	Severity Severity
	// Title is the one-line summary; Detail is plaintext (multi-line prose +
	// indented file lists), rendered verbatim in the detail dialog.
	Title  string
	Source string
	Detail string
	// ID is the template identity ("{Source}: {Number}" — DiagnosticId.cs:38)
	// for template-based entries (backlog 4.5); system emitters leave it
	// empty.
	ID string
}

// Filter cycles the visible severities (wireframe: all ▸ error ▸ warn ▸ info).
type Filter int

// Filter values.
const (
	FilterAll Filter = iota
	FilterError
	FilterWarn
	FilterInfo
)

// String is the options-line value.
func (f Filter) String() string {
	switch f {
	case FilterError:
		return "error"
	case FilterWarn:
		return "warn"
	case FilterInfo:
		return "info"
	default:
		return "all"
	}
}

// Next cycles all → error → warn → info → all.
func (f Filter) Next() Filter { return (f + 1) % 4 }

// Matches reports whether a severity passes the filter.
func (f Filter) Matches(s Severity) bool {
	switch f {
	case FilterError:
		return s == Error
	case FilterWarn:
		return s == Warn
	case FilterInfo:
		return s == Info
	default:
		return true
	}
}

// Report is one completed health check.
type Report struct {
	Entries     []Diagnostic
	GeneratedAt time.Time
	Duration    time.Duration
}

// Counts returns the severity totals across ALL entries (the title meta is
// filter-independent — wireframe 11).
func (r Report) Counts() (errors, warnings, infos int) {
	for _, d := range r.Entries {
		switch d.Severity {
		case Error:
			errors++
		case Warn:
			warnings++
		default:
			infos++
		}
	}
	return errors, warnings, infos
}

// Visible returns the entries passing the filter, preserving order.
func (r Report) Visible(f Filter) []Diagnostic {
	out := make([]Diagnostic, 0, len(r.Entries))
	for _, d := range r.Entries {
		if f.Matches(d.Severity) {
			out = append(out, d)
		}
	}
	return out
}

// Sort orders entries worst-first, then by source and title for stable output.
func Sort(entries []Diagnostic) {
	sort.SliceStable(entries, func(i, j int) bool {
		a, b := entries[i], entries[j]
		if a.Severity != b.Severity {
			return a.Severity < b.Severity
		}
		if a.Source != b.Source {
			return a.Source < b.Source
		}
		return a.Title < b.Title
	})
}
