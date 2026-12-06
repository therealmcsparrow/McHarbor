// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package dataroot

import "github.com/therealmcsparrow/mcharbor/core/rbac"

// PermDataRootMove gates starting a move and keeping or deleting an old copy. It is global and in
// no preset: a move stops workloads and deletes data, so an admin grants it on purpose.
const PermDataRootMove rbac.Permission = "data_root.move"

// permissionEntries is the catalog half of the constant above.
var permissionEntries = []rbac.PermissionEntry{
	{Key: PermDataRootMove, Category: "data_root", Action: "move", Description: "Move an environment's data root and delete the old copy", Scope: "global"},
}

func init() {
	if err := rbac.ModulePermissions.RegisterModule("dataroot", permissionEntries...); err != nil {
		panic(err) // panic-ok: a key two owners claim must abort start-up with its named error
	}
}
