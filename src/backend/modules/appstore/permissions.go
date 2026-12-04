// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package appstore

import "github.com/therealmcsparrow/mcharbor/core/rbac"

// The appstore keys live with the module that gates on them; core learns them through
// rbac.ModulePermissions, so deleting this module removes them from the catalog too.
const (
	PermStoreAppsView   rbac.Permission = "store_apps.view"
	PermStoreAppsManage rbac.Permission = "store_apps.manage"
)

// permissionEntries is the catalog half of the constants above.
var permissionEntries = []rbac.PermissionEntry{
	{Key: PermStoreAppsView, Category: "store_apps", Action: "view", Description: "Browse the app catalog", Scope: "global"},
	{Key: PermStoreAppsManage, Category: "store_apps", Action: "manage", Description: "Install, upgrade, uninstall apps", Scope: "global"},
}

func init() {
	if err := rbac.ModulePermissions.RegisterModule("appstore", permissionEntries...); err != nil {
		panic(err) // panic-ok: a key two owners claim must abort start-up with its named error
	}
}
