// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package customnodes

import "github.com/therealmcsparrow/mcharbor/core/rbac"

// The custom_nodes keys live with the module that gates on them; core learns them through
// rbac.ModulePermissions, so deleting this module removes them from the catalog too.
const (
	PermCustomNodesView   rbac.Permission = "custom_nodes.view"
	PermCustomNodesManage rbac.Permission = "custom_nodes.manage"
)

// permissionEntries is the catalog half of the constants above.
var permissionEntries = []rbac.PermissionEntry{
	{Key: PermCustomNodesView, Category: "custom_nodes", Action: "view", Description: "List custom JavaScript nodes", Scope: "global"},
	{Key: PermCustomNodesManage, Category: "custom_nodes", Action: "manage", Description: "Upload / edit custom JS nodes", Scope: "global"},
}

func init() {
	if err := rbac.ModulePermissions.RegisterModule("custom_nodes", permissionEntries...); err != nil {
		panic(err) // panic-ok: a key two owners claim must abort start-up with its named error
	}
}
