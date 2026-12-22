// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package unseal

import "github.com/therealmcsparrow/mcharbor/core/rbac"

// PermSealManage gates every change to the vault seal: enable, disable, passphrase, seal now, reset
// and its settings. Unsealing takes no permission: it is pre-auth, and the credential is the proof.
const PermSealManage rbac.Permission = "seal.manage"

var permissionEntries = []rbac.PermissionEntry{
	{Key: PermSealManage, Category: "seal", Action: "manage", Description: "Turn the vault seal on or off, seal now, change its passphrase, reset its credentials and change its settings", Scope: "global"},
}

func init() {
	if err := rbac.ModulePermissions.RegisterModule("unseal", permissionEntries...); err != nil {
		panic(err) // panic-ok: a key two owners claim must abort start-up with its named error
	}
}
