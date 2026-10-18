// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors
//
// apocrypha is a spec-driven Go port of Apocrypha (GPL-3.0-only), itself a hard fork
// of the archived Nexus Mods App. See NOTICE.md for provenance and lineage.

package main

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/app"
)

// Stamped at build time via -ldflags (see the Makefile's LDFLAGS).
var (
	version       = "dev"
	sourceDir     string // checkout this dev build came from (for `apocrypha update`)
	installPrefix string // PREFIX used for `make install`
)

func main() {
	app.SetVersion(version)
	if err := newRootCmd().Execute(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func newRootCmd() *cobra.Command {
	root := &cobra.Command{
		Use:   "apocrypha [nxm://... | ror2mm://...]",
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
	root.AddCommand(newGameCmd())
	root.AddCommand(newLoadoutCmd())
	root.AddCommand(newLaunchCmd())
	root.AddCommand(newUpdateCmd())
	root.AddCommand(newVersionCmd())
	// D16: stable machine-readable output — the G1 gate harness asserts on
	// JSON, never prose.
	root.PersistentFlags().BoolVar(&jsonOutput, "json", false,
		"render output as JSON (stable contract for scripting — the G1 harness)")
	return root
}

// jsonOutput is the global --json flag (D16).
var jsonOutput bool

func runRoot(cmd *cobra.Command, args []string) error {
	if len(args) > 0 {
		// Protocol-link handoff (nxm://, ror2mm://) is wired in Phase 3 via the
		// single-instance socket (spec: Analysis 05 §6, Plan 02 §5).
		return fmt.Errorf("protocol links are not handled yet (Phase 3): %s", args[0])
	}
	// The Bubble Tea shell arrives in Phase 2 (Work/02-Plan/03-Roadmap-and-Phases.md).
	out := cmd.OutOrStdout()
	fmt.Fprintf(out, "apocrypha %s — Phase 1 headless-core build.\n", version)
	fmt.Fprintln(out, "The interactive TUI arrives in Phase 2; use `apocrypha status` to verify the datastore boots.")
	return nil
}
