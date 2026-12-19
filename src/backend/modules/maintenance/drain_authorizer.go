// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package maintenance

import (
	"context"

	"github.com/therealmcsparrow/mcharbor/core/rbac"
)

// rbacDrainAuthorizer answers whether a user still holds environments.maintenance on an environment.
type rbacDrainAuthorizer struct{ rbac *rbac.Service }

// NewRBACDrainAuthorizer returns the DrainAuthorizer main.go wires: it re-reads the
// user's effective permissions, so a revoked role stops a scheduled drain.
func NewRBACDrainAuthorizer(svc *rbac.Service) DrainAuthorizer {
	return rbacDrainAuthorizer{rbac: svc}
}

// CanMaintain reports whether userID holds environments.maintenance on envID now.
func (m rbacDrainAuthorizer) CanMaintain(ctx context.Context, userID, envID string) (bool, error) {
	return m.rbac.HasPermissionUnlessDenied(ctx, userID, envID, PermEnvironmentsMaintenance)
}
