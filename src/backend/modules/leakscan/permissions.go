// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package leakscan

import "github.com/therealmcsparrow/mcharbor/core/rbac"

// The leak scan keys live with the module that gates on them; core learns them through
// rbac.ModulePermissions.
const (
	// PermLeakscanView reads findings and runs. It is environment-scoped and given to operators:
	// a finding names a secret and where it leaked, which points straight at it.
	PermLeakscanView rbac.Permission = "leakscan.view"
	// PermLeakscanManage changes sources and the schedule, starts a run and acknowledges a finding.
	// It is global because a run spans every environment.
	PermLeakscanManage rbac.Permission = "leakscan.manage"
)

// permissionEntries is the catalog half of the constants above.
var permissionEntries = []rbac.PermissionEntry{
	{Key: PermLeakscanView, Category: "leakscan", Action: "view", Description: "View leak scan findings and runs", Scope: "environment"},
	{Key: PermLeakscanManage, Category: "leakscan", Action: "manage", Description: "Configure leak scan sources and schedule, run a scan, acknowledge findings", Scope: "global"},
}

func init() {
	if err := rbac.ModulePermissions.RegisterModule("leakscan", permissionEntries...); err != nil {
		panic(err) // panic-ok: a key two owners claim must abort start-up with its named error
	}
}
