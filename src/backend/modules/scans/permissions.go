// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package scans

import "github.com/therealmcsparrow/mcharbor/core/rbac"

// The scans keys live with the module that gates on them; core learns them through
// rbac.ModulePermissions, so deleting this module removes them from the catalog too.
const (
	PermScansView   rbac.Permission = "scans.view"
	PermScansManage rbac.Permission = "scans.manage"
	// PermScansDigestsManage gates creating, changing and deleting scan digests. It is global
	// because a digest spans environments and delivers to organisation-wide channels.
	PermScansDigestsManage rbac.Permission = "scans.digests.manage"
)

// permissionEntries is the catalog half of the constants above.
var permissionEntries = []rbac.PermissionEntry{
	{Key: PermScansView, Category: "scans", Action: "view", Description: "View vulnerability scan results", Scope: "environment"},
	{Key: PermScansManage, Category: "scans", Action: "manage", Description: "Trigger scans, configure scanners", Scope: "environment"},
	{Key: PermScansDigestsManage, Category: "scans", Action: "digests.manage", Description: "Create, change and delete scheduled scan digests", Scope: "global"},
}

func init() {
	if err := rbac.ModulePermissions.RegisterModule("scans", permissionEntries...); err != nil {
		panic(err) // panic-ok: a key two owners claim must abort start-up with its named error
	}
}
