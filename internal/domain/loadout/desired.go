// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package loadout

import (
	"context"
	"fmt"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/store/cas"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/sync/executor"
)

// DesiredHooks are the two seams BuildDesired cannot fill from the loadout
// tables alone (both arrive with later phases; nil = empty layer):
//
//   - GameFiles: layer 0 from the hashdb recognizer (Phase 3/5.5 — the C#
//     GetGameFiles "one read path, one truth", MAIN:232-244)
//   - Intrinsics: layer 3 from the game module (plugins.txt etc. — the C#
//     IntrinsicFiles(loadout) hook, MAIN:1575-1578)
type DesiredHooks struct {
	GameFiles  func(ctx context.Context, loadoutID int64) ([]executor.DesiredFile, error)
	Intrinsics func(ctx context.Context, loadoutID int64) ([]executor.DesiredFile, error)
}

// BuildDesired resolves the loadout's desired files for the synchronizer —
// the Go analog of synchronizer.WinningFiles (Synchronizer.sql:88-164) with
// ONE deliberate split (D16 absorption option a): layer 2 (Overrides group
// files + reified deletes) is NOT included here — the executor folds it in
// through its OverrideStore (effectiveDesired), whose domain implementation
// reads these very tables. The net desired set is identical to the C# UNION.
//
// Layer 1 (mod files) applies the enabled rule (three levels —
// Synchronizer.sql:26-28/:73) and carries the group conflict priority
// (coalesce 0, :66-69); Seq = files.id gives the deterministic `item.Id
// DESC`-style tiebreak.
func (s *Store) BuildDesired(ctx context.Context, loadoutID int64, hooks DesiredHooks) ([]executor.DesiredFile, error) {
	var out []executor.DesiredFile

	if hooks.GameFiles != nil {
		gameFiles, err := hooks.GameFiles(ctx, loadoutID)
		if err != nil {
			return nil, fmt.Errorf("loadout: desired game files: %w", err)
		}
		out = append(out, gameFiles...)
	}

	rows, err := s.db.QueryContext(ctx,
		`SELECT f.target_path, f.sha256, f.size, f.id, COALESCE(g.priority, 0)
		 FROM files f
		 JOIN items i ON i.id = f.item_id
		 JOIN groups g ON g.id = i.group_id
		 LEFT JOIN groups pg ON pg.id = g.parent_id
		 WHERE i.loadout_id = ?
		   AND i.disabled = 0 AND g.disabled = 0 AND COALESCE(pg.disabled, 0) = 0
		   AND g.kind != ?
		 ORDER BY f.id`,
		loadoutID, string(GroupOverrides))
	if err != nil {
		return nil, fmt.Errorf("loadout: desired files: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var (
			path, sha string
			size      int64
			fileID    int64
			priority  int64
		)
		if err := rows.Scan(&path, &sha, &size, &fileID, &priority); err != nil {
			return nil, fmt.Errorf("loadout: desired files: %w", err)
		}
		out = append(out, executor.DesiredFile{
			Path:     path,
			Layer:    executor.LayerMod,
			Priority: int(priority),
			Seq:      fileID,
			Hash:     cas.Hash(sha),
			Size:     size,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("loadout: desired files: %w", err)
	}

	if hooks.Intrinsics != nil {
		intrinsics, err := hooks.Intrinsics(ctx, loadoutID)
		if err != nil {
			return nil, fmt.Errorf("loadout: desired intrinsics: %w", err)
		}
		out = append(out, intrinsics...)
	}
	return out, nil
}
