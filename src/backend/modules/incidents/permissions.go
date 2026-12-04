// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package incidents

import "github.com/therealmcsparrow/mcharbor/core/rbac"

// The incidents keys live with the module that gates on them; core learns them through
// rbac.ModulePermissions, so deleting this module removes them from the catalog too.
const (
	// PermIncidentsView shows incidents, their evidence and any narrative.
	PermIncidentsView rbac.Permission = "incidents.view"
	// PermIncidentsManage asks a model to narrate, changes an environment's
	// narration opt-in, and resolves or dismisses; it can send evidence off-host.
	PermIncidentsManage rbac.Permission = "incidents.manage"
)

// permissionEntries is the catalog half of the constants above.
var permissionEntries = []rbac.PermissionEntry{
	{Key: PermIncidentsView, Category: "incidents", Action: "view", Description: "View incidents, their evidence and narratives", Scope: "environment"},
	{Key: PermIncidentsManage, Category: "incidents", Action: "manage", Description: "Narrate incidents, set narration opt-in, resolve and dismiss", Scope: "environment"},
}

func init() {
	if err := rbac.ModulePermissions.RegisterModule("incidents", permissionEntries...); err != nil {
		panic(err) // panic-ok: a key two owners claim must abort start-up with its named error
	}
}
