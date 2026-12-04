// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package scim

import "github.com/therealmcsparrow/mcharbor/core/rbac"

// The scim keys live with the module that gates on them; core learns them through
// rbac.ModulePermissions, so deleting this module removes them from the catalog too.
const (
	PermScimView   rbac.Permission = "scim.view"
	PermScimManage rbac.Permission = "scim.manage"
)

// permissionEntries is the catalog half of the constants above.
var permissionEntries = []rbac.PermissionEntry{
	{Key: PermScimView, Category: "scim", Action: "view", Description: "List SCIM endpoints and sync history", Scope: "global"},
	{Key: PermScimManage, Category: "scim", Action: "manage", Description: "Add, edit, delete, and trigger SCIM endpoints", Scope: "global"},
}

func init() {
	if err := rbac.ModulePermissions.RegisterModule("scim", permissionEntries...); err != nil {
		panic(err) // panic-ok: a key two owners claim must abort start-up with its named error
	}
}
