// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package hostservices

import "github.com/therealmcsparrow/mcharbor/core/rbac"

// The hostservices keys live with the module that gates on them; core learns them through
// rbac.ModulePermissions, so deleting this module removes them from the catalog too.
// Separate from host_updates.* because stopping or reconfiguring a unit can take a host off the
// network, which patching packages on a schedule cannot.
const (
	// PermHostServicesView lists a native agent host's systemd services and reads their unit files
	// and drop-ins.
	PermHostServicesView rbac.Permission = "host_services.view"
	// PermHostServicesManage starts, stops, restarts, enables and disables units, writes and reverts
	// drop-in overrides, and runs daemon-reload.
	PermHostServicesManage rbac.Permission = "host_services.manage"
)

// permissionEntries is the catalog half of the constants above.
var permissionEntries = []rbac.PermissionEntry{
	{Key: PermHostServicesView, Category: "host_services", Action: "view", Description: "View a native agent host's systemd services, unit files and overrides", Scope: "environment"},
	{Key: PermHostServicesManage, Category: "host_services", Action: "manage", Description: "Start, stop, restart, enable and disable host services, edit and revert their overrides, and reload systemd", Scope: "environment"},
}

func init() {
	if err := rbac.ModulePermissions.RegisterModule("hostservices", permissionEntries...); err != nil {
		panic(err) // panic-ok: a key two owners claim must abort start-up with its named error
	}
}
