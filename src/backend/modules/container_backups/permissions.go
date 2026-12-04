// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package container_backups

import "github.com/therealmcsparrow/mcharbor/core/rbac"

// The container_backups keys live with the module that gates on them; core learns them through
// rbac.ModulePermissions, so deleting this module removes them from the catalog too.
const (
	// Downloading hands the caller a complete copy of the container's data,
	// which view / manage / delete do not cover — hence its own key.
	PermBackupsDownload rbac.Permission = "backups.download"
)

// permissionEntries is the catalog half of the constants above.
var permissionEntries = []rbac.PermissionEntry{
	{Key: PermBackupsDownload, Category: "backups", Action: "download", Description: "Download a backup archive", Scope: "environment"},
}

func init() {
	if err := rbac.ModulePermissions.RegisterModule("container_backups", permissionEntries...); err != nil {
		panic(err) // panic-ok: a key two owners claim must abort start-up with its named error
	}
}
