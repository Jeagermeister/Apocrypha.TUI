-- 0006_game_files.sql — wave-1 game-files baseline (the mini-hashdb).
--
-- The C# game-files layer (WinningFiles layer 0 — Synchronizer.sql:100,
-- file_hashes.loadout_files) comes from the Nexus-hosted hashdb, which is
-- Phase 5.5. Until then, the FIRST sync of an installation ADOPTs its
-- on-disk content as the baseline: whatever is in the game folder before
-- any loadout was ever applied is, by definition, the game files.
--
-- What the baseline buys (all verified by app-level tests):
--   * real-game syncs stay quiet — no whole-game ingest into overrides,
--     no ~2x CAS duplication (C# first-sync "ingest the game folder"
--     LoadoutManager.cs:133-138 assumes the hashdb neutralizes it);
--   * reset-to-vanilla and loadout switches become safe: layer 0 is in
--     the desired set, so game files resolve AAA instead of AAx-delete;
--   * modded-over game files ride the backup+extract cycle (the original
--     content is archived + pinned, reset restores it);
--   * the vanished-files guard (MAIN:1174-1190) activates: VersionKnown
--     is true exactly when a baseline exists.
--
-- Game UPDATES stale the baseline: without the hashdb an updated file is
-- indistinguishable from a user edit, so syncs INGEST it as an override
-- (preserved, never restored-over). `game rebaseline` adopts the new
-- version and prunes the now-redundant overrides (a targeted slice of the
-- deferred ReprocessOverrides, MAIN:657-700). The depot-manifest version
-- identity (installations.locator_json) will drive automatic stale
-- detection when the manifest parser lands (hashdb track).
--
-- Infrastructure state like disk_state/sync_state (D16): NOT journaled —
-- it caches the world, not the loadout model.

CREATE TABLE game_files (
    installation_id INTEGER NOT NULL,
    path            TEXT NOT NULL,        -- slash-relative, display casing (disk_state pattern)
    sha256          TEXT NOT NULL,        -- lowercase hex, 64 chars (D6)
    size            INTEGER NOT NULL,
    baselined_at    TEXT NOT NULL,        -- RFC 3339 UTC of the adopting run
    PRIMARY KEY (installation_id, path)
);
