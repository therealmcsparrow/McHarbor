// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package apikeys

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"time"

	apikeysc "github.com/therealmcsparrow/mcharbor/core/contracts/apikeys"
)

// alertReader serves the alerts module's rotation and expiry conditions from this module's table.
type alertReader struct {
	db *sql.DB
}

// NewAlertReader returns the apikeysc.AlertReader over database.
func NewAlertReader(database *sql.DB) apikeysc.AlertReader {
	return &alertReader{db: database}
}

const (
	alertKeysByAgeQuery = //nolint:gosec // G101 false positive: a SQL query over key metadata, not a credential
	`
		SELECT k.id, k.name, COALESCE(u.username, ''), k.created_at, COALESCE(k.expires_at, '')
		  FROM api_keys k
		  LEFT JOIN users u ON u.id = k.user_id
		 WHERE k.is_active = 1 AND k.ephemeral = 0
		 ORDER BY k.created_at ASC
		 LIMIT 1000`
	alertKeysExpiringQuery = //nolint:gosec // G101 false positive: a SQL query over key metadata, not a credential
	`
		SELECT k.id, k.name, COALESCE(u.username, ''), k.created_at, COALESCE(k.expires_at, '')
		  FROM api_keys k
		  LEFT JOIN users u ON u.id = k.user_id
		 WHERE k.is_active = 1 AND k.ephemeral = 0
		   AND k.expires_at IS NOT NULL AND k.expires_at <> '' AND k.expires_at > ?
		 ORDER BY k.expires_at ASC
		 LIMIT 1000`
)

// ActiveByAge lists active long-lived keys, oldest first.
func (r *alertReader) ActiveByAge(ctx context.Context) ([]apikeysc.KeyInfo, error) {
	return r.list(ctx, alertKeysByAgeQuery)
}

// ActiveExpiringAfter lists active long-lived keys that expire after the given time, soonest first.
func (r *alertReader) ActiveExpiringAfter(ctx context.Context, after time.Time) ([]apikeysc.KeyInfo, error) {
	return r.list(ctx, alertKeysExpiringQuery, after.UTC().Format(time.RFC3339))
}

func (r *alertReader) list(ctx context.Context, query string, args ...any) ([]apikeysc.KeyInfo, error) {
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("listing api keys: %w", err)
	}
	defer func() {
		if err := rows.Close(); err != nil {
			slog.Warn("closing sql rows failed", "error", err)
		}
	}()
	out := make([]apikeysc.KeyInfo, 0, 16)
	for rows.Next() { // bounded by LIMIT 1000 in the query
		var k apikeysc.KeyInfo
		if err := rows.Scan(&k.ID, &k.Name, &k.Owner, &k.CreatedAt, &k.ExpiresAt); err != nil {
			return nil, fmt.Errorf("scanning api key: %w", err)
		}
		out = append(out, k)
	}
	return out, rows.Err()
}
