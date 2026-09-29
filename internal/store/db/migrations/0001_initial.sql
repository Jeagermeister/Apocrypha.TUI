-- 0001_initial.sql — Phase 0 core schema (Plan 02 §2, D5/D6).
--
-- Deliberately minimal: the revision journal (the git-like loadout value
-- proposition) and the CAS refcount table. Domain tables (games, loadouts,
-- library, ...) arrive with their owning phases via new numbered migrations —
-- never edit an applied migration; the schema fingerprint golden test
-- (internal/store/db/fingerprint_test.go) is the drift alarm, mirroring the
-- C# SchemaFailsafes discipline (spec: Analysis 07 §1).

-- Revision headers: one row per committed revision (journal group).
CREATE TABLE revisions (
    id         INTEGER PRIMARY KEY,
    label      TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL              -- RFC 3339 UTC
);

-- Append-only change journal. Every mutation runs inside a revision and
-- records before/after images so Diff and Revert need no replay machinery
-- (D5: journal-based revisions; Revert = inverse-apply of after→before).
--   op = 'put' → entity exists after the change  (after_json  NOT NULL)
--   op = 'del' → entity absent after the change   (before_json NOT NULL)
CREATE TABLE journal (
    revision_id INTEGER NOT NULL REFERENCES revisions(id),
    seq         INTEGER NOT NULL,
    op          TEXT NOT NULL CHECK (op IN ('put', 'del')),
    entity      TEXT NOT NULL,
    entity_id   TEXT NOT NULL,
    before_json TEXT,                     -- NULL ⇒ did not exist before
    after_json  TEXT,                     -- NULL ⇒ does not exist after
    PRIMARY KEY (revision_id, seq)
);

CREATE INDEX journal_entity ON journal (entity, entity_id);

-- CAS reference counting (D6): one row per (blob, referencing object).
-- A blob with zero rows is collectable (grace period enforced in code).
-- kind ∈ {library, backup, collection, ...}; ref_id is the owning entity id.
CREATE TABLE cas_refs (
    sha256 TEXT NOT NULL,                 -- lowercase hex, 64 chars
    kind   TEXT NOT NULL,
    ref_id TEXT NOT NULL,
    PRIMARY KEY (sha256, kind, ref_id)
);

CREATE INDEX cas_refs_sha ON cas_refs (sha256);
