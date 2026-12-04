// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package statuspages

import (
	"context"

	"github.com/therealmcsparrow/mcharbor/core/rbac"
)

// rbacEnvAccess answers per-environment view checks from the RBAC service.
type rbacEnvAccess struct{ rbac *rbac.Service }

// NewRBACAccess returns the environment access check a status page edit uses,
// so a page can only show containers and stacks its editor may view.
func NewRBACAccess(svc *rbac.Service) EnvAccess { return rbacEnvAccess{rbac: svc} }

// CanView maps an item kind to its view permission and asks for it in envID.
func (a rbacEnvAccess) CanView(ctx context.Context, userID, envID, kind string) (bool, error) {
	if userID == "system" {
		return true, nil
	}
	perm := rbac.PermContainersView
	if kind == KindStack {
		perm = rbac.PermStacksView
	}
	return a.rbac.HasPermission(ctx, userID, envID, perm)
}
