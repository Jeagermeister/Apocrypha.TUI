// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strconv"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/app"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/domain/game"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/domain/loadout"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/games/detect"
)

// newGameCmd builds the `game` noun (D16 noun-verb tree).
func newGameCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "game",
		Short: "Inspect and manage detected game installations",
	}
	cmd.AddCommand(newGameListCmd(), newGameManageCmd(), newGameUnmanageCmd(), newGameRebaselineCmd())
	return cmd
}

func newGameRebaselineCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "rebaseline <installation-id|appid>",
		Short: "Re-adopt the game folder as the baseline (after a game update)",
		Long: "Wave-1 hashdb substitute (migration 0006): the baseline is the game-files\n" +
			"layer for sync — the first sync adopts it automatically. After a GAME UPDATE\n" +
			"the changed files diverge from the old baseline (syncs warn but never\n" +
			"restore over updates); rebaseline adopts the new version. Best run while\n" +
			"no loadout is applied (`loadout reset` first) so deployed mods don't get\n" +
			"baked into the baseline.",
		Args: cobra.ExactArgs(1),
		RunE: withServices(func(ctx context.Context, _ *app.App, svc *app.Services, out io.Writer, args []string) error {
			inst, err := resolveInstallation(ctx, svc, args[0])
			if err != nil {
				return err
			}
			n, err := svc.Rebaseline(ctx, inst.ID)
			if err != nil {
				return err
			}
			if jsonOutput {
				return renderJSON(out, map[string]any{"installation_id": inst.ID, "files": n})
			}
			fmt.Fprintf(out, "rebaselined installation %d: %d game file(s) adopted\n", inst.ID, n)
			return nil
		}),
	}
	return cmd
}

// gameListRow is the stable JSON contract of `game list` (D16 — the G1
// harness asserts on these field names).
type gameListRow struct {
	Name         string   `json:"name"`
	Store        string   `json:"store"`
	StoreID      string   `json:"store_id"`
	Supported    bool     `json:"supported"`
	GameID       string   `json:"game_id,omitempty"`
	Module       string   `json:"module,omitempty"`
	PrimaryFile  string   `json:"primary_file,omitempty"`
	Path         string   `json:"path"`
	TargetOS     string   `json:"target_os"`
	ProtonPrefix string   `json:"proton_prefix,omitempty"`
	SizeOnDisk   uint64   `json:"size_on_disk"`
	BuildID      string   `json:"build_id,omitempty"`
	LocatorIDs   []string `json:"locator_ids,omitempty"`
	DepotCache   string   `json:"depot_cache,omitempty"`
}

func toGameListRow(in game.Installation) gameListRow {
	row := gameListRow{
		Name:         in.Name,
		Store:        string(in.Store),
		StoreID:      in.StoreID,
		Supported:    in.Game != nil,
		Path:         in.Path,
		TargetOS:     string(in.TargetOS),
		ProtonPrefix: in.ProtonPrefix,
		SizeOnDisk:   in.SizeOnDisk,
		BuildID:      in.BuildID,
		LocatorIDs:   in.LocatorIDs,
		DepotCache:   in.DepotCache,
	}
	if in.Game != nil {
		row.GameID = in.Game.ID
		row.Module = string(in.Game.Module)
		row.PrimaryFile = in.Game.PrimaryFile
	}
	return row
}

func newGameListCmd() *cobra.Command {
	var steamRoot string
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List detected game installations (supported games annotated)",
		Long: "Detects fully-installed store apps (Steam wave 1) and annotates which\n" +
			"are supported by the registry — unsupported installs are listed too\n" +
			"(detected-unmanaged, mirroring the Games screen spec).",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			var (
				installs []game.Installation
				err      error
			)
			if steamRoot != "" {
				installs, err = detect.DetectFromRoot(steamRoot)
			} else {
				installs, err = detect.MustDetect()
			}
			if err != nil {
				return fmt.Errorf("game list: %w", err)
			}
			rows := make([]gameListRow, 0, len(installs))
			for _, in := range installs {
				rows = append(rows, toGameListRow(in))
			}
			// deterministic contract: sort by (store, numeric appid) —
			// detection order is stable, but the JSON contract must not
			// depend on filesystem enumeration
			sort.Slice(rows, func(i, j int) bool {
				if rows[i].Store != rows[j].Store {
					return rows[i].Store < rows[j].Store
				}
				a, errA := strconv.ParseUint(rows[i].StoreID, 10, 64)
				b, errB := strconv.ParseUint(rows[j].StoreID, 10, 64)
				if errA == nil && errB == nil {
					return a < b
				}
				return rows[i].StoreID < rows[j].StoreID
			})
			out := cmd.OutOrStdout()
			if jsonOutput {
				enc := json.NewEncoder(out)
				enc.SetIndent("", "  ")
				return enc.Encode(rows)
			}
			w := tabwriter.NewWriter(out, 2, 4, 2, ' ', 0)
			fmt.Fprintln(w, "SUPPORTED\tNAME\tSTORE:ID\tMODULE\tOS\tPATH")
			for _, r := range rows {
				sup := "-"
				mod := "-"
				if r.Supported {
					sup = "yes"
					mod = r.Module
				}
				fmt.Fprintf(w, "%s\t%s\t%s:%s\t%s\t%s\t%s\n", sup, r.Name, r.Store, r.StoreID, mod, r.TargetOS, r.Path)
			}
			return w.Flush()
		},
	}
	cmd.Flags().StringVar(&steamRoot, "steam-root", "",
		"detect from a specific Steam root instead of system discovery (fixtures, live-lane testing)")
	return cmd
}

// manageResult is the stable JSON contract of `game manage`.
type manageResult struct {
	InstallationID int64  `json:"installation_id"`
	GameID         string `json:"game_id"`
	LoadoutID      int64  `json:"loadout_id"`
	LoadoutName    string `json:"loadout_name"`
	ShortName      string `json:"short_name"`
	SyncRequested  bool   `json:"sync_requested"`
}

func newGameManageCmd() *cobra.Command {
	var steamRoot, name string
	var noSync bool
	cmd := &cobra.Command{
		Use:   "manage <appid>",
		Short: "Promote a detected installation to managed and create its first loadout",
		Long: "Detects the app, persists the installation, and creates the initial loadout.\n" +
			"Unless --no-sync, the first loadout applies immediately (ingesting the game\n" +
			"folder — LoadoutManager.cs:133-138). Wave-1 supported: SkyrimSE (489830),\n" +
			"Fallout 4 (377160).",
		Args: cobra.ExactArgs(1),
		RunE: withServices(func(ctx context.Context, _ *app.App, svc *app.Services, out io.Writer, args []string) error {
			appid := args[0]
			var (
				installs []game.Installation
				err      error
			)
			if steamRoot != "" {
				installs, err = detect.DetectFromRoot(steamRoot)
			} else {
				installs, err = detect.MustDetect()
			}
			if err != nil {
				return fmt.Errorf("game manage: %w", err)
			}
			var target *game.Installation
			for i := range installs {
				if installs[i].StoreID == appid {
					target = &installs[i]
					break
				}
			}
			if target == nil {
				return fmt.Errorf("game manage: no detected installation with appid %s — see `apocrypha game list`", appid)
			}
			if target.Game == nil {
				return fmt.Errorf("game manage: %q (appid %s) is not a supported game yet (wave 1: SkyrimSE 489830, Fallout 4 377160 — D9)", target.Name, appid)
			}
			installationID, err := svc.Games.Manage(ctx, *target, target.Game)
			if err != nil {
				return err
			}
			var l loadout.Loadout
			if noSync {
				l, err = svc.Loadouts.Create(ctx, installationID, name)
			} else {
				l, err = svc.Manager.CreateLoadout(ctx, installationID, name)
			}
			if err != nil {
				return fmt.Errorf("game manage: installation %d registered, but loadout creation failed: %w", installationID, err)
			}
			res := manageResult{
				InstallationID: installationID, GameID: target.Game.ID,
				LoadoutID: l.ID, LoadoutName: l.Name, ShortName: l.ShortName,
				SyncRequested: !noSync,
			}
			if jsonOutput {
				return renderJSON(out, res)
			}
			fmt.Fprintf(out, "managing %q as installation %d; created loadout %d (%q)\n",
				target.Name, installationID, l.ID, l.Name)
			if !noSync {
				fmt.Fprintln(out, "initial loadout applied (game folder indexed)")
			}
			return nil
		}),
	}
	cmd.Flags().StringVar(&steamRoot, "steam-root", "", "detect from a specific Steam root (fixtures, live-lane testing)")
	cmd.Flags().StringVar(&name, "name", "", "first loadout's name (default: \"Loadout A\")")
	cmd.Flags().BoolVar(&noSync, "no-sync", false, "create the loadout without applying it")
	return cmd
}

func newGameUnmanageCmd() *cobra.Command {
	var keepFiles, gc bool
	cmd := &cobra.Command{
		Use:   "unmanage <installation-id|appid>",
		Short: "Stop managing an installation (deactivate, delete loadouts, release pins)",
		Long: "The UnManage flow (LoadoutManager.cs:326-385): deactivate (sync + reset to\n" +
			"vanilla unless --keep-files), delete every loadout, retract sync/disk state,\n" +
			"release the game-backup CAS pins, drop the installation row. Backed-up\n" +
			"content stays in the CAS until GC (--gc runs it now).",
		Args: cobra.ExactArgs(1),
		RunE: withServices(func(ctx context.Context, _ *app.App, svc *app.Services, out io.Writer, args []string) error {
			inst, err := resolveInstallation(ctx, svc, args[0])
			if err != nil {
				return err
			}
			if err := svc.Manager.Unmanage(ctx, inst.ID, gcModeOf(gc), !keepFiles); err != nil {
				return err
			}
			if jsonOutput {
				return renderJSON(out, map[string]any{
					"unmanaged": inst.ID, "cleaned_game_folder": !keepFiles, "gc": gc,
				})
			}
			fmt.Fprintf(out, "unmanaged installation %d (%s)\n", inst.ID, inst.Name)
			if !keepFiles {
				fmt.Fprintln(out, "game folder reset toward vanilla (deployed/ingested files removed, backups kept in the CAS)")
			}
			return nil
		}),
	}
	cmd.Flags().BoolVar(&keepFiles, "keep-files", false, "leave the game folder as-is (skip deactivate/reset)")
	cmd.Flags().BoolVar(&gc, "gc", false, "run store garbage collection afterwards")
	return cmd
}
