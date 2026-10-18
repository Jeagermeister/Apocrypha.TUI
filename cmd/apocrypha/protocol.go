// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package main

import (
	"errors"
	"fmt"
	"os/exec"
	"strings"

	"github.com/spf13/cobra"
)

// associateRunner is the test seam for the xdg-settings call. The real
// implementation sets the default handler for a scheme; registration is
// deliberately explicit (2.7) — installing Apocrypha never changes the
// user's default browser/desktop handlers behind their back.
var associateRunner = func(scheme, desktopFile string) error {
	cmd := exec.Command("xdg-settings", "set", "default-url-scheme-handler", scheme, desktopFile)
	out, err := cmd.CombinedOutput()
	if err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return fmt.Errorf("xdg-settings not found — install xdg-utils")
		}
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			return err
		}
		return fmt.Errorf("%w: %s", err, msg)
	}
	return nil
}

func newAssociateNxmCmd() *cobra.Command {
	return newAssociateCmd("nxm", "Nexus Mods")
}

func newAssociateRor2mmCmd() *cobra.Command {
	return newAssociateCmd("ror2mm", "Thunderstore")
}

// newAssociateCmd builds one explicit protocol-association verb. The desktop
// file ships with MimeType=x-scheme-handler/{nxm,ror2mm}; this verb makes it
// the default handler, which is the user-visible half of "one-click install".
// The hardened registration flow (installed-path guards, stale-entry cleanup,
// wrapper-script escaping) is Phase 3.3.
func newAssociateCmd(scheme, label string) *cobra.Command {
	var desktopFile string
	cmd := &cobra.Command{
		Use:   "associate-" + scheme,
		Short: "Associate " + scheme + ":// with Apocrypha (" + label + ")",
		Long: "Register Apocrypha as the default handler for " + scheme + ":// links.\n" +
			"This is explicit: installing the app never changes your defaults. The\n" +
			"apocrypha.desktop entry must already be installed (`make install` or the\n" +
			"distribution package). Phase 3.3 adds the full xdg registration guards.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := associateRunner(scheme, desktopFile); err != nil {
				return fmt.Errorf("associate-%s: %w (is %q installed? run `make install` or install the package first)", scheme, err, desktopFile)
			}
			out := cmd.OutOrStdout()
			if jsonOutput {
				return renderJSON(out, map[string]any{
					"scheme": scheme, "desktop_file": desktopFile, "associated": true,
				})
			}
			fmt.Fprintf(out, "✓ %s:// now opens Apocrypha via %s\n", scheme, desktopFile)
			fmt.Fprintln(out, "  (the running TUI receives the link through the single-instance socket)")
			return nil
		},
	}
	cmd.Flags().StringVar(&desktopFile, "desktop-file", "apocrypha.desktop",
		"desktop entry to register as the default handler")
	return cmd
}
