// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package maintenance

import (
	"github.com/therealmcsparrow/mcharbor/core/apispec"
	"github.com/therealmcsparrow/mcharbor/core/plugincaps"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// Mount registers the maintenance routes and returns the Service, which main.go
// wires into the consuming modules.
func Mount(app *router.AppDeps) *Service {
	svc := NewService(app.DB, app.Logger, app.AuditLog)
	var routes PluginRouteServer
	if app.PluginRoutes != nil {
		routes = app.PluginRoutes
	}
	svc.SetDrainer(NewDrainer(routes, plugincaps.Default.MaintenanceDrains))
	h := NewHandler(app, svc)
	manage := rbac.RequirePermission(app.RBACService, PermEnvironmentsMaintenance)
	view := rbac.RequirePermission(app.RBACService, rbac.PermEnvironmentsView)

	app.RegisterProtectedRoutes(func(r *apispec.Router) {
		r.Route("/maintenance", func(r *apispec.Router) {
			r.Get("/", h.HandleList, apispec.Response([]State{}),
				apispec.Describe("Environments in maintenance; each is listed only when the caller holds environments.view on it."),
				apispec.Exempt("gated in handler: the list is filtered per environment by environments.view"))
			r.Get("/history", h.HandleHistory, apispec.Response(HistoryPage{}),
				apispec.Describe("Maintenance periods, newest first, for the environments the caller holds environments.view on; from and to keep the periods that overlap them."),
				apispec.Exempt("gated in handler: the history is filtered per environment by environments.view"))
			r.Route("/{envId}", func(r *apispec.Router) {
				r.Use(rbac.PinEnvToPath("envId"))
				r.With(view).Get("/", h.HandleGet, apispec.Response(State{}))
				r.With(manage).Put("/", h.HandleEnter, apispec.Request(EnterRequest{}), apispec.Response(State{}))
				r.With(manage).Delete("/", h.HandleExit)
				r.With(manage).Get("/drain-plan", h.HandleDrainPlan, apispec.Response(DrainPlan{}))
				r.With(manage).Post("/drain", h.HandleDrain, apispec.Response(DrainReport{}))
				r.With(view).Get("/windows", h.HandleWindows, apispec.Response([]Window{}))
				r.With(manage).Post("/windows", h.HandleCreateWindow, apispec.Request(WindowRequest{}), apispec.Response(Window{}))
				r.With(manage).Delete("/windows/{windowId}", h.HandleDeleteWindow)
			})
		})
	})

	svc.Run(app.ContextOrBackground())
	return svc
}
