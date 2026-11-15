// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package app

// Pre-install triage (backlog 3.9): an advisory report rendered before the
// install confirm. Warn, never block — obsolete formats already refuse at
// install time (D45) and everything here is context for the user's decision.
// The "proven on this box" compiler range derives live from the MBINCompiler
// headers of items already installed in the target loadout.

import (
	"context"
	"fmt"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/domain/library"
)

// FormatStat is one extension's footprint in an item's files.
type FormatStat struct {
	Ext   string `json:"ext"`
	Count int    `json:"count"`
	Bytes int64  `json:"bytes"`
}

// TriageReport is the pre-install advisory for one library item (3.9):
// format mix, the item's MBINCompiler header range, the range proven working
// on this box, and drift warnings. Advisory only.
type TriageReport struct {
	Formats     []FormatStat `json:"formats"` // sorted by bytes desc
	CompilerMin string       `json:"compiler_min,omitempty"`
	CompilerMax string       `json:"compiler_max,omitempty"`
	ProvenMin   string       `json:"proven_min,omitempty"`
	ProvenMax   string       `json:"proven_max,omitempty"`
	Warnings    []string     `json:"warnings,omitempty"`
}

// compilerRE matches the EXML header comment written by MBINCompiler
// (`MBINCompiler version (7.14.0.1)`).
var compilerRE = regexp.MustCompile(`MBINCompiler version \(+([0-9]+(?:\.[0-9]+){0,3})\)`)

// TriageItem builds the pre-install advisory for one item (backlog 3.9).
// It never fails the install path: callers show the report and proceed.
func (s *Services) TriageItem(ctx context.Context, loadoutID, itemID int64) (TriageReport, error) {
	root, err := s.Library.Tree(ctx, itemID)
	if err != nil {
		return TriageReport{}, err
	}
	var rep TriageReport
	stats := map[string]*FormatStat{}
	var exmls []library.File
	walkFiles(root, func(f library.File) {
		ext := strings.ToLower(path.Ext(f.Path))
		if ext == "" {
			ext = "(none)"
		}
		st := stats[ext]
		if st == nil {
			st = &FormatStat{Ext: ext}
			stats[ext] = st
		}
		st.Count++
		st.Bytes += f.Size
		if ext == ".exml" {
			exmls = append(exmls, f)
		}
	})
	for _, st := range stats {
		rep.Formats = append(rep.Formats, *st)
	}
	sort.Slice(rep.Formats, func(i, j int) bool {
		if rep.Formats[i].Bytes != rep.Formats[j].Bytes {
			return rep.Formats[i].Bytes > rep.Formats[j].Bytes
		}
		return rep.Formats[i].Ext < rep.Formats[j].Ext
	})
	rep.CompilerMin, rep.CompilerMax = s.compilerRange(ctx, exmls)
	rep.ProvenMin, rep.ProvenMax = s.provenRange(ctx, loadoutID, itemID)
	rep.Warnings = triageWarnings(rep)
	return rep, nil
}

// Lines renders the report for the install-confirm dialog and CLI output.
func (r TriageReport) Lines() []string {
	if len(r.Formats) == 0 {
		return nil
	}
	mix := make([]string, 0, len(r.Formats))
	for _, f := range r.Formats {
		mix = append(mix, fmt.Sprintf("%s ×%d (%s)", f.Ext, f.Count, humanBytes(f.Bytes)))
	}
	out := []string{"triage: " + strings.Join(mix, ", ")}
	if r.CompilerMin != "" {
		out = append(out, "compiler headers: "+versionSpan(r.CompilerMin, r.CompilerMax))
	} else {
		out = append(out, "compiler headers: none")
	}
	if r.ProvenMin != "" {
		out = append(out, "proven on this box: "+versionSpan(r.ProvenMin, r.ProvenMax))
	}
	return append(out, r.Warnings...)
}

// walkFiles visits every file node of an item tree (nested archives are
// files, not walked — same rule as the installer).
func walkFiles(n *library.TreeNode, fn func(library.File)) {
	for _, c := range n.Children {
		if c.File != nil {
			fn(*c.File)
			continue
		}
		walkFiles(c, fn)
	}
}

// compilerRange scans EXML files for MBINCompiler header versions and
// returns the min/max as written. Read failures degrade to "no header"
// (advisory data), logged for visibility.
func (s *Services) compilerRange(ctx context.Context, files []library.File) (string, string) {
	var lo, hi ver
	var loS, hiS string
	for _, f := range files {
		body, err := s.fomodReadFile(ctx, f)
		if err != nil {
			s.app.Logger.Warn("triage: read exml", "path", f.Path, "err", err)
			continue
		}
		m := compilerRE.FindSubmatch(body)
		if m == nil {
			continue
		}
		vs := string(m[1])
		v := parseVer(vs)
		if loS == "" || v.less(lo) {
			lo, loS = v, vs
		}
		if hiS == "" || hi.less(v) {
			hi, hiS = v, vs
		}
	}
	return loS, hiS
}

// provenRange derives the compiler range proven working on this box from the
// items already installed in the target loadout (excluding the triaged item).
func (s *Services) provenRange(ctx context.Context, loadoutID, skipItemID int64) (string, string) {
	items, err := s.Library.List(ctx)
	if err != nil {
		s.app.Logger.Warn("triage: list library", "err", err)
		return "", ""
	}
	ids := make([]int64, 0, len(items))
	for _, it := range items {
		if it.ID != skipItemID {
			ids = append(ids, it.ID)
		}
	}
	usages, err := s.Library.Usages(ctx, ids)
	if err != nil {
		s.app.Logger.Warn("triage: list usages", "err", err)
		return "", ""
	}
	seen := map[int64]bool{}
	var exmls []library.File
	for _, u := range usages {
		if u.LoadoutID != loadoutID || seen[u.ItemID] {
			continue
		}
		seen[u.ItemID] = true
		root, err := s.Library.Tree(ctx, u.ItemID)
		if err != nil {
			s.app.Logger.Warn("triage: proven tree", "item", u.ItemID, "err", err)
			continue
		}
		walkFiles(root, func(f library.File) {
			if strings.EqualFold(path.Ext(f.Path), ".exml") {
				exmls = append(exmls, f)
			}
		})
	}
	return s.compilerRange(ctx, exmls)
}

// triageWarnings turns the measured facts into advisory drift signals.
func triageWarnings(r TriageReport) []string {
	fmtOf := func(ext string) *FormatStat {
		for i := range r.Formats {
			if r.Formats[i].Ext == ext {
				return &r.Formats[i]
			}
		}
		return nil
	}
	var out []string
	if m := fmtOf(".mbin"); m != nil {
		out = append(out, fmt.Sprintf("! %d pre-compiled .MBIN (%s) carry no readable compiler header — drift vs your build can hard-fail", m.Count, humanBytes(m.Bytes)))
	}
	if ex := fmtOf(".exml"); ex != nil && r.CompilerMin == "" {
		out = append(out, fmt.Sprintf("! %d .EXML files carry no MBINCompiler header", ex.Count))
	}
	if r.CompilerMin != "" && r.ProvenMin != "" {
		itemLo, itemHi := parseVer(r.CompilerMin), parseVer(r.CompilerMax)
		provLo, provHi := parseVer(r.ProvenMin), parseVer(r.ProvenMax)
		itemSpan := versionSpan(r.CompilerMin, r.CompilerMax)
		provSpan := versionSpan(r.ProvenMin, r.ProvenMax)
		switch {
		case itemHi.less(provLo):
			out = append(out, fmt.Sprintf("! compiler headers %s predate the %s range proven working on this box — format drift risk", itemSpan, provSpan))
		case provHi.less(itemLo):
			out = append(out, fmt.Sprintf("! compiler headers %s are newer than the %s range proven working on this box", itemSpan, provSpan))
		}
	}
	return out
}

// versionSpan renders "X" or "X–Y" when the range has width.
func versionSpan(lo, hi string) string {
	if hi != lo {
		return lo + "–" + hi
	}
	return lo
}

// ver is a dotted version as up to four numeric components.
type ver [4]int

// less reports whether v sorts before o component-wise.
func (v ver) less(o ver) bool {
	for i := range v {
		if v[i] != o[i] {
			return v[i] < o[i]
		}
	}
	return false
}

func parseVer(s string) ver {
	var v ver
	for i, p := range strings.SplitN(s, ".", 4) {
		n, err := strconv.Atoi(p)
		if err != nil {
			continue
		}
		v[i] = n
	}
	return v
}
