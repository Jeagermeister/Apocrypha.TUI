// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/domain/loadout"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/jobs"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/store/cas"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/sync/executor"
)

// TestSyncLoadoutSerializedPerInstallation — two applies on one installation
// must serialize (the C# per-synchronizer lock that was not ported, P0-1).
// With the lock, exactly one run deploys the mod; the other sees a quiet
// steady state. Run under -race.
func TestSyncLoadoutSerializedPerInstallation(t *testing.T) {
	ctx := context.Background()
	svc, gameDir, instID := launchFixture(t)
	writeGameFile(t, gameDir, "Data/game.dat", "vanilla")

	hexMod := archiveMod(t, svc, "mod content")
	l, err := svc.Loadouts.Create(ctx, instID, "Main")
	if err != nil {
		t.Fatal(err)
	}
	g, err := svc.Loadouts.AddModGroup(ctx, l.ID, "Mod")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Loadouts.CreateItemWithFiles(ctx, g.ID, "mod", []loadout.NewFile{
		{TargetPath: "Data/mod.dat", SHA256: hexMod, Size: int64(len("mod content"))},
	}); err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	reports := make([]*executor.Report, 2)
	errs := make([]error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			reports[i], errs[i] = svc.SyncLoadout(ctx, l.ID)
		}(i)
	}
	wg.Wait()

	for i, err := range errs {
		if err != nil {
			t.Fatalf("sync %d: %v", i, err)
		}
	}
	extracted := reports[0].Extracted + reports[1].Extracted
	if extracted != 1 {
		t.Fatalf("extracted across concurrent syncs = %d, want 1 (calls must serialize)", extracted)
	}
	got, err := os.ReadFile(filepath.Join(gameDir, "Data", "mod.dat"))
	if err != nil || string(got) != "mod content" {
		t.Fatalf("deployed content = %q, %v", got, err)
	}
}

// TestDeleteActiveLoadoutIntegration — deleting the applied loadout must
// succeed, hard-delete the rows, clear the marker, and reset the disk. The
// manager tests stub the hooks; this exercises the real wiring (P1-3).
func TestDeleteActiveLoadoutIntegration(t *testing.T) {
	ctx := context.Background()
	svc, gameDir, instID := launchFixture(t)
	writeGameFile(t, gameDir, "Data/game.dat", "vanilla")

	hexMod := archiveMod(t, svc, "mod content")
	l, err := svc.Loadouts.Create(ctx, instID, "Main")
	if err != nil {
		t.Fatal(err)
	}
	g, err := svc.Loadouts.AddModGroup(ctx, l.ID, "Mod")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Loadouts.CreateItemWithFiles(ctx, g.ID, "mod", []loadout.NewFile{
		{TargetPath: "Data/mod.dat", SHA256: hexMod, Size: int64(len("mod content"))},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SyncLoadout(ctx, l.ID); err != nil {
		t.Fatalf("sync: %v", err)
	}
	if active, ok, _ := svc.Manager.ActiveLoadout(ctx, instID); !ok || active != l.ID {
		t.Fatalf("active loadout = %d/%v, want %d", active, ok, l.ID)
	}

	if err := svc.Manager.DeleteLoadout(ctx, l.ID, loadout.GcDoNotRun, true); err != nil {
		t.Fatalf("delete active loadout: %v", err)
	}
	if _, ok, _ := svc.Loadouts.Get(ctx, l.ID); ok {
		t.Error("loadout row still exists after delete")
	}
	if active, ok, _ := svc.Manager.ActiveLoadout(ctx, instID); ok {
		t.Errorf("marker still points at %d after delete", active)
	}
	if _, err := os.Stat(filepath.Join(gameDir, "Data", "mod.dat")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("deployed mod file survived the delete/reset: %v", err)
	}
	if got, err := os.ReadFile(filepath.Join(gameDir, "Data", "game.dat")); err != nil || string(got) != "vanilla" {
		t.Errorf("game file = %q, %v; want vanilla", got, err)
	}
}

// TestResetWithoutBaselineRefuses — a managed installation whose first sync
// never completed has no known vanilla state; reset must refuse rather than
// classify every file as a mod and delete it (P2-6).
func TestResetWithoutBaselineRefuses(t *testing.T) {
	ctx := context.Background()
	svc, gameDir, instID := launchFixture(t)
	writeGameFile(t, gameDir, "Data/game.dat", "vanilla")

	if _, err := svc.ResetInstallation(ctx, instID); !errors.Is(err, ErrNoBaseline) {
		t.Fatalf("reset error = %v, want ErrNoBaseline", err)
	}
	if got, err := os.ReadFile(filepath.Join(gameDir, "Data", "game.dat")); err != nil || string(got) != "vanilla" {
		t.Fatalf("game file changed by refused reset: %q, %v", got, err)
	}
}

type phaseReporter struct {
	mu   sync.Mutex
	msgs []string
}

func (p *phaseReporter) Report(_ float64, msg string) {
	p.mu.Lock()
	p.msgs = append(p.msgs, msg)
	p.mu.Unlock()
}

func (p *phaseReporter) WaitIfPaused(ctx context.Context) error { return ctx.Err() }

func (p *phaseReporter) messages() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string(nil), p.msgs...)
}

// TestSyncReportsJobPhases — the executor's phase reports reach a job reporter
// carried in the context (the TUI's jobs bridge).
func TestSyncReportsJobPhases(t *testing.T) {
	svc, gameDir, instID := launchFixture(t)
	writeGameFile(t, gameDir, "Data/game.dat", "vanilla")

	hexMod := archiveMod(t, svc, "mod content")
	l, err := svc.Loadouts.Create(context.Background(), instID, "Main")
	if err != nil {
		t.Fatal(err)
	}
	g, err := svc.Loadouts.AddModGroup(context.Background(), l.ID, "Mod")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Loadouts.CreateItemWithFiles(context.Background(), g.ID, "mod", []loadout.NewFile{
		{TargetPath: "Data/mod.dat", SHA256: hexMod, Size: int64(len("mod content"))},
	}); err != nil {
		t.Fatal(err)
	}

	rep := &phaseReporter{}
	ctx := jobs.WithReporter(context.Background(), rep)
	if _, err := svc.SyncLoadout(ctx, l.ID); err != nil {
		t.Fatalf("sync: %v", err)
	}
	joined := strings.Join(rep.messages(), "\n")
	for _, want := range []string{"indexing game folder", "planning merge", "applying loadout", "extracting"} {
		if !strings.Contains(joined, want) {
			t.Errorf("phase %q missing from reports:\n%s", want, joined)
		}
	}
}

// TestRunGCKeepsFreshBlob — production GC must pass a real grace so a blob
// ingested just before its reference commits survives (P1-1).
func TestRunGCKeepsFreshBlob(t *testing.T) {
	ctx := context.Background()
	svc, _, _ := launchFixture(t)
	h := archiveMod(t, svc, "freshly ingested, not yet referenced")
	if err := svc.runGC(ctx); err != nil {
		t.Fatalf("gc: %v", err)
	}
	if !svc.app.CAS.Exists(cas.Hash(h)) {
		t.Error("fresh unreferenced blob was collected — min-age grace missing in production wiring")
	}
}
