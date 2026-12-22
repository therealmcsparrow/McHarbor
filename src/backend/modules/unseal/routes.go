// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package unseal

import (
	"net/http"

	"github.com/therealmcsparrow/mcharbor/core/apispec"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/middleware"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// unsealPerMinute is the per-client budget of the pre-auth unseal route, before the lockout counts.
const unsealPerMinute = 5

// Mount registers the seal routes: the status and unseal routes are pre-auth (a TOTP admin cannot
// sign in while sealed), reading the config takes settings.view, every change takes seal.manage.
func Mount(app *router.AppDeps, h *Handler) {
	view := rbac.RequireGlobalPermission(app.RBACService, rbac.PermSettingsView)
	manage := rbac.RequireGlobalPermission(app.RBACService, PermSealManage)
	limit := middleware.RateLimit(unsealPerMinute, app.ClientKey)
	app.RegisterPublicRoutes(func(r *apispec.Router) {
		registerPublicRoutes(r, h, limit)
	})
	perUser := middleware.RateLimit(unsealPerMinute, userKey)
	app.RegisterProtectedRoutes(func(r *apispec.Router) {
		registerRoutes(r, h, view, manage)
		r.With(manage, perUser).Post("/seal/unseal/admin", h.HandleAdminUnseal,
			apispec.Request(Credential{}), apispec.Response(NodeState{}))
	})
}

// userKey keys the authenticated unseal's rate limit on the signed-in user, not the client address.
func userKey(r *http.Request) string {
	if u := auth.RequireAuth(r); u != nil {
		return "user:" + u.ID
	}
	return ""
}

func registerPublicRoutes(r *apispec.Router, h *Handler, limit func(http.Handler) http.Handler) {
	// Flat paths, not a /seal sub-router: the protected group registers /seal/* on the same mux.
	r.Get("/seal/status", h.HandleStatus,
		apispec.Exempt("pre-auth: seal status for the unseal page and the banner; no ids, paths or secrets"),
		apispec.Response(Status{}))
	r.With(limit).Post("/seal/unseal", h.HandleUnseal,
		apispec.Exempt("pre-auth: the passphrase, recovery key or share is the proof; rate limited per client, a cluster-wide lockout escalates and every attempt is audited"),
		apispec.Request(UnsealInput{}), apispec.Response(NodeState{}))
}

func registerRoutes(r *apispec.Router, h *Handler, view, manage func(http.Handler) http.Handler) {
	r.With(view).Get("/seal/config", h.HandleConfig, apispec.Response(ConfigView{}))
	r.With(manage).Post("/seal/enable", h.HandleEnable, apispec.Request(EnableInput{}), apispec.Response(EnableResult{}))
	r.With(manage).Post("/seal/disable", h.HandleDisable, apispec.Request(DisableInput{}), apispec.Response(DisableResult{}))
	r.With(manage).Post("/seal/passphrase", h.HandlePassphrase, apispec.Request(PassphraseInput{}))
	r.With(manage).Post("/seal/seal", h.HandleSealNow, apispec.Response(NodeState{}))
	r.With(manage).Post("/seal/credentials/reset", h.HandleReset, apispec.Request(ResetInput{}), apispec.Response(ResetResult{}))
	r.With(manage).Post("/seal/rekey", h.HandleRekey, apispec.Request(RekeyInput{}), apispec.Response(NewCredentials{}))
	r.With(manage).Post("/seal/reshare", h.HandleReshare, apispec.Request(ReshareInput{}), apispec.Response(NewCredentials{}))
	r.With(manage).Post("/seal/auto-unseal", h.HandleCreateAutoUnseal, apispec.Request(AutoUnsealInput{}), apispec.Response(AutoUnsealKey{}))
	r.With(manage).Delete("/seal/auto-unseal/{id}", h.HandleRevokeAutoUnseal)
	r.With(manage).Post("/seal/sessions", h.HandleStartSession, apispec.Response(ShareProgress{}))
	r.With(manage).Delete("/seal/sessions", h.HandleCancelSession)
	r.With(manage).Post("/seal/nodes/{id}/handover", h.HandleHandover, apispec.Request(HandoverInput{}))
	r.With(manage).Put("/seal/settings", h.HandleSettings, apispec.Request(SettingsInput{}), apispec.Response(Settings{}))
}
