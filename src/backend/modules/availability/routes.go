// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package availability

import (
	"github.com/therealmcsparrow/mcharbor/core/apispec"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// Mount registers the availability API. Every read is environment-scoped by ?env= and
// gated on availability.view there; a plugin's subject type also needs the plugin's key.
func Mount(app *router.AppDeps, h *Handler) {
	app.RegisterProtectedRoutes(func(r *apispec.Router) {
		r.Route("/availability", func(r *apispec.Router) {
			view := rbac.RequirePermission(app.RBACService, PermAvailabilityView)
			subject := apispec.Query("subject_type", "container, environment, or a type a loaded plugin declares.")
			window := apispec.Query("window", "24h, 7d, 30d or 90d; or give from and to (RFC 3339).")

			r.With(view).Get("/uptime", h.HandleUptime, subject, apispec.Query("subject_id", ""), window, apispec.Response(Uptime{}))
			r.With(view).Get("/timeline", h.HandleTimeline, subject, apispec.Query("subject_id", ""), window, apispec.Query("buckets", "1 to 365, default 90."), apispec.Response(Timeline{}))
			r.With(view).Get("/subjects", h.HandleSubjects, subject, apispec.Paginated())
			r.With(view).Get("/subject-types", h.HandleSubjectTypes, apispec.Response([]SubjectType{}))
			r.With(rbac.RequireGlobalPermission(app.RBACService, rbac.PermSettingsView)).Get("/settings", h.HandleGetSettings, apispec.Response(Settings{}))
			r.With(rbac.RequireGlobalPermission(app.RBACService, rbac.PermSettingsManage)).Put("/settings", h.HandleUpdateSettings, apispec.Request(Settings{}))
		})
	})
}
