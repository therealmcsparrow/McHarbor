// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package registry

import "github.com/therealmcsparrow/mcharbor/core/rbac"

// The registry keys live with the module that gates on them; core learns them through
// rbac.ModulePermissions, so deleting this module removes them from the catalog too.
const (
	PermRegistryView   rbac.Permission = "registry.view"
	PermRegistryManage rbac.Permission = "registry.manage"
)

// permissionEntries is the catalog half of the constants above.
var permissionEntries = []rbac.PermissionEntry{
	{Key: PermRegistryView, Category: "registry", Action: "view", Description: "List container registries", Scope: "global"},
	{Key: PermRegistryManage, Category: "registry", Action: "manage", Description: "Add / edit container registries", Scope: "global"},
}

func init() {
	if err := rbac.ModulePermissions.RegisterModule("registry", permissionEntries...); err != nil {
		panic(err) // panic-ok: a key two owners claim must abort start-up with its named error
	}
}
