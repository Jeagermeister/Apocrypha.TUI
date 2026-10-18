-- 0010_library_nexus_metadata.sql — Phase 3.6 library source metadata.
--
-- The C# library models Nexus items as subclasses (NexusModsLibraryItem +
-- mod/file metadata). Go keeps the base library row and stamps the source
-- identity onto it: game domain, mod id, file id, page URL, the site's
-- updated timestamp, and the derived update badge.
--
-- Local items leave these columns at their defaults. `update_available` is a
-- cache of the last updated.json comparison; `update_checked_at` records when
-- that comparison ran (3.6's PerFeedCacheUpdater analog).

ALTER TABLE library_items ADD COLUMN source_game TEXT NOT NULL DEFAULT '';
ALTER TABLE library_items ADD COLUMN source_mod_id INTEGER NOT NULL DEFAULT 0;
ALTER TABLE library_items ADD COLUMN source_file_id INTEGER NOT NULL DEFAULT 0;
ALTER TABLE library_items ADD COLUMN source_page_url TEXT NOT NULL DEFAULT '';
ALTER TABLE library_items ADD COLUMN source_updated_at INTEGER NOT NULL DEFAULT 0;
ALTER TABLE library_items ADD COLUMN update_available INTEGER NOT NULL DEFAULT 0;
ALTER TABLE library_items ADD COLUMN update_checked_at TEXT NOT NULL DEFAULT '';

CREATE INDEX library_items_nexus ON library_items (source_game, source_mod_id, source_file_id);
CREATE INDEX library_items_update ON library_items (update_available);
