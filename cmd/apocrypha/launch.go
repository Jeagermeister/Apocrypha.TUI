// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package main

import (
	"context"
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/app"
)

// launchJSON is the stable --json contract of `launch` (D16/1.7).
type launchJSON struct {
	InstallationID int64       `json:"installation_id"`
	GameID         string      `json:"game_id"`
	LoadoutID      int64       `json:"loadout_id"`
	LoadoutName    string      `json:"loadout_name"`
	AppID          int         `json:"app_id"`
	GameArgs       []string    `json:"game_args"`
	PreSync        *reportJSON `json:"pre_sync,omitempty"`
	PostSync       *reportJSON `json:"post_sync,omitempty"`
	Notes          []string    `json:"notes,omitempty"`
	LaunchWaitMS   int64       `json:"launch_wait_ms"`
	LaunchError    string      `json:"launch_error,omitempty"`
}

// newLaunchCmd — `apocrypha launch`: the full play cycle (ToolManager.cs
// :44-57): pre-run apply → steam://run + reaper wait → post-run ingest of
// save edits / external changes. Blocks until the game exits.
func newLaunchCmd() *cobra.Command {
	var gameRef, loadoutRef string
	var cmd *cobra.Command
	cmd = &cobra.Command{
		Use:   "launch --game <appid|installation-id> [--loadout <id|name>] [-- <game args>...]",
		Short: "Apply a loadout, launch the game, and ingest changes after it exits",
		Long: "The full play cycle, headless (ToolManager.RunTool analog):\n" +
			"  1. pre-run sync applies the loadout (a non-active loadout rides the A→B\n" +
			"     swap fast-path; the exe-in-use gate refuses double-launches),\n" +
			"  2. the game starts via steam://run and the command BLOCKS until it exits\n" +
			"     (Steam reaper wait — Proton prefixes are handled by Steam itself),\n" +
			"  3. a post-run sync ingests save edits and external changes.\n\n" +
			"Game launch options go after `--` (e.g. launch --game 264710 -- -nointro).\n" +
			"Without --loadout the currently applied loadout is used.",
		Args: cobra.ArbitraryArgs,
		RunE: withServices(func(ctx context.Context, _ *app.App, svc *app.Services, out io.Writer, args []string) error {
			if gameRef == "" {
				return fmt.Errorf("launch needs --game <appid|installation-id>")
			}
			inst, err := resolveInstallation(ctx, svc, gameRef)
			if err != nil {
				return err
			}
			var (
				loadoutID   int64
				loadoutName string
			)
			if loadoutRef != "" {
				l, err := resolveLoadout(ctx, svc, gameRef, loadoutRef)
				if err != nil {
					return err
				}
				loadoutID, loadoutName = l.ID, l.Name
			}
			gameArgs := args
			if dash := cmd.ArgsLenAtDash(); dash >= 0 {
				gameArgs = args[dash:]
			}

			rep, launchErr := svc.LaunchInstallation(ctx, inst.ID, loadoutID, gameArgs)

			if jsonOutput {
				payload := launchJSON{
					InstallationID: inst.ID, GameID: inst.GameID,
					LoadoutID: loadoutID, LoadoutName: loadoutName,
					GameArgs: gameArgs,
				}
				if gameArgs == nil {
					payload.GameArgs = []string{}
				}
				if rep != nil {
					payload.LoadoutID = rep.LoadoutID
					payload.AppID = rep.AppID
					payload.Notes = rep.Notes
					payload.LaunchWaitMS = rep.LaunchWait.Milliseconds()
					if rep.PreSync != nil {
						rj := reportToJSON(rep.PreSync)
						payload.PreSync = &rj
					}
					if rep.PostSync != nil {
						rj := reportToJSON(rep.PostSync)
						payload.PostSync = &rj
					}
					if l, ok, _ := svc.Loadouts.Get(ctx, rep.LoadoutID); ok {
						payload.LoadoutName = l.Name
					}
				}
				if launchErr != nil {
					payload.LaunchError = launchErr.Error()
				}
				if err := renderJSON(out, payload); err != nil {
					return err
				}
				return launchErr // still surface failure as exit code
			}

			if rep == nil {
				return launchErr
			}
			if rep.PreSync != nil {
				fmt.Fprint(out, "pre-run apply:   ")
				renderReportText(out, rep.PreSync)
			}
			for _, note := range rep.Notes {
				fmt.Fprintln(out, "launch note:     "+note)
			}
			if launchErr != nil {
				return launchErr
			}
			fmt.Fprintln(out, "game exited — ingesting changes")
			if rep.PostSync != nil {
				fmt.Fprint(out, "post-run ingest: ")
				renderReportText(out, rep.PostSync)
			}
			return nil
		}),
	}
	cmd.Flags().StringVar(&gameRef, "game", "", "installation id or steam appid (required)")
	cmd.Flags().StringVar(&loadoutRef, "loadout", "", "loadout id or name (default: the applied loadout)")
	return cmd
}
