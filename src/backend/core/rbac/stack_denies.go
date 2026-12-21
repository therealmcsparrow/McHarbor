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

// HasDenyOverride reports whether userID has any per-user deny row on perm, whatever its scope or
// expiry. It is the cheap first question a list asks before it pays for DeniedStackNames.
func (s *Service) HasDenyOverride(ctx context.Context, userID string, perm Permission) (bool, error) {
	if s == nil || s.db == nil || userID == "" || userID == "system" || userID == "__legacy_owner__" {
		return false, nil
	}
	var one int
	err := s.db.QueryRowContext(ctx,
		`SELECT 1 FROM user_permissions WHERE user_id = ? AND permission_key = ? AND effect = 'deny' LIMIT 1`,
		userID, string(perm)).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("looking up deny overrides: %w", err)
	}
	return true, nil
}

// DeniedStackNames returns the names among names that a live per-user deny on perm refuses to
// userID in envID: a deny written for the stack by name, as the stack resource, for the
// environment or for everything. A list drops them, so a stack the user may not open is not shown
// either. Break-glass sets a deny aside here as on the route gates (audited the same way); an API
// key is refused regardless.
func (s *Service) DeniedStackNames(ctx context.Context, userID, envID string, perm Permission, names []string) (map[string]bool, error) {
	if len(names) == 0 {
		return nil, nil
	}
	if has, err := s.HasDenyOverride(ctx, userID, perm); err != nil || !has {
		return nil, err
	}
	rows, err := s.denyRows(ctx, userID, perm)
	if err != nil {
		return nil, err
	}
	key := APIKeyFromContext(ctx)
	now := time.Now()
	var out map[string]bool
	for _, name := range names {
		req := AuthzRequest{
			UserID: userID, Permission: perm, EnvironmentID: envID,
			StackName: name, ResourceType: "stack", ResourceID: name, APIKey: key,
		}
		if !anyOverrideApplies(rows, req, now) {
			continue
		}
		denied, err := s.overrideDenied(ctx, req)
		if err != nil {
			return nil, err
		}
		if denied {
			if out == nil {
				out = map[string]bool{}
			}
			out[name] = true
		}
	}
	return out, nil
}

func (s *Service) denyRows(ctx context.Context, userID string, perm Permission) ([]overrideRow, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT environment_id, stack_name, resource_type, resource_id, expires_at
		  FROM user_permissions
		 WHERE user_id = ? AND permission_key = ? AND effect = 'deny'
		 LIMIT 1000`, userID, string(perm))
	if err != nil {
		return nil, fmt.Errorf("loading deny overrides: %w", err)
	}
	defer closeRows(rows)
	var out []overrideRow
	for rows.Next() {
		var envID, stackName, resType, resID, expiresAt sql.NullString
		if err := rows.Scan(&envID, &stackName, &resType, &resID, &expiresAt); err != nil {
			return nil, fmt.Errorf("reading a deny override: %w", err)
		}
		out = append(out, overrideRow{EnvironmentID: envID, StackName: stackName, ResourceType: resType, ResourceID: resID, ExpiresAt: expiresAt})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("reading deny overrides: %w", err)
	}
	return out, nil
}

func anyOverrideApplies(rows []overrideRow, req AuthzRequest, now time.Time) bool {
	for _, row := range rows {
		if overrideApplies(row, req, now) {
			return true
		}
	}
	return false
}
