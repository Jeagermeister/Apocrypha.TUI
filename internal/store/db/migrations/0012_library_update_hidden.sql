-- 0012_library_update_hidden.sql — per-item update visibility (3.7).
--
-- The C# library has a per-mod "hide updates" action backed by
-- IModUpdateFilterService: the item stays out of the updates list and stops
-- showing the badge, but the last updated.json comparison is kept so showing
-- it again needs no network check. Hide is presentation state, not source
-- metadata, so it lives beside update_available as its own column.

ALTER TABLE library_items ADD COLUMN update_hidden INTEGER NOT NULL DEFAULT 0;

CREATE INDEX library_items_update_visible ON library_items (update_available, update_hidden);
