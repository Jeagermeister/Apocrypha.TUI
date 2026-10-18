// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/spf13/cobra"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/app"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/theme"
)

func newStatusCmd() *cobra.Command {
	var showFingerprint bool
	cmd := &cobra.Command{
		Use:   "status",
		Short: "Boot the full app stack and report its state (Phase 0 gate G0)",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runStatus(cmd, showFingerprint)
		},
	}
	cmd.Flags().BoolVar(&showFingerprint, "fingerprint", false, "dump the schema fingerprint (drift-guard golden source)")
	return cmd
}

// installationStatus is one managed installation's live state (the
// headless mirror of the TUI status line).
type installationStatus struct {
	ID             int64  `json:"id"`
	GameID         string `json:"game_id"`
	Name           string `json:"name"`
	Path           string `json:"path"`
	ActiveLoadout  *int64 `json:"active_loadout,omitempty"`
	SwitchMarker   *int64 `json:"switch_marker,omitempty"`
	Loadouts       int    `json:"loadouts"`
	DiskStateFiles int64  `json:"disk_state_files"`
}

func runStatus(cmd *cobra.Command, showFingerprint bool) error {
	ctx, cancel := context.WithTimeout(cmd.Context(), 30*time.Second)
	defer cancel()
	out := cmd.OutOrStdout()

	a, err := app.Open(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = a.Close() }()

	// ---- gather ALL state first: --json and text modes render the same
	// facts, and JSON mode must emit NOTHING but JSON (D16 — the G1
	// harness pipes this straight into a parser)
	cfg := a.Config
	_, statErr := os.Stat(cfg.File)
	configExists := statErr == nil

	var revisions, refs int
	if err := a.DB.SQL().QueryRowContext(ctx, `SELECT COUNT(*) FROM revisions`).Scan(&revisions); err != nil {
		return err
	}
	if err := a.DB.SQL().QueryRowContext(ctx, `SELECT COUNT(*) FROM cas_refs`).Scan(&refs); err != nil {
		return err
	}
	blobs, blobBytes := countBlobs(filepath.Join(cfg.Paths.DataDir, app.CASDir, "blobs"))
	jobsLive := len(a.Jobs.Jobs())

	// managed state (Phase 1.6): installations, their loadouts and sync
	// markers
	svc, err := app.NewServices(a)
	if err != nil {
		return err
	}
	insts, err := svc.Games.List(ctx)
	if err != nil {
		return err
	}
	statuses := make([]installationStatus, 0, len(insts))
	for _, inst := range insts {
		st := installationStatus{
			ID: inst.ID, GameID: inst.GameID, Name: inst.Name, Path: inst.Path,
		}
		if mark, err := svc.SyncState.Get(ctx, inst.ID); err == nil {
			st.ActiveLoadout = mark.LastSyncedLoadoutID
			st.SwitchMarker = mark.SwitchInProgressLoadoutID
		}
		if loadouts, err := svc.Loadouts.ListVisible(ctx, inst.ID); err == nil {
			st.Loadouts = len(loadouts)
		}
		if n, err := svc.DiskState.Count(ctx, inst.ID); err == nil {
			st.DiskStateFiles = n
		}
		statuses = append(statuses, st)
	}

	fingerprint := ""
	if showFingerprint {
		fp, err := a.DB.Fingerprint(ctx)
		if err != nil {
			return err
		}
		fingerprint = fp
	}

	if jsonOutput {
		payload := map[string]any{
			"config_file":        cfg.File,
			"config_exists":      configExists,
			"data_dir":           cfg.Paths.DataDir,
			"state_dir":          cfg.Paths.StateDir,
			"log_level":          cfg.Settings.LogLevel,
			"palette":            cfg.Settings.Palette,
			"density":            cfg.Settings.Density,
			"border_style":       cfg.Settings.BorderStyle,
			"layout_shape":       cfg.Settings.LayoutShape,
			"color_profile":      theme.DetectColorProfile().String(),
			"datastore":          a.DB.Path(),
			"schema":             a.DB.SchemaVersion(),
			"version":            app.Version,
			"revisions":          revisions,
			"cas_refs":           refs,
			"cas_blobs":          blobs,
			"cas_bytes":          blobBytes,
			"jobs_live":          jobsLive,
			"installations":      statuses,
			"schema_fingerprint": fingerprint,
		}
		return renderJSON(out, payload)
	}

	if configExists {
		fmt.Fprintf(out, "config file:   %s\n", cfg.File)
	} else {
		fmt.Fprintf(out, "config file:   %s (absent — defaults active)\n", cfg.File)
	}
	fmt.Fprintf(out, "data dir:      %s\n", cfg.Paths.DataDir)
	fmt.Fprintf(out, "state dir:     %s\n", cfg.Paths.StateDir)
	fmt.Fprintf(out, "log level:     %s\n", cfg.Settings.LogLevel)
	fmt.Fprintf(out, "look:          %s · %s · %s · shape %s\n",
		cfg.Settings.Density, cfg.Settings.Palette, cfg.Settings.BorderStyle, cfg.Settings.LayoutShape)
	fmt.Fprintf(out, "color:         %s\n", theme.DetectColorProfile())
	fmt.Fprintf(out, "datastore:     %s\n", a.DB.Path())
	fmt.Fprintf(out, "schema:        %s (migrations applied)\n", a.DB.SchemaVersion())
	fmt.Fprintf(out, "revisions:     %d\n", revisions)
	fmt.Fprintf(out, "cas refs:      %d\n", refs)
	fmt.Fprintf(out, "cas blobs:     %d (%s on disk)\n", blobs, humanBytes(blobBytes))
	fmt.Fprintf(out, "jobs live:     %d\n", jobsLive)
	fmt.Fprintf(out, "managed games: %d\n", len(statuses))
	for _, st := range statuses {
		active := "-"
		if st.ActiveLoadout != nil {
			active = strconv.FormatInt(*st.ActiveLoadout, 10)
		}
		marker := ""
		if st.SwitchMarker != nil {
			marker = fmt.Sprintf(" SWITCH-INTERRUPTED(loadout %d)", *st.SwitchMarker)
		}
		fmt.Fprintf(out, "  [%d] %s — %s (loadouts: %d, active: %s, indexed files: %d)%s\n",
			st.ID, st.Name, st.GameID, st.Loadouts, active, st.DiskStateFiles, marker)
	}
	if fingerprint != "" {
		fmt.Fprintln(out, "--- schema fingerprint ---")
		fmt.Fprint(out, fingerprint)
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
