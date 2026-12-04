// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package events

import "github.com/therealmcsparrow/mcharbor/core/rbac"

// The events keys live with the module that gates on them; core learns them through
// rbac.ModulePermissions, so deleting this module removes them from the catalog too.
const (
	PermEventsView rbac.Permission = "events.view"
)

// permissionEntries is the catalog half of the constants above.
var permissionEntries = []rbac.PermissionEntry{
	{Key: PermEventsView, Category: "events", Action: "view", Description: "View Docker events", Scope: "environment"},
}

func init() {
	if err := rbac.ModulePermissions.RegisterModule("events", permissionEntries...); err != nil {
		panic(err) // panic-ok: a key two owners claim must abort start-up with its named error
	}
}
