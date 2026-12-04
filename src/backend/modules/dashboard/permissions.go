// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package dashboard

import "github.com/therealmcsparrow/mcharbor/core/rbac"

// The dashboard keys live with the module that gates on them; core learns them through
// rbac.ModulePermissions, so deleting this module removes them from the catalog too.
const (
	PermDashboardView rbac.Permission = "dashboard.view"
)

// permissionEntries is the catalog half of the constants above.
var permissionEntries = []rbac.PermissionEntry{
	{Key: PermDashboardView, Category: "dashboard", Action: "view", Description: "View dashboard widgets", Scope: "global"},
}

func init() {
	if err := rbac.ModulePermissions.RegisterModule("dashboard", permissionEntries...); err != nil {
		panic(err) // panic-ok: a key two owners claim must abort start-up with its named error
	}
}
