// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package main

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/domain/game"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/games/detect"
)

// newGameCmd builds the `game` noun (D16 noun-verb tree).
func newGameCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "game",
		Short: "Inspect and manage detected game installations",
	}
	cmd.AddCommand(newGameListCmd())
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
