// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package main

import (
	"context"
	"fmt"
	"os"
	"runtime"
	"strconv"

	"github.com/mattn/go-isatty"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/app"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/domain/game"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/instance"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/shell"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/theme"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/tui"
)

// tuiAvailable reports whether stdout is an interactive terminal (the no-args
// entry only boots the TUI on a TTY; scripts/CI get the banner — D16).
func tuiAvailable() bool { return isatty.IsTerminal(os.Stdout.Fd()) }

// runTUI opens the datastore, loads the read-only snapshot, and runs the shell.
// inst is nil for headless dumps; otherwise it is the acquired single instance
// whose socket feeds protocol links into the root.
func runTUI(ctx context.Context, inst *instance.Instance, initial []string) error {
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
	defer svc.Downloads.Close()
	// The auth manager runs on job goroutines; a non-blocking channel carries
	// the session-expired signal to the TUI event loop (3.2).
	authExpired := make(chan struct{}, 1)
	svc.NexusAuth.OnSessionExpired = func() {
		select {
		case authExpired <- struct{}{}:
		default:
		}
	}
	actions := tui.NewActions(svc)
	snap := actions.Snapshot(ctx)

	opts := tui.Options{
		Build: shell.BuildInfo{
			Version: version,
			Go:      runtime.Version(),
			OSArch:  runtime.GOOS + "/" + runtime.GOARCH,
			Source:  sourceDir,
			Prefix:  installPrefix,
		},
		Actions:     actions,
		Context:     ctx,
		AuthExpired: authExpired,
		Downloads:   svc.Downloads,
		Theme:       themeFromSettings(a.Config.Settings.Palette, a.Config.Settings.Density, a.Config.Settings.BorderStyle, a.Config.Settings.LayoutShape),
		Config:      a.Config,
		CheckUpdate: func() (string, error) {
			if sourceDir == "" {
				return "", fmt.Errorf("no embedded checkout — release self-update lands in 7.5")
			}
			res, err := checkUpdate(sourceDir)
			if err != nil {
				return "", err
			}
			return res.Summary(), nil
		},
	}
	if inst != nil {
		opts.Protocol = inst.Messages()
		opts.InitialProtocol = initial
	}

	// APOCRYPHA_TUI_DUMP renders one frame headlessly (docs/CI): no TTY needed.
	if os.Getenv("APOCRYPHA_TUI_DUMP") != "" {
		w, h := 118, 30
		if n, err := strconv.Atoi(os.Getenv("APOCRYPHA_TUI_DUMP_WIDTH")); err == nil && n > 0 {
			w = n
		}
		if n, err := strconv.Atoi(os.Getenv("APOCRYPHA_TUI_DUMP_HEIGHT")); err == nil && n > 0 {
			h = n
		}
		fmt.Println(tui.Dump(snap, opts, w, h, os.Getenv("APOCRYPHA_TUI_DUMP_SCREEN")))
		return nil
	}

	return tui.Run(snap, opts)
}

// themeFromSettings resolves the validated config look. Config values are
// canonical, but defaults keep a hand-built Options or an old file safe.
func themeFromSettings(palette, density, border, shape string) *theme.Theme {
	p, ok := theme.ParsePalette(palette)
	if !ok {
		p = theme.DefaultPalette()
	}
	d, ok := theme.ParseDensity(density)
	if !ok {
		d = theme.DefaultDensity()
	}
	b, ok := theme.ParseBorderStyle(border)
	if !ok {
		b = theme.DefaultBorderStyle()
	}
	s, ok := theme.ParseLayoutShape(shape)
	if !ok {
		s = theme.DefaultLayoutShape()
	}
	return theme.NewLookProfile(p, d, b, s, theme.DetectColorProfile())
}
