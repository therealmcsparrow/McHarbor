// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import "github.com/therealmcsparrow/mcharbor/core/rbac"

// The secrets keys live with the module that gates on them; core learns them through
// rbac.ModulePermissions, so deleting this module removes them from the catalog too.
const (
	PermSecretsApply rbac.Permission = "secrets.apply"
	PermSecretsUse   rbac.Permission = "secrets.use"
	// PermSecretsManagePolicy and PermSecretsApproveReveal gate the per-secret policy; core/secrets
	// names the same strings for its own checks (TestPolicyKeysMatchCore pins them equal).
	PermSecretsManagePolicy  rbac.Permission = "secrets.manage_policy"
	PermSecretsApproveReveal rbac.Permission = "secrets.approve_reveal"
	// The sealed-mount keys; each also needs a step-up window and refuses API keys.
	PermSecretsMountView           rbac.Permission = "secrets.mount.view"
	PermSecretsBackupKeyManage     rbac.Permission = "secrets.backup_key.manage"
	PermSecretsSealedStorageManage rbac.Permission = "secrets.sealed_storage.manage"
)

// permissionEntries is the catalog half of the constants above.
var permissionEntries = []rbac.PermissionEntry{
	{Key: PermSecretsApply, Category: "secrets", Action: "apply", Description: "Recreate containers and redeploy stacks so they pick up a rotated secret", Scope: "environment"},
	{Key: PermSecretsUse, Category: "secrets", Action: "use", Description: "Link a vault secret to a credential field, and save or test a reference to an external secret source where that source lives", Scope: "environment"},
	{Key: PermSecretsManagePolicy, Category: "secrets", Action: "manage_policy", Description: "Set a secret's own policy (reveal mode, who may reveal or link it, what expiry does); loosening a protected policy needs a second holder's approval", Scope: "environment"},
	{Key: PermSecretsApproveReveal, Category: "secrets", Action: "approve_reveal", Description: "Approve another person's request to reveal a two-person secret, inside a step-up window; never one's own", Scope: "environment"},
	{Key: PermSecretsMountView, Category: "secrets", Action: "mount.view", Description: "Open a shell or read the files of a sealed secret mount, inside a step-up window", Scope: "environment"},
	{Key: PermSecretsBackupKeyManage, Category: "secrets", Action: "backup_key.manage", Description: "Set or rotate the passphrase that seals volume backups, inside a step-up window", Scope: "global"},
	{Key: PermSecretsSealedStorageManage, Category: "secrets", Action: "sealed_storage.manage", Description: "Choose where an environment keeps its sealed volumes and set up the TPM-sealed root, inside a step-up window", Scope: "global"},
}

func init() {
	if err := rbac.ModulePermissions.RegisterModule("secrets", permissionEntries...); err != nil {
		panic(err) // panic-ok: a key two owners claim must abort start-up with its named error
	}
}
