// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package statuspages

import (
	"net/http"

	"github.com/therealmcsparrow/mcharbor/core/apispec"
	"github.com/therealmcsparrow/mcharbor/core/middleware"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/response"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// publicRequestsPerMinute is the per-client budget of the unauthenticated route.
const publicRequestsPerMinute = 60

// Mount builds the service over the data sources main.go passes in and registers
// the management and public routes. Either source may be nil; access gates which
// environments an editor may put on a page.
func Mount(app *router.AppDeps, health HealthSource, incidents IncidentSource, access EnvAccess) *Service {
	svc := NewService(NewStore(app.DB), health, incidents, access)
	h := NewHandler(app, svc)
	view := rbac.RequirePermission(app.RBACService, PermStatusPagesView)
	manage := rbac.RequirePermission(app.RBACService, PermStatusPagesManage)

	app.RegisterProtectedRoutes(func(r *apispec.Router) {
		r.Route("/status-pages", func(r *apispec.Router) {
			r.With(view).Get("/", h.HandleList, apispec.Response([]Page{}))
			r.With(view).Get("/hostname-support", h.HandleHostnameSupport, apispec.Response(HostnameSupport{}))
			r.With(manage).Get("/sources", h.HandleSources, apispec.Query("env", "The environment whose plugin kinds are listed; allowed says whether the caller holds the kind's read key there."), apispec.Response([]Source{}))
			r.With(manage).Get("/sources/{kind}/subjects", h.HandleSourceSubjects, apispec.Query("env", "The environment whose services are listed."), apispec.Response([]SourceSubject{}))
			r.With(manage).Get("/hostname-check", h.HandleHostnameCheck, apispec.Response(DNSCheck{}))
			r.With(manage).Post("/", h.HandleCreate, apispec.Request(PageInput{}), apispec.Response(Page{}))
			r.With(view).Get("/{id}", h.HandleGet, apispec.Response(Page{}))
			r.With(manage).Put("/{id}", h.HandleUpdate, apispec.Request(PageInput{}), apispec.Response(Page{}))
			r.With(manage).Delete("/{id}", h.HandleDelete, apispec.Response(Page{}))
			r.With(view).Get("/{id}/preview", h.HandlePreview, apispec.Response(PublicPage{}))
			r.With(view).Get("/{id}/hostname", h.HandleHostnameGet, apispec.Response(Page{}))
			r.With(manage).Put("/{id}/hostname", h.HandleHostnameSet, apispec.Request(HostnameInput{}), apispec.Response(Page{}))
			r.With(manage).Delete("/{id}/hostname", h.HandleHostnameClear, apispec.Response(Page{}))
			r.With(manage).Post("/{id}/publish", h.HandlePublish, apispec.Request(PublishInput{}), apispec.Response(Page{}))
		})
	})

	app.RegisterPublicRoutes(func(r *apispec.Router) {
		r.With(publicRateLimit(app.ClientKey)).Get("/public/status/{slug}", h.HandlePublic,
			apispec.Exempt("pre-auth: read-only status summary for a page the operator published; limited per client address, serves only operator-typed display names, and answers an unknown and an unpublished page with the same 404"),
			apispec.Response(PublicPage{}))
	})
	app.RegisterEdgeMiddleware(svc.HostGate(func(w http.ResponseWriter, r *http.Request) {
		response.NotFoundCode(w, r, ErrStatusPageNotFound)
	}))
	return svc
}

// publicRateLimit is the per-client limiter in front of the unauthenticated route.
func publicRateLimit(clientKey func(*http.Request) string) func(http.Handler) http.Handler {
	return middleware.RateLimit(publicRequestsPerMinute, func(r *http.Request) string {
		key := ""
		if clientKey != nil {
			key = clientKey(r)
		}
		return limiterKey(key, r.RemoteAddr)
	})
}
