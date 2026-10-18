// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

// Package screens holds the data shapes the TUI screens render. The TUI root
// builds a Snapshot from the domain services once at startup (async refresh
// lands with the jobs bridge, 2.3); screens stay pure views over it.
package screens

// ManagedGame is one managed installation plus its loadout summary.
type ManagedGame struct {
	ID       int64
	Name     string
	Path     string
	StoreID  string
	Loadouts int
	Active   string
}

// DetectedGame is one store-detected installation and its support/managed state.
type DetectedGame struct {
	Name      string
	StoreID   string
	TargetOS  string
	Path      string
	Supported bool
	Managed   bool
}

// Snapshot is the read-only view of the world the screens render.
type Snapshot struct {
	Managed  []ManagedGame
	Detected []DetectedGame
}
