-- 0009_nexus_metadata.sql — Phase 3.4 Nexus mod/file metadata cache.
--
-- The reference builds CompositeItemModels from MnemonicDB entities populated
-- by NexusModsLibrary.GetOrAddModPage/GetOrAddFile. Go keeps the same cache
-- shape in SQLite: one row per (game domain, mod id) and one per file, with a
-- fetched_at timestamp for TTL/staleness decisions.
--
-- Infrastructure state, not journaled: mod-page metadata is a remote cache,
-- not loadout content. The domain name is stored verbatim (nexusmods.com's
-- human-friendly game id, e.g. "skyrimspecialedition") and is the key prefix
-- used by NXM links and REST paths.
--
-- GraphQL-only fields (collection revision links, media uploads) arrive with
-- Phase 4; the REST fields here cover the free/premium download and metadata
-- paths needed by 3.6.

CREATE TABLE nexus_mods (
    domain           TEXT NOT NULL,
    mod_id           INTEGER NOT NULL,
    uid              INTEGER NOT NULL DEFAULT 0,
    game_id          INTEGER NOT NULL DEFAULT 0,
    name             TEXT NOT NULL DEFAULT '',
    summary          TEXT NOT NULL DEFAULT '',
    version          TEXT NOT NULL DEFAULT '',
    author           TEXT NOT NULL DEFAULT '',
    category_id      INTEGER NOT NULL DEFAULT 0,
    available        INTEGER NOT NULL DEFAULT 1,
    updated_at       INTEGER NOT NULL DEFAULT 0,   -- unix seconds (site updated_timestamp)
    fetched_at       TEXT NOT NULL,                 -- RFC 3339 UTC
    PRIMARY KEY (domain, mod_id)
);

CREATE TABLE nexus_files (
    domain           TEXT NOT NULL,
    mod_id           INTEGER NOT NULL,
    file_id          INTEGER NOT NULL,
    uid              INTEGER NOT NULL DEFAULT 0,
    name             TEXT NOT NULL DEFAULT '',
    version          TEXT NOT NULL DEFAULT '',
    mod_version      TEXT NOT NULL DEFAULT '',
    file_name        TEXT NOT NULL DEFAULT '',
    category_name    TEXT NOT NULL DEFAULT '',
    is_primary       INTEGER NOT NULL DEFAULT 0,
    size_kb          INTEGER NOT NULL DEFAULT 0,
    size_bytes       INTEGER NOT NULL DEFAULT 0,
    uploaded_at      INTEGER NOT NULL DEFAULT 0,   -- unix seconds
    fetched_at       TEXT NOT NULL,                 -- RFC 3339 UTC
    PRIMARY KEY (domain, mod_id, file_id)
);

CREATE INDEX nexus_files_mod ON nexus_files (domain, mod_id);
