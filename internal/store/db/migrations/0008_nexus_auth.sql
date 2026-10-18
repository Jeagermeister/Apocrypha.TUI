-- 0008_nexus_auth.sql — Phase 3.1 Nexus OAuth token store (Analysis 05 §1.1).
--
-- The C# app persists JWTToken as a MnemonicDB singleton (AccessToken,
-- RefreshToken, ExpiresAt) and an ApiKey singleton. Go keeps the same shape
-- in SQLite: one row each, CHECK(id = 1) enforces the singleton.
--
-- These are infrastructure rows, NOT journaled loadout content: auth state is
-- a cache of the server's session, and journaling secrets would put them in
-- revertable history. The database file is 0600 via db.Open's directory mode
-- and SQLite's file mode; tokens are never printed by the CLI.
--
-- Rotation: refresh tokens are single-use server-side; Manager serializes
-- refreshes and stores the replacement refresh token (or keeps the old one
-- when the server omits it).

CREATE TABLE nexus_tokens (
    id            INTEGER PRIMARY KEY CHECK (id = 1),
    access_token  TEXT NOT NULL,
    token_type    TEXT NOT NULL DEFAULT 'Bearer',
    refresh_token TEXT NOT NULL,
    scope         TEXT NOT NULL DEFAULT '',
    expires_at    TEXT NOT NULL,          -- RFC 3339 UTC
    created_at    TEXT NOT NULL,          -- RFC 3339 UTC (server created_at or receipt time)
    updated_at    TEXT NOT NULL
);

CREATE TABLE nexus_api_key (
    id         INTEGER PRIMARY KEY CHECK (id = 1),
    api_key    TEXT NOT NULL,
    updated_at TEXT NOT NULL
);
