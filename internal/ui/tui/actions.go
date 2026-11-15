// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package tui

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"sort"
	"strings"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/app"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/diagnosis"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/domain/library"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/domain/loadout"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/games/detect"
	fomodengine "github.com/Jeagermeister/Apocrypha.TUI/internal/games/fomod"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/platform/linux"
	nexusauth "github.com/Jeagermeister/Apocrypha.TUI/internal/sources/nexus/auth"
	nexusprotocol "github.com/Jeagermeister/Apocrypha.TUI/internal/sources/protocol"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/store/journal"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/sync/executor"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/screens"
)

// UpdateFailure is one item that a bulk update could not replace (3.7).
type UpdateFailure struct {
	ItemID int64
	Name   string
	Error  string
}

// UpdateReport summarizes a bulk library update for the root's toast and
// retry dialog.
type UpdateReport struct {
	Requested int
	Updated   int
	Skipped   int
	Failures  []UpdateFailure
}

// Summary is the one-line result shown in the toast.
func (r UpdateReport) Summary() string {
	switch {
	case r.Requested == 0:
		return "· no items with available updates"
	case len(r.Failures) > 0:
		return fmt.Sprintf("! Updated %d of %d — %d failed", r.Updated, r.Requested, len(r.Failures))
	case r.Updated == 0:
		return "· All selected items are already up to date"
	default:
		return fmt.Sprintf("✓ Updated %d item(s)", r.Updated)
	}
}

// Actions is the narrow command surface the TUI needs from the domain. The
// production implementation wraps *app.Services; tests inject fakes. Keeping
// this small is deliberate — screens stay pure views, and the root is the only
// place that mutates.
type Actions interface {
	// Snapshot re-reads the read-only world state.
	Snapshot(ctx context.Context) screens.Snapshot
	// Manage promotes a detected installation and creates its first loadout.
	Manage(ctx context.Context, storeID string) (installationID int64, name string, err error)
	// CreateLoadout creates a loadout on an installation (empty name = default).
	CreateLoadout(ctx context.Context, installationID int64, name string) (string, error)
	// CloneLoadout clones a loadout (empty name = default).
	CloneLoadout(ctx context.Context, loadoutID int64, name string) (string, error)
	// DeleteLoadout deletes a loadout, deactivating it first when applied.
	DeleteLoadout(ctx context.Context, loadoutID int64) (string, error)
	// Unmanage stops managing an installation, leaving the game folder alone.
	Unmanage(ctx context.Context, installationID int64) (string, error)
	// ToggleItem enables/disables one item.
	ToggleItem(ctx context.Context, loadoutID, itemID int64, enabled bool) (string, error)
	// Apply runs the loadout sync and summarizes the report.
	Apply(ctx context.Context, loadoutID int64) (string, error)
	// Diff lists the pending changes of a loadout.
	Diff(ctx context.Context, loadoutID int64) ([]string, error)
	// Launch runs the play cycle (apply → launch → post-run ingest).
	Launch(ctx context.Context, installationID, loadoutID int64) (string, error)
	// AddLibraryFile ingests an archive/loose file into the library.
	AddLibraryFile(ctx context.Context, path string) (string, error)
	// InstallLibraryItem runs the game installer chain into a loadout.
	InstallLibraryItem(ctx context.Context, loadoutID, itemID int64) (string, error)
	// TriageLines renders the pre-install triage advisory (3.9).
	TriageLines(ctx context.Context, loadoutID, itemID int64) ([]string, error)
	// FomodConfig parses a FOMOD item's choices and its saved preset.
	FomodConfig(ctx context.Context, itemID, loadoutID int64) (*fomodengine.Config, *fomodengine.Preset, error)
	// InstallLibraryItemWithFomod installs with the wizard's selection.
	InstallLibraryItemWithFomod(ctx context.Context, loadoutID, itemID int64, sel *fomodengine.Selection) (string, error)
	// DeleteLibraryItems removes library rows + linked loadout groups.
	DeleteLibraryItems(ctx context.Context, ids []int64) (string, error)
	// NexusLoginStart starts a PKCE flow and returns the authorize URL.
	NexusLoginStart(ctx context.Context) (nexusauth.Flow, error)
	// NexusLoginComplete validates the callback and persists the session.
	NexusLoginComplete(ctx context.Context, flow nexusauth.Flow, callback string) (string, error)
	// NexusSetAPIKey stores an API key.
	NexusSetAPIKey(ctx context.Context, key string) (string, error)
	// NexusLogout clears the OAuth session.
	NexusLogout(ctx context.Context) (string, error)
	// NexusOpenURL hands the authorize URL to the desktop.
	NexusOpenURL(ctx context.Context, url string) error
	// NexusCopyURL copies the authorize URL to the clipboard.
	NexusCopyURL(ctx context.Context, text string) (string, error)
	// StartNXMModDownload resolves and queues an NXM mod download.
	StartNXMModDownload(ctx context.Context, u nexusprotocol.URL) (string, error)
	// RefreshLibraryUpdates refreshes Nexus update badges.
	RefreshLibraryUpdates(ctx context.Context) (string, error)
	// UpdateLibraryItem replaces an item in all linked loadouts.
	UpdateLibraryItem(ctx context.Context, itemID int64, keepOld bool) (string, error)
	// UpdateLibraryItems replaces several items, collecting per-item failures.
	UpdateLibraryItems(ctx context.Context, ids []int64, keepOld bool) (UpdateReport, error)
	// SetLibraryUpdateHidden hides or shows one item's update badge.
	SetLibraryUpdateHidden(ctx context.Context, itemID int64, hidden bool) (string, error)
	// RevisionScope returns the revision-id set touching a loadout (F4 view).
	RevisionScope(ctx context.Context, loadoutID int64) (map[int64]bool, error)
	// RevisionDiff renders the plaintext diff of the window (from, to].
	RevisionDiff(ctx context.Context, from, to int64) ([]string, error)
	// RevertJournal rewinds the GLOBAL journal to a revision (D23).
	RevertJournal(ctx context.Context, toRev int64) (string, error)
	// Diagnostics runs the health-check emitters for a game/loadout context.
	Diagnostics(ctx context.Context, installationID, loadoutID int64) (diagnosis.Report, error)
}

type serviceActions struct{ svc *app.Services }

// NewActions wires the production Actions over the domain services.
func NewActions(svc *app.Services) Actions { return serviceActions{svc: svc} }

func (a serviceActions) Snapshot(ctx context.Context) screens.Snapshot {
	return LoadSnapshot(ctx, a.svc)
}

// Manage mirrors `apocrypha game manage`: promote the installation and create
// + apply the initial loadout (the Manager's initial-sync rule, which adopts
// the game-folder baseline). TUI and CLI now have one post-condition.
func (a serviceActions) Manage(ctx context.Context, storeID string) (int64, string, error) {
	installs, err := detect.MustDetect()
	if err != nil {
		return 0, "", err
	}
	for _, in := range installs {
		if in.StoreID != storeID {
			continue
		}
		if in.Game == nil {
			return 0, "", fmt.Errorf("%s is not a supported game yet", in.Name)
		}
		id, err := a.svc.Games.Manage(ctx, in, in.Game)
		if err != nil {
			return 0, "", err
		}
		if _, err := a.svc.Manager.CreateLoadout(ctx, id, ""); err != nil {
			return id, in.Name, err
		}
		return id, in.Name, nil
	}
	return 0, "", fmt.Errorf("no detected installation with store id %s", storeID)
}

func (a serviceActions) CreateLoadout(ctx context.Context, installationID int64, name string) (string, error) {
	l, err := a.svc.Loadouts.Create(ctx, installationID, name)
	if err != nil {
		return "", err
	}
	return "✓ Created loadout " + l.Name, nil
}

func (a serviceActions) CloneLoadout(ctx context.Context, loadoutID int64, name string) (string, error) {
	l, err := a.svc.Loadouts.Clone(ctx, loadoutID, name)
	if err != nil {
		return "", err
	}
	return "✓ Cloned to " + l.Name, nil
}

func (a serviceActions) DeleteLoadout(ctx context.Context, loadoutID int64) (string, error) {
	name := fmt.Sprintf("loadout %d", loadoutID)
	if l, ok, err := a.svc.Loadouts.Get(ctx, loadoutID); err == nil && ok {
		name = l.Name
	}
	if err := a.svc.Manager.DeleteLoadout(ctx, loadoutID, loadout.GcDoNotRun, true); err != nil {
		return "", err
	}
	return "✓ Deleted loadout " + name, nil
}

func (a serviceActions) Unmanage(ctx context.Context, installationID int64) (string, error) {
	name := fmt.Sprintf("installation %d", installationID)
	if rec, ok, err := a.svc.Games.Get(ctx, installationID); err == nil && ok {
		name = rec.Name
	}
	// cleanGameFolder=false is the design's contract: game files are NOT touched.
	if err := a.svc.Manager.Unmanage(ctx, installationID, loadout.GcDoNotRun, false); err != nil {
		return "", err
	}
	return "✓ Unmanaged " + name, nil
}

func (a serviceActions) ToggleItem(ctx context.Context, loadoutID, itemID int64, enabled bool) (string, error) {
	changed, skipped, err := a.svc.Loadouts.SetEnabled(ctx, loadoutID, []int64{itemID}, nil, enabled)
	if err != nil {
		return "", err
	}
	if len(skipped) > 0 {
		return "", fmt.Errorf("item cannot be toggled here (parent disabled or collection-required)")
	}
	if changed == 0 {
		return "· no change", nil
	}
	if enabled {
		return "✓ Enabled item", nil
	}
	return "✓ Disabled item", nil
}

func (a serviceActions) Apply(ctx context.Context, loadoutID int64) (string, error) {
	rep, err := a.svc.SyncLoadout(ctx, loadoutID)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("✓ Applied — %d extracted, %d deleted, %d ingested, %d backed up",
		rep.Extracted, rep.Deleted, rep.Ingested, rep.BackedUp), nil
}

func (a serviceActions) Diff(ctx context.Context, loadoutID int64) ([]string, error) {
	entries, err := a.svc.DiffLoadout(ctx, loadoutID)
	if err != nil {
		return nil, err
	}
	return diffLines(entries), nil
}

// diffLines renders the pending-apply preview (wireframe 12, flat-list form):
// a `+N −N ~N files · size` summary, a blank line, then one marker+path line
// per change sorted by path. The file-tree shape stays deferred (Work/05).
func diffLines(entries []executor.DiffEntry) []string {
	type change struct {
		marker string
		path   string
	}
	added, modified, removed := 0, 0, 0
	var total int64
	var changes []change
	for _, e := range entries {
		var marker string
		switch e.Change {
		case executor.ChangeAdded:
			marker, added = "+", added+1
		case executor.ChangeModified:
			marker, modified = "~", modified+1
		case executor.ChangeRemoved:
			marker, removed = "-", removed+1
		default:
			continue
		}
		changes = append(changes, change{marker: marker, path: e.Path})
		total += e.Size
	}
	if len(changes) == 0 {
		return []string{"(no pending changes)"}
	}
	sort.Slice(changes, func(i, j int) bool { return changes[i].path < changes[j].path })
	lines := []string{
		fmt.Sprintf("+%d −%d ~%d files · %s", added, removed, modified, humanSize(total)),
		"",
	}
	for _, c := range changes {
		lines = append(lines, c.marker+" "+c.path)
	}
	return lines
}

// humanSize mirrors the wireframe's summary units (B / KB / MB / GB).
func humanSize(n int64) string {
	switch {
	case n < 1024:
		return fmt.Sprintf("%d B", n)
	case n < 1024*1024:
		return fmt.Sprintf("%.0f KB", float64(n)/1024)
	case n < 1024*1024*1024:
		return fmt.Sprintf("%.1f MB", float64(n)/(1024*1024))
	default:
		return fmt.Sprintf("%.1f GB", float64(n)/(1024*1024*1024))
	}
}

func (a serviceActions) AddLibraryFile(ctx context.Context, path string) (string, error) {
	item, err := a.svc.AddLibraryFile(ctx, path, library.AddOptions{})
	if err != nil {
		return "", err
	}
	kind := "file"
	if item.IsArchive {
		kind = "archive"
	}
	return fmt.Sprintf("✓ Added library item #%d %s (%s)", item.ID, item.Name, kind), nil
}

func (a serviceActions) InstallLibraryItem(ctx context.Context, loadoutID, itemID int64) (string, error) {
	name := fmt.Sprintf("item %d", itemID)
	if item, err := a.svc.Library.Get(ctx, itemID); err == nil {
		name = item.Name
	}
	res, err := a.svc.InstallLibraryItem(ctx, loadoutID, itemID)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("✓ Installed %s (group %d, %s) — apply to deploy", name, res.GroupID, res.Installer), nil
}

func (a serviceActions) TriageLines(ctx context.Context, loadoutID, itemID int64) ([]string, error) {
	rep, err := a.svc.TriageItem(ctx, loadoutID, itemID)
	if err != nil {
		return nil, err
	}
	return rep.Lines(), nil
}

func (a serviceActions) FomodConfig(ctx context.Context, itemID, loadoutID int64) (*fomodengine.Config, *fomodengine.Preset, error) {
	return a.svc.FomodConfig(ctx, itemID, loadoutID)
}

func (a serviceActions) InstallLibraryItemWithFomod(ctx context.Context, loadoutID, itemID int64, sel *fomodengine.Selection) (string, error) {
	name := fmt.Sprintf("item %d", itemID)
	if item, err := a.svc.Library.Get(ctx, itemID); err == nil {
		name = item.Name
	}
	res, err := a.svc.InstallLibraryItemWithFomod(ctx, loadoutID, itemID, sel)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("✓ Installed %s (group %d, %s) — apply to deploy", name, res.GroupID, res.Installer), nil
}

func (a serviceActions) DeleteLibraryItems(ctx context.Context, ids []int64) (string, error) {
	rep, err := a.svc.DeleteLibraryItems(ctx, ids)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("✓ Deleted %d library item(s); removed %d linked group(s)", rep.Items, rep.Groups), nil
}

func (a serviceActions) NexusLoginStart(ctx context.Context) (nexusauth.Flow, error) {
	return nexusauth.NewFlow(a.svc.NexusAuth.Config)
}

func (a serviceActions) NexusLoginComplete(ctx context.Context, flow nexusauth.Flow, callback string) (string, error) {
	code, err := flow.ValidateCallback(callback)
	if err != nil {
		return "", err
	}
	tok, err := a.svc.NexusAuth.Login(ctx, flow, code)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("✓ Logged in to Nexus Mods (token expires %s)",
		tok.ExpiresAt.Local().Format("2006-01-02 15:04")), nil
}

func (a serviceActions) NexusSetAPIKey(ctx context.Context, key string) (string, error) {
	if err := a.svc.NexusAuth.SetAPIKey(ctx, key); err != nil {
		return "", err
	}
	return "✓ Stored Nexus API key", nil
}

func (a serviceActions) NexusLogout(ctx context.Context) (string, error) {
	if err := a.svc.NexusAuth.Logout(ctx); err != nil {
		return "", err
	}
	return "✓ Logged out of Nexus Mods", nil
}

func (a serviceActions) NexusOpenURL(ctx context.Context, url string) error {
	return linux.OpenURI(ctx, url)
}

func (a serviceActions) NexusCopyURL(ctx context.Context, text string) (string, error) {
	for _, argv := range [][]string{
		{"wl-copy"},
		{"xclip", "-selection", "clipboard"},
		{"xsel", "--clipboard", "--input"},
	} {
		cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
		cmd.Stdin = strings.NewReader(text)
		if err := cmd.Run(); err == nil {
			return "copied the authorize URL to the clipboard", nil
		}
	}
	return "", fmt.Errorf("no clipboard tool found (wl-copy/xclip/xsel) — the URL is in ctrl+L")
}

func (a serviceActions) StartNXMModDownload(ctx context.Context, u nexusprotocol.URL) (string, error) {
	return a.svc.StartNXMModDownload(ctx, u)
}

func (a serviceActions) UpdateLibraryItem(ctx context.Context, itemID int64, keepOld bool) (string, error) {
	return a.svc.UpdateLibraryItem(ctx, itemID, keepOld)
}

func (a serviceActions) UpdateLibraryItems(ctx context.Context, ids []int64, keepOld bool) (UpdateReport, error) {
	rep, err := a.svc.UpdateLibraryItems(ctx, ids, keepOld)
	out := UpdateReport{Requested: rep.Requested, Updated: rep.Updated, Skipped: rep.Skipped}
	for _, f := range rep.Failures {
		out.Failures = append(out.Failures, UpdateFailure{ItemID: f.ItemID, Name: f.Name, Error: f.Error})
	}
	return out, err
}

func (a serviceActions) SetLibraryUpdateHidden(ctx context.Context, itemID int64, hidden bool) (string, error) {
	return a.svc.SetLibraryUpdateHidden(ctx, itemID, hidden)
}

func (a serviceActions) RefreshLibraryUpdates(ctx context.Context) (string, error) {
	n, err := a.svc.RefreshLibraryUpdates(ctx)
	if err != nil {
		var cooldown *app.UpdateCheckCooldownError
		if errors.As(err, &cooldown) {
			secs := int(cooldown.Remaining.Seconds() + 0.5)
			if secs < 1 {
				secs = 1
			}
			return fmt.Sprintf("· update check ran recently — try again in %ds", secs), nil
		}
		return "", err
	}
	return fmt.Sprintf("✓ library updates checked — %d item(s) have updates", n), nil
}

func (a serviceActions) Launch(ctx context.Context, installationID, loadoutID int64) (string, error) {
	rep, err := a.svc.LaunchInstallation(ctx, installationID, loadoutID, nil)
	if err != nil {
		return "", err
	}
	ingested := 0
	if rep.PostSync != nil {
		ingested = rep.PostSync.Ingested
	}
	text := fmt.Sprintf("✓ Game exited — %d file(s) ingested after play", ingested)
	if len(rep.Notes) > 0 {
		text += " · " + rep.Notes[0]
	}
	return text, nil
}

func (a serviceActions) RevisionScope(ctx context.Context, loadoutID int64) (map[int64]bool, error) {
	return a.svc.RevisionScope(ctx, loadoutID)
}

// RevisionDiff renders journal entries as plaintext lines: one line per
// entity change with a +/~/− marker and the name/path field when the JSON
// image carries one (wireframe 05's diff dialog).
func (a serviceActions) RevisionDiff(ctx context.Context, from, to int64) ([]string, error) {
	entries, err := a.svc.JournalDiff(ctx, from, to)
	if err != nil {
		return nil, err
	}
	var lines []string
	for _, e := range entries {
		lines = append(lines, diffEntryLine(e))
	}
	if len(lines) == 0 {
		lines = []string{"(no changes in this revision)"}
	}
	return lines, nil
}

// diffEntryLine renders one journal entry. The marker follows the sync
// diff's +/~/− convention: added (no before-image), removed (no
// after-image), modified otherwise.
func diffEntryLine(e journal.Entry) string {
	marker := "~"
	switch {
	case e.Before == nil:
		marker = "+"
	case e.After == nil:
		marker = "-"
	}
	name := entityName(e.After)
	if name == "" {
		name = entityName(e.Before)
	}
	text := marker + " " + e.Entity + "#" + e.EntityID
	if name != "" {
		text += "  " + name
	}
	return text
}

// entityName picks the most legible field out of a journal JSON image —
// entities across the domain name their display field "name" or "path".
func entityName(image []byte) string {
	if image == nil {
		return ""
	}
	var m map[string]any
	if json.Unmarshal(image, &m) != nil {
		return ""
	}
	for _, key := range []string{"name", "path", "to"} {
		if v, ok := m[key].(string); ok && v != "" {
			return v
		}
	}
	return ""
}

func (a serviceActions) RevertJournal(ctx context.Context, toRev int64) (string, error) {
	head, err := a.svc.Revisions(ctx)
	if err != nil {
		return "", err
	}
	if len(head) > 0 && head[len(head)-1].ID <= toRev {
		return fmt.Sprintf("· already at r%d — nothing to revert", toRev), nil
	}
	newRev, _, err := a.svc.RevertJournal(ctx, toRev)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("✓ Reverted to r%d (recorded as r%d) — re-apply loadouts to reconverge the game folders", toRev, newRev), nil
}

func (a serviceActions) Diagnostics(ctx context.Context, installationID, loadoutID int64) (diagnosis.Report, error) {
	return a.svc.Diagnose(ctx, installationID, loadoutID), nil
}
