-- 0011_fomod_choices.sql — FOMOD preset-choice persistence (4.4).
--
-- Records the wizard's confirmed choice set (name-based, collection-compatible
-- JSON) per library item + loadout. A NULL loadout_id is the default prefill for
-- new loadouts; per-loadout rows let two loadouts install different variants of
-- the same archive. Choices are install configuration (like sync_state), not
-- game content, so they are deliberately not journaled — the files they produce
-- are already revision-tracked.

CREATE TABLE fomod_choices (
    id              INTEGER PRIMARY KEY AUTOINCREMENT,
    library_item_id INTEGER NOT NULL REFERENCES library_items(id) ON DELETE CASCADE,
    loadout_id      INTEGER REFERENCES loadouts(id) ON DELETE CASCADE,
    choices_json    TEXT NOT NULL,
    source          TEXT NOT NULL DEFAULT 'wizard',
    updated_at      TEXT NOT NULL
);

-- One row per scope; COALESCE folds the library-default (NULL) scope so it is
-- unique too (SQLite treats NULLs as distinct in a plain UNIQUE constraint).
CREATE UNIQUE INDEX fomod_choices_scope
    ON fomod_choices (library_item_id, COALESCE(loadout_id, 0));
