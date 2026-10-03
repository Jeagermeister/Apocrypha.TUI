// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package loadout

import (
	"context"
	"testing"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/store/cas"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/store/journal"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/sync/executor"
)

func TestBuildDesiredWinnerAndFilters(t *testing.T) {
	ctx := context.Background()
	s, j, _ := newTestStore(t)
	l, _ := s.Create(ctx, 1, "")

	// low-priority mod: shared.txt = "loser" + unique file
	g1, _ := s.AddModGroup(ctx, l.ID, "Low")
	it1, _ := s.CreateItemWithFiles(ctx, g1.ID, "low item", []NewFile{
		{TargetPath: "shared.txt", SHA256: "aaaa", Size: 5},
		{TargetPath: "low-only.txt", SHA256: "bbbb", Size: 3},
	})
	// high-priority mod wins shared.txt (Synchronizer.sql:66-69 — higher
	// group priority first, file id DESC tiebreak)
	g2, _ := s.AddModGroup(ctx, l.ID, "High")
	s.CreateItemWithFiles(ctx, g2.ID, "high item", []NewFile{
		{TargetPath: "shared.txt", SHA256: "cccc", Size: 9},
	})
	// a disabled item's files must not appear
	g3, _ := s.AddModGroup(ctx, l.ID, "DisabledMod")
	it3, _ := s.CreateItemWithFiles(ctx, g3.ID, "off item", []NewFile{
		{TargetPath: "disabled.txt", SHA256: "dddd", Size: 1},
	})
	if _, _, err := s.SetEnabled(ctx, l.ID, []int64{it3.ID}, nil, false); err != nil {
		t.Fatal(err)
	}
	// an overrides-group file must NOT appear here — the executor folds
	// layer 2 through the OverrideStore (D16 option a)
	revise(t, j, "override", func(jtx *journal.Tx) error {
		return NewOverrideStore(s).JournalPut(ctx, jtx, executor.OverrideEntry{
			LoadoutID: l.ID, Path: "ingested.txt", Kind: executor.OverrideKindFile,
			SHA256: "eeee", Size: 2,
		})
	})
	_ = it1

	hooks := DesiredHooks{
		GameFiles: func(context.Context, int64) ([]executor.DesiredFile, error) {
			return []executor.DesiredFile{{Path: "game.dat", Layer: executor.LayerGame, Hash: cas.Hash("ff"), Size: 1}}, nil
		},
		Intrinsics: func(context.Context, int64) ([]executor.DesiredFile, error) {
			return []executor.DesiredFile{{Path: "plugins.txt", Layer: executor.LayerIntrinsic}}, nil
		},
	}
	got, err := s.BuildDesired(ctx, l.ID, hooks)
	if err != nil {
		t.Fatal(err)
	}
	byPath := map[string]executor.DesiredFile{}
	for _, d := range got {
		byPath[d.Path] = d
	}
	if w := byPath["shared.txt"]; w.Hash != "cccc" || w.Priority != 2 || w.Layer != executor.LayerMod {
		t.Errorf("shared.txt winner = %+v, want the HIGH group's file (priority 2)", w)
	}
	if _, ok := byPath["low-only.txt"]; !ok {
		t.Error("the losing mod's unique file must still be desired")
	}
	if _, ok := byPath["disabled.txt"]; ok {
		t.Error("disabled item's files must not be desired (Synchronizer.sql:73)")
	}
	if _, ok := byPath["ingested.txt"]; ok {
		t.Error("overrides-group files must NOT come from BuildDesired — the executor folds them (D16)")
	}
	if g := byPath["game.dat"]; g.Layer != executor.LayerGame {
		t.Errorf("game hook passthrough = %+v", g)
	}
	if i := byPath["plugins.txt"]; i.Layer != executor.LayerIntrinsic {
		t.Errorf("intrinsic hook passthrough = %+v", i)
	}
	// Seq = files.id → deterministic (item.Id DESC tiebreak analog)
	if byPath["shared.txt"].Seq == 0 {
		t.Error("Seq must carry the file id")
	}
}

func TestBuildDesiredDisabledGroupExcluded(t *testing.T) {
	ctx := context.Background()
	s, _, _ := newTestStore(t)
	l, _ := s.Create(ctx, 1, "")
	g, _ := s.AddModGroup(ctx, l.ID, "Mod")
	s.CreateItemWithFiles(ctx, g.ID, "item", []NewFile{{TargetPath: "x.txt", SHA256: "aa", Size: 1}})
	if _, _, err := s.SetEnabled(ctx, l.ID, nil, []int64{g.ID}, false); err != nil {
		t.Fatal(err)
	}
	got, err := s.BuildDesired(ctx, l.ID, DesiredHooks{})
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range got {
		if d.Path == "x.txt" {
			t.Error("files of a disabled group must not be desired")
		}
	}
}
