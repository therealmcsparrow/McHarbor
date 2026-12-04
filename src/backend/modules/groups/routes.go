// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package groups

import (
	"github.com/therealmcsparrow/mcharbor/core/apispec"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// Mount registers group management module routes.
func Mount(app *router.AppDeps) {
	h := NewHandler(app)

	app.RegisterProtectedRoutes(func(r *apispec.Router) {
		r.Route("/groups", func(r *apispec.Router) {
			r.With(rbac.RequirePermission(app.RBACService, PermGroupsView)).Get("/", h.HandleList)
			r.With(rbac.RequirePermission(app.RBACService, PermGroupsManage)).Post("/", h.HandleCreate, apispec.Request(CreateGroupInput{}))
			r.Route("/{id}", func(r *apispec.Router) {
				r.With(rbac.RequirePermission(app.RBACService, PermGroupsView)).Get("/", h.HandleGet)
				r.With(rbac.RequirePermission(app.RBACService, PermGroupsManage)).Put("/", h.HandleUpdate, apispec.Request(UpdateGroupInput{}))
				r.With(rbac.RequirePermission(app.RBACService, PermGroupsManage)).Delete("/", h.HandleDelete)
				r.With(rbac.RequirePermission(app.RBACService, PermGroupsManage)).Post("/members", h.HandleAddMember, apispec.Request(AddMemberInput{}))
				r.With(rbac.RequirePermission(app.RBACService, PermGroupsManage)).Delete("/members/{userId}", h.HandleRemoveMember)
				r.With(rbac.RequirePermission(app.RBACService, PermGroupsManage)).Post("/roles", h.HandleAssignRole, apispec.Request(AssignRoleInput{}))
				r.With(rbac.RequirePermission(app.RBACService, PermGroupsManage)).Delete("/roles/{assignmentId}", h.HandleUnassignRole)
			})
		})
	})
}
