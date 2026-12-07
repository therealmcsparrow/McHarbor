// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package dataroot

import "github.com/therealmcsparrow/mcharbor/core/rbac"

// PermDataRootMove gates starting a move and keeping or deleting an old copy. It is global and in
// no preset: a move stops workloads and deletes data, so an admin grants it on purpose.
const PermDataRootMove rbac.Permission = "data_root.move"

// PermDataRootBrowse gates listing folder names on an environment's host for the path pickers. It
// is environment-scoped and apart from environments.manage, so whoever installs apps can pick a folder.
const PermDataRootBrowse rbac.Permission = "data_root.browse"

// permissionEntries is the catalog half of the constants above.
var permissionEntries = []rbac.PermissionEntry{
	{Key: PermDataRootMove, Category: "data_root", Action: "move", Description: "Move an environment's data root and delete the old copy", Scope: "global"},
	{Key: PermDataRootBrowse, Category: "data_root", Action: "browse", Description: "Browse folder names on an environment's host to pick a path", Scope: "environment"},
}

func init() {
	if err := rbac.ModulePermissions.RegisterModule("dataroot", permissionEntries...); err != nil {
		panic(err) // panic-ok: a key two owners claim must abort start-up with its named error
	}
}
