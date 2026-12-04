// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package license

import "github.com/therealmcsparrow/mcharbor/core/rbac"

// The license keys live with the module that gates on them; core learns them through
// rbac.ModulePermissions, so deleting this module removes them from the catalog too.
const (
	PermLicenseView   rbac.Permission = "license.view"
	PermLicenseManage rbac.Permission = "license.manage"
)

// permissionEntries is the catalog half of the constants above.
var permissionEntries = []rbac.PermissionEntry{
	{Key: PermLicenseView, Category: "license", Action: "view", Description: "View the licence, its entitlement, and recorded usage", Scope: "global"},
	{Key: PermLicenseManage, Category: "license", Action: "manage", Description: "Request, refresh, and release the licence", Scope: "global"},
}

func init() {
	if err := rbac.ModulePermissions.RegisterModule("license", permissionEntries...); err != nil {
		panic(err) // panic-ok: a key two owners claim must abort start-up with its named error
	}
}
