// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors
//
// apocrypha is a spec-driven Go port of Apocrypha (GPL-3.0-only), itself a hard fork
// of the archived Nexus Mods App. See NOTICE.md for provenance and lineage.

package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/app"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/instance"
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
		// Protocol links are positional args to the root, not subcommands
		// (without this Cobra rejects `apocrypha nxm://…` as an unknown
		// command before RunE ever sees it — D28).
		Args: cobra.ArbitraryArgs,
		RunE: runRoot,
	}
	root.AddCommand(newStatusCmd())
	root.AddCommand(newDiagnosticsCmd())
	root.AddCommand(newGameCmd())
	root.AddCommand(newLoadoutCmd())
	root.AddCommand(newLibraryCmd())
	root.AddCommand(newJournalCmd())
	root.AddCommand(newLaunchCmd())
	root.AddCommand(newUpdateCmd())
	root.AddCommand(newUninstallCmd())
	root.AddCommand(newVersionCmd())
	root.AddCommand(newAssociateNxmCmd())
	root.AddCommand(newAssociateRor2mmCmd())
	root.AddCommand(newNexusCmd())
	// D16: stable machine-readable output — the G1 gate harness asserts on
	// JSON, never prose.
	root.PersistentFlags().BoolVar(&jsonOutput, "json", false,
		"render output as JSON (stable contract for scripting — the G1 harness)")
	return root
}

// jsonOutput is the global --json flag (D16).
var jsonOutput bool

func runRoot(cmd *cobra.Command, args []string) error {
	ctx := cmd.Context()
	if ctx == nil {
		ctx = context.Background()
	}
	for _, a := range args {
		if !isProtocolLink(a) {
			return fmt.Errorf("unrecognized argument %q (expected nxm:// or ror2mm://)", a)
		}
	}

	// Headless frame capture must work beside a running TUI (docs/CI), so the
	// dump path deliberately bypasses the singleton.
	if os.Getenv("APOCRYPHA_TUI_DUMP") != "" {
		return runTUI(ctx, nil, args)
	}

	out := cmd.OutOrStdout()
	interactive := tuiAvailable()
	if !interactive && len(args) == 0 {
		fmt.Fprintf(out, "apocrypha %s — no TTY; the interactive TUI needs a terminal.\n", version)
		fmt.Fprintln(out, "Use `apocrypha --help` for commands, or `apocrypha status` to verify the datastore.")
		return nil
	}

	opts := instance.DefaultOptions()
	inst, err := instance.Acquire(opts)
	if errors.Is(err, instance.ErrAlreadyRunning) {
		if len(args) > 0 {
			if ferr := instance.Forward(opts, args); ferr != nil {
				return fmt.Errorf("hand off to the running instance: %w", ferr)
			}
			fmt.Fprintln(out, "handed off to the running Apocrypha instance")
			return nil
		}
		fmt.Fprintln(out, "Apocrypha is already running.")
		return nil
	}
	if err != nil {
		return err
	}
	defer func() { _ = inst.Close() }()

	if !interactive {
		// We acquired the lock but cannot show a TUI in this process (the
		// browser handoff with no running instance). Release via defer and
		// explain; Phase 3's registration may launch a terminal instead.
		return fmt.Errorf("no running Apocrypha instance to handle %s — start the TUI first", args[0])
	}
	return runTUI(ctx, inst, args)
}

func isProtocolLink(s string) bool {
	return strings.HasPrefix(s, "nxm://") || strings.HasPrefix(s, "ror2mm://")
}
