// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

// Package screens holds the data shapes the TUI screens render and the intent
// messages they emit. The TUI root builds a Snapshot from the domain services
// and executes the intents; screens stay pure views over the snapshot.
package screens

import "time"

// LoadoutSummary is one loadout of a managed game.
type LoadoutSummary struct {
	ID          int64
	Name        string
	ShortName   string
	Active      bool
	LastApplied time.Time
}

// ManagedGame is one managed installation plus its loadout summary.
type ManagedGame struct {
	ID          int64
	Name        string
	Path        string
	StoreID     string
	Loadouts    int
	Active      string
	LoadoutList []LoadoutSummary
}

// DetectedGame is one store-detected installation and its support/managed state.
type DetectedGame struct {
	ID        int64 // installation id when managed, else 0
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

// Intent messages. Screens return these from Update via a tea.Cmd; the TUI root
// executes them (it owns the services) — screens never touch the domain.

// OpenGameMsg opens the loadouts screen for a managed installation.
type OpenGameMsg struct{ InstallationID int64 }

// ManageGameMsg promotes a detected installation and creates its first loadout.
type ManageGameMsg struct{ StoreID string }

// CreateLoadoutMsg opens the new-loadout dialog for an installation.
type CreateLoadoutMsg struct{ InstallationID int64 }

// CloneLoadoutMsg opens the clone dialog for a loadout.
type CloneLoadoutMsg struct{ LoadoutID int64 }

// DeleteLoadoutMsg opens the delete confirm for a loadout.
type DeleteLoadoutMsg struct {
	LoadoutID int64
	Name      string
}

// UnmanageGameMsg opens the unmanage confirm for a managed installation.
type UnmanageGameMsg struct {
	InstallationID int64
	Name           string
}
