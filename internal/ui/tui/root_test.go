// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package tui

import (
	"context"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/diagnosis"
	fomodengine "github.com/Jeagermeister/Apocrypha.TUI/internal/games/fomod"
	nexusauth "github.com/Jeagermeister/Apocrypha.TUI/internal/sources/nexus/auth"
	nexusprotocol "github.com/Jeagermeister/Apocrypha.TUI/internal/sources/protocol"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/screens"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/shell"
)

func testSnap() screens.Snapshot {
	return screens.Snapshot{
		Managed: []screens.ManagedGame{{
			ID: 1, Name: "Subnautica", Path: "/games/Subnautica", StoreID: "264710",
			Loadouts: 1, Active: "Loadout A",
			LoadoutList: []screens.LoadoutSummary{{
				ID: 11, InstallationID: 1, Name: "Loadout A", ShortName: "A", Active: true, PendingKnown: true,
				Items: []screens.ItemSummary{{ID: 101, Group: "Mods", Name: "SkyUI", Enabled: true}},
			}},
		}},
		Detected: []screens.DetectedGame{{
			Name: "Subnautica", StoreID: "264710", Path: "/games/Subnautica",
			Supported: true, Managed: true,
		}},
	}
}

// feed drives the model like the Bubble Tea loop: Update(msg) → cmd() → Update…
// until no command remains. It stops on nil messages (never executes the shell's
// blocking bus-wait, which only `Init` returns).
func feed(r *Root, msg tea.Msg) {
	for i := 0; i < 8; i++ {
		_, cmd := r.Update(msg)
		if cmd == nil {
			return
		}
		msg = cmd()
		if msg == nil {
			return
		}
	}
}

func sized(t *testing.T) *Root {
	t.Helper()
	r := New(testSnap(), Options{Build: shell.BuildInfo{Version: "1.0.0"}})
	r.Update(tea.WindowSizeMsg{Width: 118, Height: 30})
	return r
}

func TestRootFrameAndChrome(t *testing.T) {
	r := sized(t)
	lines := strings.Split(r.View().Content, "\n")
	if len(lines) != 30 {
		t.Fatalf("frame rows = %d, want 30", len(lines))
	}
	for i, l := range lines {
		if got := lipgloss.Width(l); got > 118 {
			t.Fatalf("row %d is %d cells (max 118)", i, got)
		}
	}
	content := ansi.Strip(r.View().Content)
	for _, want := range []string{"Apocrypha", "Home", "MANAGED GAMES", "Subnautica", "F1 help", "q quit"} {
		if !strings.Contains(content, want) {
			t.Fatalf("chrome missing %q:\n%s", want, content)
		}
	}
}

func TestRootNavigateHomeGamesHome(t *testing.T) {
	r := sized(t)
	_, cmd := r.Update(tea.KeyPressMsg{Text: "g", Code: 'g'})
	if cmd == nil {
		t.Fatal("g produced no command")
	}
	if msg := cmd(); msg != nil {
		r.Update(msg)
	}
	if got := r.Shell().Stack().Top().Title(); got != "Games" {
		t.Fatalf("top = %q, want Games", got)
	}
	if !strings.Contains(ansi.Strip(r.View().Content), "GAMES") {
		t.Fatal("games body not rendered")
	}

	r.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	if got := r.Shell().Stack().Top().Title(); got != "Home" {
		t.Fatalf("after esc top = %q, want Home", got)
	}
}

func TestRootHelpAndAbout(t *testing.T) {
	r := New(testSnap(), Options{
		Build:       shell.BuildInfo{Version: "9.9.9"},
		CheckUpdate: func() (string, error) { return "✓ up to date with origin/main", nil },
	})
	r.Update(tea.WindowSizeMsg{Width: 118, Height: 30})

	// F1 → the keymap help overlay; esc closes it.
	r.Update(tea.KeyPressMsg{Code: tea.KeyF1})
	if !r.Shell().OverlayActive() {
		t.Fatal("F1 did not open help")
	}
	if o, ok := r.Shell().CurrentOverlay().(*shell.TextOverlay); !ok || o.Title() != "Keys" {
		t.Fatalf("help overlay = %T", r.Shell().CurrentOverlay())
	}
	r.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	if r.Shell().OverlayActive() {
		t.Fatal("esc did not close help")
	}

	// ctrl+P → palette → "about" → the About/Version overlay.
	r.Update(tea.KeyPressMsg{Code: 'p', Mod: tea.ModCtrl})
	for _, ch := range "about" {
		r.Update(tea.KeyPressMsg{Text: string(ch), Code: ch})
	}
	r.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	a, ok := r.Shell().CurrentOverlay().(*shell.AboutOverlay)
	if !ok {
		t.Fatalf("about overlay = %T", r.Shell().CurrentOverlay())
	}
	if !strings.Contains(ansi.Strip(a.View(80, 24)), "9.9.9") {
		t.Fatal("about overlay missing the version")
	}
	feed(r, tea.KeyPressMsg{Text: "u", Code: 'u'})
	if !strings.Contains(a.Status(), "up to date") {
		t.Fatalf("check status = %q", a.Status())
	}
	r.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	if r.Shell().OverlayActive() {
		t.Fatal("about did not close on esc")
	}
}

// fakeActions is the test double for the root's domain surface.
type fakeActions struct {
	snap          screens.Snapshot
	managed       bool
	unmanaged     bool
	deleted       bool
	created       string
	toggled       int64
	toggleEnabled bool
	applied       bool
	launched      bool
	addedPath     string
	installedItem int64
	libraryDelete bool
	nexusCallback string
	nexusKey      string
	nexusLogout   bool
	nexusOpened   string
	nexusCopied   string
	nexusDownload nexusprotocol.URL
	fomodCfg      *fomodengine.Config
	fomodPreset   *fomodengine.Preset
	fomodSel      *fomodengine.Selection
	triageLines   []string
	triageErr     error
	triageItem    int64
	revertedTo    int64
	batchIDs      []int64
	batchKeepOld  bool
	batchReport   UpdateReport
	batchErr      error
	hiddenItem    int64
	hiddenValue   bool
}

func (f *fakeActions) Snapshot(context.Context) screens.Snapshot { return f.snap }

func (f *fakeActions) Manage(_ context.Context, storeID string) (int64, string, error) {
	f.managed = true
	f.snap.Managed = append(f.snap.Managed, screens.ManagedGame{
		ID: 2, Name: "Bannerlord", StoreID: storeID, Path: "/y", Loadouts: 1,
		LoadoutList: []screens.LoadoutSummary{{ID: 12, Name: "Loadout A", ShortName: "A"}},
	})
	for i := range f.snap.Detected {
		if f.snap.Detected[i].StoreID == storeID {
			f.snap.Detected[i].Managed = true
			f.snap.Detected[i].ID = 2
		}
	}
	return 2, "Bannerlord", nil
}

func (f *fakeActions) CreateLoadout(_ context.Context, _ int64, name string) (string, error) {
	f.created = name
	return "✓ Created loadout " + name, nil
}

func (f *fakeActions) CloneLoadout(context.Context, int64, string) (string, error) {
	return "✓ Cloned", nil
}

func (f *fakeActions) DeleteLoadout(context.Context, int64) (string, error) {
	f.deleted = true
	return "✓ Deleted", nil
}

func (f *fakeActions) Unmanage(context.Context, int64) (string, error) {
	f.unmanaged = true
	return "✓ Unmanaged", nil
}

func (f *fakeActions) ToggleItem(_ context.Context, _, itemID int64, enabled bool) (string, error) {
	f.toggled = itemID
	f.toggleEnabled = enabled
	return "✓ toggled", nil
}

func (f *fakeActions) Apply(context.Context, int64) (string, error) {
	f.applied = true
	return "✓ applied", nil
}

func (f *fakeActions) Diff(context.Context, int64) ([]string, error) {
	return []string{"+ G1Probe/a.txt", "~ engine.bin"}, nil
}

func (f *fakeActions) Launch(context.Context, int64, int64) (string, error) {
	f.launched = true
	return "✓ Game exited", nil
}

func (f *fakeActions) AddLibraryFile(_ context.Context, path string) (string, error) {
	f.addedPath = path
	return "✓ Added", nil
}

func (f *fakeActions) InstallLibraryItem(_ context.Context, _, itemID int64) (string, error) {
	f.installedItem = itemID
	return "✓ Installed", nil
}

func (f *fakeActions) TriageLines(_ context.Context, _, itemID int64) ([]string, error) {
	f.triageItem = itemID
	return f.triageLines, f.triageErr
}

func (f *fakeActions) FomodConfig(context.Context, int64, int64) (*fomodengine.Config, *fomodengine.Preset, error) {
	return f.fomodCfg, f.fomodPreset, nil
}

func (f *fakeActions) InstallLibraryItemWithFomod(_ context.Context, _, itemID int64, sel *fomodengine.Selection) (string, error) {
	f.installedItem, f.fomodSel = itemID, sel
	return "✓ Installed via FOMOD", nil
}

func (f *fakeActions) DeleteLibraryItems(context.Context, []int64) (string, error) {
	f.libraryDelete = true
	return "✓ Deleted", nil
}

func (f *fakeActions) NexusLoginStart(context.Context) (nexusauth.Flow, error) {
	return nexusauth.Flow{
		AuthorizeURL: "https://users.nexusmods.com/oauth/authorize?state=test",
		State:        "test", Verifier: "verifier",
	}, nil
}

func (f *fakeActions) NexusLoginComplete(_ context.Context, _ nexusauth.Flow, callback string) (string, error) {
	f.nexusCallback = callback
	return "✓ Logged in to Nexus Mods", nil
}

func (f *fakeActions) NexusSetAPIKey(_ context.Context, key string) (string, error) {
	f.nexusKey = key
	return "✓ Stored Nexus API key", nil
}

func (f *fakeActions) NexusLogout(context.Context) (string, error) {
	f.nexusLogout = true
	return "✓ Logged out", nil
}

func (f *fakeActions) NexusOpenURL(_ context.Context, url string) error {
	f.nexusOpened = url
	return nil
}

func (f *fakeActions) NexusCopyURL(_ context.Context, text string) (string, error) {
	f.nexusCopied = text
	return "copied", nil
}

func (f *fakeActions) StartNXMModDownload(_ context.Context, u nexusprotocol.URL) (string, error) {
	f.nexusDownload = u
	return "⇣ Downloading test mod", nil
}

func (f *fakeActions) RefreshLibraryUpdates(context.Context) (string, error) {
	return "✓ library updates checked", nil
}

func (f *fakeActions) UpdateLibraryItem(context.Context, int64, bool) (string, error) {
	return "✓ Updated", nil
}

func (f *fakeActions) UpdateLibraryItems(_ context.Context, ids []int64, keepOld bool) (UpdateReport, error) {
	f.batchIDs = append([]int64(nil), ids...)
	f.batchKeepOld = keepOld
	if f.batchReport.Requested == 0 {
		f.batchReport.Requested = len(ids)
		f.batchReport.Updated = len(ids)
	}
	return f.batchReport, f.batchErr
}

func (f *fakeActions) SetLibraryUpdateHidden(_ context.Context, itemID int64, hidden bool) (string, error) {
	f.hiddenItem, f.hiddenValue = itemID, hidden
	return "✓ visibility", nil
}

func (f *fakeActions) RevisionScope(context.Context, int64) (map[int64]bool, error) {
	return nil, nil // nil scope = show all revisions (tests)
}

func (f *fakeActions) RevisionDiff(context.Context, int64, int64) ([]string, error) {
	return []string{"+ items#42 Better Rewards", "~ loadouts#11 Loadout A"}, nil
}

func (f *fakeActions) RevertJournal(_ context.Context, toRev int64) (string, error) {
	f.revertedTo = toRev
	return "✓ Reverted", nil
}

func (f *fakeActions) Diagnostics(context.Context, int64, int64) (diagnosis.Report, error) {
	return diagnosis.Report{Entries: []diagnosis.Diagnostic{
		{Severity: diagnosis.Error, Title: "BepInEx loader is not installed at the game root", Source: "Subnautica", Detail: "Missing:\n  winhttp.dll"},
		{Severity: diagnosis.Warn, Title: "Low free disk space", Source: "storage", Detail: "900 MB free"},
		{Severity: diagnosis.Info, Title: "Journal healthy — 35 revisions", Source: "journal", Detail: "Newest: r35"},
	}}, nil
}

func TestRootManageGame(t *testing.T) {
	snap := screens.Snapshot{Detected: []screens.DetectedGame{
		{Name: "Bannerlord", StoreID: "261550", Path: "/y", Supported: true},
	}}
	fake := &fakeActions{snap: snap}
	r := New(snap, Options{Actions: fake})
	r.Update(tea.WindowSizeMsg{Width: 118, Height: 30})

	feed(r, tea.KeyPressMsg{Text: "g", Code: 'g'})
	if got := r.Shell().Stack().Top().Title(); got != "Games" {
		t.Fatalf("top = %q, want Games", got)
	}

	feed(r, tea.KeyPressMsg{Text: "m", Code: 'm'})
	if !r.Shell().DialogActive() {
		t.Fatal("m did not open the Manage dialog")
	}
	feed(r, tea.KeyPressMsg{Code: tea.KeyEnter}) // default button = Manage
	if !fake.managed {
		t.Fatal("Manage was not called")
	}
	content := ansi.Strip(r.View().Content)
	if !strings.Contains(content, "managed") {
		t.Fatalf("games screen did not refresh after manage:\n%s", content)
	}
	if !strings.Contains(content, "1 managed") {
		t.Fatalf("summary not refreshed after manage:\n%s", content)
	}
}

func TestRootOpenGame(t *testing.T) {
	r := New(testSnap(), Options{})
	r.Update(tea.WindowSizeMsg{Width: 118, Height: 30})
	r.Update(screens.OpenGameMsg{InstallationID: 1})
	if got := r.Shell().Stack().Top().Title(); got != "Subnautica" {
		t.Fatalf("top = %q, want Subnautica", got)
	}
	if !strings.Contains(ansi.Strip(r.View().Content), "Loadout A") {
		t.Fatal("game screen did not render the loadout")
	}
	r.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	if got := r.Shell().Stack().Top().Title(); got != "Home" {
		t.Fatalf("after esc top = %q, want Home", got)
	}
}

func TestRootCreateLoadoutDialog(t *testing.T) {
	fake := &fakeActions{snap: testSnap()}
	r := New(testSnap(), Options{Actions: fake})
	r.Update(tea.WindowSizeMsg{Width: 118, Height: 30})
	r.Update(screens.OpenGameMsg{InstallationID: 1}) // Game screen

	feed(r, tea.KeyPressMsg{Text: "n", Code: 'n'})
	if !r.Shell().DialogActive() {
		t.Fatal("n did not open the new-loadout dialog")
	}
	for _, ch := range "Speedrun" {
		r.Update(tea.KeyPressMsg{Text: string(ch), Code: ch})
	}
	r.Update(tea.KeyPressMsg{Code: tea.KeyEnter}) // blur the input
	feed(r, tea.KeyPressMsg{Code: tea.KeyEnter})  // confirm Create
	if fake.created != "Speedrun" {
		t.Fatalf("created name = %q, want Speedrun", fake.created)
	}
}

func TestRootDeleteLoadoutConfirm(t *testing.T) {
	fake := &fakeActions{snap: testSnap()}
	r := New(testSnap(), Options{Actions: fake})
	r.Update(tea.WindowSizeMsg{Width: 118, Height: 30})
	r.Update(screens.OpenGameMsg{InstallationID: 1})

	// delete (doc 03/18: `x` here is unmanage, so delete uses the Delete key).
	feed(r, tea.KeyPressMsg{Code: tea.KeyDelete})
	if !r.Shell().DialogActive() {
		t.Fatal("delete did not open the delete confirm")
	}
	feed(r, tea.KeyPressMsg{Code: tea.KeyEscape})
	if fake.deleted {
		t.Fatal("esc deleted the loadout")
	}

	// confirm: default is Cancel; move to Delete and enter.
	feed(r, tea.KeyPressMsg{Code: tea.KeyDelete})
	r.Update(tea.KeyPressMsg{Code: tea.KeyRight})
	feed(r, tea.KeyPressMsg{Code: tea.KeyEnter})
	if !fake.deleted {
		t.Fatal("delete was not executed")
	}
}

// TestRootGameScreenXUnmanages — doc 03/18 reserve `x` on the Game screen for
// unmanage; delete-loadout moved to the Delete key.
func TestRootGameScreenXUnmanages(t *testing.T) {
	fake := &fakeActions{snap: testSnap()}
	r := New(testSnap(), Options{Actions: fake})
	r.Update(tea.WindowSizeMsg{Width: 118, Height: 30})
	r.Update(screens.OpenGameMsg{InstallationID: 1})

	feed(r, tea.KeyPressMsg{Text: "x", Code: 'x'})
	if !r.Shell().DialogActive() {
		t.Fatal("x did not open the unmanage confirm")
	}
	r.Update(tea.KeyPressMsg{Code: tea.KeyRight})
	feed(r, tea.KeyPressMsg{Code: tea.KeyEnter})
	if !fake.unmanaged {
		t.Fatal("unmanage was not executed")
	}
	if fake.deleted {
		t.Fatal("x deleted a loadout")
	}
	if got := r.Shell().Stack().Top().Title(); got != "Games" {
		t.Fatalf("after unmanage top = %q, want Games (navigation reset)", got)
	}
}

// TestRootEmptyLoadoutNameCreatesNothing — doc 18:30.
func TestRootEmptyLoadoutNameCreatesNothing(t *testing.T) {
	fake := &fakeActions{snap: testSnap()}
	r := New(testSnap(), Options{Actions: fake})
	r.Update(tea.WindowSizeMsg{Width: 118, Height: 30})
	feed(r, screens.OpenGameMsg{InstallationID: 1})

	feed(r, tea.KeyPressMsg{Text: "n", Code: 'n'})
	feed(r, tea.KeyPressMsg{Code: tea.KeyEnter}) // blur the empty input
	feed(r, tea.KeyPressMsg{Code: tea.KeyEnter}) // confirm Create
	if fake.created != "" {
		t.Fatalf("empty name created %q", fake.created)
	}
	// Drain the queued bus event (the real event loop's waitForEvent does this).
	if cmd := r.Shell().Init(); cmd != nil {
		if msg := cmd(); msg != nil {
			r.Update(msg)
		}
	}
	if !strings.Contains(ansi.Strip(r.View().Content), "name empty") {
		t.Fatalf("empty-name warn toast not shown:\n%s", ansi.Strip(r.View().Content))
	}
}

func TestRootUnmanageConfirm(t *testing.T) {
	fake := &fakeActions{snap: testSnap()}
	r := New(testSnap(), Options{Actions: fake})
	r.Update(tea.WindowSizeMsg{Width: 118, Height: 30})
	feed(r, tea.KeyPressMsg{Text: "g", Code: 'g'})

	feed(r, tea.KeyPressMsg{Text: "x", Code: 'x'})
	if !r.Shell().DialogActive() {
		t.Fatal("x did not open the unmanage confirm")
	}
	r.Update(tea.KeyPressMsg{Code: tea.KeyRight})
	feed(r, tea.KeyPressMsg{Code: tea.KeyEnter})
	if !fake.unmanaged {
		t.Fatal("unmanage was not executed")
	}
}

func TestRootToggleAndApply(t *testing.T) {
	fake := &fakeActions{snap: testSnap()}
	r := New(testSnap(), Options{Actions: fake})
	r.Update(tea.WindowSizeMsg{Width: 118, Height: 30})

	feed(r, screens.OpenGameMsg{InstallationID: 1})
	feed(r, screens.OpenLoadoutMsg{LoadoutID: 11})
	if got := r.Shell().Stack().Top().Title(); got != "Loadout A" {
		t.Fatalf("top = %q, want Loadout A", got)
	}

	feed(r, tea.KeyPressMsg{Text: " ", Code: ' '})
	if fake.toggled != 101 || fake.toggleEnabled {
		t.Fatalf("toggle = %d/%v, want 101/false", fake.toggled, fake.toggleEnabled)
	}

	// `a` opens the apply confirm (doc 18: Cancel · Show diff · Apply);
	// the default is Cancel, so walk to Apply and confirm.
	feed(r, tea.KeyPressMsg{Text: "a", Code: 'a'})
	if !r.Shell().DialogActive() {
		t.Fatal("a did not open the apply confirm")
	}
	if fake.applied {
		t.Fatal("apply ran before confirmation")
	}
	r.Update(tea.KeyPressMsg{Code: tea.KeyRight})
	r.Update(tea.KeyPressMsg{Code: tea.KeyRight})
	feed(r, tea.KeyPressMsg{Code: tea.KeyEnter})
	if !fake.applied {
		t.Fatal("apply was not executed")
	}
}

func TestRootApplyCancelDoesNothing(t *testing.T) {
	fake := &fakeActions{snap: testSnap()}
	r := New(testSnap(), Options{Actions: fake})
	r.Update(tea.WindowSizeMsg{Width: 118, Height: 30})
	feed(r, screens.OpenGameMsg{InstallationID: 1})
	feed(r, screens.OpenLoadoutMsg{LoadoutID: 11})

	feed(r, tea.KeyPressMsg{Text: "a", Code: 'a'})
	if !r.Shell().DialogActive() {
		t.Fatal("a did not open the apply confirm")
	}
	feed(r, tea.KeyPressMsg{Code: tea.KeyEscape})
	if fake.applied {
		t.Fatal("cancelled apply still ran")
	}
}

// TestShellCtrlCQuitsThroughDialog — doc 16:7 promises ctrl+C always quits;
// before the fix the dialog focus trap swallowed it (P1-7).
func TestShellCtrlCQuitsThroughDialog(t *testing.T) {
	fake := &fakeActions{snap: testSnap()}
	r := New(testSnap(), Options{Actions: fake})
	r.Update(tea.WindowSizeMsg{Width: 118, Height: 30})
	feed(r, screens.OpenGameMsg{InstallationID: 1})

	feed(r, tea.KeyPressMsg{Text: "n", Code: 'n'})
	if !r.Shell().DialogActive() {
		t.Fatal("n did not open a dialog")
	}
	_, cmd := r.Update(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
	if cmd == nil {
		t.Fatal("ctrl+C was swallowed by the dialog")
	}
}

// TestRootBusyGuard — a second mutating action must not start while the
// first is in flight (P0-1, TUI half).
func TestRootBusyGuard(t *testing.T) {
	fake := &fakeActions{snap: testSnap()}
	r := New(testSnap(), Options{Actions: fake})

	first := r.runAction(jobSpec{kind: "sync", label: "one"}, func(context.Context) (string, error) { return "✓ one", nil })
	if first == nil {
		t.Fatal("first action did not start")
	}
	if second := r.runAction(jobSpec{kind: "sync", label: "two"}, func(context.Context) (string, error) {
		t.Fatal("second action ran while busy")
		return "", nil
	}); second != nil {
		t.Fatal("second action started while busy")
	}
	if msg := first(); msg == nil {
		t.Fatal("first action produced no result")
	} else {
		r.Update(msg)
	}
	if third := r.runAction(jobSpec{kind: "sync", label: "three"}, func(context.Context) (string, error) { return "✓ three", nil }); third == nil {
		t.Fatal("actions did not resume after the first completed")
	}
}

// TestRootActionErrorStillReloads — a partially committed action must refresh
// the visible world even when it returns an error (P2-16).
func TestRootActionErrorStillReloads(t *testing.T) {
	fake := &fakeActions{snap: testSnap()}
	r := New(testSnap(), Options{Actions: fake})
	cmd := r.runAction(jobSpec{kind: "sync", label: "err"}, func(context.Context) (string, error) { return "", context.Canceled })
	if cmd == nil {
		t.Fatal("action did not start")
	}
	res, ok := cmd().(actionResultMsg)
	if !ok {
		t.Fatalf("result = %T", cmd())
	}
	if !res.reload {
		t.Fatal("error result did not request a reload")
	}
	_, reload := r.Update(res)
	if reload == nil {
		t.Fatal("error result did not produce a snapshot reload")
	}
}

// blockingApplyActions keeps an apply job live until its context is cancelled.
type blockingApplyActions struct {
	fakeActions
	started chan struct{}
}

func (f *blockingApplyActions) Apply(ctx context.Context, _ int64) (string, error) {
	close(f.started)
	<-ctx.Done()
	return "", ctx.Err()
}

// startApplyJob drives the Mods screen through the apply confirm and returns
// the action command (the job is already running; do not execute the command
// until the test is ready to wait for it).
func startApplyJob(t *testing.T, r *Root) tea.Cmd {
	t.Helper()
	r.Update(tea.WindowSizeMsg{Width: 118, Height: 30})
	feed(r, screens.OpenGameMsg{InstallationID: 1})
	feed(r, screens.OpenLoadoutMsg{LoadoutID: 11})
	feed(r, tea.KeyPressMsg{Text: "a", Code: 'a'})
	r.Update(tea.KeyPressMsg{Code: tea.KeyRight})
	r.Update(tea.KeyPressMsg{Code: tea.KeyRight})
	_, cmd := r.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("apply produced no job command")
	}
	return cmd
}

func TestRootApplyRunsAsJobAndCancels(t *testing.T) {
	fake := &blockingApplyActions{
		fakeActions: fakeActions{snap: testSnap()},
		started:     make(chan struct{}),
	}
	r := New(testSnap(), Options{Actions: fake})
	cmd := startApplyJob(t, r)

	select {
	case <-fake.started:
	case <-time.After(2 * time.Second):
		t.Fatal("apply job did not start")
	}
	live := r.Jobs().Jobs()
	if len(live) != 1 {
		t.Fatalf("live jobs = %d, want 1", len(live))
	}

	// ctrl+J opens the live panel with the job row.
	r.Update(tea.KeyPressMsg{Code: 'j', Mod: tea.ModCtrl})
	o, ok := r.Shell().CurrentOverlay().(*shell.JobsOverlay)
	if !ok {
		t.Fatalf("ctrl+J opened %T, want *JobsOverlay", r.Shell().CurrentOverlay())
	}
	if view := ansi.Strip(o.View(100, 20)); !strings.Contains(view, "Apply Loadout A") {
		t.Fatalf("jobs panel missing the apply job:\n%s", view)
	}

	r.jobAction(live[0].ID(), shell.JobCancel)
	if msg := cmd(); msg == nil {
		t.Fatal("cancelled job produced no result")
	} else {
		r.Update(msg)
	}
	if r.busy {
		t.Fatal("busy flag stayed set after job cancellation")
	}
}

func TestRootNexusLoginFlow(t *testing.T) {
	fake := &fakeActions{snap: testSnap()}
	r := New(testSnap(), Options{Actions: fake})
	r.Update(tea.WindowSizeMsg{Width: 118, Height: 30})

	r.Update(shell.LoginIntentMsg{Intent: shell.LoginOpen})
	o, ok := r.Shell().CurrentOverlay().(*shell.LoginOverlay)
	if !ok || o.Phase() != shell.LoginStart {
		t.Fatalf("overlay = %#v", r.Shell().CurrentOverlay())
	}

	// Cancel · Use API key · Paste callback… → select Paste and open it.
	r.Update(tea.KeyPressMsg{Code: tea.KeyTab})
	r.Update(tea.KeyPressMsg{Code: tea.KeyTab})
	r.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if o.Phase() != shell.LoginPaste {
		t.Fatalf("phase = %v", o.Phase())
	}
	r.Update(tea.PasteMsg{Content: "nxm://oauth/callback?code=the-code&state=test"})
	_, cmd := r.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("submit returned no command")
	}
	_, resultCmd := r.Update(cmd()) // overlay intent -> root starts the exchange
	if resultCmd == nil {
		t.Fatal("login exchange returned no command")
	}
	r.Update(resultCmd()) // exchange result -> success state
	if fake.nexusCallback != "nxm://oauth/callback?code=the-code&state=test" {
		t.Fatalf("callback = %q", fake.nexusCallback)
	}
	if o.Phase() != shell.LoginSuccess {
		t.Fatalf("phase after submit = %v", o.Phase())
	}
	// Close returns to the previous screen.
	if _, closeCmd := r.Update(tea.KeyPressMsg{Code: tea.KeyEnter}); closeCmd != nil {
		r.Update(closeCmd())
	}
	if r.Shell().OverlayActive() {
		t.Fatal("overlay did not close")
	}
}

func TestRootAuthExpiredReprompts(t *testing.T) {
	fake := &fakeActions{snap: testSnap()}
	r := New(testSnap(), Options{Actions: fake})
	r.Update(tea.WindowSizeMsg{Width: 118, Height: 30})
	r.Update(authExpiredMsg{})
	o, ok := r.Shell().CurrentOverlay().(*shell.LoginOverlay)
	if !ok {
		t.Fatalf("no login overlay: %#v", r.Shell().CurrentOverlay())
	}
	if !strings.Contains(o.Error(), "session expired") {
		t.Fatalf("expired overlay error = %q", o.Error())
	}
}

func TestRootNexusStatusSegment(t *testing.T) {
	r := sized(t)
	if !strings.Contains(ansi.Strip(r.View().Content), "⚡ not logged in") {
		t.Fatalf("missing logged-out status:\n%s", ansi.Strip(r.View().Content))
	}
	snap := testSnap()
	snap.NexusAuth = screens.NexusAuthSummary{LoggedIn: true}
	r.Update(snapshotMsg{snap: snap})
	if !strings.Contains(ansi.Strip(r.View().Content), "⚡ Nexus") {
		t.Fatalf("missing logged-in status:\n%s", ansi.Strip(r.View().Content))
	}
}

func TestRootDownloadsScreenAndStatus(t *testing.T) {
	r := sized(t)
	snap := testSnap()
	snap.Downloads = []screens.DownloadSummary{{
		ID: "dl-1", Name: "Ordinator", Game: "Skyrim SE",
		FileSize: 15 << 20, Progress: 0.45, Rate: 3.2 * 1024 * 1024, Status: "running",
	}}
	r.Update(snapshotMsg{snap: snap})
	content := ansi.Strip(r.View().Content)
	if !strings.Contains(content, "⇣ 1 active") || !strings.Contains(content, "45%") {
		t.Fatalf("missing download status segment:\n%s", content)
	}
	feed(r, tea.KeyPressMsg{Text: "d", Code: 'd'})
	if got := r.Shell().Stack().Top().Title(); got != "Downloads" {
		t.Fatalf("top = %q, want Downloads", got)
	}
	if !strings.Contains(ansi.Strip(r.View().Content), "Ordinator") {
		t.Fatalf("downloads row missing")
	}
}

func TestRootLibraryNavigationAndInstallDialog(t *testing.T) {
	snap := testSnap()
	snap.Library = []screens.LibraryItemSummary{{
		ID: 7, Name: "SkyUI", Version: "5.2", Source: "nexus", Size: 4 << 20,
		InstalledIn: 0,
	}}
	r := New(snap, Options{Build: shell.BuildInfo{Version: "1.0.0"}})
	r.Update(tea.WindowSizeMsg{Width: 118, Height: 30})

	feed(r, tea.KeyPressMsg{Text: "l", Code: 'l'})
	if got := r.Shell().Stack().Top().Title(); got != "Library" {
		t.Fatalf("top screen = %q, want Library", got)
	}

	feed(r, tea.KeyPressMsg{Code: tea.KeyEnter})
	d := r.Shell().CurrentDialog()
	if d == nil || !strings.Contains(d.Spec().Title, "SkyUI") {
		t.Fatalf("install dialog = %+v", d)
	}
	if !strings.Contains(strings.Join(d.Spec().Body, " "), "Loadout A") {
		t.Fatalf("dialog body lacks the install target: %+v", d.Spec().Body)
	}
}

func TestRootFomodWizardSelectionReachesAction(t *testing.T) {
	snap := testSnap()
	snap.Library = []screens.LibraryItemSummary{{ID: 7, Name: "Faster Scanning", Version: "7.0", Source: "nexus"}}
	cfg := &fomodengine.Config{
		ModuleName: "Faster Scanning",
		Steps: []fomodengine.Step{{
			Name: "Scanning Options",
			Groups: []fomodengine.Group{{
				Name: "Speed", Type: fomodengine.SelectExactlyOne,
				Options: []fomodengine.Option{
					{Name: "1 sec", Type: fomodengine.TypeOptional},
					{Name: "Instant", Type: fomodengine.TypeOptional},
				},
			}},
		}},
	}
	fake := &fakeActions{snap: snap, fomodCfg: cfg}
	r := New(snap, Options{Actions: fake})
	r.Update(tea.WindowSizeMsg{Width: 118, Height: 30})
	feed(r, tea.KeyPressMsg{Text: "l", Code: 'l'})
	feed(r, tea.KeyPressMsg{Code: tea.KeyEnter}) // open install confirm
	r.Update(tea.KeyPressMsg{Code: tea.KeyRight})
	r.Update(tea.KeyPressMsg{Code: tea.KeyEnter}) // confirm install -> FOMOD overlay
	if _, ok := r.Shell().CurrentOverlay().(*shell.FomodOverlay); !ok {
		t.Fatalf("overlay = %T, want FomodOverlay", r.Shell().CurrentOverlay())
	}
	// Select the second option, then walk to the Install button.
	r.Update(tea.KeyPressMsg{Text: "j", Code: 'j'})
	r.Update(tea.KeyPressMsg{Text: " ", Code: ' '})
	r.Update(tea.KeyPressMsg{Code: tea.KeyTab})
	feed(r, tea.KeyPressMsg{Code: tea.KeyEnter})
	if fake.fomodSel == nil || !fake.fomodSel.Steps[0].Groups[0].Options[1] {
		t.Fatalf("selection did not reach the action: %+v", fake.fomodSel)
	}
	if fake.installedItem != 7 {
		t.Fatalf("installed item = %d, want 7", fake.installedItem)
	}
}

func TestRootLibraryInstallWithoutContextWarns(t *testing.T) {
	r := New(screens.Snapshot{Library: []screens.LibraryItemSummary{{ID: 7, Name: "SkyUI"}}}, Options{})
	r.Update(tea.WindowSizeMsg{Width: 118, Height: 30})
	// The library screen is reachable even with no games; a direct install
	// intent must surface the wireframe's "no loadout context" warning.
	feed(r, tea.KeyPressMsg{Text: "l", Code: 'l'})
	feed(r, tea.KeyPressMsg{Code: tea.KeyEnter})
	// Drain the queued bus event into the shell toast (the real loop has a
	// standing waitForEvent; tests must not execute the blocking Init).
	if cmd := r.Shell().Init(); cmd != nil {
		if msg := cmd(); msg != nil {
			r.Update(msg)
		}
	}
	content := ansi.Strip(r.View().Content)
	if !strings.Contains(content, "No loadout context") {
		t.Fatalf("missing no-context warning:\n%s", content)
	}
}

func TestRootProtocolMessageToasts(t *testing.T) {
	r := New(testSnap(), Options{})
	r.Update(tea.WindowSizeMsg{Width: 118, Height: 30})
	r.Update(protocolMsg{args: []string{"nxm://no-mans-sky/mods/1/files/2"}})
	if cmd := r.Shell().Init(); cmd != nil {
		if msg := cmd(); msg != nil {
			r.Update(msg)
		}
	}
	if !strings.Contains(ansi.Strip(r.View().Content), "Nexus mod link") {
		t.Fatal("protocol link did not surface a toast")
	}
}

func TestRootProtocolOAuthFeedsLogin(t *testing.T) {
	fake := &fakeActions{snap: testSnap()}
	r := New(testSnap(), Options{Actions: fake})
	r.Update(tea.WindowSizeMsg{Width: 118, Height: 30})
	r.Update(shell.LoginIntentMsg{Intent: shell.LoginOpen}) // fake flow state = "test"

	cmd := r.routeProtocol("nxm://oauth/callback?code=c&state=test")
	if cmd == nil {
		t.Fatal("matching oauth callback did not start the exchange")
	}
	r.Update(cmd())
	if fake.nexusCallback != "nxm://oauth/callback?code=c&state=test" {
		t.Fatalf("callback = %q", fake.nexusCallback)
	}
}

func TestRootProtocolOAuthWrongState(t *testing.T) {
	fake := &fakeActions{snap: testSnap()}
	r := New(testSnap(), Options{Actions: fake})
	r.Update(tea.WindowSizeMsg{Width: 118, Height: 30})
	r.Update(shell.LoginIntentMsg{Intent: shell.LoginOpen})
	if cmd := r.routeProtocol("nxm://oauth/callback?code=c&state=wrong"); cmd != nil {
		t.Fatal("wrong-state callback started an exchange")
	}
	// Drain both queued events (OAuth URL log + the warning).
	for i := 0; i < 2; i++ {
		if cmd := r.Shell().Init(); cmd != nil {
			if msg := cmd(); msg != nil {
				r.Update(msg)
			}
		}
	}
	if !strings.Contains(ansi.Strip(r.View().Content), "no login is pending") {
		t.Fatalf("missing mismatch warning:\n%s", ansi.Strip(r.View().Content))
	}
}

func TestRootModProtocolStartsDownload(t *testing.T) {
	snap := testSnap()
	snap.NexusAuth = screens.NexusAuthSummary{APIKeySet: true}
	fake := &fakeActions{snap: snap}
	r := New(snap, Options{Actions: fake})
	r.Update(tea.WindowSizeMsg{Width: 118, Height: 30})
	cmd := r.routeProtocol("nxm://skyrimspecialedition/mods/123/files/456?key=k&expires=9999999999")
	if cmd == nil {
		t.Fatal("mod link did not queue a download")
	}
	r.Update(cmd())
	if fake.nexusDownload.ModID != 123 || fake.nexusDownload.FileID != 456 {
		t.Fatalf("download = %+v", fake.nexusDownload)
	}
}

func TestRootModProtocolWithoutAuthQueuesLogin(t *testing.T) {
	fake := &fakeActions{snap: testSnap()}
	r := New(testSnap(), Options{Actions: fake})
	r.Update(tea.WindowSizeMsg{Width: 118, Height: 30})
	r.routeProtocol("nxm://skyrimspecialedition/mods/123/files/456?key=k&expires=9999999999")
	if !r.Shell().OverlayActive() {
		t.Fatal("mod link without auth did not open login")
	}
	if r.pendingNXMMod == nil || r.pendingNXMMod.ModID != 123 {
		t.Fatalf("pending = %+v", r.pendingNXMMod)
	}
	// A successful login continues the queued download.
	_, cmd := r.Update(loginResultMsg{text: "✓ Logged in"})
	if cmd == nil {
		t.Fatal("login result did not continue the pending download")
	}
	msg := cmd()
	if batch, ok := msg.(tea.BatchMsg); ok {
		for _, c := range batch {
			if c == nil {
				continue
			}
			if m := c(); m != nil {
				r.Update(m)
			}
		}
	} else if msg != nil {
		r.Update(msg)
	}
	if fake.nexusDownload.ModID != 123 || fake.nexusDownload.FileID != 456 {
		t.Fatalf("pending download = %+v", fake.nexusDownload)
	}
}

func TestRootProtocolTestAndCollection(t *testing.T) {
	r := New(testSnap(), Options{})
	r.Update(tea.WindowSizeMsg{Width: 118, Height: 30})
	r.routeProtocol("nxm://protocol-test/?id=abc")
	if cmd := r.Shell().Init(); cmd != nil {
		if msg := cmd(); msg != nil {
			r.Update(msg)
		}
	}
	if !strings.Contains(ansi.Strip(r.View().Content), "protocol registration works") {
		t.Fatalf("missing protocol-test toast:\n%s", ansi.Strip(r.View().Content))
	}
	r.routeProtocol("nxm://skyrimspecialedition/collections/foo/revisions/3")
	if cmd := r.Shell().Init(); cmd != nil {
		if msg := cmd(); msg != nil {
			r.Update(msg)
		}
	}
	if !strings.Contains(ansi.Strip(r.View().Content), "Nexus collection link") {
		t.Fatalf("missing collection toast:\n%s", ansi.Strip(r.View().Content))
	}
}

func TestRootDiffAndLaunch(t *testing.T) {
	fake := &fakeActions{snap: testSnap()}
	r := New(testSnap(), Options{Actions: fake})
	r.Update(tea.WindowSizeMsg{Width: 118, Height: 30})
	feed(r, screens.OpenGameMsg{InstallationID: 1})
	feed(r, screens.OpenLoadoutMsg{LoadoutID: 11})

	feed(r, tea.KeyPressMsg{Text: "d", Code: 'd'})
	if !r.Shell().OverlayActive() {
		t.Fatal("d did not open the diff overlay")
	}
	txt, ok := r.Shell().CurrentOverlay().(*shell.TextOverlay)
	if !ok {
		t.Fatalf("overlay = %T, want *TextOverlay", r.Shell().CurrentOverlay())
	}
	if !strings.Contains(ansi.Strip(txt.View(80, 24)), "G1Probe/a.txt") {
		t.Fatal("diff overlay missing the pending path")
	}
	r.Update(tea.KeyPressMsg{Code: tea.KeyEscape})

	feed(r, tea.KeyPressMsg{Text: "l", Code: 'l'})
	if !fake.launched {
		t.Fatal("launch was not executed")
	}
}

// TestRootFomodPresetPrefillsWizard — the saved preset reaches the wizard and
// is shown as a restore notice (4.4).
func TestRootFomodPresetPrefillsWizard(t *testing.T) {
	snap := testSnap()
	snap.Library = []screens.LibraryItemSummary{{ID: 7, Name: "Faster Scanning", Version: "7.0", Source: "nexus"}}
	cfg := &fomodengine.Config{
		ModuleName: "Faster Scanning",
		Steps: []fomodengine.Step{{
			Name: "Scanning Options",
			Groups: []fomodengine.Group{{
				Name: "Speed", Type: fomodengine.SelectExactlyOne,
				Options: []fomodengine.Option{
					{Name: "1 sec", Type: fomodengine.TypeOptional},
					{Name: "Instant", Type: fomodengine.TypeOptional},
				},
			}},
		}},
	}
	preset := &fomodengine.Preset{Type: "fomod", Options: []fomodengine.PresetStep{{
		Name: "Scanning Options", Groups: []fomodengine.PresetGroup{{
			Name: "Speed", Choices: []fomodengine.PresetChoice{{Name: "Instant", Idx: 1}},
		}},
	}}}
	fake := &fakeActions{snap: snap, fomodCfg: cfg, fomodPreset: preset}
	r := New(snap, Options{Actions: fake})
	r.Update(tea.WindowSizeMsg{Width: 118, Height: 30})
	feed(r, tea.KeyPressMsg{Text: "l", Code: 'l'})
	feed(r, tea.KeyPressMsg{Code: tea.KeyEnter}) // install confirm
	r.Update(tea.KeyPressMsg{Code: tea.KeyRight})
	r.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	o, ok := r.Shell().CurrentOverlay().(*shell.FomodOverlay)
	if !ok {
		t.Fatalf("overlay = %T", r.Shell().CurrentOverlay())
	}
	if sel := o.Selection(); !sel.Steps[0].Groups[0].Options[1] {
		t.Fatalf("preset did not prefill: %+v", sel)
	}
	if view := ansi.Strip(o.View(100, 24)); !strings.Contains(view, "preset restored") {
		t.Fatalf("restore notice missing:\n%s", view)
	}
}

func TestRootLibraryBulkUpdateConfirm(t *testing.T) {
	snap := testSnap()
	snap.Library = []screens.LibraryItemSummary{
		{ID: 1, Name: "Mod A", Source: "nexus", UpdateAvailable: true},
		{ID: 2, Name: "Mod B", Source: "nexus", UpdateAvailable: true},
	}
	fake := &fakeActions{snap: snap}
	r := New(snap, Options{Actions: fake})
	r.Update(tea.WindowSizeMsg{Width: 118, Height: 30})

	r.Update(screens.UpdateLibraryBatchMsg{Items: []screens.LibraryUpdateTarget{
		{ID: 1, Name: "Mod A"}, {ID: 2, Name: "Mod B"},
	}, Marked: true})
	d := r.Shell().CurrentDialog()
	if d == nil || !strings.Contains(d.Spec().Title, "2 marked") {
		t.Fatalf("batch dialog = %+v", d)
	}
	r.Update(tea.KeyPressMsg{Code: tea.KeyRight})
	feed(r, tea.KeyPressMsg{Code: tea.KeyEnter}) // Update (not keep-old)
	if len(fake.batchIDs) != 2 || fake.batchIDs[0] != 1 || fake.batchIDs[1] != 2 {
		t.Fatalf("batch ids = %v", fake.batchIDs)
	}
	if fake.batchKeepOld {
		t.Fatal("keep-old was set by the Update button")
	}
	if r.Shell().DialogActive() {
		t.Fatal("retry dialog opened without failures")
	}
}

func TestRootLibraryBulkUpdateRetryPrompt(t *testing.T) {
	snap := testSnap()
	snap.Library = []screens.LibraryItemSummary{
		{ID: 1, Name: "Mod A", Source: "nexus", UpdateAvailable: true},
		{ID: 2, Name: "Mod B", Source: "nexus", UpdateAvailable: true},
	}
	fake := &fakeActions{snap: snap, batchReport: UpdateReport{
		Requested: 2, Updated: 1,
		Failures: []UpdateFailure{{ItemID: 2, Name: "Mod B", Error: "boom"}},
	}}
	r := New(snap, Options{Actions: fake})
	r.Update(tea.WindowSizeMsg{Width: 118, Height: 30})

	r.Update(screens.UpdateLibraryBatchMsg{Items: []screens.LibraryUpdateTarget{
		{ID: 1, Name: "Mod A"}, {ID: 2, Name: "Mod B"},
	}})
	r.Update(tea.KeyPressMsg{Code: tea.KeyRight})
	feed(r, tea.KeyPressMsg{Code: tea.KeyEnter})

	d := r.Shell().CurrentDialog()
	if d == nil || !strings.Contains(d.Spec().Title, "failed") {
		t.Fatalf("retry dialog = %+v", d)
	}
	if !strings.Contains(strings.Join(d.Spec().Body, " "), "Mod B") {
		t.Fatalf("retry body lacks the failure: %+v", d.Spec().Body)
	}
	fake.batchIDs = nil
	r.Update(tea.KeyPressMsg{Code: tea.KeyRight})
	feed(r, tea.KeyPressMsg{Code: tea.KeyEnter})
	if len(fake.batchIDs) != 1 || fake.batchIDs[0] != 2 {
		t.Fatalf("retry ids = %v, want [2]", fake.batchIDs)
	}
}

func TestRootLibraryToggleUpdateHidden(t *testing.T) {
	snap := testSnap()
	snap.Library = []screens.LibraryItemSummary{{ID: 1, Name: "Mod A", Source: "nexus", UpdateAvailable: true}}
	fake := &fakeActions{snap: snap}
	r := New(snap, Options{Actions: fake})
	r.Update(tea.WindowSizeMsg{Width: 118, Height: 30})

	feed(r, screens.ToggleLibraryUpdateHiddenMsg{ItemID: 1, Name: "Mod A", Hidden: true})
	if fake.hiddenItem != 1 || !fake.hiddenValue {
		t.Fatalf("hidden = %d/%v", fake.hiddenItem, fake.hiddenValue)
	}
}
