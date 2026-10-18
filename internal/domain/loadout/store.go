// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package loadout

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/store/journal"
)

// Sentinel errors for lookup APIs.
var (
	// ErrNotFound — no visible loadout matches the reference.
	ErrNotFound = errors.New("loadout: not found")
	// ErrAmbiguous — a name matches multiple loadouts of the installation;
	// the error text lists the candidates (D16 id-or-name addressing).
	ErrAmbiguous = errors.New("loadout: ambiguous name")
)

// Store is the loadout repository: SQLite rows behind, journal revisions
// out. Every mutation runs inside a journal revision through the Codecs, so
// the whole domain is revertable (D5).
type Store struct {
	db *sql.DB
	j  *journal.Journal
}

// NewStore wraps a database + journal (the journal MUST be composed with
// Codecs() registered).
func NewStore(db *sql.DB, j *journal.Journal) *Store {
	return &Store{db: db, j: j}
}

// DB exposes the handle for read-only queries by higher layers (CLI
// renderers); mutations must go through Store methods.
func (s *Store) DB() *sql.DB { return s.db }

// Revise runs fn inside one journal revision. It is the composition seam for
// installer chains, which need several Store Tx helpers under one revision
// with savepoints (installer.Install).
func (s *Store) Revise(ctx context.Context, label string, fn func(*journal.Tx) error) (int64, error) {
	return s.j.Revise(ctx, label, fn)
}

// nextID allocates the next entity id inside a revision. It respects BOTH
// the live rows and sqlite_sequence (AUTOINCREMENT high-water mark) so ids
// are never reused by new entities — journal history binds images to ids,
// and reuse would corrupt revert (the C# datom store never reuses
// EntityIds; the temp-id remap warning at LoadoutManager.cs:395-400 is the
// same concern).
func nextID(ctx context.Context, tx *sql.Tx, table string) (int64, error) {
	var maxRow int64
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(id), 0) FROM `+table).Scan(&maxRow); err != nil {
		return 0, fmt.Errorf("loadout: next id (%s): %w", table, err)
	}
	var seq int64
	err := tx.QueryRowContext(ctx, `SELECT seq FROM sqlite_sequence WHERE name = ?`, table).Scan(&seq)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return 0, fmt.Errorf("loadout: next id (%s seq): %w", table, err)
	}
	if seq > maxRow {
		maxRow = seq
	}
	return maxRow + 1, nil
}

// Create makes a new loadout — the domain half of LoadoutManager.CreateLoadout
// (:76-152): short name from the A..Z/AA..ZZ cycle, name = suggested or
// "Loadout <short>", and EXACTLY ONE group, the "My Mods" user collection
// (:115-128). The Overrides group is created lazily by the synchronizer
// (MAIN:189-209); there is no game-files group (removed upstream,
// _0004_RemoveGameFiles.cs). Initial sync is the CALLER's job (C#
// :133-138 syncs when no loadout is currently applied — the Manager wires
// that).
func (s *Store) Create(ctx context.Context, installationID int64, suggestedName string) (Loadout, error) {
	var created Loadout
	label := fmt.Sprintf("loadout: create (installation %d)", installationID)
	_, err := s.j.Revise(ctx, label, func(jtx *journal.Tx) error {
		tx := jtx.SQL()
		shortName, err := nextShortName(ctx, tx, installationID)
		if err != nil {
			return err
		}
		name := suggestedName
		if name == "" {
			name = "Loadout " + shortName // :106
		}
		id, err := nextID(ctx, tx, "loadouts")
		if err != nil {
			return err
		}
		created = Loadout{
			ID: id, InstallationID: installationID, Name: name, ShortName: shortName,
			Kind: KindDefault, CreatedAt: time.Now().UTC(),
		}
		row := created
		if err := jtx.Mutate(ctx, EntityLoadout, strconv.FormatInt(id, 10),
			func(ctx context.Context, tx *sql.Tx) error { return restoreLoadout(ctx, tx, id, row) }); err != nil {
			return err
		}
		// the user's default collection (:115-128)
		gid, err := nextID(ctx, tx, "groups")
		if err != nil {
			return err
		}
		grp := Group{ID: gid, LoadoutID: id, Name: DefaultGroupName, Kind: GroupCollection}
		if err := jtx.Mutate(ctx, EntityGroup, strconv.FormatInt(gid, 10),
			func(ctx context.Context, tx *sql.Tx) error { return restoreGroup(ctx, tx, gid, grp) }); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return Loadout{}, err
	}
	return created, nil
}

// nextShortName cycles A..Z then AA..ZZ over the installation's visible
// loadouts, fallback "ZZ" — the LoadoutNameProvider port
// (LoadoutNameProvider.cs:14-50; "Short names should not be assumed to be
// unique" :12 — collisions past ZZ are tolerated).
func nextShortName(ctx context.Context, tx *sql.Tx, installationID int64) (string, error) {
	rows, err := tx.QueryContext(ctx,
		`SELECT short_name FROM loadouts WHERE installation_id = ? AND kind = ?`,
		installationID, string(KindDefault))
	if err != nil {
		return "", fmt.Errorf("loadout: short names: %w", err)
	}
	defer func() { _ = rows.Close() }()
	used := map[string]bool{}
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			return "", fmt.Errorf("loadout: short names: %w", err)
		}
		used[n] = true
	}
	if err := rows.Err(); err != nil {
		return "", fmt.Errorf("loadout: short names: %w", err)
	}
	for c := 'A'; c <= 'Z'; c++ {
		if !used[string(c)] {
			return string(c), nil
		}
	}
	for a := 'A'; a <= 'Z'; a++ {
		for b := 'A'; b <= 'Z'; b++ {
			cand := string([]rune{a, b})
			if !used[cand] {
				return cand, nil
			}
		}
	}
	return "ZZ", nil
}

// Get loads one loadout by id (any kind — callers filter with IsVisible).
func (s *Store) Get(ctx context.Context, id int64) (Loadout, bool, error) {
	l, ok, err := scanLoadout(s.db.QueryRowContext(ctx,
		`SELECT `+loadoutCols+` FROM loadouts WHERE id = ?`, id).Scan)
	if err != nil {
		return Loadout{}, false, fmt.Errorf("loadout: get %d: %w", id, err)
	}
	return l, ok, nil
}

// ListVisible returns the visible loadouts (kind = default), newest first;
// installationID 0 lists across installations.
func (s *Store) ListVisible(ctx context.Context, installationID int64) ([]Loadout, error) {
	q := `SELECT ` + loadoutCols + ` FROM loadouts WHERE kind = ?`
	args := []any{string(KindDefault)}
	if installationID != 0 {
		q += ` AND installation_id = ?`
		args = append(args, installationID)
	}
	q += ` ORDER BY id`
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("loadout: list: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []Loadout
	for rows.Next() {
		l, ok, err := scanLoadout(rows.Scan)
		if err != nil {
			return nil, fmt.Errorf("loadout: list: %w", err)
		}
		if ok {
			out = append(out, l)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("loadout: list: %w", err)
	}
	return out, nil
}

// Resolve addresses a loadout by id or by name unique within the
// installation (D16). Numeric refs try the id first; names match visible
// loadouts only. An ambiguous name yields ErrAmbiguous listing candidates.
func (s *Store) Resolve(ctx context.Context, installationID int64, ref string) (Loadout, error) {
	if id, err := strconv.ParseInt(ref, 10, 64); err == nil {
		l, ok, err := s.Get(ctx, id)
		if err != nil {
			return Loadout{}, err
		}
		if !ok || !l.IsVisible() {
			return Loadout{}, fmt.Errorf("%w: loadout %s", ErrNotFound, ref)
		}
		if installationID != 0 && l.InstallationID != installationID {
			return Loadout{}, fmt.Errorf("%w: loadout %d belongs to installation %d, not %d",
				ErrNotFound, id, l.InstallationID, installationID)
		}
		return l, nil
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+loadoutCols+` FROM loadouts
		 WHERE installation_id = ? AND name = ? AND kind = ? ORDER BY id`,
		installationID, ref, string(KindDefault))
	if err != nil {
		return Loadout{}, fmt.Errorf("loadout: resolve %q: %w", ref, err)
	}
	defer func() { _ = rows.Close() }()
	var matches []Loadout
	for rows.Next() {
		l, ok, err := scanLoadout(rows.Scan)
		if err != nil {
			return Loadout{}, fmt.Errorf("loadout: resolve %q: %w", ref, err)
		}
		if ok {
			matches = append(matches, l)
		}
	}
	if err := rows.Err(); err != nil {
		return Loadout{}, fmt.Errorf("loadout: resolve %q: %w", ref, err)
	}
	switch len(matches) {
	case 0:
		return Loadout{}, fmt.Errorf("%w: %q (installation %d)", ErrNotFound, ref, installationID)
	case 1:
		return matches[0], nil
	default:
		ids := make([]string, 0, len(matches))
		for _, m := range matches {
			ids = append(ids, strconv.FormatInt(m.ID, 10))
		}
		return Loadout{}, fmt.Errorf("%w: %q matches loadout ids [%s] — use the id",
			ErrAmbiguous, ref, strings.Join(ids, ", "))
	}
}

// StampLastApplied records the executor's apply commit on the loadout
// (Loadout.LastAppliedDateTime — MAIN:546). Wired as an executor commit
// hook; journaled through Mutate so revert restores the previous stamp
// (the C# datom lives in the same apply tx).
func (s *Store) StampLastApplied(ctx context.Context, jtx *journal.Tx, loadoutID int64, at time.Time) error {
	id := strconv.FormatInt(loadoutID, 10)
	return jtx.Mutate(ctx, EntityLoadout, id, func(ctx context.Context, tx *sql.Tx) error {
		l, ok, err := scanLoadout(tx.QueryRowContext(ctx,
			`SELECT `+loadoutCols+` FROM loadouts WHERE id = ?`, loadoutID).Scan)
		if err != nil {
			return fmt.Errorf("loadout: stamp %d: %w", loadoutID, err)
		}
		if !ok {
			return fmt.Errorf("%w: cannot stamp %d", ErrNotFound, loadoutID)
		}
		l.LastAppliedAt = at.UTC()
		return restoreLoadout(ctx, tx, loadoutID, l)
	})
}
