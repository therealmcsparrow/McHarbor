// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package activity

import "github.com/therealmcsparrow/mcharbor/core/rbac"

// The activity keys live with the module that gates on them; core learns them through
// rbac.ModulePermissions, so deleting this module removes them from the catalog too.
const (
	PermActivityView rbac.Permission = "activity.view"
)

// permissionEntries is the catalog half of the constants above.
var permissionEntries = []rbac.PermissionEntry{
	{Key: PermActivityView, Category: "activity", Action: "view", Description: "View activity feed", Scope: "global"},
}

func init() {
	if err := rbac.ModulePermissions.RegisterModule("activity", permissionEntries...); err != nil {
		panic(err) // panic-ok: a key two owners claim must abort start-up with its named error
	}
}
