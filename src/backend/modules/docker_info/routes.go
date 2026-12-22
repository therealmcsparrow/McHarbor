// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package dockerinfo

import (
	"github.com/therealmcsparrow/mcharbor/core/apispec"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// Mount registers docker info module routes; the daemon details of an environment need
// environments.view or containers.view there, and a deny on either closes the route.
func Mount(app *router.AppDeps) {
	h := NewHandler(app)

	app.RegisterProtectedRoutes(func(r *apispec.Router) {
		r.Route("/docker", func(r *apispec.Router) {
			r.With(rbac.RequireAnyPermission(app.RBACService, rbac.PermEnvironmentsView, rbac.PermContainersView)).
				Get("/info", h.HandleSystemInfo, apispec.Scoped())
		})
	})
}
