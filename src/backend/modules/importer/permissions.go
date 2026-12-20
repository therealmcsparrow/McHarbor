// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package importer

import "github.com/therealmcsparrow/mcharbor/core/rbac"

// PermImportsManage gates every import route: a scan reads another tool's credentials and can
// read a host folder, so it is its own key, granted by no preset.
const PermImportsManage rbac.Permission = "imports.manage"

// Keys of other modules an apply re-checks per item; this package may not import those modules,
// so it names them.
const (
	permSecretsUse     rbac.Permission = "secrets.use"
	permRegistryManage rbac.Permission = "registry.manage"
	permGitManage      rbac.Permission = "git.manage"
	permGitopsManage   rbac.Permission = "gitops.manage"
)

// permissionEntries is the catalog half of the constant above.
var permissionEntries = []rbac.PermissionEntry{
	{Key: PermImportsManage, Category: "imports", Action: "manage", Description: "Import stacks and registries from Portainer, Dockge or Arcane", Scope: "environment"},
}

func init() {
	if err := rbac.ModulePermissions.RegisterModule("importer", permissionEntries...); err != nil {
		panic(err) // panic-ok: a key two owners claim must abort start-up with its named error
	}
}
