// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package widgets

import "github.com/therealmcsparrow/mcharbor/core/rbac"

// The widgets keys live with the module that gates on them; core learns them through
// rbac.ModulePermissions, so deleting this module removes them from the catalog too.
const (
	PermStoreWidgetsView   rbac.Permission = "store_widgets.view"
	PermStoreWidgetsManage rbac.Permission = "store_widgets.manage"
	PermWidgetsView        rbac.Permission = "widgets.view"
	PermWidgetsManage      rbac.Permission = "widgets.manage"
)

// catalogPermissionEntries is the catalog half of the constants above.
var catalogPermissionEntries = []rbac.PermissionEntry{
	{Key: PermStoreWidgetsView, Category: "store_widgets", Action: "view", Description: "Browse widget catalog", Scope: "global"},
	{Key: PermStoreWidgetsManage, Category: "store_widgets", Action: "manage", Description: "Install widgets", Scope: "global"},
	{Key: PermWidgetsView, Category: "widgets", Action: "view", Description: "List widget definitions", Scope: "global"},
	{Key: PermWidgetsManage, Category: "widgets", Action: "manage", Description: "Install / configure widgets", Scope: "global"},
}

func init() {
	if err := rbac.ModulePermissions.RegisterModule("widgets", catalogPermissionEntries...); err != nil {
		panic(err) // panic-ok: a key two owners claim must abort start-up with its named error
	}
}
