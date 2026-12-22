// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package apikeys

import "github.com/therealmcsparrow/mcharbor/core/rbac"

// The api_keys keys live with the module that gates on them; core learns them through
// rbac.ModulePermissions, so deleting this module removes them from the catalog too.
const (
	PermAPIKeysView rbac.Permission = "api_keys.view"
	// PermAPIKeysWorkloadManage guards the trust policies that let a CI token mint a key.
	PermAPIKeysWorkloadManage rbac.Permission = "api_keys.workload.manage"
)

// permissionEntries is the catalog half of the constants above.
var permissionEntries = []rbac.PermissionEntry{
	{Key: PermAPIKeysView, Category: "api_keys", Action: "view", Description: "List API keys and their grants", Scope: "account"},
	{Key: PermAPIKeysWorkloadManage, Category: "api_keys", Action: "workload.manage", Description: "Create, edit and delete the workload identity trust policies that let CI jobs exchange an OIDC token for a short-lived API key", Scope: "global"},
}

func init() {
	if err := rbac.ModulePermissions.RegisterModule("api_keys", permissionEntries...); err != nil {
		panic(err) // panic-ok: a key two owners claim must abort start-up with its named error
	}
}
