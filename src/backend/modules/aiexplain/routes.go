// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package aiexplain

import (
	"net/http"

	"github.com/therealmcsparrow/mcharbor/core/apispec"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/response"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// requireAvailable is the kill switch: no configured provider means the route is offline.
func requireAvailable(m Model) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if m == nil || !m.Available(r.Context()) {
				response.ErrCode(w, r, http.StatusServiceUnavailable, i18n.ErrAIDisabled)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// Mount registers /ai/explain; evidence and model are injected from bootstrap.
func Mount(app *router.AppDeps, evidence EvidenceSource, model Model) {
	h := &Handler{app: app, svc: &Service{Evidence: evidence, Model: model}}
	mountRoutes(app, h)
}

func mountRoutes(app *router.AppDeps, h *Handler) {
	app.RegisterProtectedRoutes(func(r *apispec.Router) {
		r.Route("/ai/explain", func(r *apispec.Router) {
			r.Get("/status", h.HandleStatus, apispec.Response(StatusResult{}),
				apispec.Exempt("every user: reports only whether an AI provider is configured"))
			r.With(
				requireAvailable(h.svc.Model),
				rbac.RequirePermission(app.RBACService, rbac.PermAIAssistantUse),
				rbac.RequirePermission(app.RBACService, rbac.PermContainersView),
			).Post("/", h.HandleExplain, apispec.Scoped(), apispec.Request(Request{}), apispec.Response(Result{}))
		})
	})
}
