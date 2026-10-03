-- 0002_disk_state.sql — Phase 1.2 sync disk index (Plan 02 §5).
--
-- DiskStateEntry analog (Analysis 02 §1): the last full scan of a game
-- installation's files. The synchronizer's 3-way merge reads "disk (current)"
-- from here (Analysis 02 §3: re-indexed via IndexGame → DiskStateEntry,
-- merge-join read-back). installation_id gains its FK when the installations
-- table lands with task 1.6 (Plan 02 §5) — deliberately not FK'd yet.

CREATE TABLE disk_state (
    installation_id INTEGER NOT NULL,
    path            TEXT NOT NULL,        -- slash-relative to the game root
    sha256          TEXT NOT NULL,        -- lowercase hex, 64 chars (D6: sha256 everywhere)
    size            INTEGER NOT NULL,
    mtime_ns        INTEGER NOT NULL,     -- unix nanoseconds, incremental re-index key
    scanned_rev     INTEGER NOT NULL DEFAULT 0,  -- revision during which this scan ran
    PRIMARY KEY (installation_id, path)
);
