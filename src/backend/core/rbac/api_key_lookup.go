// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package rbac

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// ErrAPIKeyUnusable is a key that was deleted, revoked or has expired since it was last used.
var ErrAPIKeyUnusable = errors.New("the API key no longer exists, is revoked or has expired")

// LoadActiveAPIKeyPrincipal rebuilds the principal of keyID and names its owner, so a
// decision taken later in a session can be checked against the key that asked for it.
func LoadActiveAPIKeyPrincipal(ctx context.Context, db *sql.DB, keyID string) (*APIKeyPrincipal, string, error) {
	var userID, scopesJSON, name string
	var isActive bool
	var expiresAt sql.NullString
	err := db.QueryRowContext(ctx,
		`SELECT user_id, expires_at, is_active, scopes, name FROM api_keys WHERE id = ?`, keyID,
	).Scan(&userID, &expiresAt, &isActive, &scopesJSON, &name)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, "", ErrAPIKeyUnusable
	}
	if err != nil {
		return nil, "", fmt.Errorf("reading api key %s: %w", keyID, err)
	}
	if !isActive {
		return nil, "", ErrAPIKeyUnusable
	}
	if expiresAt.Valid {
		if expires, perr := time.Parse(time.RFC3339, expiresAt.String); perr == nil && time.Now().UTC().After(expires) {
			return nil, "", ErrAPIKeyUnusable
		}
	}
	p, err := loadAPIKeyPrincipal(ctx, db, keyID, scopesJSON)
	if err != nil {
		return nil, "", err
	}
	p.Name = name
	return p, userID, nil
}
