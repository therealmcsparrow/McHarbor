// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package webhooks

import "github.com/therealmcsparrow/mcharbor/core/rbac"

// The webhook keys live with the module that gates on them; core learns them through
// rbac.ModulePermissions, so deleting this module removes them from the catalog too.
const (
	PermWebhooksView   rbac.Permission = "webhooks.view"
	PermWebhooksManage rbac.Permission = "webhooks.manage"
	PermWebhooksDelete rbac.Permission = "webhooks.delete"
)

// permissionEntries is the catalog half of the constants above.
var permissionEntries = []rbac.PermissionEntry{
	{Key: PermWebhooksView, Category: "webhooks", Action: "view", Description: "List webhook endpoints", Scope: "global"},
	{Key: PermWebhooksManage, Category: "webhooks", Action: "manage", Description: "Create / edit webhooks", Scope: "global"},
	{Key: PermWebhooksDelete, Category: "webhooks", Action: "delete", Description: "Delete webhooks", Scope: "global"},
}

func init() {
	if err := rbac.ModulePermissions.RegisterModule("webhooks", permissionEntries...); err != nil {
		panic(err) // panic-ok: a key two owners claim must abort start-up with its named error
	}
}
