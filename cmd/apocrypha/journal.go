// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package main

import (
	"context"
	"fmt"
	"io"
	"strconv"

	"github.com/spf13/cobra"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/app"
)

// newJournalCmd is the global history surface. Revert lives here rather than
// under `loadout` because the journal is one linear history across every
// loadout and installation (D23): a per-loadout revert silently rewound the
// others, so the verb and its confirmation now say so.
func newJournalCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "journal",
		Short: "Inspect and rewind the global revision journal",
	}
	cmd.AddCommand(newJournalRevertCmd())
	return cmd
}

func newJournalRevertCmd() *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:   "revert <revision>",
		Short: "Rewind the GLOBAL journal to a revision (ALL loadouts)",
		Long: "Inverse-applies every journal entry after <revision> in one new revision.\n\n" +
			"This is GLOBAL: it rewinds ALL loadouts on ALL installations. A 'loadout\n" +
			"revert' could never be per-loadout — the journal is one linear history — so\n" +
			"the verb moved here and requires --yes. The disk is NOT touched: sync or\n" +
			"reset each affected loadout afterwards to converge it.\n\n" +
			"Pass --yes to confirm; without it the command refuses.",
		Args: cobra.ExactArgs(1),
		RunE: withServices(func(ctx context.Context, _ *app.App, svc *app.Services, out io.Writer, args []string) error {
			if !yes {
				return fmt.Errorf("journal revert rewinds ALL loadouts — re-run with --yes to confirm")
			}
			toRev, err := strconv.ParseInt(args[0], 10, 64)
			if err != nil {
				return fmt.Errorf("revision must be a number: %w", err)
			}
			newRev, installations, err := svc.RevertJournal(ctx, toRev)
			if err != nil {
				return err
			}
			if jsonOutput {
				return renderJSON(out, map[string]any{
					"reverted_to":   toRev,
					"revision":      newRev,
					"installations": installations,
				})
			}
			fmt.Fprintf(out, "reverted the GLOBAL journal to revision %d (new revision %d)\n", toRev, newRev)
			fmt.Fprintf(out, "rolled back applied-state snapshots for %d installation(s)\n", len(installations))
			fmt.Fprintln(out, "disk is unchanged — sync or reset each affected loadout to converge")
			return nil
		}),
	}
	cmd.Flags().BoolVar(&yes, "yes", false, "confirm the GLOBAL revert (required)")
	return cmd
}
