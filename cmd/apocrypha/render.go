// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/app"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/domain/game"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/domain/loadout"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/sync/executor"
)

// withServices opens the full app stack for one verb invocation and tears it
// down afterwards (CLI verbs are one-shot; the TUI keeps a long-lived App).
func withServices(fn func(ctx context.Context, a *app.App, svc *app.Services, out io.Writer, args []string) error) func(*cobra.Command, []string) error {
	return func(cmd *cobra.Command, args []string) error {
		ctx := cmd.Context()
		if ctx == nil {
			ctx = context.Background()
		}
		a, err := app.Open(ctx)
		if err != nil {
			return err
		}
		defer func() { _ = a.Close() }()
		if err := game.NewRepo(a.DB.SQL()).SeedGames(ctx); err != nil {
			return err
		}
		svc, err := app.NewServices(a)
		if err != nil {
			return err
		}
		return fn(ctx, a, svc, cmd.OutOrStdout(), args)
	}
}

// gcModeOf maps the --gc flag onto the domain's GC mode
// (GarbageCollectorRunMode analog).
func gcModeOf(gc bool) loadout.GcMode {
	if gc {
		return loadout.GcRun
	}
	return loadout.GcDoNotRun
}

// renderJSON emits the stable --json contract (D16 — the G1 harness asserts
// on this, never on prose).
func renderJSON(out io.Writer, v any) error {
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

func newTabWriter(out io.Writer) *tabwriter.Writer {
	return tabwriter.NewWriter(out, 2, 4, 2, ' ', 0)
}

// resolveInstallation resolves a game reference: an installations id first,
// then a store id (appid) among managed installations.
func resolveInstallation(ctx context.Context, svc *app.Services, ref string) (game.InstallationRecord, error) {
	if id, err := strconv.ParseInt(ref, 10, 64); err == nil {
		if inst, ok, err := svc.Games.Get(ctx, id); err != nil {
			return game.InstallationRecord{}, err
		} else if ok {
			return inst, nil
		}
		// fall through: maybe it's an appid
	}
	all, err := svc.Games.List(ctx)
	if err != nil {
		return game.InstallationRecord{}, err
	}
	for _, inst := range all {
		if inst.StoreID == ref {
			return inst, nil
		}
	}
	return game.InstallationRecord{}, fmt.Errorf("no managed installation matches %q — see `apocrypha game list` (detected) / `game manage`", ref)
}

// resolveLoadout addresses a loadout per D16: numeric id (installation
// implied) or a name unique within --game.
func resolveLoadout(ctx context.Context, svc *app.Services, gameRef, loadoutRef string) (loadout.Loadout, error) {
	if id, err := strconv.ParseInt(loadoutRef, 10, 64); err == nil {
		l, ok, err := svc.Loadouts.Get(ctx, id)
		if err != nil {
			return loadout.Loadout{}, err
		}
		if !ok || !l.IsVisible() {
			return loadout.Loadout{}, fmt.Errorf("%w: %s", loadout.ErrNotFound, loadoutRef)
		}
		return l, nil
	}
	if gameRef == "" {
		return loadout.Loadout{}, fmt.Errorf("loadout name %q needs --game <appid|installation-id> (names are unique per installation only)", loadoutRef)
	}
	inst, err := resolveInstallation(ctx, svc, gameRef)
	if err != nil {
		return loadout.Loadout{}, err
	}
	return svc.Loadouts.Resolve(ctx, inst.ID, loadoutRef)
}

// ---- stable JSON contracts (D16) ----

type loadoutJSON struct {
	ID             int64  `json:"id"`
	InstallationID int64  `json:"installation_id"`
	Name           string `json:"name"`
	ShortName      string `json:"short_name"`
	Active         bool   `json:"active"`
	CreatedAt      string `json:"created_at"`
	LastAppliedAt  string `json:"last_applied_at,omitempty"`
}

type warningJSON struct {
	Path   string `json:"path,omitempty"`
	Kind   string `json:"kind"`
	Detail string `json:"detail,omitempty"`
}

type indexJSON struct {
	Files       int   `json:"files"`
	Hashed      int   `json:"hashed"`
	Reused      int   `json:"reused"`
	Bytes       int64 `json:"bytes"`
	BytesHashed int64 `json:"bytes_hashed"`
}

type reportJSON struct {
	BackedUp          int           `json:"backed_up"`
	Ingested          int           `json:"ingested"`
	Adapted           int           `json:"adapted"`
	Reified           int           `json:"reified"`
	Deleted           int           `json:"deleted"`
	Extracted         int           `json:"extracted"`
	IntrinsicsWritten int           `json:"intrinsics_written"`
	Warnings          []warningJSON `json:"warnings"`
	Revision          int64         `json:"revision"`
	ElapsedMS         int64         `json:"elapsed_ms"`
	Index             indexJSON     `json:"index"`
}

func reportToJSON(r *executor.Report) reportJSON {
	out := reportJSON{
		BackedUp: r.BackedUp, Ingested: r.Ingested, Adapted: r.Adapted,
		Reified: r.Reified, Deleted: r.Deleted, Extracted: r.Extracted,
		IntrinsicsWritten: r.IntrinsicsWritten, Revision: r.Revision,
		ElapsedMS: r.Elapsed.Milliseconds(),
		Index: indexJSON{
			Files: r.Index.Files, Hashed: r.Index.Hashed, Reused: r.Index.Reused,
			Bytes: r.Index.Bytes, BytesHashed: r.Index.BytesHashed,
		},
	}
	for _, w := range r.Warnings {
		out.Warnings = append(out.Warnings, warningJSON{Path: w.Path, Kind: w.Kind, Detail: w.Detail})
	}
	if out.Warnings == nil {
		out.Warnings = []warningJSON{}
	}
	return out
}

func renderReportText(out io.Writer, r *executor.Report) {
	fmt.Fprintf(out, "revision %d in %s: %d extracted, %d deleted, %d backed up, %d ingested, %d reified, %d intrinsic\n",
		r.Revision, r.Elapsed.Round(time.Millisecond), r.Extracted, r.Deleted, r.BackedUp, r.Ingested, r.Reified, r.IntrinsicsWritten)
	for _, w := range r.Warnings {
		fmt.Fprintf(out, "  warning [%s] %s: %s\n", w.Kind, w.Path, w.Detail)
	}
}
