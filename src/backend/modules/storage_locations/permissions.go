// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package storage_locations

import "github.com/therealmcsparrow/mcharbor/core/rbac"

// The storage_locations keys live with the module that gates on them; core learns them through
// rbac.ModulePermissions, so deleting this module removes them from the catalog too.
const (
	PermStorageLocationsView   rbac.Permission = "storage_locations.view"
	PermStorageLocationsManage rbac.Permission = "storage_locations.manage"
	PermStorageLocationsDelete rbac.Permission = "storage_locations.delete"
)

// permissionEntries is the catalog half of the constants above.
var permissionEntries = []rbac.PermissionEntry{
	{Key: PermStorageLocationsView, Category: "storage_locations", Action: "view", Description: "List storage locations", Scope: "global"},
	{Key: PermStorageLocationsManage, Category: "storage_locations", Action: "manage", Description: "Add / edit storage locations", Scope: "global"},
	{Key: PermStorageLocationsDelete, Category: "storage_locations", Action: "delete", Description: "Delete storage locations", Scope: "global"},
}

func init() {
	if err := rbac.ModulePermissions.RegisterModule("storage_locations", permissionEntries...); err != nil {
		panic(err) // panic-ok: a key two owners claim must abort start-up with its named error
	}
}
