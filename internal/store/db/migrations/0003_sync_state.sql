-- 0003_sync_state.sql — Phase 1.5 executor bookkeeping (Plan 02 §3, §5).
--
-- sync_state = the GameInstallMetadata analog (spec: Sdk/Games/Models/
-- GameInstallMetadata.cs:50-62): per-installation sync markers, including
-- the crash-recovery marker SwitchInProgressLoadout ("its presence means
-- the last switch did not finish: disk is an indeterminate mix").
-- installation_id gains its FK when the installations table lands (task 1.6).
--
-- applied_state = disk state as of the last successful apply commit — the
-- "previously applied" side of the 3-way merge. C# reads it via MnemonicDB
-- time travel (spec: ILoadoutSynchronizer.cs:62-77 — DiskStateEntry as of
-- LastSyncedLoadoutTransaction); Plan 02 §3:93 sanctions "journal replay or
-- snapshot table" — snapshot chosen: replaced atomically inside the commit
-- journal transaction (scan rows − deletes + extracts, mirroring the C#
-- in-tx DiskStateEntry datom updates, MAIN:967-977 and :888-916).
-- Paths are stored lowercase: joins are case-folded (the C# GamePath
-- case-insensitivity analog — CaseCanonicalizer.cs:20-24 safety note).
--
-- sync_overrides = state table for the executor's own journaled entities:
-- ingested external changes (kind 'override' — the C# Overrides-group
-- LoadoutFile, MAIN:988-1068) and reified deletes (kind 'reified_delete' —
-- the C# DeletedFile entity, MAIN:807-853, Reason at :845). Journaled via
-- the Codec in internal/store/syncstate (D5: before/after images). Task 1.6
-- (domain/loadout) adopts these rows into the real Overrides group.

CREATE TABLE sync_state (
    installation_id               INTEGER PRIMARY KEY,
    last_synced_loadout_id        INTEGER,                  -- NULL = never applied (LastSyncedLoadout)
    last_synced_tx                INTEGER NOT NULL DEFAULT 0, -- journal rev of last apply (LastSyncedLoadoutTransaction)
    last_scanned_tx               INTEGER NOT NULL DEFAULT 0, -- journal rev of last scan (LastScannedDiskStateTransaction)
    switch_in_progress_loadout_id INTEGER                   -- NULL = no interrupted switch (SwitchInProgressLoadout)
);

CREATE TABLE applied_state (
    installation_id INTEGER NOT NULL,
    path            TEXT NOT NULL,        -- lowercase, slash-relative
    sha256          TEXT NOT NULL,
    size            INTEGER NOT NULL,
    mtime_ns        INTEGER NOT NULL,
    scanned_rev     INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (installation_id, path)
);

CREATE TABLE sync_overrides (
    loadout_id  INTEGER NOT NULL,
    path        TEXT NOT NULL,            -- declared casing (display); joins fold case
    kind        TEXT NOT NULL CHECK (kind IN ('override', 'reified_delete')),
    sha256      TEXT NOT NULL DEFAULT '', -- override only
    size        INTEGER NOT NULL DEFAULT 0,
    reason      TEXT NOT NULL DEFAULT '', -- reified_delete only
    created_rev INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (loadout_id, path)
);
