// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package git

import "github.com/therealmcsparrow/mcharbor/core/rbac"

// The git keys live with the module that gates on them; core learns them through
// rbac.ModulePermissions, so deleting this module removes them from the catalog too.
const (
	PermGitView   rbac.Permission = "git.view"
	PermGitManage rbac.Permission = "git.manage"
)

// permissionEntries is the catalog half of the constants above.
var permissionEntries = []rbac.PermissionEntry{
	{Key: PermGitView, Category: "git", Action: "view", Description: "List git repos and credentials", Scope: "global"},
	{Key: PermGitManage, Category: "git", Action: "manage", Description: "Add / edit git repos", Scope: "global"},
}

func init() {
	if err := rbac.ModulePermissions.RegisterModule("git", permissionEntries...); err != nil {
		panic(err) // panic-ok: a key two owners claim must abort start-up with its named error
	}
}
