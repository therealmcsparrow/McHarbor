// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package database

import "github.com/therealmcsparrow/mcharbor/core/rbac"

// The database keys live with the module that gates on them; core learns them through
// rbac.ModulePermissions, so deleting this module removes them from the catalog too.
// PermDatabaseView reads which SQL backend McHarbor runs on and the state of any migration between
// backends. PermDatabaseManage changes that backend and runs the data migration, which touches every
// row in the product; it is a key of its own rather than a fold into system.manage, so "may restart
// the container" and "may repoint the database" stay separate grants.
const (
	PermDatabaseView   rbac.Permission = "database.view"
	PermDatabaseManage rbac.Permission = "database.manage"
)

// permissionEntries is the catalog half of the constants above.
var permissionEntries = []rbac.PermissionEntry{
	{Key: PermDatabaseView, Category: "database", Action: "view", Description: "View the database backend and migration status", Scope: "global"},
	{Key: PermDatabaseManage, Category: "database", Action: "manage", Description: "Change the database backend and migrate the data", Scope: "global"},
}

func init() {
	if err := rbac.ModulePermissions.RegisterModule("database", permissionEntries...); err != nil {
		panic(err) // panic-ok: a key two owners claim must abort start-up with its named error
	}
}
