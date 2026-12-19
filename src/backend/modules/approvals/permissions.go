// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package approvals

import "github.com/therealmcsparrow/mcharbor/core/rbac"

// Three keys because reading the queue, changing which actions need a second
// person, and being that second person are separate authorities: an auditor
// reads, a security admin writes rules, and approvers decide.
const (
	// PermApprovalsView shows every approval request and its decisions.
	PermApprovalsView rbac.Permission = "approvals.view"
	// PermApprovalsManage changes which destructive actions need a second person.
	PermApprovalsManage rbac.Permission = "approvals.manage"
	// PermApprovalsDecide approves or denies another user's request.
	PermApprovalsDecide rbac.Permission = "approvals.decide"
	// PermApprovalsRun lets an API key run or cancel the key owner's own approval request,
	// without account.self.manage, which would also open MFA, sudo, profile and elevations.
	PermApprovalsRun rbac.Permission = "approvals.run"
)

// permissionEntries is the catalog half of the constants above.
var permissionEntries = []rbac.PermissionEntry{
	{Key: PermApprovalsView, Category: "approvals", Action: "view", Description: "View every approval request and its decisions", Scope: "global"},
	{Key: PermApprovalsManage, Category: "approvals", Action: "manage", Description: "Create, edit, and delete approval rules for destructive actions", Scope: "global"},
	{Key: PermApprovalsDecide, Category: "approvals", Action: "decide", Description: "Approve or deny another user's approval request", Scope: "global"},
	{Key: PermApprovalsRun, Category: "approvals", Action: "run", Description: "Run or cancel your own approved approval request, for API keys", Scope: "account"},
}

func init() {
	if err := rbac.ModulePermissions.RegisterModule("approvals", permissionEntries...); err != nil {
		panic(err) // panic-ok: a key two owners claim must abort start-up with its named error
	}
}
