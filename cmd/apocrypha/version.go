// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package main

import (
	"fmt"
	"io"
	"runtime"

	"github.com/spf13/cobra"
)

// buildInfo is the machine-readable build/version payload (`apocrypha version`).
type buildInfo struct {
	Version string `json:"version"`
	Go      string `json:"go"`
	OS      string `json:"os"`
	Arch    string `json:"arch"`
	Source  string `json:"source,omitempty"`
	Prefix  string `json:"install_prefix,omitempty"`
}

func currentBuildInfo() buildInfo {
	return buildInfo{
		Version: version,
		Go:      runtime.Version(),
		OS:      runtime.GOOS,
		Arch:    runtime.GOARCH,
		Source:  sourceDir,
		Prefix:  installPrefix,
	}
}

// newVersionCmd is the detailed version/build report (the cobra --version flag
// stays as the one-line form).
func newVersionCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Show version and build information",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			out := cmd.OutOrStdout()
			info := currentBuildInfo()
			if jsonOutput {
				return renderJSON(out, info)
			}
			printBuildInfo(out, info)
			return nil
		},
	}
}

func printBuildInfo(w io.Writer, b buildInfo) {
	fmt.Fprintf(w, "apocrypha %s\n", b.Version)
	fmt.Fprintf(w, "  go:       %s %s/%s\n", b.Go, b.OS, b.Arch)
	if b.Source != "" {
		fmt.Fprintf(w, "  source:   %s\n", b.Source)
	} else {
		fmt.Fprintln(w, "  source:   (release build)")
	}
	if b.Prefix != "" {
		fmt.Fprintf(w, "  prefix:   %s\n", b.Prefix)
	}
	if b.Source != "" {
		fmt.Fprintln(w, "  update:   apocrypha update --check")
	} else {
		fmt.Fprintln(w, "  update:   packaged release (download-based self-update lands in 7.5)")
	}
}
