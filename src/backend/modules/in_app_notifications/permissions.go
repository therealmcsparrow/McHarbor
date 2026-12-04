// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package inappnotifications

import "github.com/therealmcsparrow/mcharbor/core/rbac"

// The in_app_notifications keys live with the module that gates on them; core learns them through
// rbac.ModulePermissions, so deleting this module removes them from the catalog too.
const (
	PermInAppNotificationsView rbac.Permission = "in_app_notifications.view"
)

// permissionEntries is the catalog half of the constants above.
var permissionEntries = []rbac.PermissionEntry{
	{Key: PermInAppNotificationsView, Category: "in_app_notifications", Action: "view", Description: "View in-app notification center", Scope: "account"},
}

func init() {
	if err := rbac.ModulePermissions.RegisterModule("in_app_notifications", permissionEntries...); err != nil {
		panic(err) // panic-ok: a key two owners claim must abort start-up with its named error
	}
}
