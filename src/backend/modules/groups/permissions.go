// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package groups

import "github.com/therealmcsparrow/mcharbor/core/rbac"

// The groups keys live with the module that gates on them; core learns them through
// rbac.ModulePermissions, so deleting this module removes them from the catalog too.
const (
	PermGroupsView   rbac.Permission = "groups.view"
	PermGroupsManage rbac.Permission = "groups.manage"
)

// permissionEntries is the catalog half of the constants above.
var permissionEntries = []rbac.PermissionEntry{
	{Key: PermGroupsView, Category: "groups", Action: "view", Description: "List groups and memberships", Scope: "global"},
	{Key: PermGroupsManage, Category: "groups", Action: "manage", Description: "Create, edit, remove groups", Scope: "global"},
}

func init() {
	if err := rbac.ModulePermissions.RegisterModule("groups", permissionEntries...); err != nil {
		panic(err) // panic-ok: a key two owners claim must abort start-up with its named error
	}
}
