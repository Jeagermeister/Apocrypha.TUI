// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

// Package sync is the synchronization subtree: the headless core that keeps
// a game directory, the applied-state history, and the desired loadouts in
// agreement (Plan 02 §3 pipeline).
//
// Sub-packages, in pipeline order:
//
//   - indexer — walk a game directory into disk state (sha256+size+mtime,
//     incremental reuse, per-game filters)
//   - rules — the pure 3-way merge decision table (Signature → Actions,
//     ported exhaustively from the C# ActionMapping)
//   - executor — tree build, classification, action execution with
//     journal-atomic bookkeeping, crash markers, and failsafes
//
// This file also hosts the end-to-end scenario suite (scenarios_test.go,
// task 1.4) — the behavior catalog the executor must satisfy, ported from
// the C# Synchronizer.Tests verified.md scenarios.
package sync
