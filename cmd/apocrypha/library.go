// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package main

import (
	"context"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/app"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/domain/library"
)

// newLibraryCmd builds the `library` noun: add-from-path, list/show,
// install into a loadout, and the warning-gated delete. The TUI library
// screen uses the same app.Services methods.
func newLibraryCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "library",
		Short: "Add archives to the content library and install them into loadouts",
	}
	cmd.AddCommand(
		newLibraryAddCmd(), newLibraryListCmd(), newLibraryShowCmd(),
		newLibraryInstallCmd(), newLibraryReinstallCmd(), newLibraryDeleteCmd(), newLibraryUpdatesCmd(), newLibraryUpdateCmd(),
		newLibraryHideUpdateCmd(), newLibraryShowUpdateCmd(),
	)
	return cmd
}

func newLibraryAddCmd() *cobra.Command {
	var name, version, source string
	cmd := &cobra.Command{
		Use:   "add <path>",
		Short: "Ingest an archive or loose file into the library",
		Long: "Content-addresses <path> and, when it is an archive (detected by content,\n" +
			"never by extension), stores every entry plus nested archives. The item can\n" +
			"then be installed into a loadout with `library install`.",
		Args: cobra.ExactArgs(1),
		RunE: withServices(func(ctx context.Context, _ *app.App, svc *app.Services, out io.Writer, args []string) error {
			item, err := svc.AddLibraryFile(ctx, args[0], library.AddOptions{
				Name: name, Version: version, Source: source,
			})
			if err != nil {
				return err
			}
			if jsonOutput {
				return renderJSON(out, item)
			}
			kind := "file"
			if item.IsArchive {
				kind = "archive"
			}
			fmt.Fprintf(out, "added library item %d (%s, %s, %s)\n", item.ID, item.Name, kind, formatSize(item.Size))
			fmt.Fprintf(out, "sha256 %s\n", item.SHA256)
			fmt.Fprintln(out, "install with `apocrypha library install <id> --loadout <loadout>`")
			return nil
		}),
	}
	cmd.Flags().StringVar(&name, "name", "", "display name (default: file name, archive extension trimmed)")
	cmd.Flags().StringVar(&version, "version", "", "mod version (display only)")
	cmd.Flags().StringVar(&source, "source", library.SourceLocal, "source (local|nexus|thunderstore|modio)")
	return cmd
}

type libraryRow struct {
	Item      library.Item
	Installed int
	Usages    []string
}

func newLibraryListCmd() *cobra.Command {
	var installedOnly bool
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List library items (optionally only installed ones)",
		Args:  cobra.NoArgs,
		RunE: withServices(func(ctx context.Context, _ *app.App, svc *app.Services, out io.Writer, args []string) error {
			items, err := svc.Library.List(ctx)
			if err != nil {
				return err
			}
			ids := make([]int64, len(items))
			for i := range items {
				ids[i] = items[i].ID
			}
			usages, err := svc.Library.Usages(ctx, ids)
			if err != nil {
				return err
			}
			byItem := map[int64][]library.Usage{}
			for _, u := range usages {
				byItem[u.ItemID] = append(byItem[u.ItemID], u)
			}
			rows := make([]libraryRow, 0, len(items))
			for _, it := range items {
				us := byItem[it.ID]
				names := map[string]bool{}
				loadoutIDs := map[int64]bool{}
				for _, u := range us {
					loadoutIDs[u.LoadoutID] = true
					names[fmt.Sprintf("%s (%s)", u.LoadoutName, u.GameName)] = true
				}
				var list []string
				for n := range names {
					list = append(list, n)
				}
				sort.Strings(list)
				if installedOnly && len(loadoutIDs) == 0 {
					continue
				}
				rows = append(rows, libraryRow{Item: it, Installed: len(loadoutIDs), Usages: list})
			}
			if jsonOutput {
				type rowJSON struct {
					ID          int64    `json:"id"`
					Name        string   `json:"name"`
					Version     string   `json:"version,omitempty"`
					Source      string   `json:"source"`
					Size        int64    `json:"size"`
					IsArchive   bool     `json:"is_archive"`
					InstalledIn int      `json:"installed_in"`
					Loadouts    []string `json:"loadouts,omitempty"`
					Update      bool     `json:"update_available"`
					Hidden      bool     `json:"update_hidden"`
				}
				outRows := make([]rowJSON, 0, len(rows))
				for _, r := range rows {
					outRows = append(outRows, rowJSON{
						ID: r.Item.ID, Name: r.Item.Name, Version: r.Item.Version,
						Source: r.Item.Source, Size: r.Item.Size, IsArchive: r.Item.IsArchive,
						InstalledIn: r.Installed, Loadouts: r.Usages,
						Update: r.Item.UpdateAvailable, Hidden: r.Item.UpdateHidden,
					})
				}
				return renderJSON(out, outRows)
			}
			w := newTabWriter(out)
			fmt.Fprintln(w, "ID\tNAME\tVERSION\tSIZE\tSOURCE\tINSTALLED\tUPDATE")
			for _, r := range rows {
				ver := r.Item.Version
				if ver == "" {
					ver = "—"
				}
				inst := "—"
				if r.Installed > 0 {
					inst = fmt.Sprintf("%d loadout(s)", r.Installed)
				}
				upd := ""
				if r.Item.UpdateVisible() {
					upd = "↑"
				} else if r.Item.UpdateAvailable && r.Item.UpdateHidden {
					upd = "·"
				}
				fmt.Fprintf(w, "%d\t%s\t%s\t%s\t%s\t%s\t%s\n",
					r.Item.ID, r.Item.Name, ver, formatSize(r.Item.Size), r.Item.Source, inst, upd)
			}
			return w.Flush()
		}),
	}
	cmd.Flags().BoolVar(&installedOnly, "installed", false, "only items installed in at least one loadout")
	return cmd
}

func newLibraryShowCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "show <item-id>",
		Short: "Show one library item and its archive entries",
		Args:  cobra.ExactArgs(1),
		RunE: withServices(func(ctx context.Context, _ *app.App, svc *app.Services, out io.Writer, args []string) error {
			id, err := parseID(args[0])
			if err != nil {
				return err
			}
			item, err := svc.Library.Get(ctx, id)
			if err != nil {
				return err
			}
			files, err := svc.Library.Files(ctx, id)
			if err != nil {
				return err
			}
			if jsonOutput {
				return renderJSON(out, map[string]any{"item": item, "files": files})
			}
			fmt.Fprintf(out, "#%d %s\n", item.ID, item.Name)
			if item.Version != "" {
				fmt.Fprintf(out, "version %s\n", item.Version)
			}
			fmt.Fprintf(out, "source %s · %s · %s\n", item.Source, formatSize(item.Size), item.SHA256)
			fmt.Fprintf(out, "original %s\n", item.OriginalPath)
			w := newTabWriter(out)
			fmt.Fprintln(w, "\tPATH\tSIZE\tARCHIVE\tSHA256")
			for _, f := range files {
				arch := ""
				if f.IsArchive {
					arch = "yes"
				}
				fmt.Fprintf(w, "\t%s\t%s\t%s\t%s\n", f.Path, formatSize(f.Size), arch, f.SHA256)
			}
			return w.Flush()
		}),
	}
	return cmd
}

func newLibraryInstallCmd() *cobra.Command {
	var gameRef, loadoutRef string
	var apply bool
	cmd := &cobra.Command{
		Use:   "install <item-id> --loadout <loadout>",
		Short: "Install a library item into a loadout (then optionally apply)",
		Args:  cobra.ExactArgs(1),
		RunE: withServices(func(ctx context.Context, _ *app.App, svc *app.Services, out io.Writer, args []string) error {
			id, err := parseID(args[0])
			if err != nil {
				return err
			}
			if loadoutRef == "" {
				return fmt.Errorf("install needs --loadout <id|name> (with --game for name refs)")
			}
			l, err := resolveLoadout(ctx, svc, gameRef, loadoutRef)
			if err != nil {
				return err
			}
			// Pre-install triage (3.9): advisory context — warn, never block.
			report, triErr := svc.TriageItem(ctx, l.ID, id)
			if !jsonOutput {
				if triErr != nil {
					fmt.Fprintln(out, "! triage unavailable:", triErr)
				} else {
					for _, line := range report.Lines() {
						fmt.Fprintln(out, line)
					}
				}
			}
			res, err := svc.InstallLibraryItem(ctx, l.ID, id)
			if err != nil {
				return err
			}
			text := fmt.Sprintf("installed library item %d into loadout %d (group %d, installer %s)",
				id, l.ID, res.GroupID, res.Installer)
			if apply {
				rep, err := svc.SyncLoadout(ctx, l.ID)
				if err != nil {
					return err
				}
				text += fmt.Sprintf("; applied — %d extracted, %d deleted, %d ingested, %d backed up",
					rep.Extracted, rep.Deleted, rep.Ingested, rep.BackedUp)
			} else {
				text += "; run `apocrypha loadout sync` to deploy"
			}
			if jsonOutput {
				return renderJSON(out, map[string]any{
					"item_id": id, "loadout_id": l.ID, "group_id": res.GroupID,
					"installer": res.Installer, "applied": apply, "triage": report,
				})
			}
			fmt.Fprintln(out, text)
			return nil
		}),
	}
	cmd.Flags().StringVar(&loadoutRef, "loadout", "", "loadout id or name (required)")
	cmd.Flags().StringVar(&gameRef, "game", "", "installation id or steam appid (required for name refs)")
	cmd.Flags().BoolVar(&apply, "apply", false, "apply (sync) the loadout after installing")
	return cmd
}

func newLibraryReinstallCmd() *cobra.Command {
	var gameRef, loadoutRef string
	var apply bool
	cmd := &cobra.Command{
		Use:   "reinstall <item-id> --loadout <loadout>",
		Short: "Replace an item's existing install group with a fresh install",
		Long: "Removes the item's linked group(s) in one loadout, then runs the installer\n" +
			"chain again. Useful after an installer-routing fix (for example a BepInEx\n" +
			"loader pack that must live at the game root).",
		Args: cobra.ExactArgs(1),
		RunE: withServices(func(ctx context.Context, _ *app.App, svc *app.Services, out io.Writer, args []string) error {
			id, err := parseID(args[0])
			if err != nil {
				return err
			}
			if loadoutRef == "" {
				return fmt.Errorf("reinstall needs --loadout <id|name> (with --game for name refs)")
			}
			l, err := resolveLoadout(ctx, svc, gameRef, loadoutRef)
			if err != nil {
				return err
			}
			res, err := svc.ReinstallLibraryItem(ctx, l.ID, id)
			if err != nil {
				return err
			}
			text := fmt.Sprintf("reinstalled library item %d into loadout %d (group %d, installer %s)",
				id, l.ID, res.GroupID, res.Installer)
			if apply {
				rep, err := svc.SyncLoadout(ctx, l.ID)
				if err != nil {
					return err
				}
				text += fmt.Sprintf("; applied — %d extracted, %d deleted, %d ingested, %d backed up",
					rep.Extracted, rep.Deleted, rep.Ingested, rep.BackedUp)
			}
			if jsonOutput {
				return renderJSON(out, map[string]any{
					"item_id": id, "loadout_id": l.ID, "group_id": res.GroupID,
					"installer": res.Installer, "applied": apply,
				})
			}
			fmt.Fprintln(out, text)
			return nil
		}),
	}
	cmd.Flags().StringVar(&loadoutRef, "loadout", "", "loadout id or name (required)")
	cmd.Flags().StringVar(&gameRef, "game", "", "installation id or steam appid (required for name refs)")
	cmd.Flags().BoolVar(&apply, "apply", false, "apply (sync) the loadout after reinstalling")
	return cmd
}

func newLibraryUpdateCmd() *cobra.Command {
	var keepOld, all bool
	cmd := &cobra.Command{
		Use:   "update <item-id>... [--all]",
		Short: "Download the newest Nexus file and replace the item in all loadouts",
		Long: "Premium/API-key sessions download and replace automatically. Free accounts\n" +
			"need a browser NXM handoff; the command returns that guidance instead of\n" +
			"silently failing. --keep-old retains the previous library item.\n\n" +
			"--all updates every Nexus item with a visible update badge (items hidden\n" +
			"with `library hide-update` are skipped). Failures are collected, reported,\n" +
			"and make the command exit non-zero so a bulk run can be retried.",
		Args: func(_ *cobra.Command, args []string) error {
			if all && len(args) > 0 {
				return fmt.Errorf("give item ids or --all, not both")
			}
			if !all && len(args) == 0 {
				return fmt.Errorf("give at least one item id or --all")
			}
			return nil
		},
		RunE: withServices(func(ctx context.Context, _ *app.App, svc *app.Services, out io.Writer, args []string) error {
			if all {
				rep, err := svc.UpdateVisibleLibraryItems(ctx, keepOld)
				if err != nil {
					return err
				}
				return renderUpdateBatch(out, rep)
			}
			ids := make([]int64, 0, len(args))
			for _, a := range args {
				id, err := parseID(a)
				if err != nil {
					return err
				}
				ids = append(ids, id)
			}
			if len(ids) == 1 {
				text, err := svc.UpdateLibraryItem(ctx, ids[0], keepOld)
				if err != nil {
					return err
				}
				if jsonOutput {
					return renderJSON(out, map[string]any{"item_id": ids[0], "keep_old": keepOld, "result": text})
				}
				fmt.Fprintln(out, text)
				return nil
			}
			rep, err := svc.UpdateLibraryItems(ctx, ids, keepOld)
			if err != nil {
				return err
			}
			return renderUpdateBatch(out, rep)
		}),
	}
	cmd.Flags().BoolVar(&keepOld, "keep-old", false, "keep the previous library item after replacement")
	cmd.Flags().BoolVar(&all, "all", false, "update every item with a visible update badge")
	return cmd
}

// renderUpdateBatch prints a bulk-update report and turns failures into a
// non-zero exit (the retry-failed contract).
func renderUpdateBatch(out io.Writer, rep app.UpdateBatchReport) error {
	if jsonOutput {
		if err := renderJSON(out, rep); err != nil {
			return err
		}
		return rep.Err()
	}
	fmt.Fprintln(out, rep.Summary())
	for _, f := range rep.Failures {
		fmt.Fprintf(out, "! %s: %s\n", f.Name, f.Error)
	}
	return rep.Err()
}

func newLibraryHideUpdateCmd() *cobra.Command { return newLibraryUpdateVisibilityCmd(true) }
func newLibraryShowUpdateCmd() *cobra.Command { return newLibraryUpdateVisibilityCmd(false) }

func newLibraryUpdateVisibilityCmd(hidden bool) *cobra.Command {
	verb, short := "hide-update", "Hide an item's update badge without losing the check result"
	if !hidden {
		verb, short = "show-update", "Show an item's update badge again"
	}
	return &cobra.Command{
		Use:   verb + " <item-id>",
		Short: short,
		Long: "The C# per-mod hide/show updates action: a hidden item keeps its last\n" +
			"updated.json comparison, so showing it again needs no network check.",
		Args: cobra.ExactArgs(1),
		RunE: withServices(func(ctx context.Context, _ *app.App, svc *app.Services, out io.Writer, args []string) error {
			id, err := parseID(args[0])
			if err != nil {
				return err
			}
			text, err := svc.SetLibraryUpdateHidden(ctx, id, hidden)
			if err != nil {
				return err
			}
			if jsonOutput {
				return renderJSON(out, map[string]any{"item_id": id, "hidden": hidden, "result": text})
			}
			fmt.Fprintln(out, text)
			return nil
		}),
	}
}

func newLibraryUpdatesCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "check-updates",
		Short: "Refresh Nexus update badges from updated.json",
		Args:  cobra.NoArgs,
		RunE: withServices(func(ctx context.Context, _ *app.App, svc *app.Services, out io.Writer, _ []string) error {
			n, err := svc.RefreshLibraryUpdates(ctx)
			if err != nil {
				return err
			}
			if jsonOutput {
				return renderJSON(out, map[string]any{"updates_available": n})
			}
			fmt.Fprintf(out, "✓ library updates checked — %d item(s) have updates\n", n)
			return nil
		}),
	}
}

func newLibraryDeleteCmd() *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:   "delete <item-id>...",
		Short: "Delete library items, their linked loadout groups, and their blobs",
		Long: "Shows the delete warnings (local = not redownloadable, linked loadouts)\n" +
			"and refuses without --yes. Linked loadout groups are removed first (the\n" +
			"loadout journal records that removal); library rows and CAS pins follow,\n" +
			"then an immediate GC reclaims the blobs.",
		Args: cobra.MinimumNArgs(1),
		RunE: withServices(func(ctx context.Context, _ *app.App, svc *app.Services, out io.Writer, args []string) error {
			ids := make([]int64, 0, len(args))
			for _, a := range args {
				id, err := parseID(a)
				if err != nil {
					return err
				}
				ids = append(ids, id)
			}
			warns, err := svc.LibraryWarnings(ctx, ids)
			if err != nil {
				return err
			}
			if !yes {
				fmt.Fprintln(out, "refusing to delete without --yes; warnings:")
				for _, w := range warns {
					fmt.Fprintf(out, "  #%d %s: non-permanent=%t manually-added=%t linked-loadouts=%d\n",
						w.Item.ID, w.Item.Name, w.NonPermanent, w.ManuallyAdded, len(w.Usages))
					for _, u := range w.Usages {
						fmt.Fprintf(out, "      used by %s (%s)\n", u.LoadoutName, u.GameName)
					}
				}
				return fmt.Errorf("library delete: pass --yes to confirm")
			}
			rep, err := svc.DeleteLibraryItems(ctx, ids)
			if err != nil {
				return err
			}
			if jsonOutput {
				return renderJSON(out, map[string]any{
					"items": rep.Items, "groups": rep.Groups, "loadouts": rep.Loadouts,
				})
			}
			fmt.Fprintf(out, "deleted %d library item(s); removed %d linked loadout group(s)\n", rep.Items, rep.Groups)
			if len(rep.Loadouts) > 0 {
				fmt.Fprintf(out, "affected loadouts: %s\n", strings.Join(rep.Loadouts, ", "))
			}
			return nil
		}),
	}
	cmd.Flags().BoolVar(&yes, "yes", false, "confirm deletion (required)")
	return cmd
}

func parseID(s string) (int64, error) {
	id, err := strconv.ParseInt(s, 10, 64)
	if err != nil || id <= 0 {
		return 0, fmt.Errorf("invalid id %q", s)
	}
	return id, nil
}

func formatSize(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for x := n / unit; x >= unit; x /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(n)/float64(div), "KMGTPE"[exp])
}
