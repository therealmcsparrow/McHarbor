// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package leakscan

import (
	"github.com/therealmcsparrow/mcharbor/core/apispec"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// Mount registers the leak scan routes over an assembled handler. Reads take leakscan.view; every
// change, a run and an acknowledgement take leakscan.manage.
func Mount(app *router.AppDeps, h *Handler) {
	view := rbac.RequirePermission(app.RBACService, PermLeakscanView)
	manage := rbac.RequirePermission(app.RBACService, PermLeakscanManage)
	app.RegisterProtectedRoutes(func(r *apispec.Router) {
		r.Route("/leakscan", func(r *apispec.Router) {
			r.With(view).Get("/findings", h.HandleFindings, apispec.Scoped(), apispec.Paginated(),
				apispec.Query("status", "open, acknowledged or resolved"), apispec.Query("secretId", "only findings naming this secret"),
				apispec.Response([]Finding{}))
			r.With(view).Get("/runs", h.HandleRuns, apispec.Query("limit", "how many runs, 1-500 (default 50)"), apispec.Response([]Run{}))
			r.With(view).Get("/settings", h.HandleSettings, apispec.Response(Settings{}))
			r.With(view).Get("/coverage", h.HandleCoverage, apispec.Response(Coverage{}))
			r.With(manage).Post("/run", h.HandleRun, apispec.Response(RunStarted{}))
			r.With(manage).Put("/sources", h.HandleSources, apispec.Request(SourcesInput{}))
			r.With(manage).Put("/schedule", h.HandleSchedule, apispec.Request(ScheduleInput{}))
			r.With(manage).Post("/findings/{id}/acknowledge", h.HandleAcknowledge, apispec.Request(AcknowledgeInput{}))
		})
	})
}
