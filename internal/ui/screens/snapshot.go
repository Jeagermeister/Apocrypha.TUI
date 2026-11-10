// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

// Package screens holds the data shapes the TUI screens render and the intent
// messages they emit. The TUI root builds a Snapshot from the domain services
// and executes the intents; screens stay pure views over the snapshot.
package screens

import "time"

// ItemSummary is one item (mod) in a loadout with its effective enablement
// (the three-level item/group/parent-disabled rule).
type ItemSummary struct {
	ID      int64
	Group   string
	Name    string
	Enabled bool
}

// LoadoutSummary is one loadout of a managed game.
type LoadoutSummary struct {
	ID             int64
	InstallationID int64
	Name           string
	ShortName      string
	Active         bool
	LastApplied    time.Time
	AppliedRev     int64
	Pending        int
	PendingKnown   bool // false when the diff could not be computed
	Items          []ItemSummary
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

// LibraryItemSummary is one content-library row (backlog 2.5).
type LibraryItemSummary struct {
	ID              int64
	Name            string
	Version         string
	Source          string
	Size            int64
	IsArchive       bool
	InstalledIn     int      // distinct loadouts
	UpdateAvailable bool     // the site has a newer file (3.6)
	UpdateHidden    bool     // the user hid this item's badge (3.7)
	Usages          []string // "Loadout (Game)" for the delete warning
}

// UpdateVisible reports whether the update badge should be shown (3.7).
func (l LibraryItemSummary) UpdateVisible() bool { return l.UpdateAvailable && !l.UpdateHidden }

// NexusAuthSummary is the token-free Nexus session state the shell/status
// line and login overlay render (3.2).
type NexusAuthSummary struct {
	LoggedIn     bool
	Expired      bool
	ExpiresAt    time.Time
	APIKeySet    bool
	APIKeyStored bool
	APIKeyEnv    bool
}

// NexusRateSummary is the last-seen API budget (x-rl-* headers).
type NexusRateSummary struct {
	Seen            bool
	HourlyLimit     int
	HourlyRemaining int
	DailyLimit      int
	DailyRemaining  int
}

// DownloadSummary is one downloads-table row (DownloadInfo field subset).
type DownloadSummary struct {
	ID              string
	Name            string
	Game            string
	FileSize        int64
	DownloadedBytes int64
	Progress        float64
	Rate            float64
	Status          string
	Error           string
	CompletedAt     time.Time
}

// DownloadAction is a per-row/bulk control from the Downloads screen.
type DownloadAction int

const (
	DownloadPause DownloadAction = iota
	DownloadResume
	DownloadCancel
)

// DownloadActionMsg asks the root to control a download job.
type DownloadActionMsg struct {
	ID     string
	Action DownloadAction
}

// RevisionSummary is one journal revision row for the Revisions screen
// (wireframe 05). Added/Removed/Entries back the CHANGES column.
type RevisionSummary struct {
	ID        int64
	Label     string
	CreatedAt time.Time
	Entries   int
	Added     int
	Removed   int
}

// Snapshot is the read-only view of the world the screens render.
type Snapshot struct {
	Managed   []ManagedGame
	Detected  []DetectedGame
	Library   []LibraryItemSummary
	NexusAuth NexusAuthSummary
	NexusRate NexusRateSummary
	Downloads []DownloadSummary
	// Revisions is the journal history, NEWEST first (the C# revisions page
	// order). The Revisions screen filters by loadout scope client-side.
	Revisions []RevisionSummary
}

// Intent messages. Screens return these from Update via a tea.Cmd; the TUI root
// executes them (it owns the services) — screens never touch the domain.

// OpenGameMsg opens the loadouts screen for a managed installation.
type OpenGameMsg struct{ InstallationID int64 }

// ManageGameMsg asks the root to open the Manage dialog for a detected
// installation (doc 02: enter on a detected-only row).
type ManageGameMsg struct {
	StoreID   string
	Name      string
	Path      string
	Supported bool
}

// WarnMsg asks the root to surface a warn toast (screens cannot publish to the
// bus directly — they only emit intents).
type WarnMsg struct{ Text string }

// CreateLoadoutMsg opens the new-loadout dialog for an installation.
type CreateLoadoutMsg struct{ InstallationID int64 }

// CloneLoadoutMsg opens the clone dialog for a loadout.
type CloneLoadoutMsg struct{ LoadoutID int64 }

// DeleteLoadoutMsg opens the delete confirm for a loadout.
type DeleteLoadoutMsg struct {
	LoadoutID int64
	Name      string
}

// OpenLoadoutMsg opens the Mods-in-loadout screen for a loadout.
type OpenLoadoutMsg struct{ LoadoutID int64 }

// ToggleItemMsg toggles one item's enabled state.
type ToggleItemMsg struct {
	LoadoutID int64
	ItemID    int64
	Name      string
	Enabled   bool
}

// ApplyLoadoutMsg applies a loadout (the full sync cycle).
type ApplyLoadoutMsg struct{ LoadoutID int64 }

// DiffLoadoutMsg asks for the pending-change preview of a loadout.
type DiffLoadoutMsg struct{ LoadoutID int64 }

// LaunchGameMsg runs the play cycle (apply → launch → post-run ingest).
type LaunchGameMsg struct {
	InstallationID int64
	LoadoutID      int64
}

// UnmanageGameMsg opens the unmanage confirm for a managed installation.
type UnmanageGameMsg struct {
	InstallationID int64
	Name           string
}

// AddLibraryItemMsg opens the add-from-path dialog.
type AddLibraryItemMsg struct{}

// InstallLibraryItemMsg asks the root to install a library item into the
// current loadout context.
type InstallLibraryItemMsg struct {
	ItemID int64
	Name   string
}

// UpdateLibraryItemMsg asks the root to update one Nexus library item.
type UpdateLibraryItemMsg struct {
	ItemID int64
	Name   string
}

// LibraryUpdateTarget is one item in a bulk update request.
type LibraryUpdateTarget struct {
	ID   int64
	Name string
}

// UpdateLibraryBatchMsg asks the root to confirm and run a bulk update (3.7).
// Marked is true when the user picked rows with space; false means "all
// visible updates".
type UpdateLibraryBatchMsg struct {
	Items  []LibraryUpdateTarget
	Marked bool
}

// ToggleLibraryUpdateHiddenMsg hides or shows one item's update badge (3.7).
type ToggleLibraryUpdateHiddenMsg struct {
	ItemID int64
	Name   string
	Hidden bool
}

// DeleteLibraryItemMsg opens the warning-gated delete confirm.
type DeleteLibraryItemMsg struct {
	ItemID      int64
	Name        string
	InstalledIn int
	Usages      []string
}

// OpenRevisionsMsg pushes the Revisions screen for a loadout (wireframe 05:
// F4 from Mods).
type OpenRevisionsMsg struct{ LoadoutID int64 }

// RevisionDiffMsg asks the root for the plaintext diff of one committed
// revision — the window (RevID-1, RevID], titled by Label.
type RevisionDiffMsg struct {
	RevID int64
	Label string
}

// RevertToRevisionMsg opens the global-revert confirm for a committed
// revision (D23: revert rewinds the WHOLE journal, never just one loadout).
type RevertToRevisionMsg struct {
	RevID int64
	Label string
}

// SetSettingMsg applies one toggled/cycled setting value (Settings screen).
// The root validates, persists, and live-applies look rows.
type SetSettingMsg struct {
	Key   string
	Value string
}

// OpenPathSettingMsg asks the root for a path prompt dialog (Settings
// screen storage-location row).
type OpenPathSettingMsg struct {
	Key     string
	Label   string
	Current string
}

// OpenDiagnosticsMsg runs the health check for a game/loadout context and
// pushes the Diagnostics screen (wireframe 11: F5).
type OpenDiagnosticsMsg struct {
	InstallationID int64
	LoadoutID      int64
}

// OpenDiagnosticMsg asks the root to open one entry's plaintext detail dialog.
type OpenDiagnosticMsg struct {
	Title    string
	Severity string
	Source   string
	Detail   string
}
