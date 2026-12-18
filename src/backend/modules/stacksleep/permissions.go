// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package stacksleep

import "github.com/therealmcsparrow/mcharbor/core/rbac"

// PermStacksSleepManage lets a caller set a stack's sleep policy and wake it by hand. It is its own key
// rather than stacks.manage or stacks.autoscale.manage because a policy stops the stack unattended and
// lets anyone who reaches its hostname start it again, so it is granted on purpose; reading needs stacks.view.
const PermStacksSleepManage rbac.Permission = "stacks.sleep.manage"

// permissionEntries is the catalog half of the constant above.
var permissionEntries = []rbac.PermissionEntry{
	{Key: PermStacksSleepManage, Category: "stacks", Action: "sleep.manage", Description: "Stop a stack after a time without requests and start it again on the next one, or wake it by hand", Scope: "stack"},
}

func init() {
	if err := rbac.ModulePermissions.RegisterModule("stacksleep", permissionEntries...); err != nil {
		panic(err) // panic-ok: a key two owners claim must abort start-up with its named error
	}
}
