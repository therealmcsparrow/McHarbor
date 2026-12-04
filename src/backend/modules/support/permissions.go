// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package support

import "github.com/therealmcsparrow/mcharbor/core/rbac"

// The support keys live with the module that gates on them; core learns them through
// rbac.ModulePermissions, so deleting this module removes them from the catalog too.
const (
	// PermSupportView runs diagnostics, reads the state inventory and previews what a
	// support bundle would contain, all read-only.
	PermSupportView rbac.Permission = "support.view"
	// PermSupportManage generates, downloads and deletes support bundles, which carry
	// redacted configuration and logs off the host.
	PermSupportManage rbac.Permission = "support.manage"
)

// permissionEntries is the catalog half of the constants above.
var permissionEntries = []rbac.PermissionEntry{
	{Key: PermSupportView, Category: "support", Action: "view", Description: "Run diagnostics, view the state inventory and preview support bundles", Scope: "global"},
	{Key: PermSupportManage, Category: "support", Action: "manage", Description: "Generate, download and delete redacted support bundles", Scope: "global"},
}

func init() {
	if err := rbac.ModulePermissions.RegisterModule("support", permissionEntries...); err != nil {
		panic(err) // panic-ok: a key two owners claim must abort start-up with its named error
	}
}
