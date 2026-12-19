// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package statuspages

import (
	"context"

	"github.com/therealmcsparrow/mcharbor/core/rbac"
)

// permAvailabilityView is the availability module's read key, which an item of a plugin
// kind falls back to once its plugin is gone. It is spelled here because modules may not import each other.
const permAvailabilityView rbac.Permission = "availability.view"

// rbacEnvAccess answers per-environment view checks from the RBAC service.
type rbacEnvAccess struct {
	rbac    *rbac.Service
	sources SourceDirectory
}

// NewRBACAccess returns the environment access check a status page edit uses,
// so a page can only show what its editor may view. sources maps a plugin kind to the
// read key its plugin declared; it may be nil when no plugin declares a kind.
func NewRBACAccess(svc *rbac.Service, sources SourceDirectory) EnvAccess {
	return rbacEnvAccess{rbac: svc, sources: sources}
}

// CanView maps an item kind to its view permission and asks for it in envID. A plugin
// kind needs the key its plugin declared, or availability.view when that plugin is not loaded.
func (a rbacEnvAccess) CanView(ctx context.Context, userID, envID, kind string) (bool, error) {
	if userID == "system" {
		return true, nil
	}
	return a.rbac.HasPermissionUnlessDenied(ctx, userID, envID, a.permFor(kind))
}

func (a rbacEnvAccess) permFor(kind string) rbac.Permission {
	switch kind {
	case KindStack:
		return rbac.PermStacksView
	case KindContainer:
		return rbac.PermContainersView
	}
	if a.sources != nil {
		if src, ok := a.sources.Source(kind); ok && src.Permission != "" {
			return rbac.Permission(src.Permission)
		}
	}
	return permAvailabilityView
}
