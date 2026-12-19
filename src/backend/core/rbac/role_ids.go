// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package rbac

import "context"

// RoleIDs returns the roles userID holds in envID ("" for global): direct and group assignments,
// global ones included, stack-scoped ones not. It is what an object-level grant naming a role matches.
func (s *Service) RoleIDs(ctx context.Context, userID, envID string) ([]string, error) {
	return s.collectRoleIDs(ctx, userID, envID)
}
