// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package workflows

import "github.com/therealmcsparrow/mcharbor/core/rbac"

// The workflows keys live with the module that gates on them; core learns them through
// rbac.ModulePermissions, so deleting this module removes them from the catalog too.
const (
	PermStoreNodesView   rbac.Permission = "store_nodes.view"
	PermStoreNodesManage rbac.Permission = "store_nodes.manage"
	PermWorkflowsRun     rbac.Permission = "workflows.run"
)

// permissionEntries is the catalog half of the constants above.
var permissionEntries = []rbac.PermissionEntry{
	{Key: PermStoreNodesView, Category: "store_nodes", Action: "view", Description: "Browse workflow node catalog", Scope: "global"},
	{Key: PermStoreNodesManage, Category: "store_nodes", Action: "manage", Description: "Install workflow nodes", Scope: "global"},
	{Key: PermWorkflowsRun, Category: "workflows", Action: "run", Description: "Trigger a workflow manually", Scope: "global"},
}

func init() {
	if err := rbac.ModulePermissions.RegisterModule("workflows", permissionEntries...); err != nil {
		panic(err) // panic-ok: a key two owners claim must abort start-up with its named error
	}
}
