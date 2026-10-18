// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package tui

import (
	"context"
	"fmt"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/app"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/games/detect"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/ui/screens"
)

// Actions is the narrow command surface the TUI needs from the domain. The
// production implementation wraps *app.Services; tests inject fakes. Keeping
// this small is deliberate — screens stay pure views, and the root is the only
// place that mutates.
type Actions interface {
	// Snapshot re-reads the read-only world state.
	Snapshot(ctx context.Context) screens.Snapshot
	// Manage promotes a detected installation and creates its first loadout.
	Manage(ctx context.Context, storeID string) (installationID int64, name string, err error)
}

type serviceActions struct{ svc *app.Services }

// NewActions wires the production Actions over the domain services.
func NewActions(svc *app.Services) Actions { return serviceActions{svc: svc} }

func (a serviceActions) Snapshot(ctx context.Context) screens.Snapshot {
	return LoadSnapshot(ctx, a.svc)
}

// Manage mirrors `apocrypha game manage --no-sync`: promote the installation,
// then create the initial loadout (the initial sync is an explicit action).
func (a serviceActions) Manage(ctx context.Context, storeID string) (int64, string, error) {
	installs, err := detect.MustDetect()
	if err != nil {
		return 0, "", err
	}
	for _, in := range installs {
		if in.StoreID != storeID {
			continue
		}
		if in.Game == nil {
			return 0, "", fmt.Errorf("%s is not a supported game yet", in.Name)
		}
		id, err := a.svc.Games.Manage(ctx, in, in.Game)
		if err != nil {
			return 0, "", err
		}
		if _, err := a.svc.Loadouts.Create(ctx, id, ""); err != nil {
			return id, in.Name, err
		}
		return id, in.Name, nil
	}
	return 0, "", fmt.Errorf("no detected installation with store id %s", storeID)
}
