// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package inappnotifications

import (
	"github.com/therealmcsparrow/mcharbor/core/apispec"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// Mount registers in-app notification routes.
func Mount(app *router.AppDeps) {
	h := NewHandler(app)
	h.startItemKeyBackfill()

	app.RegisterProtectedRoutes(func(r *apispec.Router) {
		r.Route("/in-app-notifications", func(r *apispec.Router) {
			// Reads carry the in_app_notifications.view key, which migration
			// 098 grants to every seeded role so the bell keeps working.
			r.With(rbac.RequirePermission(app.RBACService, PermInAppNotificationsView)).Get("/", h.HandleList, apispec.Paginated(), apispec.Query("q", ""), apispec.Query("mode", ""), apispec.Query("level", ""), apispec.Query("status", ""))
			r.With(rbac.RequirePermission(app.RBACService, PermInAppNotificationsView)).Get("/unread-count", h.HandleUnreadCount)
			r.With(rbac.RequirePermission(app.RBACService, PermInAppNotificationsView)).Get("/counts", h.HandleCounts, apispec.Response(Counts{}))
			// Intentionally ungated: every one of these resolves the
			// notification through the session user, so a caller can only
			// ever mark or delete their own. A permission here would gate
			// a user out of dismissing their own notifications.
			// Exempt: self-service, own notifications only.
			r.Post("/read-all", h.HandleMarkAllRead, apispec.Exempt("self-service: acts only on the caller's own notifications"))
			r.Post("/{id}/read", h.HandleMarkRead, apispec.Exempt("self-service: acts only on the caller's own notifications"))
			r.Delete("/{id}", h.HandleDelete, apispec.Exempt("self-service: acts only on the caller's own notifications"))
		})

		r.Route("/notifications/policy", func(r *apispec.Router) {
			// The policy is installation-wide and settings.view/manage are global-scope keys,
			// so these use the same global gate as every other settings route.
			r.With(rbac.RequireGlobalPermission(app.RBACService, rbac.PermSettingsView)).Get("/", h.HandlePolicyGet, apispec.Response(PolicyResponse{}))
			r.With(rbac.RequireGlobalPermission(app.RBACService, rbac.PermSettingsManage)).Put("/", h.HandlePolicyPut, apispec.Request(PolicyUpdateRequest{}), apispec.Response(PolicyResponse{}))
		})
		// Both act on the caller's own account, so the gate is self-service, as for /auth/profile.
		r.Route("/profile/notification-preferences", func(r *apispec.Router) {
			r.With(rbac.RequireSelfService(app.RBACService)).Get("/", h.HandlePreferencesGet, apispec.Response(PreferencesResponse{}))
			r.With(rbac.RequireSelfService(app.RBACService)).Put("/", h.HandlePreferencesPut, apispec.Request(PreferencesUpdateRequest{}), apispec.Response(PreferencesResponse{}))
		})
	})
}
