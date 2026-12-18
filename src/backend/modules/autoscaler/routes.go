// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package autoscaler

import (
	"github.com/therealmcsparrow/mcharbor/core/apispec"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// Mount registers the autoscaling API. Reading a stack's policies needs stacks.view on the stack;
// changing or removing one needs stacks.autoscale.manage on it.
func Mount(app *router.AppDeps, h *Handler) {
	app.RegisterProtectedRoutes(func(r *apispec.Router) {
		r.Route("/autoscaler/stacks/{name}", func(r *apispec.Router) {
			view := rbac.RequireStackPermission(app.RBACService, rbac.PermStacksView, "name")
			manage := rbac.RequireStackPermission(app.RBACService, PermStacksAutoscaleManage, "name")
			r.With(view).Get("/", h.HandleGet, apispec.Response(StackView{}),
				apispec.Describe("Every service of the stack's compose file with its autoscaling policy and, for a service that cannot run as replicas, the reason."))
			r.With(manage).Put("/services/{service}", h.HandleSet, apispec.Request(Policy{}), apispec.Response(Record{}),
				apispec.Describe("Sets one service's policy: replica bounds, CPU, memory and request-rate targets and cooldowns. A service with container_name or a fixed host port is refused when the policy is enabled."))
			r.With(manage).Delete("/services/{service}", h.HandleDelete,
				apispec.Describe("Removes one service's policy, which leaves its replica count where it is."))
		})
	})
}
