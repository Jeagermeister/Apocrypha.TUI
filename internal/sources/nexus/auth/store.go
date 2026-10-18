// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package auth

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// ErrNoToken means the singleton token row is absent.
var ErrNoToken = errors.New("nexus auth: no stored token")

// Store persists the singleton token + API key (migration 0008). It is
// deliberately not journaled: auth state is a cache of the server session.
type Store struct {
	db *sql.DB
}

// NewStore wraps a migrated database.
func NewStore(db *sql.DB) *Store { return &Store{db: db} }

// Load returns the stored token.
func (s *Store) Load(ctx context.Context) (Token, error) {
	var (
		t                    Token
		expiresAt, createdAt string
		updatedAt            string
	)
	err := s.db.QueryRowContext(ctx,
		`SELECT access_token, token_type, refresh_token, scope, expires_at, created_at, updated_at
		 FROM nexus_tokens WHERE id = 1`).
		Scan(&t.AccessToken, &t.TokenType, &t.RefreshToken, &t.Scope, &expiresAt, &createdAt, &updatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Token{}, ErrNoToken
	}
	if err != nil {
		return Token{}, fmt.Errorf("nexus auth: load token: %w", err)
	}
	t.ExpiresAt, err = time.Parse(time.RFC3339Nano, expiresAt)
	if err != nil {
		return Token{}, fmt.Errorf("nexus auth: token expires_at: %w", err)
	}
	t.CreatedAt, err = time.Parse(time.RFC3339Nano, createdAt)
	if err != nil {
		return Token{}, fmt.Errorf("nexus auth: token created_at: %w", err)
	}
	return t, nil
}

// Save upserts the singleton token.
func (s *Store) Save(ctx context.Context, t Token) error {
	now := time.Now().UTC().Format(time.RFC3339Nano)
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO nexus_tokens
		   (id, access_token, token_type, refresh_token, scope, expires_at, created_at, updated_at)
		 VALUES (1, ?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(id) DO UPDATE SET
		   access_token = excluded.access_token,
		   token_type = excluded.token_type,
		   refresh_token = excluded.refresh_token,
		   scope = excluded.scope,
		   expires_at = excluded.expires_at,
		   created_at = excluded.created_at,
		   updated_at = excluded.updated_at`,
		t.AccessToken, t.TokenType, t.RefreshToken, t.Scope,
		t.ExpiresAt.UTC().Format(time.RFC3339Nano),
		t.CreatedAt.UTC().Format(time.RFC3339Nano), now)
	if err != nil {
		return fmt.Errorf("nexus auth: save token: %w", err)
	}
	return nil
}

// Clear removes the token (logout / rejected refresh).
func (s *Store) Clear(ctx context.Context) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM nexus_tokens WHERE id = 1`); err != nil {
		return fmt.Errorf("nexus auth: clear token: %w", err)
	}
	return nil
}

// APIKey returns the persisted API key ("" when unset).
func (s *Store) APIKey(ctx context.Context) (string, error) {
	var key string
	err := s.db.QueryRowContext(ctx, `SELECT api_key FROM nexus_api_key WHERE id = 1`).Scan(&key)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("nexus auth: load api key: %w", err)
	}
	return key, nil
}

// SetAPIKey upserts the persisted API key.
func (s *Store) SetAPIKey(ctx context.Context, key string) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO nexus_api_key (id, api_key, updated_at) VALUES (1, ?, ?)
		 ON CONFLICT(id) DO UPDATE SET api_key = excluded.api_key, updated_at = excluded.updated_at`,
		key, time.Now().UTC().Format(time.RFC3339Nano))
	if err != nil {
		return fmt.Errorf("nexus auth: save api key: %w", err)
	}
	return nil
}

// ClearAPIKey removes the persisted API key.
func (s *Store) ClearAPIKey(ctx context.Context) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM nexus_api_key WHERE id = 1`); err != nil {
		return fmt.Errorf("nexus auth: clear api key: %w", err)
	}
	return nil
}
