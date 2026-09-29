// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors
//
// apocrypha-tui is a spec-driven Go port of Apocrypha (GPL-3.0-only), itself a hard fork
// of the archived Nexus Mods App. See NOTICE.md for provenance and lineage.

package main

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/app"
)

// version is stamped at build time via -ldflags "-X main.version=...".
var version = "dev"

func main() {
	app.SetVersion(version)
	if err := newRootCmd().Execute(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func newRootCmd() *cobra.Command {
	root := &cobra.Command{
		Use:   "apocrypha-tui [nxm://... | ror2mm://...]",
		Short: "Apocrypha TUI — terminal-native mod manager",
		Long: "Apocrypha TUI is a terminal-native mod manager for Linux: git-like loadouts with\n" +
			"revisions/diff/revert, a 3-way-merge synchronizer that never blind-overwrites game\n" +
			"folders, content-addressed file storage, and Nexus Mods / Thunderstore / mod.io\n" +
			"integration with Proton-aware launching.\n\n" +
			"It is a clean-break Go rewrite of Apocrypha; see NOTICE.md for provenance.",
		Version:       version,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE:          runRoot,
	}
	root.AddCommand(newStatusCmd())
	return root
}

func runRoot(cmd *cobra.Command, args []string) error {
	if len(args) > 0 {
		// Protocol-link handoff (nxm://, ror2mm://) is wired in Phase 3 via the
		// single-instance socket (spec: Analysis 05 §6, Plan 02 §5).
		return fmt.Errorf("protocol links are not handled yet (Phase 3): %s", args[0])
	}
	// The Bubble Tea shell arrives in Phase 2 (Work/02-Plan/03-Roadmap-and-Phases.md).
	out := cmd.OutOrStdout()
	fmt.Fprintf(out, "apocrypha-tui %s — Phase 0 foundations build.\n", version)
	fmt.Fprintln(out, "The interactive TUI arrives in Phase 2; use `apocrypha-tui status` to verify the datastore boots.")
	return nil
}
