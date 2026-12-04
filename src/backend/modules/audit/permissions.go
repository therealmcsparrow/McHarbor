// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package audit

import "github.com/therealmcsparrow/mcharbor/core/rbac"

// The audit keys live with the module that gates on them; core learns them through
// rbac.ModulePermissions, so deleting this module removes them from the catalog too.
const (
	PermAuditExport rbac.Permission = "audit.export"
)

// permissionEntries is the catalog half of the constants above.
var permissionEntries = []rbac.PermissionEntry{
	{Key: PermAuditExport, Category: "audit", Action: "export", Description: "Export audit entries as CSV/PDF", Scope: "global"},
}

func init() {
	if err := rbac.ModulePermissions.RegisterModule("audit", permissionEntries...); err != nil {
		panic(err) // panic-ok: a key two owners claim must abort start-up with its named error
	}
}
