// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package main

import (
	"context"
	"fmt"
	"io"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/app"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/domain/loadout"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/sync/executor"
)

// newLoadoutCmd builds the `loadout` noun (D16): list, create, clone,
// delete, sync, switch, reset, revert, revisions, diff — the headless
// surface that doubles as the G1 harness.
func newLoadoutCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "loadout",
		Short: "Manage loadouts (git-like mod profiles) and their sync lifecycle",
	}
	cmd.AddCommand(
		newLoadoutListCmd(), newLoadoutCreateCmd(), newLoadoutCloneCmd(),
		newLoadoutDeleteCmd(), newLoadoutSyncCmd(), newLoadoutSwitchCmd(),
		newLoadoutResetCmd(), newLoadoutRevertCmd(), newLoadoutRevisionsCmd(),
		newLoadoutDiffCmd(), newLoadoutAddFileCmd(),
	)
	return cmd
}

// newLoadoutAddFileCmd — the manual-install primitive (headless stand-in
// for Phase-3 installers + how the G1 script loads mod content):
// CAS-ingest a local file and add it to the loadout as a fresh prioritized
// mod group.
func newLoadoutAddFileCmd() *cobra.Command {
	var gameRef, groupName string
	cmd := &cobra.Command{
		Use:   "add-file <loadout> <target-path> <source-file>",
		Short: "Install one local file into a loadout (new prioritized mod group)",
		Long: "Content-addresses <source-file> into the CAS and adds it to the loadout\n" +
			"at <target-path> (slash-relative inside the game folder) as a new mod group\n" +
			"with top conflict priority — the install shape Phase 3's installers will\n" +
			"produce automatically. Apply with `loadout sync` afterwards.",
		Args: cobra.ExactArgs(3),
		RunE: withServices(func(ctx context.Context, _ *app.App, svc *app.Services, out io.Writer, args []string) error {
			l, err := resolveLoadout(ctx, svc, gameRef, args[0])
			if err != nil {
				return err
			}
			targetPath := strings.TrimPrefix(filepath.ToSlash(args[1]), "/")
			gid, iid, sha, size, err := svc.InstallFile(ctx, l.ID, targetPath, args[2], groupName)
			if err != nil {
				return err
			}
			if jsonOutput {
				return renderJSON(out, map[string]any{
					"loadout_id": l.ID, "group_id": gid, "item_id": iid,
					"target_path": targetPath, "sha256": sha, "size": size,
				})
			}
			fmt.Fprintf(out, "installed %s → %s (group %d, item %d, %d bytes)\n", args[2], targetPath, gid, iid, size)
			fmt.Fprintln(out, "run `apocrypha loadout sync` to deploy it")
			return nil
		}),
	}
	cmd.Flags().StringVar(&gameRef, "game", "", "installation id or steam appid (required for name refs)")
	cmd.Flags().StringVar(&groupName, "group", "", "mod group name (default: source file name)")
	return cmd
}

func newLoadoutListCmd() *cobra.Command {
	var gameRef string
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List visible loadouts (optionally for one installation)",
		Args:  cobra.NoArgs,
		RunE: withServices(func(ctx context.Context, _ *app.App, svc *app.Services, out io.Writer, args []string) error {
			var installationID int64
			if gameRef != "" {
				inst, err := resolveInstallation(ctx, svc, gameRef)
				if err != nil {
					return err
				}
				installationID = inst.ID
			}
			loadouts, err := svc.Loadouts.ListVisible(ctx, installationID)
			if err != nil {
				return err
			}
			rows := make([]loadoutJSON, 0, len(loadouts))
			for _, l := range loadouts {
				active, _, _ := svc.Manager.ActiveLoadout(ctx, l.InstallationID)
				rows = append(rows, loadoutJSON{
					ID: l.ID, InstallationID: l.InstallationID, Name: l.Name, ShortName: l.ShortName,
					Active: active == l.ID, CreatedAt: l.CreatedAt.UTC().Format("2006-01-02T15:04:05Z"),
					LastAppliedAt: l.LastAppliedAt.Format("2006-01-02T15:04:05Z"),
				})
				if l.LastAppliedAt.IsZero() {
					rows[len(rows)-1].LastAppliedAt = ""
				}
			}
			if jsonOutput {
				return renderJSON(out, rows)
			}
			w := newTabWriter(out)
			fmt.Fprintln(w, "ID\tACTIVE\tNAME\tSHORT\tINSTALLATION\tLAST APPLIED")
			for _, r := range rows {
				act := "-"
				if r.Active {
					act = "*"
				}
				applied := r.LastAppliedAt
				if applied == "" {
					applied = "never"
				}
				fmt.Fprintf(w, "%d\t%s\t%s\t%s\t%d\t%s\n", r.ID, act, r.Name, r.ShortName, r.InstallationID, applied)
			}
			return w.Flush()
		}),
	}
	cmd.Flags().StringVar(&gameRef, "game", "", "installation id or steam appid filter")
	return cmd
}

func newLoadoutCreateCmd() *cobra.Command {
	var gameRef, name string
	cmd := &cobra.Command{
		Use:   "create",
		Short: "Create a loadout (the first one for an installation auto-syncs)",
		Args:  cobra.NoArgs,
		RunE: withServices(func(ctx context.Context, _ *app.App, svc *app.Services, out io.Writer, args []string) error {
			if gameRef == "" {
				return fmt.Errorf("create needs --game <appid|installation-id>")
			}
			inst, err := resolveInstallation(ctx, svc, gameRef)
			if err != nil {
				return err
			}
			l, err := svc.Manager.CreateLoadout(ctx, inst.ID, name)
			if err != nil {
				return err
			}
			if jsonOutput {
				return renderJSON(out, loadoutJSON{
					ID: l.ID, InstallationID: l.InstallationID, Name: l.Name, ShortName: l.ShortName,
					CreatedAt: l.CreatedAt.UTC().Format("2006-01-02T15:04:05Z"),
				})
			}
			fmt.Fprintf(out, "created loadout %d (%q, short %s) for installation %d\n", l.ID, l.Name, l.ShortName, l.InstallationID)
			return nil
		}),
	}
	cmd.Flags().StringVar(&gameRef, "game", "", "installation id or steam appid (required)")
	cmd.Flags().StringVar(&name, "name", "", "loadout name (default: \"Loadout <short name>\")")
	return cmd
}

func newLoadoutCloneCmd() *cobra.Command {
	var gameRef, name string
	cmd := &cobra.Command{
		Use:   "clone <loadout>",
		Short: "Clone a loadout (entity remap; carries priorities and load order)",
		Args:  cobra.ExactArgs(1),
		RunE: withServices(func(ctx context.Context, _ *app.App, svc *app.Services, out io.Writer, args []string) error {
			src, err := resolveLoadout(ctx, svc, gameRef, args[0])
			if err != nil {
				return err
			}
			clone, err := svc.Loadouts.Clone(ctx, src.ID, name)
			if err != nil {
				return err
			}
			if jsonOutput {
				return renderJSON(out, loadoutJSON{
					ID: clone.ID, InstallationID: clone.InstallationID, Name: clone.Name, ShortName: clone.ShortName,
					CreatedAt: clone.CreatedAt.UTC().Format("2006-01-02T15:04:05Z"),
				})
			}
			fmt.Fprintf(out, "cloned loadout %d → %d (%q, short %s)\n", src.ID, clone.ID, clone.Name, clone.ShortName)
			return nil
		}),
	}
	cmd.Flags().StringVar(&gameRef, "game", "", "installation id or steam appid (required for name refs)")
	cmd.Flags().StringVar(&name, "name", "", "clone name (default: \"Loadout <new short name>\")")
	return cmd
}

func newLoadoutDeleteCmd() *cobra.Command {
	var gameRef string
	var gc, noDeactivate bool
	cmd := &cobra.Command{
		Use:   "delete <loadout>",
		Short: "Delete a loadout (deactivates first when it is the applied one)",
		Args:  cobra.ExactArgs(1),
		RunE: withServices(func(ctx context.Context, _ *app.App, svc *app.Services, out io.Writer, args []string) error {
			l, err := resolveLoadout(ctx, svc, gameRef, args[0])
			if err != nil {
				return err
			}
			mode := gcModeOf(gc)
			if err := svc.Manager.DeleteLoadout(ctx, l.ID, mode, !noDeactivate); err != nil {
				return err
			}
			if jsonOutput {
				return renderJSON(out, map[string]any{"deleted": l.ID, "gc": gc})
			}
			fmt.Fprintf(out, "deleted loadout %d (%q)\n", l.ID, l.Name)
			return nil
		}),
	}
	cmd.Flags().StringVar(&gameRef, "game", "", "installation id or steam appid (required for name refs)")
	cmd.Flags().BoolVar(&gc, "gc", false, "run store garbage collection after deletion")
	cmd.Flags().BoolVar(&noDeactivate, "no-deactivate", false, "skip the deactivate (sync+reset) step when deleting the applied loadout")
	return cmd
}

func newLoadoutSyncCmd() *cobra.Command {
	var gameRef string
	cmd := &cobra.Command{
		Use:   "sync <loadout>",
		Short: "Apply a loadout (3-way merge; ingests external changes)",
		Args:  cobra.ExactArgs(1),
		RunE: withServices(func(ctx context.Context, _ *app.App, svc *app.Services, out io.Writer, args []string) error {
			l, err := resolveLoadout(ctx, svc, gameRef, args[0])
			if err != nil {
				return err
			}
			rep, err := svc.SyncLoadout(ctx, l.ID)
			if err != nil {
				return err
			}
			return emitReport(out, rep)
		}),
	}
	cmd.Flags().StringVar(&gameRef, "game", "", "installation id or steam appid (required for name refs)")
	return cmd
}

func newLoadoutSwitchCmd() *cobra.Command {
	var gameRef string
	cmd := &cobra.Command{
		Use:   "switch <loadout>",
		Short: "Pure A→B switch (crash-marked; never ingests disk edits)",
		Args:  cobra.ExactArgs(1),
		RunE: withServices(func(ctx context.Context, _ *app.App, svc *app.Services, out io.Writer, args []string) error {
			l, err := resolveLoadout(ctx, svc, gameRef, args[0])
			if err != nil {
				return err
			}
			rep, err := svc.SwitchLoadout(ctx, l.ID)
			if err != nil {
				return err
			}
			return emitReport(out, rep)
		}),
	}
	cmd.Flags().StringVar(&gameRef, "game", "", "installation id or steam appid (required for name refs)")
	return cmd
}

func newLoadoutResetCmd() *cobra.Command {
	var gameRef string
	cmd := &cobra.Command{
		Use:   "reset",
		Short: "Reset an installation to the vanilla game state",
		Args:  cobra.NoArgs,
		RunE: withServices(func(ctx context.Context, _ *app.App, svc *app.Services, out io.Writer, args []string) error {
			if gameRef == "" {
				return fmt.Errorf("reset needs --game <appid|installation-id>")
			}
			inst, err := resolveInstallation(ctx, svc, gameRef)
			if err != nil {
				return err
			}
			rep, err := svc.ResetInstallation(ctx, inst.ID)
			if err != nil {
				return err
			}
			return emitReport(out, rep)
		}),
	}
	cmd.Flags().StringVar(&gameRef, "game", "", "installation id or steam appid (required)")
	return cmd
}

func newLoadoutRevertCmd() *cobra.Command {
	var gameRef string
	var noSync bool
	cmd := &cobra.Command{
		Use:   "revert <loadout> <revision>",
		Short: "Inverse-apply the journal back to a revision, then re-sync",
		Args:  cobra.ExactArgs(2),
		RunE: withServices(func(ctx context.Context, _ *app.App, svc *app.Services, out io.Writer, args []string) error {
			l, err := resolveLoadout(ctx, svc, gameRef, args[0])
			if err != nil {
				return err
			}
			toRev, err := strconv.ParseInt(args[1], 10, 64)
			if err != nil {
				return fmt.Errorf("revision must be a number: %w", err)
			}
			newRev, rep, err := svc.RevertLoadout(ctx, l.ID, toRev, noSync)
			if err != nil {
				return err
			}
			if jsonOutput {
				payload := map[string]any{"reverted_to": toRev, "revision": newRev}
				if rep != nil {
					rj := reportToJSON(rep)
					payload["sync"] = rj
				}
				return renderJSON(out, payload)
			}
			fmt.Fprintf(out, "reverted to revision %d (new revision %d)\n", toRev, newRev)
			if rep != nil {
				renderReportText(out, rep)
			}
			return nil
		}),
	}
	cmd.Flags().StringVar(&gameRef, "game", "", "installation id or steam appid (required for name refs)")
	cmd.Flags().BoolVar(&noSync, "no-sync", false, "revert the journal only; do not re-apply")
	return cmd
}

func newLoadoutRevisionsCmd() *cobra.Command {
	var gameRef, loadoutRef string
	cmd := &cobra.Command{
		Use:   "revisions",
		Short: "List journal revisions (all, or those touching one loadout)",
		Args:  cobra.NoArgs,
		RunE: withServices(func(ctx context.Context, a *app.App, svc *app.Services, out io.Writer, args []string) error {
			revs, err := a.Journal.ListRevisions(ctx)
			if err != nil {
				return err
			}
			if loadoutRef != "" {
				l, err := resolveLoadout(ctx, svc, gameRef, loadoutRef)
				if err != nil {
					return err
				}
				keep, err := revisionsTouching(ctx, a, svc, l.ID)
				if err != nil {
					return err
				}
				filtered := revs[:0:0]
				for _, r := range revs {
					if keep[r.ID] {
						filtered = append(filtered, r)
					}
				}
				revs = filtered
			}
			type revisionJSON struct {
				ID        int64  `json:"id"`
				Label     string `json:"label"`
				CreatedAt string `json:"created_at"`
			}
			rows := make([]revisionJSON, 0, len(revs))
			for _, r := range revs {
				rows = append(rows, revisionJSON{ID: r.ID, Label: r.Label, CreatedAt: r.CreatedAt.UTC().Format("2006-01-02T15:04:05Z")})
			}
			if jsonOutput {
				return renderJSON(out, rows)
			}
			w := newTabWriter(out)
			fmt.Fprintln(w, "REV\tCREATED\tLABEL")
			for _, r := range rows {
				fmt.Fprintf(w, "%d\t%s\t%s\n", r.ID, r.CreatedAt, r.Label)
			}
			return w.Flush()
		}),
	}
	cmd.Flags().StringVar(&loadoutRef, "loadout", "", "only revisions touching this loadout (id or name)")
	cmd.Flags().StringVar(&gameRef, "game", "", "installation id or steam appid (with --loadout by name)")
	return cmd
}

func newLoadoutDiffCmd() *cobra.Command {
	var gameRef string
	cmd := &cobra.Command{
		Use:   "diff <loadout>",
		Short: "Preview what applying a loadout would change (read-only)",
		Args:  cobra.ExactArgs(1),
		RunE: withServices(func(ctx context.Context, _ *app.App, svc *app.Services, out io.Writer, args []string) error {
			l, err := resolveLoadout(ctx, svc, gameRef, args[0])
			if err != nil {
				return err
			}
			entries, err := svc.DiffLoadout(ctx, l.ID)
			if err != nil {
				return err
			}
			type diffJSON struct {
				Path   string `json:"path"`
				Hash   string `json:"hash,omitempty"`
				Size   int64  `json:"size"`
				Change string `json:"change"`
			}
			rows := make([]diffJSON, 0, len(entries))
			for _, e := range entries {
				rows = append(rows, diffJSON{Path: e.Path, Hash: string(e.Hash), Size: e.Size, Change: e.Change.String()})
			}
			if jsonOutput {
				return renderJSON(out, rows)
			}
			w := newTabWriter(out)
			fmt.Fprintln(w, "CHANGE\tPATH\tSIZE")
			for _, r := range rows {
				fmt.Fprintf(w, "%s\t%s\t%d\n", r.Change, r.Path, r.Size)
			}
			return w.Flush()
		}),
	}
	cmd.Flags().StringVar(&gameRef, "game", "", "installation id or steam appid (required for name refs)")
	return cmd
}

// emitReport renders an executor report per the output mode.
func emitReport(out io.Writer, rep *executor.Report) error {
	if jsonOutput {
		return renderJSON(out, reportToJSON(rep))
	}
	renderReportText(out, rep)
	return nil
}

// revisionsTouching returns the revisions that journaled ANY entity of the
// loadout's tree (loadout, groups, items, files, deleted_files,
// sort_orders) — the Go analog of the C# TrackedEntitiesForLoadout change-
// tracking set (LoadoutQueries.sql:5-14). Sync revisions appear because the
// LastAppliedDateTime stamp journals the loadout entity (MAIN:546).
func revisionsTouching(ctx context.Context, a *app.App, svc *app.Services, loadoutID int64) (map[int64]bool, error) {
	type pair struct{ entity, id string }
	pairs := []pair{{loadout.EntityLoadout, strconv.FormatInt(loadoutID, 10)}}
	collect := func(entity, query string, args ...any) error {
		rows, err := a.DB.SQL().QueryContext(ctx, query, args...)
		if err != nil {
			return err
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			var id int64
			if err := rows.Scan(&id); err != nil {
				return err
			}
			pairs = append(pairs, pair{entity, strconv.FormatInt(id, 10)})
		}
		return rows.Err()
	}
	if err := collect(loadout.EntityGroup, `SELECT id FROM groups WHERE loadout_id = ?`, loadoutID); err != nil {
		return nil, err
	}
	if err := collect(loadout.EntityItem, `SELECT id FROM items WHERE loadout_id = ?`, loadoutID); err != nil {
		return nil, err
	}
	if err := collect(loadout.EntityFile,
		`SELECT f.id FROM files f JOIN items i ON i.id = f.item_id WHERE i.loadout_id = ?`, loadoutID); err != nil {
		return nil, err
	}
	if err := collect(loadout.EntityDeletedFile, `SELECT id FROM deleted_files WHERE loadout_id = ?`, loadoutID); err != nil {
		return nil, err
	}
	if err := collect(loadout.EntitySortOrder, `SELECT id FROM sort_orders WHERE loadout_id = ?`, loadoutID); err != nil {
		return nil, err
	}
	query := `SELECT DISTINCT revision_id FROM journal WHERE (entity, entity_id) IN (VALUES `
	qargs := make([]any, 0, len(pairs)*2)
	for i, p := range pairs {
		if i > 0 {
			query += ", "
		}
		query += "(?, ?)"
		qargs = append(qargs, p.entity, p.id)
	}
	query += ")"
	rows, err := a.DB.SQL().QueryContext(ctx, query, qargs...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	keep := map[int64]bool{}
	for rows.Next() {
		var rev int64
		if err := rows.Scan(&rev); err != nil {
			return nil, err
		}
		keep[rev] = true
	}
	return keep, rows.Err()
}
