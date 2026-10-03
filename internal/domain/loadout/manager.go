// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package loadout

import (
	"context"
	"fmt"
	"strconv"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/domain/game"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/store/cas"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/store/diskstate"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/store/syncstate"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/sync/executor"
)

// GcMode is the GarbageCollectorRunMode analog (GarbageCollectorRunMode.cs
// :6-29 — the Go port collapses the async variants; CLI verbs run sync).
type GcMode int

const (
	GcDoNotRun GcMode = iota
	GcRun
)

// SyncHooks wires the Manager to the synchronizer without a hard executor
// dependency (composition root binds these to executor methods; tests stub
// them). Nil hooks skip their step (documented per flow).
type SyncHooks struct {
	// Sync applies a loadout (executor.Synchronize with the domain's
	// BuildDesired + OverrideStore wiring).
	Sync func(ctx context.Context, loadoutID int64) error
	// Reset returns an installation to the vanilla state
	// (executor.ResetToVanilla with the hashdb game-files hook).
	Reset func(ctx context.Context, installationID int64) error
	// GC runs the store's garbage collection (mode-aware).
	GC func(ctx context.Context, mode GcMode) error
}

// Manager composes the loadout lifecycle flows — the LoadoutManager.cs port
// at the service level (the Store below it is the repository level).
type Manager struct {
	Store     *Store
	Games     *game.Repo
	SyncState *syncstate.Store
	DiskState *diskstate.Store
	CAS       *cas.Store
	Hooks     SyncHooks
}

// CreateLoadout — LoadoutManager.CreateLoadout (:76-152): create the entity
// tree, then "if there is no currently synced loadout, then we can ingest
// the game folder" (:133-138) — the first loadout of an installation syncs
// immediately; a stale last-synced pointer (deleted loadout) re-syncs too
// (:139-148).
func (m *Manager) CreateLoadout(ctx context.Context, installationID int64, name string) (Loadout, error) {
	l, err := m.Store.Create(ctx, installationID, name)
	if err != nil {
		return Loadout{}, err
	}
	st, err := m.SyncState.Get(ctx, installationID)
	if err != nil {
		return l, err
	}
	needSync := st.LastSyncedLoadoutID == nil
	if !needSync {
		cur, ok, err := m.Store.Get(ctx, *st.LastSyncedLoadoutID)
		if err != nil {
			return l, err
		}
		needSync = !ok || !cur.IsVisible()
	}
	if needSync && m.Hooks.Sync != nil {
		if err := m.Hooks.Sync(ctx, l.ID); err != nil {
			return l, fmt.Errorf("loadout: created %d but the initial sync failed: %w", l.ID, err)
		}
	}
	return l, nil
}

// ActiveLoadout reads the installation's applied pointer —
// GetCurrentlyActiveLoadout (:318-324): "active" == LastSyncedLoadout.
func (m *Manager) ActiveLoadout(ctx context.Context, installationID int64) (int64, bool, error) {
	st, err := m.SyncState.Get(ctx, installationID)
	if err != nil {
		return 0, false, err
	}
	if st.LastSyncedLoadoutID == nil {
		return 0, false, nil
	}
	return *st.LastSyncedLoadoutID, true, nil
}

// Deactivate returns an installation to vanilla — DeactivateCurrentLoadout
// (:297-316): sync the active loadout first "so we don't lose any changes"
// (:304-305), then reset the game folder (:315).
func (m *Manager) Deactivate(ctx context.Context, installationID int64) error {
	active, ok, err := m.ActiveLoadout(ctx, installationID)
	if err != nil {
		return err
	}
	if !ok {
		return nil // :302 — nothing applied
	}
	if m.Hooks.Sync != nil {
		if err := m.Hooks.Sync(ctx, active); err != nil {
			return fmt.Errorf("loadout: deactivate sync %d: %w", active, err)
		}
	}
	if m.Hooks.Reset != nil {
		if err := m.Hooks.Reset(ctx, installationID); err != nil {
			return fmt.Errorf("loadout: deactivate reset: %w", err)
		}
	}
	return nil
}

// DeleteLoadout — (:252-286): soft-delete first (its own revision,
// :254-258), deactivate-if-active via sync+reset (:263-267), hard delete
// (:269-282), then GC per mode (:285). Library content is never touched —
// GC roots protect it (:96-119 + DataStoreReferenceMarker.cs:81-83).
func (m *Manager) DeleteLoadout(ctx context.Context, loadoutID int64, gc GcMode, deactivateIfActive bool) error {
	l, ok, err := m.Store.Get(ctx, loadoutID)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("%w: loadout %d", ErrNotFound, loadoutID)
	}
	if err := m.Store.MarkDeleted(ctx, loadoutID); err != nil {
		return err
	}
	if deactivateIfActive {
		active, isApplied, err := m.ActiveLoadout(ctx, l.InstallationID)
		if err != nil {
			return err
		}
		if isApplied && active == loadoutID {
			if err := m.Deactivate(ctx, l.InstallationID); err != nil {
				return err
			}
		}
	}
	if err := m.Store.HardDelete(ctx, loadoutID); err != nil {
		return err
	}
	if gc == GcRun && m.Hooks.GC != nil {
		if err := m.Hooks.GC(ctx, GcRun); err != nil {
			return fmt.Errorf("loadout: post-delete GC: %w", err)
		}
	}
	return nil
}

// Unmanage stops managing an installation — (:326-385): optional
// deactivate (cleanGameFolder), mark every visible loadout deleted and hard
// delete it (:336-353), retract sync + disk state (:355-380), release the
// game-backup CAS pins (GameBackedUpFile retraction analog), drop the
// installation row, optional GC (:382).
func (m *Manager) Unmanage(ctx context.Context, installationID int64, gc GcMode, cleanGameFolder bool) error {
	if cleanGameFolder {
		if err := m.Deactivate(ctx, installationID); err != nil {
			return err
		}
	}
	loadouts, err := m.Store.ListVisible(ctx, installationID)
	if err != nil {
		return err
	}
	for _, l := range loadouts {
		if err := m.Store.MarkDeleted(ctx, l.ID); err != nil {
			return err
		}
		// already deactivated above (or left dirty on purpose) — do not
		// re-deactivate per loadout (:348-353 deactivateIfActive: false)
		if err := m.Store.HardDelete(ctx, l.ID); err != nil {
			return err
		}
	}
	if err := m.SyncState.DeleteInstallation(ctx, installationID); err != nil {
		return err
	}
	if err := m.DiskState.SaveReplace(ctx, installationID, nil); err != nil {
		return err
	}
	if m.CAS != nil {
		if _, err := m.CAS.ReleaseAllRefs(ctx, executor.RefKindGameBackup, strconv.FormatInt(installationID, 10)); err != nil {
			return err
		}
	}
	if err := m.Games.Unmanage(ctx, installationID); err != nil {
		return err
	}
	if gc == GcRun && m.Hooks.GC != nil {
		if err := m.Hooks.GC(ctx, GcRun); err != nil {
			return fmt.Errorf("loadout: post-unmanage GC: %w", err)
		}
	}
	return nil
}
