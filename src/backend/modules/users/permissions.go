// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package users

import "github.com/therealmcsparrow/mcharbor/core/rbac"

// The users keys live with the module that gates on them; core learns them through
// rbac.ModulePermissions, so deleting this module removes them from the catalog too.
const (
	PermAccountPasswordReset rbac.Permission = "account.password.reset"
	PermPermissionsAssign    rbac.Permission = "permissions.assign"
	PermSessionsManage       rbac.Permission = "sessions.manage"
)

// permissionEntries is the catalog half of the constants above.
var permissionEntries = []rbac.PermissionEntry{
	{Key: PermAccountPasswordReset, Category: "account", Action: "password.reset", Description: "Issue admin-set password or email reset link", Scope: "account"},
	{Key: PermPermissionsAssign, Category: "permissions", Action: "assign", Description: "Grant or revoke user-level permission overrides", Scope: "global"},
	{Key: PermSessionsManage, Category: "sessions", Action: "manage", Description: "Revoke any user's sessions", Scope: "account"},
}

func init() {
	if err := rbac.ModulePermissions.RegisterModule("users", permissionEntries...); err != nil {
		panic(err) // panic-ok: a key two owners claim must abort start-up with its named error
	}
}
