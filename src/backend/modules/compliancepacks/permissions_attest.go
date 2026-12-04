// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package compliancepacks

import "github.com/therealmcsparrow/mcharbor/core/rbac"

// PermComplianceAttest records a sign-off on a compliance snapshot or an access
// review. Kept apart from compliance.manage so starting a check and accepting its
// result are two authorities, which is the separation an auditor looks for.
const PermComplianceAttest rbac.Permission = "compliance.attest"

func init() {
	if err := rbac.ModulePermissions.RegisterModule("compliancepacks", rbac.PermissionEntry{
		Key:         PermComplianceAttest,
		Category:    "compliance",
		Action:      "attest",
		Description: "Record a sign-off on a compliance-pack run or an access review. Attestations cannot be edited or deleted",
		Scope:       string(rbac.ScopeGlobal),
	}); err != nil {
		panic(err) // panic-ok: a key two owners claim must abort start-up with its named error
	}
}
