// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"context"
	"database/sql"
	"errors"
)

// metaStore is the module's one reader and writer of secrets_meta, a small key-value table this
// module owns: the solo-reveal switch and the last rotation-reminder digest live in it.
type metaStore struct {
	db *sql.DB
}

// get returns the value under id; a missing row is reported as found == false, not as an error.
func (m metaStore) get(ctx context.Context, id string) (value string, found bool, err error) {
	err = m.db.QueryRowContext(ctx, "SELECT value FROM secrets_meta WHERE id = ?", id).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return value, true, nil
}

// put stores value under id, replacing any earlier value; now is the RFC 3339 timestamp to record.
func (m metaStore) put(ctx context.Context, id, value, now string) error {
	_, err := m.db.ExecContext(ctx, `
		INSERT INTO secrets_meta (id, value, created_at, updated_at) VALUES (?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`,
		id, value, now, now)
	return err
}
