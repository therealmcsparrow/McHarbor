// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package encryptionkeys

import (
	"net/http"

	"github.com/therealmcsparrow/mcharbor/core/apispec"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// Mount registers the encryption routes. Reading the status takes settings.view, the key that
// gates Security -> Management -> Encryption; every change to the ring takes the global encryption.rotate.
func Mount(app *router.AppDeps, h *Handler) {
	view := rbac.RequireGlobalPermission(app.RBACService, rbac.PermSettingsView)
	rotate := rbac.RequireGlobalPermission(app.RBACService, PermEncryptionRotate)
	app.RegisterProtectedRoutes(func(r *apispec.Router) {
		registerRoutes(r, h, view, rotate)
	})
}

// registerRoutes lays out the routes behind view and rotate, so a test can mount them with its own gates.
func registerRoutes(r *apispec.Router, h *Handler, view, rotate func(http.Handler) http.Handler) {
	r.Route("/encryption", func(r *apispec.Router) {
		r.With(view).Get("/status", h.HandleStatus, apispec.Response(Status{}))
		r.With(rotate).Post("/rotate", h.HandleRotate, apispec.Response(RotateResult{}))
		r.With(rotate).Post("/reencrypt", h.HandleReencrypt, apispec.Response(RunStatus{}))
		r.With(rotate).Post("/master-key", h.HandleMasterChange, apispec.Request(MasterChangeInput{}), apispec.Response(MasterChangeResult{}))
		r.With(rotate).Delete("/master-key", h.HandleMasterCancel)
		r.With(rotate).Post("/switch", h.HandleSwitch, apispec.Request(SwitchInput{}), apispec.Response(SwitchJob{}))
	})
}
