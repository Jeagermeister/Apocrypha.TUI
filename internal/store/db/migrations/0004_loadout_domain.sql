-- 0004_loadout_domain.sql — Phase 1.6 loadout domain + managed installations
-- (Plan 02 §2 schema sketch, refined by D16 + the LoadoutManager digest).
--
-- Identity tables first (games from the static registry, installations from
-- detection), then the loadout tree (loadouts → groups → items → files, plus
-- reified deletes and sort orders). Sync markers deliberately live in
-- sync_state (migration 0003, D16 refinement) — per-apply hot writes never
-- touch the installation identity row.
--
-- Digest corrections vs the Plan 02 sketch / backlog wording:
--   * NO game-files group: the C# fork REMOVED it (migration
--     _0004_RemoveGameFiles.cs:38-74) — the game layer comes from the hashdb
--     at sync time. CreateLoadout makes exactly ONE group: the "My Mods"
--     CollectionGroup (LoadoutManager.cs:115-128). The Overrides group is
--     created lazily by the synchronizer (MAIN:189-209).
--   * NO per-file priority: conflict priority is PER GROUP — one
--     LoadoutItemGroupPriority row per (loadout, target group), higher wins
--     (ConflictPriority.cs:9-18, Synchronizer.sql:66-69). Go form: the
--     groups.priority column (a group belongs to exactly one loadout, so the
--     column is equivalent to the C# join table); 0 = no priority row
--     (coalesce semantics), dense 1..N invariant maintained by the domain's
--     priority TxFuncs (LoadoutManager.TxFuncs.cs:38-114).
--   * No UNIQUE on loadouts.name: C# names can duplicate ("Short names
--     should not be assumed unique" — LoadoutNameProvider.cs:12); D16
--     id-or-name addressing errors on ambiguity instead.
--
-- Per D16 the executor's sync_overrides table is dissolved once the domain's
-- OverrideStore implementation lands: ingested external changes become
-- items+files in the loadout's Overrides group, reified deletes become
-- deleted_files rows (migration 0005 drops sync_overrides).

-- games: the static registry persisted for FK stability (id = the C# GameId
-- string, e.g. "CreationEngine.SkyrimSE" — SkyrimSE.cs:30).
CREATE TABLE games (
    id            TEXT PRIMARY KEY,
    nexus_game_id INTEGER NOT NULL DEFAULT 0,   -- 0 = not on Nexus (GameInstallMetadata.cs:21 sentinel)
    display_name  TEXT NOT NULL,
    store_json    TEXT NOT NULL DEFAULT '{}',   -- store identifiers (steam appids, ...)
    module        TEXT NOT NULL                 -- generic|bethesda|bepinex|... (Plan 02 §2)
);

-- installations: one MANAGED install (game manage promotes a detection
-- result; GameLocatorResult fields persisted — detect.Installation).
CREATE TABLE installations (
    id            INTEGER PRIMARY KEY,
    game_id       TEXT NOT NULL REFERENCES games(id),
    store         TEXT NOT NULL,                -- steam
    store_id      TEXT NOT NULL,                -- decimal appid
    name          TEXT NOT NULL DEFAULT '',     -- store-reported name
    path          TEXT NOT NULL,                -- absolute game root (Game location)
    target_os     TEXT NOT NULL DEFAULT 'linux',-- linux | windows (Proton)
    proton_prefix TEXT NOT NULL DEFAULT '',
    depot_cache   TEXT NOT NULL DEFAULT '',
    build_id      TEXT NOT NULL DEFAULT '',
    size_on_disk  INTEGER NOT NULL DEFAULT 0,
    locator_json  TEXT NOT NULL DEFAULT '[]',   -- depot manifest ids (version identity, Analysis 04 §6)
    managed_at    TEXT NOT NULL,                -- RFC 3339 UTC
    UNIQUE (store, store_id, path)
);

-- loadouts. kind = LoadoutKind (LoadoutKind.cs:6-27): default|vanilla_state|
-- deleted; IsVisible ⇔ kind='default' (Loadout.cs:108); DeleteLoadout
-- soft-deletes first (LoadoutManager.cs:254-258). locator_json/game_version
-- ride on the loadout (Loadout.cs:33-38; refreshed by UpdateLocatorIds at
-- sync — hashdb-dependent, wired in Phase 3/5.5).
CREATE TABLE loadouts (
    id              INTEGER PRIMARY KEY AUTOINCREMENT,
    installation_id INTEGER NOT NULL REFERENCES installations(id),
    name            TEXT NOT NULL,
    short_name      TEXT NOT NULL DEFAULT '-',  -- Loadout.cs:28 default "-"
    kind            TEXT NOT NULL DEFAULT 'default',
    locator_json    TEXT NOT NULL DEFAULT '[]',
    game_version    TEXT NOT NULL DEFAULT '',
    created_at      TEXT NOT NULL,              -- RFC 3339 UTC
    last_applied_at TEXT NOT NULL DEFAULT ''    -- '' = never applied (Loadout.cs:64-68 optional)
);
CREATE INDEX loadouts_installation ON loadouts (installation_id);

-- groups: LoadoutItemGroup/CollectionGroup analog. kind: collection (My Mods
-- + later Nexus collections), overrides (lazy, synchronizer-created),
-- regular (plain mod groups / LibraryLinkedLoadoutItem analogs —
-- library_item_id set once Phase 3 installers land). disabled = the
-- LoadoutItem.Disabled marker (LoadoutItem.cs:28); effective enablement is
-- hierarchical (Synchronizer.sql:26-28 three-level rule). priority = the
-- LoadoutItemGroupPriority value (higher wins, dense 1..N — see header).
CREATE TABLE groups (
    id              INTEGER PRIMARY KEY AUTOINCREMENT,
    loadout_id      INTEGER NOT NULL REFERENCES loadouts(id),
    parent_id       INTEGER REFERENCES groups(id),  -- collection nesting; NULL = top level
    name            TEXT NOT NULL,
    kind            TEXT NOT NULL DEFAULT 'regular',-- regular|collection|overrides
    read_only       INTEGER NOT NULL DEFAULT 0,     -- CollectionGroup.IsReadOnly (:20)
    disabled        INTEGER NOT NULL DEFAULT 0,
    priority        INTEGER NOT NULL DEFAULT 0,     -- 0 = unprioritized (coalesce semantics)
    library_item_id INTEGER,                        -- linked library item (Phase 3; no FK yet)
    collection_meta_json TEXT NOT NULL DEFAULT ''   -- IsRequired/download refs arrive with collections (Phase 4)
);
CREATE INDEX groups_loadout ON groups (loadout_id);

-- items: LoadoutItem analog (one installed mod / file-set inside a group).
CREATE TABLE items (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    loadout_id INTEGER NOT NULL REFERENCES loadouts(id),
    group_id   INTEGER NOT NULL REFERENCES groups(id),
    name       TEXT NOT NULL,
    disabled   INTEGER NOT NULL DEFAULT 0,
    created_at TEXT NOT NULL DEFAULT ''
);
CREATE INDEX items_group ON items (group_id);
CREATE INDEX items_loadout ON items (loadout_id);

-- files: LoadoutFile analog — content-addressed (CAS hash). Hash+Size live
-- directly on the file (this fork has no LoadoutFileWithHash/Size split —
-- LoadoutFile.cs:34-39).
CREATE TABLE files (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    item_id     INTEGER NOT NULL REFERENCES items(id),
    target_path TEXT NOT NULL,          -- slash-relative, declared casing
    sha256      TEXT NOT NULL,          -- lowercase hex (D6)
    size        INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX files_item ON files (item_id);

-- deleted_files: reified deletes (DeletedFile analog — DeletedFile.cs:12-19,
-- Reason at :19; created by the synchronizer MAIN:838-851).
CREATE TABLE deleted_files (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    loadout_id  INTEGER NOT NULL REFERENCES loadouts(id),
    target_path TEXT NOT NULL,
    reason      TEXT NOT NULL DEFAULT ''
);
CREATE INDEX deleted_files_loadout ON deleted_files (loadout_id);

-- sort_orders: plugin/REDmod load orders (variety = "plugins" | "redmod" |
-- ...; C# keys by (loadout, parent-entity, type-guid) with per-item rows —
-- SortOrder.cs:23-40 + SortOrderItem.cs:25-33; the flattened position_json
-- list is equivalent for wave 1 (parent = loadout only; the collection
-- dimension arrives with Phase 4). Copied on clone (LoadoutManager.cs:201-206
-- — CopyLoadout_CopiesLoadOrder). position_json entries are payload strings
-- (plugin file names), NOT entity ids — if a future variety embeds ids, the
-- clone remap must extend (C# Tuple3 remap :565-589).
CREATE TABLE sort_orders (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    loadout_id   INTEGER NOT NULL REFERENCES loadouts(id),
    variety      TEXT NOT NULL,
    position_json TEXT NOT NULL DEFAULT '[]',
    UNIQUE (loadout_id, variety)
);
