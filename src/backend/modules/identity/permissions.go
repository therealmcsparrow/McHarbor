// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package identity

import "github.com/therealmcsparrow/mcharbor/core/rbac"

// The identity keys live with the module that gates on them; core learns them through
// rbac.ModulePermissions, so deleting this module removes them from the catalog too.
const (
	PermIdentityProvidersView   rbac.Permission = "identity_providers.view"
	PermIdentityProvidersManage rbac.Permission = "identity_providers.manage"
)

// permissionEntries is the catalog half of the constants above.
var permissionEntries = []rbac.PermissionEntry{
	{Key: PermIdentityProvidersView, Category: "identity_providers", Action: "view", Description: "List identity providers", Scope: "global"},
	{Key: PermIdentityProvidersManage, Category: "identity_providers", Action: "manage", Description: "Add / edit identity providers", Scope: "global"},
}

func init() {
	if err := rbac.ModulePermissions.RegisterModule("identity", permissionEntries...); err != nil {
		panic(err) // panic-ok: a key two owners claim must abort start-up with its named error
	}
}
