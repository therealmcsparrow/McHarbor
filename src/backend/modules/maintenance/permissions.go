// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package maintenance

import "github.com/therealmcsparrow/mcharbor/core/rbac"

// PermEnvironmentsMaintenance puts one environment into or out of maintenance and runs its
// drain; it is separate from environments.manage so an operator can schedule a window
// without being able to edit or delete the environment itself.
const PermEnvironmentsMaintenance rbac.Permission = "environments.maintenance"

func init() {
	if err := rbac.ModulePermissions.RegisterModule("maintenance", rbac.PermissionEntry{
		Key: PermEnvironmentsMaintenance, Category: "environments", Action: "maintenance",
		Description: "Put an environment into or out of maintenance (pausing its alerts, auto-heal and update policies), " +
			"schedule maintenance windows and drain the guests and services it hosts",
		Scope: string(rbac.ScopeEnvironment),
	}); err != nil {
		panic(err) // panic-ok: a key two owners claim must abort start-up with its named error
	}
}
