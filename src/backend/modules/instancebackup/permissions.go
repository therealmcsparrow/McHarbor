// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package instancebackup

import "github.com/therealmcsparrow/mcharbor/core/rbac"

// The instancebackup keys live with the module that gates on them; core learns them through
// rbac.ModulePermissions, so deleting this module removes them from the catalog too.
const (
	PermInstanceBackupView         rbac.Permission = "instance_backup.view"
	PermInstanceBackupManage       rbac.Permission = "instance_backup.manage"
	PermInstanceBackupRestore      rbac.Permission = "instance_backup.restore"
	PermInstanceBackupRestoreAudit rbac.Permission = "instance_backup.restore_audit"
)

// permissionEntries is the catalog half of the constants above.
var permissionEntries = []rbac.PermissionEntry{
	{Key: PermInstanceBackupView, Category: "instance_backup", Action: "view", Description: "See instance export history, schedules and manifests", Scope: "global"},
	{Key: PermInstanceBackupManage, Category: "instance_backup", Action: "manage", Description: "Create, download and delete instance exports and their schedules", Scope: "global"},
	{Key: PermInstanceBackupRestore, Category: "instance_backup", Action: "restore", Description: "Restore an instance export, leaving audit history untouched", Scope: "global"},
	{Key: PermInstanceBackupRestoreAudit, Category: "instance_backup", Action: "restore_audit", Description: "Restore audit history from an instance export", Scope: "global"},
}

func init() {
	if err := rbac.ModulePermissions.RegisterModule("instancebackup", permissionEntries...); err != nil {
		panic(err) // panic-ok: a key two owners claim must abort start-up with its named error
	}
}
