// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package stacks

import "github.com/therealmcsparrow/mcharbor/core/rbac"

// PermStacksHooksManage gates a stack's deploy hooks: a hook runs a workflow as the system on
// every deploy and can refuse one, so setting it is a stronger right than editing the stack.
// The route also needs workflows.view, because picking the workflow reads the workflow list.
const PermStacksHooksManage rbac.Permission = "stacks.hooks.manage"

// permissionEntries is the catalog half of the constant above.
var permissionEntries = []rbac.PermissionEntry{
	{Key: PermStacksHooksManage, Category: "stacks", Action: "hooks.manage", Description: "Set the workflows a stack runs before and after it deploys", Scope: "stack"},
}

func init() {
	if err := rbac.ModulePermissions.RegisterModule("stacks", permissionEntries...); err != nil {
		panic(err) // panic-ok: a key two owners claim must abort start-up with its named error
	}
}
