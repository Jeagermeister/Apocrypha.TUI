// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package executor

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/store/cas"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/sync/rules"
)

// Layer is a desired-state provenance layer — higher layers win conflicts
// (spec: Synchronizer.sql WinningFiles :88-164, `ORDER BY Layer DESC` :158;
// MAIN:232-294 seeds the tree game-files-first, then SQL layers 1-3).
type Layer int

const (
	// LayerGame — vanilla files recognized by the hashdb (layer 0,
	// MAIN:232-244 "one read path, one truth").
	LayerGame Layer = iota
	// LayerMod — regular loadout items (layer 1; within-layer winner by
	// conflict priority then entity id — WinningLeafLoadoutItem :66-69).
	LayerMod
	// LayerOverrides — the Overrides group: ingested external changes and
	// reified deletes (layer 2, MAIN:988-1068 / :807-853).
	LayerOverrides
	// LayerIntrinsic — game-module intrinsic files like plugins.txt
	// (layer 3, MAIN:294, IntrinsicFiles hook :1575-1578).
	LayerIntrinsic
)

// DesiredFile is one candidate for the desired loadout state. The executor
// resolves winners itself (BuildTree), so callers pass every candidate —
// including losers — exactly as the C# WinningFiles query consumes UNION'd
// layers. Task 1.6 (domain/loadout) produces these from loadout entities;
// scenario tests hand-build them.
type DesiredFile struct {
	// Path is slash-relative to the game root, declared casing.
	Path string
	// Layer places the candidate in the provenance order (higher wins).
	Layer Layer
	// Priority is the conflict priority within LayerMod — HIGHER WINS
	// (spec: ConflictPriority.cs:10-14, Synchronizer.sql:66-69).
	Priority int
	// Seq is a stable entity id (higher wins ties; the C# `item.Id DESC`
	// determinism tiebreak — Synchronizer.sql:66-69).
	Seq int64
	// Hash is the content identity; "" for intrinsics (zero-hash
	// SyncNodePart — MAIN:294) and irrelevant for Deleted entries.
	Hash cas.Hash
	// Size in bytes (Hash != "" only).
	Size int64
	// Deleted marks a reified delete (C# DeletedFile winner →
	// syncTree.Remove, MAIN:279-283): the path gets NO loadout part, so
	// disk/prev parts signature as "loadout no longer wants this".
	Deleted bool
}

// sourceType derives the signature's source-item classification.
func (d DesiredFile) sourceType() rules.SourceItemType {
	switch {
	case d.Deleted:
		return rules.SourceDeleted
	case d.Layer == LayerGame:
		return rules.SourceGame
	case d.Layer == LayerIntrinsic:
		return rules.SourceIntrinsic
	default:
		return rules.SourceLoadout
	}
}

// ScanFile is one side of the observed state (disk scan or applied
// snapshot) — the MergeStates input (MAIN:311-344).
type ScanFile struct {
	Path    string
	Hash    cas.Hash
	Size    int64
	ModTime time.Time
}

// NodePart is one state slot of a sync node (SyncNodePart analog —
// SyncTreeNode.cs:22-59). The empty hash is the C# Hash.Zero: the slot is
// absent (HaveDisk/HavePrevious/HaveLoadout, SyncTreeNode.cs:84-94).
type NodePart struct {
	Hash    cas.Hash
	Size    int64
	ModTime time.Time
}

// Exists reports whether this side has the file (non-zero hash —
// SyncTreeNode.cs:84).
func (p NodePart) Exists() bool { return p.Hash != "" }

// Node is one path's full 3-way merge state (SyncNode analog —
// SyncTreeNode.cs:64-110).
type Node struct {
	// Path is the display path: desired declared casing wins, then
	// applied-snapshot, then disk-actual (first-inserted key of the C#
	// case-insensitive GamePath dictionary).
	Path string
	// DiskPath is the ACTUAL on-disk casing from the scan ("" when the
	// disk part is absent). Disk-reading actions (backup, delete, adapt)
	// must use it — on case-sensitive filesystems the declared casing can
	// differ from reality (the Fallout-4 case-variant class), and C#'s
	// literal ToAbsolutePath is a latent bug there; the scan always knows
	// the truth.
	DiskPath string
	Disk     NodePart
	Prev     NodePart
	// Loadout is the winning desired part; intrinsics keep it absent
	// (zero hash — MAIN:294), which is why ProcessSyncTree feeds
	// loadoutHash only when non-zero (MAIN:449-457).
	Loadout   NodePart
	Source    rules.SourceItemType
	Signature rules.Signature
	Actions   rules.Actions
}

// Tree is the sync tree: one node per case-folded path (C#:
// Dictionary<GamePath, SyncNode> with case-insensitive GamePath keys).
type Tree struct {
	nodes map[string]*Node // key: strings.ToLower(path)
	// Warnings collects non-fatal anomalies (duplicate candidates,
	// case-variant collisions) — the C# LogWarning branches
	// (MAIN:267-276; GameLocationsService.cs:50 seenPaths).
	Warnings []string
}

// Len is the node count.
func (t *Tree) Len() int { return len(t.nodes) }

// Get returns the node for a path (case-folded), nil when absent.
func (t *Tree) Get(path string) *Node { return t.nodes[strings.ToLower(path)] }

// Nodes returns every node sorted by case-folded path — deterministic
// iteration for actions, reports, and tests (the C# dictionary order is
// unspecified; every consumer there is order-independent or sorted).
func (t *Tree) Nodes() []*Node {
	out := make([]*Node, 0, len(t.nodes))
	keys := make([]string, 0, len(t.nodes))
	for k := range t.nodes {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		out = append(out, t.nodes[k])
	}
	return out
}

func (t *Tree) getOrCreate(key, displayPath string) *Node {
	if n, ok := t.nodes[key]; ok {
		return n
	}
	n := &Node{Path: displayPath}
	t.nodes[key] = n
	return n
}

// betterWinner orders desired candidates: Layer desc, then (within any
// layer) Priority desc, Seq desc, raw Path desc — collapsing the C#
// two-stage SQL (WinningFiles `ORDER BY Layer DESC, Path.Path DESC` :158-164
// over WinningLeafLoadoutItem `ORDER BY priority DESC, Id DESC` :66-69) into
// one deterministic ordering. Equal-precedence candidates still tie-break on
// the raw path, so case variants resolve to exactly one winner (the
// Synchronizer.sql:136-147 lower(path) partition guarantee).
func betterWinner(a, b DesiredFile) bool {
	if a.Layer != b.Layer {
		return a.Layer > b.Layer
	}
	if a.Priority != b.Priority {
		return a.Priority > b.Priority
	}
	if a.Seq != b.Seq {
		return a.Seq > b.Seq
	}
	return a.Path > b.Path
}

// BuildTree resolves the desired winners and merges the three states —
// the BuildSyncTree + MergeStates port (MAIN:222-308 + :311-344). It is
// PURE (no I/O): classification (ProcessTree) needs the CAS and happens
// separately. prev/disk inputs are the raw scan/snapshot slices; casing
// collisions within one input keep the first occurrence and warn (the C#
// seenPaths.TryAdd mask, GameLocationsService.cs:50).
func BuildTree(disk, prev []ScanFile, desired []DesiredFile) *Tree {
	t := &Tree{nodes: map[string]*Node{}}

	// ---- 1. resolve winners per case-folded path ----
	winners := make(map[string]DesiredFile)
	candCount := make(map[string]int)
	tied := make(map[string]bool)
	for _, d := range desired {
		key := strings.ToLower(d.Path)
		candCount[key]++
		cur, ok := winners[key]
		if !ok {
			winners[key] = d
			continue
		}
		if betterWinner(d, cur) {
			// exact precedence tie before this candidate wins ⇒ the
			// outcome rested on the raw-path tiebreak: a defect signal
			// (MAIN:267-276 warns instead of asserting)
			if d.Layer == cur.Layer && d.Priority == cur.Priority && d.Seq == cur.Seq {
				tied[key] = true
			}
			winners[key] = d
		} else if d.Layer == cur.Layer && d.Priority == cur.Priority && d.Seq == cur.Seq {
			tied[key] = true
		}
	}
	keys := make([]string, 0, len(winners))
	for k := range winners {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if tied[k] {
			t.Warnings = append(t.Warnings,
				fmt.Sprintf("duplicate desired path %q resolved by tiebreak (defect signal — spec: MAIN:267-276)", winners[k].Path))
		}
		w := winners[k]
		if w.Deleted {
			// reified delete: no loadout part at all — the node (if any)
			// survives via prev/disk merge with the default source
			// (MAIN:279-283 syncTree.Remove + MergeStates recreation)
			continue
		}
		n := t.getOrCreate(k, w.Path)
		n.Source = w.sourceType()
		// intrinsics carry Hash "" by contract → part stays absent
		// (zero-hash SyncNodePart, MAIN:294)
		n.Loadout = NodePart{Hash: w.Hash, Size: w.Size}
	}

	// ---- 2. merge prev, then disk (MergeStates order, MAIN:311-344) ----
	merge := func(files []ScanFile, side func(*Node) *NodePart, label string) {
		seen := make(map[string]bool, len(files))
		for _, f := range files {
			key := strings.ToLower(f.Path)
			if seen[key] {
				t.Warnings = append(t.Warnings,
					fmt.Sprintf("case-variant collision in %s state: %q masked by an earlier spelling (spec: GameLocationsService.cs:50)", label, f.Path))
				continue
			}
			seen[key] = true
			n := t.getOrCreate(key, f.Path)
			*side(n) = NodePart{Hash: f.Hash, Size: f.Size, ModTime: f.ModTime}
		}
	}
	merge(prev, func(n *Node) *NodePart { return &n.Prev }, "applied")
	mergeDisk := func(files []ScanFile) {
		seen := make(map[string]bool, len(files))
		for _, f := range files {
			key := strings.ToLower(f.Path)
			if seen[key] {
				t.Warnings = append(t.Warnings,
					fmt.Sprintf("case-variant collision in disk state: %q masked by an earlier spelling (spec: GameLocationsService.cs:50)", f.Path))
				continue
			}
			seen[key] = true
			n := t.getOrCreate(key, f.Path)
			n.DiskPath = f.Path // actual on-disk casing — disk-reading actions use it
			n.Disk = NodePart{Hash: f.Hash, Size: f.Size, ModTime: f.ModTime}
		}
	}
	mergeDisk(disk)

	return t
}

// ProcessTree computes each node's signature and actions — the
// ProcessSyncTree port (MAIN:442-462): archived flags = CAS blob presence
// (HaveArchive = _fileStore.HaveFile, MAIN:1207-1210), PathIsIgnored = the
// game module's IsIgnoredBackupPath (MAIN:456 — classification-time, NOT an
// index skip; see indexer/skip.go's two-filter note). Unclassifiable
// signatures are a hard error (the C# Debug.Assert + throw — never silently
// DoNothing).
func (e *Executor) ProcessTree(ctx context.Context, t *Tree) error {
	archived := make(map[cas.Hash]bool)
	have := func(h cas.Hash) bool {
		if h == "" {
			return false
		}
		if v, ok := archived[h]; ok {
			return v
		}
		v := e.cas.Exists(h)
		archived[h] = v
		return v
	}
	for _, n := range t.Nodes() {
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("executor: %w", err)
		}
		sig := rules.BuildSignature(
			n.Disk.Hash, n.Prev.Hash, n.Loadout.Hash,
			have(n.Disk.Hash), have(n.Prev.Hash), have(n.Loadout.Hash),
			e.isIgnored(n.Path), n.Source)
		actions, ok := rules.Classify(sig)
		if !ok {
			return fmt.Errorf("%w: %s (signature %s = %#04x)", ErrUnclassifiable, n.Path, sig, uint16(sig))
		}
		n.Signature = sig
		n.Actions = actions
	}
	return nil
}
