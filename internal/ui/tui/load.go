// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package tui

import (
	"context"
	"fmt"
	"sort"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/app"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/download"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/games/detect"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/sync/executor"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/screens"
)

// LoadSnapshot reads the managed installations (with loadout summaries) and the
// store-detected installations. Read-only; failures degrade to empty sections so
// the screens show guidance instead of a broken frame. (Async refresh lands with
// the jobs bridge, 2.3.)
func LoadSnapshot(ctx context.Context, svc *app.Services) screens.Snapshot {
	var snap screens.Snapshot

	if managed, err := svc.Games.List(ctx); err == nil {
		for _, rec := range managed {
			g := screens.ManagedGame{ID: rec.ID, Name: rec.Name, Path: rec.Path, StoreID: rec.StoreID}
			synced, _ := svc.SyncState.Get(ctx, rec.ID)
			if los, err := svc.Loadouts.ListVisible(ctx, rec.ID); err == nil {
				g.Loadouts = len(los)
				activeID, hasActive, _ := svc.Manager.ActiveLoadout(ctx, rec.ID)
				for _, lo := range los {
					sum := screens.LoadoutSummary{
						ID: lo.ID, InstallationID: rec.ID, Name: lo.Name, ShortName: lo.ShortName,
						LastApplied: lo.LastAppliedAt, AppliedRev: synced.LastSyncedTx,
					}
					if diff, err := svc.DiffLoadout(ctx, lo.ID); err == nil {
						sum.PendingKnown = true
						for _, e := range diff {
							if e.Change != executor.ChangeNone {
								sum.Pending++
							}
						}
					}
					if hasActive && lo.ID == activeID {
						sum.Active = true
						g.Active = lo.Name
					}
					if groups, err := svc.Loadouts.Groups(ctx, lo.ID); err == nil {
						disabled := make(map[int64]bool, len(groups))
						for _, grp := range groups {
							disabled[grp.ID] = grp.Disabled
						}
						for _, grp := range groups {
							parentDisabled := false
							if grp.ParentID != nil {
								parentDisabled = disabled[*grp.ParentID]
							}
							items, err := svc.Loadouts.Items(ctx, grp.ID)
							if err != nil {
								continue
							}
							for _, it := range items {
								sum.Items = append(sum.Items, screens.ItemSummary{
									ID:      it.ID,
									Group:   grp.Name,
									Name:    it.Name,
									Enabled: !it.Disabled && !grp.Disabled && !parentDisabled,
								})
							}
						}
					}
					g.LoadoutList = append(g.LoadoutList, sum)
				}
			}
			snap.Managed = append(snap.Managed, g)
		}
	}

	if items, err := svc.Library.List(ctx); err == nil {
		ids := make([]int64, len(items))
		for i := range items {
			ids[i] = items[i].ID
		}
		usages, _ := svc.Library.Usages(ctx, ids)
		byItem := map[int64]map[int64]string{} // item → loadout → "Loadout (Game)"
		for _, u := range usages {
			if byItem[u.ItemID] == nil {
				byItem[u.ItemID] = map[int64]string{}
			}
			byItem[u.ItemID][u.LoadoutID] = fmt.Sprintf("%s (%s)", u.LoadoutName, u.GameName)
		}
		for _, it := range items {
			sum := screens.LibraryItemSummary{
				ID: it.ID, Name: it.Name, Version: it.Version, Source: it.Source,
				Size: it.Size, IsArchive: it.IsArchive, UpdateAvailable: it.UpdateAvailable, UpdateHidden: it.UpdateHidden,
			}
			for _, name := range byItem[it.ID] {
				sum.Usages = append(sum.Usages, name)
			}
			sort.Strings(sum.Usages)
			sum.InstalledIn = len(byItem[it.ID])
			snap.Library = append(snap.Library, sum)
		}
	}

	if svc.Downloads != nil {
		snap.Downloads = downloadSummaries(svc.Downloads.List())
	}

	if st, err := svc.NexusAuth.Status(ctx); err == nil {
		snap.NexusAuth = screens.NexusAuthSummary{
			LoggedIn: st.LoggedIn, Expired: st.Expired, ExpiresAt: st.ExpiresAt,
			APIKeySet: st.APIKeySet, APIKeyStored: st.APIKeyStored, APIKeyEnv: st.APIKeyEnv,
		}
	}

	if rate := svc.NexusAPI.Traffic.Snapshot(); rate.Seen {
		snap.NexusRate = screens.NexusRateSummary{
			Seen: true, HourlyLimit: rate.HourlyLimit, HourlyRemaining: rate.HourlyRemaining,
			DailyLimit: rate.DailyLimit, DailyRemaining: rate.DailyRemaining,
		}
	}

	if installs, err := detect.MustDetect(); err == nil {
		for _, in := range installs {
			d := screens.DetectedGame{
				Name:      in.Name,
				StoreID:   in.StoreID,
				TargetOS:  string(in.TargetOS),
				Path:      in.Path,
				Supported: in.Game != nil,
			}
			for _, m := range snap.Managed {
				if m.StoreID == d.StoreID && m.Path == d.Path {
					d.Managed = true
					d.ID = m.ID
					break
				}
			}
			snap.Detected = append(snap.Detected, d)
		}
	}

	// Journal history for the Revisions screen, presented newest-first like
	// the C# revisions page (Analysis 03 §Revisions).
	if revs, err := svc.Revisions(ctx); err == nil {
		for i := len(revs) - 1; i >= 0; i-- {
			snap.Revisions = append(snap.Revisions, screens.RevisionSummary{
				ID: revs[i].ID, Label: revs[i].Label, CreatedAt: revs[i].CreatedAt,
				Entries: revs[i].Entries, Added: revs[i].Added, Removed: revs[i].Removed,
			})
		}
	}

	return snap
}

// downloadSummaries converts the download manager's rows for the Downloads
// screen snapshot.
func downloadSummaries(rows []download.Info) []screens.DownloadSummary {
	out := make([]screens.DownloadSummary, 0, len(rows))
	for _, d := range rows {
		out = append(out, screens.DownloadSummary{
			ID: d.ID, Name: d.Name, Game: d.Game, FileSize: d.FileSize,
			DownloadedBytes: d.DownloadedBytes, Progress: d.Progress, Rate: d.Rate,
			Status: d.Status, Error: d.Error, CompletedAt: d.CompletedAt,
		})
	}
	return out
}
