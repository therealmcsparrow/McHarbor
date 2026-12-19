// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package logs

import (
	"github.com/therealmcsparrow/mcharbor/core/apispec"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// Mount registers log streaming module routes.
func Mount(app *router.AppDeps) {
	h := NewHandler(app)
	registerLeakSource(app.DB, h.stored)

	app.RegisterProtectedRoutes(func(r *apispec.Router) {
		r.Route("/logs", func(r *apispec.Router) {
			// Stored logs come from whichever plugin declares a log-store capability. logs.view gates
			// the host route; the plugin's own key is checked again on the in-process call.
			viewLogs := rbac.RequirePermission(app.RBACService, rbac.PermLogsView)
			r.With(viewLogs).Get("/stored", h.HandleStored, apispec.Scoped(), apispec.Response(StoredPage{}),
				apispec.Query("start", "RFC 3339 start of the range; an hour ago by default."),
				apispec.Query("end", "RFC 3339 end of the range, at most 30 days after start; now by default."),
				apispec.Query("text", "Text to match in each line."),
				apispec.Query("mode", "contains, exact or regex."),
				apispec.Query("limit", "Lines per page, 1 to 1000; 500 by default."),
				apispec.Query("cursor", "The nextCursor of the previous page, for older lines."),
				apispec.Query("label.<key>", "A label filter the log store declares (stack, service, container, namespace, pod)."))
			r.With(viewLogs).Get("/stored/labels", h.HandleStoredLabels, apispec.Scoped(), apispec.Response(StoredLabels{}),
				apispec.Query("start", "RFC 3339 start of the range."),
				apispec.Query("end", "RFC 3339 end of the range."))
			r.With(viewLogs).Get("/stored/shipper/targets", h.HandleShipperTargets, apispec.Scoped(), apispec.Response([]ShipperTarget{}))
			r.With(viewLogs).Post("/stored/shipper/apply", h.HandleShipperApply, apispec.Scoped())
			r.With(rbac.RequirePermission(app.RBACService, rbac.PermLogsView)).Get("/{id}", h.HandleStreamLogs, apispec.SSE(), apispec.Scoped(),
				apispec.Query("tail", "Number of lines from the end to start with."),
				apispec.Query("stdout", "Include stdout; true by default."),
				apispec.Query("stderr", "Include stderr; true by default."),
				apispec.Query("follow", "Keep the stream open for new lines."),
				apispec.Query("cursor", "Resume after this event id; the Last-Event-ID header wins."))
		})
	})
}
