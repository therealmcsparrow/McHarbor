// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package alerts

import "github.com/therealmcsparrow/mcharbor/core/rbac"

// PermAlertsAcknowledge gates acknowledging a firing alert. It is narrower than alerts.manage so a
// phone or an integration can silence a page without being able to edit or delete rules.
const PermAlertsAcknowledge rbac.Permission = "alerts.acknowledge"

// permissionEntries is the catalog half of the constant above; alerts.view, alerts.manage and
// alerts.delete stay in core because other modules gate on them too.
var permissionEntries = []rbac.PermissionEntry{
	{Key: PermAlertsAcknowledge, Category: "alerts", Action: "acknowledge", Description: "Acknowledge a firing alert", Scope: "global"},
}

func init() {
	if err := rbac.ModulePermissions.RegisterModule("alerts", permissionEntries...); err != nil {
		panic(err) // panic-ok: a key two owners claim must abort start-up with its named error
	}
}
