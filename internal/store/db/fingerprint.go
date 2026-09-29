// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package db

import (
	"context"
	"fmt"
	"strings"
)

// Fingerprint renders the full sqlite_master contents (tables, indexes,
// views, triggers — name and defining SQL) as a stable, human-diffable
// string. The golden test over this value is the schema-drift alarm: any
// schema change MUST land as a new migration plus a deliberate golden
// update (GOLDEN_UPDATE=1), never silently.
//
// spec: the C# repo's SchemaFailsafes fingerprint discipline (Analysis 07 §1)
// — persisted identities mean schema shape is part of the product contract.
func (d *DB) Fingerprint(ctx context.Context) (string, error) {
	rows, err := d.sql.QueryContext(ctx,
		`SELECT type, name, tbl_name, COALESCE(sql, '') FROM sqlite_master ORDER BY name, type`)
	if err != nil {
		return "", fmt.Errorf("db: read sqlite_master: %w", err)
	}
	defer rows.Close()

	var b strings.Builder
	for rows.Next() {
		var typ, name, tbl, ddl string
		if err := rows.Scan(&typ, &name, &tbl, &ddl); err != nil {
			return "", fmt.Errorf("db: scan sqlite_master: %w", err)
		}
		// Normalize: single-line DDL, collapsed runs of whitespace, so
		// formatting churn in migration files does not churn the golden.
		ddl = strings.Join(strings.Fields(ddl), " ")
		fmt.Fprintf(&b, "%s %s (on %s): %s\n", typ, name, tbl, ddl)
	}
	if err := rows.Err(); err != nil {
		return "", fmt.Errorf("db: iterate sqlite_master: %w", err)
	}
	return b.String(), nil
}
