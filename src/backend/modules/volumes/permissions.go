// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package volumes

import "github.com/therealmcsparrow/mcharbor/core/rbac"

// PermVolumesBrowse gates listing a volume's folders and downloading its files. It is apart from
// volumes.view because file contents can hold secrets the volume list never shows.
const PermVolumesBrowse rbac.Permission = "volumes.browse"

// PermVolumesWrite gates uploading, editing, renaming and deleting files inside a volume, and
// creating folders there.
const PermVolumesWrite rbac.Permission = "volumes.write"

// permissionEntries is the catalog half of the constants above.
var permissionEntries = []rbac.PermissionEntry{
	{Key: PermVolumesBrowse, Category: "volumes", Action: "browse", Description: "List and download files inside volumes", Scope: "environment"},
	{Key: PermVolumesWrite, Category: "volumes", Action: "write", Description: "Upload, edit, rename and delete files inside volumes", Scope: "environment"},
}

func init() {
	if err := rbac.ModulePermissions.RegisterModule("volumes", permissionEntries...); err != nil {
		panic(err) // panic-ok: a key two owners claim must abort start-up with its named error
	}
}
