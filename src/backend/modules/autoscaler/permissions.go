// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package autoscaler

import "github.com/therealmcsparrow/mcharbor/core/rbac"

// PermStacksAutoscaleManage lets a caller set a stack's autoscaling policy. It is its own key rather
// than stacks.manage because a policy lets McHarbor start and stop containers unattended, on
// signals nobody is watching, so it is granted on purpose; reading a policy needs stacks.view.
const PermStacksAutoscaleManage rbac.Permission = "stacks.autoscale.manage"

// permissionEntries is the catalog half of the constant above.
var permissionEntries = []rbac.PermissionEntry{
	{Key: PermStacksAutoscaleManage, Category: "stacks", Action: "autoscale.manage", Description: "Set how many replicas a stack's services run, by CPU, memory and request rate", Scope: "stack"},
}

func init() {
	if err := rbac.ModulePermissions.RegisterModule("autoscaler", permissionEntries...); err != nil {
		panic(err) // panic-ok: a key two owners claim must abort start-up with its named error
	}
}
