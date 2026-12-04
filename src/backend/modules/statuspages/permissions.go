// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package statuspages

import "github.com/therealmcsparrow/mcharbor/core/rbac"

// PermStatusPagesView lists status pages and previews what each would publish.
const PermStatusPagesView rbac.Permission = "status_pages.view"

// PermStatusPagesManage creates, edits, publishes and deletes status pages. It is
// global because publishing exposes an estate summary to people with no account.
const PermStatusPagesManage rbac.Permission = "status_pages.manage"

func init() {
	if err := rbac.ModulePermissions.RegisterModule("statuspages",
		rbac.PermissionEntry{
			Key: PermStatusPagesView, Category: "status_pages", Action: "view",
			Description: "View status pages and preview what a page shows the public",
			Scope:       string(rbac.ScopeGlobal),
		},
		rbac.PermissionEntry{
			Key: PermStatusPagesManage, Category: "status_pages", Action: "manage",
			Description: "Create, edit, publish and delete public status pages, which show chosen services and their uptime to anyone with the link",
			Scope:       string(rbac.ScopeGlobal),
		},
	); err != nil {
		panic(err) // panic-ok: a key two owners claim must abort start-up with its named error
	}
}
