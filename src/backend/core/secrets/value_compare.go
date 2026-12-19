// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"context"
	"crypto/subtle"
	"database/sql"
	"errors"
	"fmt"
)

// ValueEquals reports whether a secret currently holds candidate, so linking a stored variable to
// an existing secret can refuse a silent value change. It answers a boolean and never returns the
// value; the comparison is constant-time.
func (s *Service) ValueEquals(ctx context.Context, id, candidate string) (bool, error) {
	var ciphertext string
	err := s.db.QueryRowContext(ctx, "SELECT value FROM secrets WHERE id = ?", id).Scan(&ciphertext)
	if errors.Is(err, sql.ErrNoRows) {
		return false, ErrNotFound
	}
	if err != nil {
		return false, fmt.Errorf("loading secret for comparison: %w", err)
	}
	stored, err := s.decryptValue(ciphertext, id)
	if err != nil {
		return false, err
	}
	return subtle.ConstantTimeCompare([]byte(stored), []byte(candidate)) == 1, nil
}
