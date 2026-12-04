// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package schedules

import "github.com/therealmcsparrow/mcharbor/core/rbac"

// The schedules keys live with the module that gates on them; core learns them through
// rbac.ModulePermissions, so deleting this module removes them from the catalog too.
const (
	PermSchedulesView   rbac.Permission = "schedules.view"
	PermSchedulesDelete rbac.Permission = "schedules.delete"
)

// permissionEntries is the catalog half of the constants above.
var permissionEntries = []rbac.PermissionEntry{
	{Key: PermSchedulesView, Category: "schedules", Action: "view", Description: "List scheduled jobs", Scope: "global"},
	{Key: PermSchedulesDelete, Category: "schedules", Action: "delete", Description: "Delete schedules", Scope: "global"},
}

func init() {
	if err := rbac.ModulePermissions.RegisterModule("schedules", permissionEntries...); err != nil {
		panic(err) // panic-ok: a key two owners claim must abort start-up with its named error
	}
}
