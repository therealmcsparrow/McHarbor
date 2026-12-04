// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package builds

import "github.com/therealmcsparrow/mcharbor/core/rbac"

// PermBuildsView reads build definitions, the builder flags and every run's log.
// It is environment-scoped to the builder, because a log can name internal hosts.
const PermBuildsView rbac.Permission = "builds.view"

// PermBuildsManage creates and edits definitions, flags builders and starts or
// cancels runs; a run executes a Dockerfile on the builder, so it is never a view.
const PermBuildsManage rbac.Permission = "builds.manage"

// PermBuildsDelete removes a definition with its history and prunes a builder's
// build cache, the two actions that destroy something an operator cannot rebuild.
const PermBuildsDelete rbac.Permission = "builds.delete"

func init() {
	if err := rbac.ModulePermissions.RegisterModule("builds",
		rbac.PermissionEntry{
			Key: PermBuildsView, Category: "builds", Action: "view",
			Description: "View image build definitions, builder environments and build history with logs",
			Scope:       string(rbac.ScopeEnvironment),
		},
		rbac.PermissionEntry{
			Key: PermBuildsManage, Category: "builds", Action: "manage",
			Description: "Create and edit image build definitions, flag builder environments, and start or cancel builds",
			Scope:       string(rbac.ScopeEnvironment),
		},
		rbac.PermissionEntry{
			Key: PermBuildsDelete, Category: "builds", Action: "delete",
			Description: "Delete image build definitions with their history and prune a builder's build cache",
			Scope:       string(rbac.ScopeEnvironment),
		},
	); err != nil {
		panic(err) // panic-ok: a key two owners claim must abort start-up with its named error
	}
}
