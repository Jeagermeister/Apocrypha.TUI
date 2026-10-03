// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

// Package app is the composition root (Plan 02 §1): it wires configuration,
// datastore, journal, CAS and job monitor into one App value. In Phase 0 the
// journal has no entity codecs yet — domain packages (loadouts, library, ...)
// register theirs here as they land in Phase 1+.
//
// Nothing below internal/app may construct these subsystems ad hoc; screens,
// verbs and services receive an *App (or the specific interfaces they need
// from it) so there is exactly one place where lifetimes are decided.
package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"path/filepath"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/config"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/domain/loadout"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/jobs"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/store/cas"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/store/db"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/store/journal"
)

// DatastoreFile is the SQLite file name inside Paths.DataDir.
const DatastoreFile = "apocrypha.db"

// CASDir is the content-addressed store directory inside Paths.DataDir.
const CASDir = "cas"

// App holds every process-lifetime subsystem.
type App struct {
	Config  *config.Config
	Logger  *slog.Logger
	DB      *db.DB
	Journal *journal.Journal
	CAS     *cas.Store
	Jobs    *jobs.Monitor

	logCloser io.Closer
}

// Open loads configuration, opens the log, the datastore (applying
// migrations), the journal and the CAS, and starts the job monitor.
// On any failure everything already opened is closed and the error returned.
func Open(ctx context.Context) (*App, error) {
	cfg, err := config.Load()
	if err != nil {
		return nil, err
	}
	a := &App{Config: cfg}
	// Cleanup helper used on every failed step below.
	fail := func(step string, err error) (*App, error) {
		_ = a.Close()
		return nil, fmt.Errorf("app: %s: %w", step, err)
	}

	logger, logCloser, err := cfg.OpenLog()
	if err != nil {
		return fail("open log", err)
	}
	a.Logger, a.logCloser = logger, logCloser

	d, err := db.Open(ctx, filepath.Join(cfg.Paths.DataDir, DatastoreFile))
	if err != nil {
		return fail("open datastore", err)
	}
	a.DB = d

	// Domain codecs: the loadout entities (D5 — every mutation journals
	// before/after images through these). The executor's overrides layer
	// lives in these tables too (D16 absorption — migration 0005 dropped
	// the interim sync_overrides table).
	j, err := journal.New(d.SQL(), loadout.Codecs()...)
	if err != nil {
		return fail("init journal", err)
	}
	a.Journal = j

	store, err := cas.Open(filepath.Join(cfg.Paths.DataDir, CASDir), d.SQL())
	if err != nil {
		return fail("open cas", err)
	}
	a.CAS = store

	a.Jobs = jobs.New()
	a.Logger.Info("app opened",
		"data_dir", cfg.Paths.DataDir,
		"schema", d.SchemaVersion(),
		"version", Version)
	return a, nil
}

// Version is stamped by the build (same value the root command reports);
// set from main via SetVersion at startup.
var Version = "dev"

// SetVersion records the build version for logging. Called once from main.
func SetVersion(v string) { Version = v }

// Close shuts everything down in reverse dependency order. Errors are
// joined; the App is unusable afterwards. Close is idempotent-safe (each
// subsystem tolerates being closed once; nils are skipped).
func (a *App) Close() error {
	var errs []error
	if a.Jobs != nil {
		a.Jobs.Close()
		a.Jobs = nil
	}
	if a.Logger != nil {
		a.Logger.Info("app closing")
	}
	if a.DB != nil {
		if err := a.DB.Close(); err != nil {
			errs = append(errs, fmt.Errorf("close datastore: %w", err))
		}
		a.DB = nil
	}
	if a.logCloser != nil {
		if err := a.logCloser.Close(); err != nil {
			errs = append(errs, fmt.Errorf("close log: %w", err))
		}
		a.logCloser = nil
		a.Logger = nil
	}
	return errors.Join(errs...)
}
