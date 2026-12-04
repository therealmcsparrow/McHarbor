// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cluster

import "github.com/therealmcsparrow/mcharbor/core/rbac"

// The cluster keys live with the module that gates on them; core learns them through
// rbac.ModulePermissions, so deleting this module removes them from the catalog too.
const (
	// PermClusterView shows the HA topology, node roles, readiness and the migration plan.
	PermClusterView rbac.Permission = "cluster.view"
	// PermClusterManage fails over to another node and drains or resumes nodes, which
	// moves every user's traffic, so it is separate from settings.manage.
	PermClusterManage rbac.Permission = "cluster.manage"
)

// permissionEntries is the catalog half of the constants above.
var permissionEntries = []rbac.PermissionEntry{
	{Key: PermClusterView, Category: "cluster", Action: "view", Description: "View high-availability topology, node roles and readiness", Scope: "global"},
	{Key: PermClusterManage, Category: "cluster", Action: "manage", Description: "Fail over to another node and drain or resume nodes", Scope: "global"},
}

func init() {
	if err := rbac.ModulePermissions.RegisterModule("cluster", permissionEntries...); err != nil {
		panic(err) // panic-ok: a key two owners claim must abort start-up with its named error
	}
}
