// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import "github.com/therealmcsparrow/mcharbor/core/rbac"

// The secrets keys live with the module that gates on them; core learns them through
// rbac.ModulePermissions, so deleting this module removes them from the catalog too.
const (
	PermSecretsApply rbac.Permission = "secrets.apply"
	PermSecretsUse   rbac.Permission = "secrets.use"
)

// permissionEntries is the catalog half of the constants above.
var permissionEntries = []rbac.PermissionEntry{
	{Key: PermSecretsApply, Category: "secrets", Action: "apply", Description: "Recreate containers and redeploy stacks so they pick up a rotated secret", Scope: "environment"},
	{Key: PermSecretsUse, Category: "secrets", Action: "use", Description: "Link a vault secret to a credential field, and save or test a reference to an external secret source where that source lives", Scope: "environment"},
}

func init() {
	if err := rbac.ModulePermissions.RegisterModule("secrets", permissionEntries...); err != nil {
		panic(err) // panic-ok: a key two owners claim must abort start-up with its named error
	}
}
