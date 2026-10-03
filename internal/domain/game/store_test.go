// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package game

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/store/db"
)

func openRepo(t *testing.T) *Repo {
	t.Helper()
	d, err := db.Open(context.Background(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	t.Cleanup(func() { _ = d.Close() })
	return NewRepo(d.SQL())
}

func testInstallation() Installation {
	return Installation{
		Game:         BySteamAppID(489830),
		Store:        StoreSteam,
		StoreID:      "489830",
		Name:         "Skyrim Special Edition",
		Path:         "/games/skyrim",
		LocatorIDs:   []string{"777", "888"},
		TargetOS:     OSWindows,
		ProtonPrefix: "/games/compatdata/489830/pfx",
		DepotCache:   "/games/depotcache",
		BuildID:      "12345",
		SizeOnDisk:   13_000_000_000,
	}
}

func TestManageRoundtrip(t *testing.T) {
	ctx := context.Background()
	r := openRepo(t)
	in := testInstallation()

	id, err := r.Manage(ctx, in, in.Game)
	if err != nil {
		t.Fatalf("Manage: %v", err)
	}
	if id == 0 {
		t.Fatal("Manage returned id 0")
	}
	got, ok, err := r.Get(ctx, id)
	if err != nil || !ok {
		t.Fatalf("Get: %v %v", ok, err)
	}
	if got.GameID != "CreationEngine.SkyrimSE" || got.StoreID != "489830" ||
		got.TargetOS != OSWindows || got.ProtonPrefix != in.ProtonPrefix ||
		got.SizeOnDisk != in.SizeOnDisk || got.BuildID != "12345" {
		t.Errorf("roundtrip fields: %+v", got)
	}
	if len(got.LocatorIDs) != 2 || got.LocatorIDs[0] != "777" || got.LocatorIDs[1] != "888" {
		t.Errorf("locator ids: %v", got.LocatorIDs)
	}
	if got.ManagedAt.IsZero() {
		t.Error("managed_at not stamped")
	}

	// get-or-create: managing the same install again returns the SAME id
	// and refreshes fields (LoadoutManager.cs:55-74 semantics)
	updated := in
	updated.BuildID = "99999"
	id2, err := r.Manage(ctx, updated, updated.Game)
	if err != nil {
		t.Fatal(err)
	}
	if id2 != id {
		t.Errorf("re-manage created a second row: %d vs %d", id2, id)
	}
	got2, _, _ := r.Get(ctx, id)
	if got2.BuildID != "99999" {
		t.Errorf("re-manage did not refresh: %+v", got2)
	}
}

func TestManageUnsupportedRefused(t *testing.T) {
	ctx := context.Background()
	r := openRepo(t)
	in := testInstallation()
	in.Game = nil // detected-unmanaged
	if _, err := r.Manage(ctx, in, nil); err == nil {
		t.Error("managing an unsupported detection must fail")
	}
}

func TestListAndUnmanage(t *testing.T) {
	ctx := context.Background()
	r := openRepo(t)
	in := testInstallation()
	if _, err := r.Manage(ctx, in, in.Game); err != nil {
		t.Fatal(err)
	}
	second := in
	second.StoreID = "377160"
	second.Path = "/games/fo4"
	second.Name = "Fallout 4"
	second.Game = BySteamAppID(377160)
	if _, err := r.Manage(ctx, second, second.Game); err != nil {
		t.Fatal(err)
	}
	list, err := r.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 {
		t.Fatalf("list = %+v, want 2", list)
	}
	// ordered by name: Fallout 4 before Skyrim Special Edition
	if list[0].Name != "Fallout 4" {
		t.Errorf("list order: %+v", list[0])
	}
	if err := r.Unmanage(ctx, list[0].ID); err != nil {
		t.Fatal(err)
	}
	list2, _ := r.List(ctx)
	if len(list2) != 1 || list2[0].Name != "Skyrim Special Edition" {
		t.Errorf("after unmanage: %+v", list2)
	}
	// registry rows survive (games table is static reference data)
	if err := r.SeedGames(ctx); err != nil {
		t.Errorf("SeedGames must be idempotent: %v", err)
	}
}
