// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package availability

import "github.com/therealmcsparrow/mcharbor/core/rbac"

// PermAvailabilityView reads the availability history of an environment's subjects. It is
// its own key because a status history is a reporting record, granted with containers.view.
const PermAvailabilityView rbac.Permission = "availability.view"

// permissionEntries is the catalog half of the constant above.
var permissionEntries = []rbac.PermissionEntry{
	{Key: PermAvailabilityView, Category: "availability", Action: "view", Description: "View the availability history and uptime of containers, environments and plugin subjects", Scope: "environment"},
}

func init() {
	if err := rbac.ModulePermissions.RegisterModule("availability", permissionEntries...); err != nil {
		panic(err) // panic-ok: a key two owners claim must abort start-up with its named error
	}
}
