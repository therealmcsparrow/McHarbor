// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package encryptionkeys

import "github.com/therealmcsparrow/mcharbor/core/rbac"

// PermEncryptionRotate gates every change to the key ring: rotating the data key, re-encrypting and
// the switch of an existing install to the ring. Reading the status takes settings.view.
const PermEncryptionRotate rbac.Permission = "encryption.rotate"

// permissionEntries is the catalog half of the constant above.
var permissionEntries = []rbac.PermissionEntry{
	{Key: PermEncryptionRotate, Category: "encryption", Action: "rotate", Description: "Rotate the data encryption key, re-encrypt stored values and switch to the key ring", Scope: "global"},
}

func init() {
	if err := rbac.ModulePermissions.RegisterModule("encryptionkeys", permissionEntries...); err != nil {
		panic(err) // panic-ok: a key two owners claim must abort start-up with its named error
	}
}
