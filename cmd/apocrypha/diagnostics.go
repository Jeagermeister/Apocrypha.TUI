// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package main

import (
	"context"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/app"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/diagnosis"
)

// newDiagnosticsCmd is the headless form of the F5 diagnostics screen — the
// same emitter report, for scripts and live-check evidence (P1-5, free NXM).
func newDiagnosticsCmd() *cobra.Command {
	var gameRef, loadoutRef string
	var verbose bool
	cmd := &cobra.Command{
		Use:   "diagnostics",
		Short: "Run the health check (storage, CAS, journal, Proton/BepInEx, Nexus, handlers)",
		Long: "Run the same health-report emitters as the TUI's F5 screen.\n" +
			"With --game/--loadout the installation and loadout checks join the\n" +
			"workspace checks (storage, config, schema, CAS, journal, Nexus,\n" +
			"protocol handler, downloads). Read-only.",
		Args: cobra.NoArgs,
		RunE: withServices(func(ctx context.Context, _ *app.App, svc *app.Services, out io.Writer, _ []string) error {
			var instID, loadoutID int64
			if gameRef != "" {
				inst, err := resolveInstallation(ctx, svc, gameRef)
				if err != nil {
					return err
				}
				instID = inst.ID
			}
			if loadoutRef != "" {
				l, err := resolveLoadout(ctx, svc, gameRef, loadoutRef)
				if err != nil {
					return err
				}
				loadoutID = l.ID
				if instID == 0 {
					instID = l.InstallationID
				}
			}

			rep := svc.Diagnose(ctx, instID, loadoutID)
			if jsonOutput {
				return renderJSON(out, diagnosticsToJSON(rep))
			}
			errors, warnings, infos := rep.Counts()
			fmt.Fprintf(out, "%d error · %d warn · %d info · %s\n\n",
				errors, warnings, infos, rep.Duration.Round(time.Millisecond))
			for _, d := range rep.Entries {
				fmt.Fprintf(out, "%-8s %s  [%s]\n", d.Severity.Label(), d.Title, d.Source)
				if verbose && d.Detail != "" {
					for _, line := range strings.Split(d.Detail, "\n") {
						fmt.Fprintln(out, "         "+line)
					}
					fmt.Fprintln(out)
				}
			}
			return nil
		}),
	}
	cmd.Flags().StringVar(&gameRef, "game", "", "installation id or steam appid (adds installation checks)")
	cmd.Flags().StringVar(&loadoutRef, "loadout", "", "loadout id or name (adds loadout checks; implies its installation)")
	cmd.Flags().BoolVar(&verbose, "verbose", false, "include each entry's plaintext detail")
	return cmd
}

type diagnosticJSON struct {
	Severity string `json:"severity"`
	Title    string `json:"title"`
	Source   string `json:"source"`
	Detail   string `json:"detail,omitempty"`
	ID       string `json:"id,omitempty"`
}

type diagnosticsReportJSON struct {
	GeneratedAt string           `json:"generated_at"`
	DurationMS  int64            `json:"duration_ms"`
	Errors      int              `json:"errors"`
	Warnings    int              `json:"warnings"`
	Infos       int              `json:"infos"`
	Entries     []diagnosticJSON `json:"entries"`
}

func diagnosticsToJSON(rep diagnosis.Report) diagnosticsReportJSON {
	errors, warnings, infos := rep.Counts()
	out := diagnosticsReportJSON{
		GeneratedAt: rep.GeneratedAt.UTC().Format(time.RFC3339),
		DurationMS:  rep.Duration.Milliseconds(),
		Errors:      errors, Warnings: warnings, Infos: infos,
		Entries: make([]diagnosticJSON, 0, len(rep.Entries)),
	}
	for _, d := range rep.Entries {
		out.Entries = append(out.Entries, diagnosticJSON{
			Severity: d.Severity.String(), Title: d.Title, Source: d.Source, Detail: d.Detail, ID: d.ID,
		})
	}
	return out
}
