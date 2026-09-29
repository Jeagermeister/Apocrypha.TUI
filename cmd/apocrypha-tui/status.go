// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/spf13/cobra"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/config"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/store/db"
)

// datastoreFile is the SQLite file inside Paths.DataDir (Plan 02 §2 layout:
// <data>/apocrypha.db with CAS blobs under <data>/cas/).
func datastoreFile(cfg *config.Config) string {
	return filepath.Join(cfg.Paths.DataDir, "apocrypha.db")
}

func newStatusCmd() *cobra.Command {
	var showFingerprint bool
	cmd := &cobra.Command{
		Use:   "status",
		Short: "Boot the datastore and report its state (Phase 0 gate G0)",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runStatus(cmd, showFingerprint)
		},
	}
	cmd.Flags().BoolVar(&showFingerprint, "fingerprint", false, "dump the schema fingerprint (drift-guard golden source)")
	return cmd
}

func runStatus(cmd *cobra.Command, showFingerprint bool) error {
	ctx, cancel := context.WithTimeout(cmd.Context(), 30*time.Second)
	defer cancel()
	out := cmd.OutOrStdout()

	cfg, err := config.Load()
	if err != nil {
		return err
	}
	if _, err := os.Stat(cfg.File); err == nil {
		fmt.Fprintf(out, "config file:   %s\n", cfg.File)
	} else {
		fmt.Fprintf(out, "config file:   %s (absent — defaults active)\n", cfg.File)
	}
	fmt.Fprintf(out, "data dir:      %s\n", cfg.Paths.DataDir)
	fmt.Fprintf(out, "state dir:     %s\n", cfg.Paths.StateDir)
	fmt.Fprintf(out, "log level:     %s\n", cfg.Settings.LogLevel)

	d, err := db.Open(ctx, datastoreFile(cfg))
	if err != nil {
		return err
	}
	defer func() { _ = d.Close() }()

	fmt.Fprintf(out, "datastore:     %s\n", d.Path())
	fmt.Fprintf(out, "schema:        %s (migrations applied)\n", d.SchemaVersion())

	var revisions, refs int
	if err := d.SQL().QueryRowContext(ctx, `SELECT COUNT(*) FROM revisions`).Scan(&revisions); err != nil {
		return err
	}
	if err := d.SQL().QueryRowContext(ctx, `SELECT COUNT(*) FROM cas_refs`).Scan(&refs); err != nil {
		return err
	}
	fmt.Fprintf(out, "revisions:     %d\n", revisions)
	fmt.Fprintf(out, "cas refs:      %d\n", refs)

	blobs, blobBytes := countBlobs(filepath.Join(cfg.Paths.DataDir, "cas", "blobs"))
	fmt.Fprintf(out, "cas blobs:     %d (%s on disk)\n", blobs, humanBytes(blobBytes))

	if showFingerprint {
		fp, err := d.Fingerprint(ctx)
		if err != nil {
			return err
		}
		fmt.Fprintln(out, "--- schema fingerprint ---")
		fmt.Fprint(out, fp)
	}
	return nil
}

func countBlobs(root string) (files int, bytes int64) {
	_ = filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return nil // store may not exist yet — status must not fail on it
		}
		if !d.IsDir() {
			if info, err := d.Info(); err == nil {
				files++
				bytes += info.Size()
			}
		}
		return nil
	})
	return files, bytes
}

func humanBytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(n)/float64(div), "KMGTPE"[exp])
}
