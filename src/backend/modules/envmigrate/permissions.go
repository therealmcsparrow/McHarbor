// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package envmigrate

import "github.com/therealmcsparrow/mcharbor/core/rbac"

// PermEnvironmentsMigrate gates every migration route. It is checked at both the source and the
// target environment, can copy host folders on opt-in, and no preset grants it.
const PermEnvironmentsMigrate rbac.Permission = "environments.migrate"

// Keys of other modules a migration re-checks per item, at the environments the item touches; this
// package may not import those modules, so it names them.
const (
	permStacksManage         rbac.Permission = "stacks.manage"
	permContainersManage     rbac.Permission = "containers.manage"
	permSecretsManage        rbac.Permission = "secrets.manage"
	permSecretsUse           rbac.Permission = "secrets.use"
	permInstanceBackupManage rbac.Permission = "instance_backup.manage"
)

// permissionEntries is the catalog half of the constant above.
var permissionEntries = []rbac.PermissionEntry{
	{Key: PermEnvironmentsMigrate, Category: "environments", Action: "migrate", Description: "Move an environment's stacks, containers and data to another host", Scope: "environment"},
}

func init() {
	if err := rbac.ModulePermissions.RegisterModule("envmigrate", permissionEntries...); err != nil {
		panic(err) // panic-ok: a key two owners claim must abort start-up with its named error
	}
}
