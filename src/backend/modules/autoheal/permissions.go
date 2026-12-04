// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package autoheal

import "github.com/therealmcsparrow/mcharbor/core/rbac"

// The autoheal keys live with the module that gates on them; core learns them through
// rbac.ModulePermissions, so deleting this module removes them from the catalog too.
const (
	PermAutohealView   rbac.Permission = "autoheal.view"
	PermAutohealManage rbac.Permission = "autoheal.manage"
)

// permissionEntries is the catalog half of the constants above.
var permissionEntries = []rbac.PermissionEntry{
	{Key: PermAutohealView, Category: "autoheal", Action: "view", Description: "List autoheal configurations", Scope: "environment"},
	{Key: PermAutohealManage, Category: "autoheal", Action: "manage", Description: "Configure autoheal", Scope: "environment"},
}

func init() {
	if err := rbac.ModulePermissions.RegisterModule("autoheal", permissionEntries...); err != nil {
		panic(err) // panic-ok: a key two owners claim must abort start-up with its named error
	}
}
