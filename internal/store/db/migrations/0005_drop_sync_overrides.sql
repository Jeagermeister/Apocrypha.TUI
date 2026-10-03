-- 0005_drop_sync_overrides.sql — D16 absorption complete.
--
-- The executor's overrides layer now lives in the loadout-domain entities:
-- ingested external changes are items+files inside the lazily created
-- "Overrides" group, reified deletes are deleted_files rows
-- (internal/domain/loadout/overrides.go implements executor.OverrideStore
-- over them). sync_overrides (migration 0003) was the pre-domain bridge and
-- never held production data — pre-release reshape, exactly the free moment
-- D16 reserved for it.

DROP TABLE sync_overrides;
