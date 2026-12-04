// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package system

import "github.com/therealmcsparrow/mcharbor/core/rbac"

// The system keys live with the module that gates on them; core learns them through
// rbac.ModulePermissions, so deleting this module removes them from the catalog too.
const (
	PermHostUpdatesView   rbac.Permission = "host_updates.view"
	PermHostUpdatesManage rbac.Permission = "host_updates.manage"
	// PermHostUpdatesReboot schedules a reboot of the host, which stops every
	// container and guest on it; apart from manage because patching does not.
	PermHostUpdatesReboot rbac.Permission = "host_updates.reboot"
	// PermSystemView reads McHarbor's own composition: which modules this process booted,
	// in what order, and what each provides and requires.
	PermSystemView rbac.Permission = "system.view"
)

// permissionEntries is the catalog half of the constants above.
var permissionEntries = []rbac.PermissionEntry{
	{Key: PermHostUpdatesView, Category: "host_updates", Action: "view", Description: "View host OS details and pending package updates", Scope: "environment"},
	{Key: PermHostUpdatesManage, Category: "host_updates", Action: "manage", Description: "Schedule host OS update checks and install updates", Scope: "environment"},
	{Key: PermSystemView, Category: "system", Action: "view", Description: "View the modules this McHarbor process booted, their order and dependencies", Scope: "global"},
	{Key: PermHostUpdatesReboot, Category: "host_updates", Action: "reboot", Description: "Schedule or cancel a reboot of the host, which stops its containers and guests first", Scope: "environment"},
}

func init() {
	if err := rbac.ModulePermissions.RegisterModule("system", permissionEntries...); err != nil {
		panic(err) // panic-ok: a key two owners claim must abort start-up with its named error
	}
}
