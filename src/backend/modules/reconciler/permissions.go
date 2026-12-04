// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package reconciler

import "github.com/therealmcsparrow/mcharbor/core/rbac"

// The reconciler keys live with the module that gates on them; core learns them through
// rbac.ModulePermissions, so deleting this module removes them from the catalog too.
const (
	PermReconcilerView   rbac.Permission = "reconciler.view"
	PermReconcilerManage rbac.Permission = "reconciler.manage"
	// PermReconcilerEnforce lets McHarbor change containers without a person
	// approving each change, so it is granted apart from managing intent.
	PermReconcilerEnforce rbac.Permission = "reconciler.enforce"
)

// permissionEntries is the catalog half of the constants above.
var permissionEntries = []rbac.PermissionEntry{
	{Key: PermReconcilerView, Category: "reconciler", Action: "view", Description: "View reconciler state", Scope: "environment"},
	{Key: PermReconcilerManage, Category: "reconciler", Action: "manage", Description: "Trigger reconciliation", Scope: "environment"},
	{Key: PermReconcilerEnforce, Category: "reconciler", Action: "enforce", Description: "Let the reconciler apply fixes without approval", Scope: "environment"},
}

func init() {
	if err := rbac.ModulePermissions.RegisterModule("reconciler", permissionEntries...); err != nil {
		panic(err) // panic-ok: a key two owners claim must abort start-up with its named error
	}
}
