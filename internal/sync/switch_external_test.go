// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package sync

// 7.7 repro: external (game/user-written) state must survive loadout
// switches byte-identically — "game wins" (D46). The switch fast path must
// adopt such files into the target instead of deleting them (target lacks
// the path) or extracting a stale model copy over them (target holds an
// older hash). Both shapes were observed live on 2026-11-14 (the "deleted: 5"
// and "extracted: 2" sync reports).

import (
	"testing"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/domain/loadout"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/store/journal"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/sync/executor"
)

// declareGameWritten wires the fixture's game-written prefixes (D46).
func declareGameWritten(d *executor.Deps) {
	d.GameWrittenPaths = []string{"Binaries/SETTINGS"}
}

// TestSwitchKeepsExternalWritesTargetLacks — the live incident's shape: the
// game-written file is ingested into A after B was created, so B never saw
// the path. Switching to B must leave the file byte-identical.
func TestSwitchKeepsExternalWritesTargetLacks(t *testing.T) {
	f := newFixture(t, declareGameWritten)
	f.setLoadout(1, f.mod("Mod/x.dat", "mod", 0))
	f.sync(1)

	// The game writes its settings; the next sync ingests them as the
	// outgoing loadout's override.
	f.writeDisk("Binaries/SETTINGS/X.MXML", "fresh")
	if rep := f.sync(1); rep.Ingested != 1 {
		t.Fatalf("ingested = %d, want 1 (external write must be ingested)", rep.Ingested)
	}

	// B never saw the path.
	f.setLoadout(2)
	f.sync(2) // swap fast path: outgoing pre-sync + SwitchTo

	if got := f.readDisk("Binaries/SETTINGS/X.MXML"); got != "fresh" {
		t.Fatalf("game-written file after switch = %q, want %q — the switch must keep external state (game wins)", got, "fresh")
	}
	// The target adopts the external state (or the next sync would drop it).
	assertAdopted(t, f, 2, "Binaries/SETTINGS/X.MXML")
}

// assertAdopted checks the target loadout holds the path as a file override
// with the disk's content hash.
func assertAdopted(t *testing.T, f *fixture, loadoutID int64, path string) {
	t.Helper()
	got, ok, err := loadout.NewOverrideStore(f.los).Get(f.ctx, nil, loadoutID, path)
	if err != nil || !ok {
		t.Fatalf("override %s in loadout %d = %v, %v (want adopted)", path, loadoutID, ok, err)
	}
	if got.Kind != executor.OverrideKindFile || got.SHA256 != string(f.archived(f.readDisk(path))) {
		t.Fatalf("adopted override = %+v, want disk content hash", got)
	}
}

// TestSwitchKeepsExternalWritesTargetStale — the target holds an older model
// copy of the same path (the "extracted: 2" shape): the game's fresh write
// must win over the stale copy.
func TestSwitchKeepsExternalWritesTargetStale(t *testing.T) {
	f := newFixture(t, declareGameWritten)
	f.setLoadout(1, f.mod("Mod/x.dat", "mod", 0))
	f.sync(1)

	f.writeDisk("Binaries/SETTINGS/X.MXML", "fresh")
	if rep := f.sync(1); rep.Ingested != 1 {
		t.Fatalf("ingested = %d, want 1", rep.Ingested)
	}

	// B carries a stale override for the same path (created earlier) — with
	// a REAL archived blob, like the live incident's stored copies.
	f.ensureLoadoutRow(3)
	ov := loadout.NewOverrideStore(f.los)
	stale := f.archived("stale content")
	if _, err := f.j.Revise(f.ctx, "stale override", func(jtx *journal.Tx) error {
		return ov.JournalPut(f.ctx, jtx, executor.OverrideEntry{
			LoadoutID: 3, Path: "Binaries/SETTINGS/X.MXML",
			Kind: executor.OverrideKindFile, SHA256: string(stale), Size: 13,
		})
	}); err != nil {
		t.Fatal(err)
	}
	f.setLoadout(3)
	f.sync(3)

	if got := f.readDisk("Binaries/SETTINGS/X.MXML"); got != "fresh" {
		t.Fatalf("game-written file after switch = %q, want %q — a stale model copy must not clobber external state", got, "fresh")
	}
	assertAdopted(t, f, 3, "Binaries/SETTINGS/X.MXML")
}

// TestSwitchReportIncludesOutgoingWork (7.7 visibility): the outgoing
// pre-sync ingests external drift in its own revision; its counters must not
// vanish from the report the user sees.
func TestSwitchReportIncludesOutgoingWork(t *testing.T) {
	f := newFixture(t, declareGameWritten)
	f.setLoadout(1, f.mod("Mod/x.dat", "mod", 0))
	f.sync(1)

	// Game writes settings AFTER the last sync: only the switch's outgoing
	// pre-sync will see them.
	f.writeDisk("Binaries/SETTINGS/X.MXML", "fresh")
	f.setLoadout(2)
	rep := f.sync(2)

	if rep.Ingested < 1 {
		t.Fatalf("report ingested = %d, want >= 1 — the outgoing pre-sync's work must be visible", rep.Ingested)
	}
	if got := f.readDisk("Binaries/SETTINGS/X.MXML"); got != "fresh" {
		t.Fatalf("game-written file after switch = %q, want %q", got, "fresh")
	}
}
