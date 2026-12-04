// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package plugins

import (
	"net/http"

	"github.com/therealmcsparrow/mcharbor/core/apispec"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// Mount attaches the appstore plugins HTTP routes to the supplied
// router. Every route is session-protected and carries a plugins.*
// gate: view (or manage) for reads, manage for install / update, and
// manage-or-delete for uninstall. Routes are registered
// here rather than through Handler.Mount so the gates live in routes.go
// with every other module.
func Mount(app *router.AppDeps, h *Handler) {
	app.RegisterProtectedRoutes(func(r *apispec.Router) { mountRoutes(r, app, h) })
}

// mountRoutes registers the plugin routes on r; split from Mount so a test can
// mount the real gates on a router of its own.
func mountRoutes(r *apispec.Router, app *router.AppDeps, h *Handler) {
	view := rbac.RequireAnyPermission(app.RBACService, rbac.PermPluginsView, rbac.PermPluginsManage)
	manage := rbac.RequirePermission(app.RBACService, rbac.PermPluginsManage)
	remove := rbac.RequireAnyPermission(app.RBACService, rbac.PermPluginsManage, rbac.PermPluginsDelete)
	r.With(view).Get("/appstore/plugins/installed", h.handleListInstalled)
	r.With(view).Get("/appstore/plugins/catalog", h.handleListCatalog)
	seeURLs := settingsViewGate(func(req *http.Request) (bool, error) {
		if app.RBACService == nil {
			return false, nil
		}
		return app.RBACService.AllowedOn(req, "", rbac.PermSettingsView)
	})
	h.seeURLs = seeURLs
	r.With(view).Get("/appstore/plugins/catalog/trust", h.handleCatalogTrust, apispec.Response(CatalogTrustStatus{}))
	r.With(view).Get("/appstore/plugins/{slug}", h.handleGet)
	r.With(view).Get("/appstore/plugins/{slug}/sbom", h.handleSBOM, apispec.Response(SBOMReport{}), apispec.Query("version", "release to check, the newest stable when absent"))
	r.With(view).Get("/appstore/plugins/{slug}/icon", h.handleCatalogIcon, apispec.Binary(), apispec.Query("variant", "dark for the plugin's dark-mode mark, falling back to the plain one"))
	r.With(manage).Post("/appstore/plugins/install/stream", h.handleInstallStream, apispec.SSE(), apispec.Request(InstallRequest{}))
	r.With(manage).Post("/appstore/plugins/{slug}/update/stream", h.handleUpdateStream, apispec.SSE(), apispec.Request(UpdateRequest{}))
	r.With(manage).Put("/appstore/plugins/{slug}/channel", h.handleSetChannel, apispec.Request(ChannelRequest{}), apispec.Response(ChannelResult{}))
	r.With(manage).Get("/appstore/plugins/{slug}/return/check", h.handleReturnCheck, apispec.Response(ReturnCheckResult{}))
	r.With(manage).Post("/appstore/plugins/{slug}/return", h.handleReturn, apispec.Request(ReturnRequest{}), apispec.Response(ReturnResult{}))
	r.With(manage).Post("/appstore/plugins/{slug}/reconcile", h.handleReconcile, apispec.Request(ReconcileRequest{}), apispec.Response(ReconcileResult{}))
	r.With(remove).Post("/appstore/plugins/uninstall", h.handleUninstall, apispec.Request(UninstallRequest{}))
}
