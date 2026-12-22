// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package passkeys

import (
	"github.com/therealmcsparrow/mcharbor/core/apispec"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// Mount registers the passkey routes.
func Mount(app *router.AppDeps, h *Handler) {
	// Not in the auth group: every page with a step-up field reads it, which would use up the login budget.
	app.RegisterPublicRoutes(func(r *apispec.Router) {
		r.Get("/auth/passkey/status", h.HandleStatus, apispec.Response(Status{}),
			apispec.Exempt("pre-auth: the web address passkeys belong to, for the login page"))
	})
	app.RegisterAuthRoutes(func(r *apispec.Router) {
		r.Post("/auth/passkey/begin", h.HandleBeginLogin, apispec.Exempt("pre-auth: no session exists yet"))
		r.Post("/auth/passkey/finish", h.HandleFinishLogin, apispec.Exempt("pre-auth: no session exists yet"), apispec.Request(credentialInput{}))
	})
	app.RegisterProtectedRoutes(func(r *apispec.Router) {
		self := rbac.RequireSelfService(app.RBACService)
		r.With(self).Get("/passkeys", h.HandleList, apispec.Response([]Passkey{}))
		r.With(self).Post("/passkeys/register/begin", h.HandleBeginRegister)
		r.With(self).Post("/passkeys/register/finish", h.HandleFinishRegister, apispec.Request(registerInput{}), apispec.Response(Passkey{}))
		r.With(self).Post("/passkeys/step-up/begin", h.HandleBeginStepUp)
		r.With(self).Post("/passkeys/step-up/finish", h.HandleFinishStepUp, apispec.Request(credentialInput{}), apispec.Response(Proof{}))
		r.With(self).Patch("/passkeys/{passkeyId}", h.HandleRename, apispec.Request(nameInput{}))
		r.With(self).Delete("/passkeys/{passkeyId}", h.HandleDelete)
		r.With(rbac.RequireGlobalPermission(app.RBACService, rbac.PermSettingsView)).Get("/passkeys/settings", h.HandleSettings, apispec.Response(Settings{}))
		r.With(rbac.RequireGlobalPermission(app.RBACService, rbac.PermSettingsManage)).Put("/passkeys/settings", h.HandleSaveSettings,
			apispec.Request(settingsInput{}), apispec.Response(Settings{}))
		r.With(rbac.RequirePermission(app.RBACService, rbac.PermUsersView)).Get("/users/{id}/passkeys", h.HandleListFor, apispec.Response([]Passkey{}))
		r.With(rbac.RequirePermission(app.RBACService, rbac.PermUsersManage)).Delete("/users/{id}/passkeys/{passkeyId}", h.HandleDeleteFor)
	})
}
