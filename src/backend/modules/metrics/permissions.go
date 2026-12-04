// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package metrics

import "github.com/therealmcsparrow/mcharbor/core/rbac"

// The metrics keys live with the module that gates on them; core learns them through
// rbac.ModulePermissions, so deleting this module removes them from the catalog too.
const (
	PermHostManage rbac.Permission = "host.manage"
)

// permissionEntries is the catalog half of the constants above.
var permissionEntries = []rbac.PermissionEntry{
	{Key: PermHostManage, Category: "host", Action: "manage", Description: "Prune, restart daemon, manage host", Scope: "environment"},
}

func init() {
	if err := rbac.ModulePermissions.RegisterModule("metrics", permissionEntries...); err != nil {
		panic(err) // panic-ok: a key two owners claim must abort start-up with its named error
	}
}
