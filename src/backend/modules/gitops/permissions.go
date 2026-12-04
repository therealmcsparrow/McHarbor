// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package gitops

import "github.com/therealmcsparrow/mcharbor/core/rbac"

// The gitops keys live with the module that gates on them; core learns them through
// rbac.ModulePermissions, so deleting this module removes them from the catalog too.
const (
	PermGitopsView    rbac.Permission = "gitops.view"
	PermGitopsManage  rbac.Permission = "gitops.manage"
	PermGitopsDelete  rbac.Permission = "gitops.delete"
	PermGitopsApprove rbac.Permission = "gitops.approve"
)

// permissionEntries is the catalog half of the constants above.
var permissionEntries = []rbac.PermissionEntry{
	{Key: PermGitopsView, Category: "gitops", Action: "view", Description: "List GitOps pipelines and previews", Scope: "global"},
	{Key: PermGitopsManage, Category: "gitops", Action: "manage", Description: "Create / edit GitOps pipelines", Scope: "global"},
	{Key: PermGitopsDelete, Category: "gitops", Action: "delete", Description: "Delete GitOps pipelines", Scope: "global"},
	{Key: PermGitopsApprove, Category: "gitops", Action: "approve", Description: "Approve or reject promotion gates", Scope: "global"},
}

func init() {
	if err := rbac.ModulePermissions.RegisterModule("gitops", permissionEntries...); err != nil {
		panic(err) // panic-ok: a key two owners claim must abort start-up with its named error
	}
}
