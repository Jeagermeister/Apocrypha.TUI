-- 0007_library.sql — Phase 2.5 Library v1 (Analysis 02 §2, Analysis 03 §b6;
-- spec: Apocrypha.Library/AddLibraryFileJob.cs, Sdk/Library/Models/*).
--
-- The C# library is a datom hierarchy of shared-entity files:
--
--   LibraryItem      (a file + Name)
--     LibraryFile    (Hash, Size, FileName)
--     LibraryArchive (marker)
--       LibraryArchiveFileEntry (Path, Parent → archive)
--         LibraryFile
--
-- The Go port keeps the same shape with explicit rows. An item is one
-- top-level file (the user's archive or plain file). `library_files` holds
-- the top file plus every archive entry, each with its own CAS hash; a
-- nested archive is an entry with is_archive=1 and its own children linked
-- through parent_id. `path` is always item-root-relative (nested children
-- are prefixed with the nested archive's path), so the generic installer can
-- rebuild the direct-entry tree with one query per level.
--
-- The top-level file is the row with parent_id IS NULL (exactly one per
-- item). library_items duplicates its hash/size/is_archive for cheap table
-- rendering, matching the C# model where LibraryItem includes LibraryFile.
--
-- Content pins: every row's hash gets a cas_refs row (kind='library',
-- ref_id=<item id>) during ingest — the D6 reference model. Deleting an item
-- releases those refs and the normal CAS GC reclaims the blobs.
--
-- Library tables are NOT journaled (unlike loadouts): the journal is the
-- loadout history (D5); the library is a content cache. Deleting a library
-- item removes its linked loadout groups first (LibraryService
-- .RemoveLibraryItems → LoadoutManager.RemoveItems), which IS journaled.

CREATE TABLE library_items (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    name          TEXT NOT NULL,
    version       TEXT NOT NULL DEFAULT '',
    source        TEXT NOT NULL DEFAULT 'local',   -- local | nexus | thunderstore | modio
    original_path TEXT NOT NULL DEFAULT '',        -- source path for local adds
    sha256        TEXT NOT NULL,                   -- top-level blob (D6 lowercase hex)
    size          INTEGER NOT NULL,
    is_archive    INTEGER NOT NULL DEFAULT 0,
    created_at    TEXT NOT NULL                    -- RFC 3339 UTC
);

CREATE TABLE library_files (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    item_id    INTEGER NOT NULL REFERENCES library_items(id) ON DELETE CASCADE,
    parent_id  INTEGER REFERENCES library_files(id) ON DELETE CASCADE, -- NULL = top file
    path       TEXT NOT NULL,          -- slash-relative from the item root
    sha256     TEXT NOT NULL,
    size       INTEGER NOT NULL,
    is_archive INTEGER NOT NULL DEFAULT 0,
    UNIQUE (item_id, path)
);
CREATE INDEX library_files_item ON library_files (item_id);
CREATE INDEX library_files_parent ON library_files (parent_id);
