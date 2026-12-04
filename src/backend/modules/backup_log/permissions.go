// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package backup_log

import "github.com/therealmcsparrow/mcharbor/core/rbac"

// The backup_log keys live with the module that gates on them; core learns them through
// rbac.ModulePermissions, so deleting this module removes them from the catalog too.
const (
	PermBackupLogView rbac.Permission = "backup_log.view"
)

// permissionEntries is the catalog half of the constants above.
var permissionEntries = []rbac.PermissionEntry{
	{Key: PermBackupLogView, Category: "backup_log", Action: "view", Description: "View backup log entries", Scope: "environment"},
}

func init() {
	if err := rbac.ModulePermissions.RegisterModule("backup_log", permissionEntries...); err != nil {
		panic(err) // panic-ok: a key two owners claim must abort start-up with its named error
	}
}
