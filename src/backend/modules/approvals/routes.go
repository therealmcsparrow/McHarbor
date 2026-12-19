// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package approvals

import (
	"github.com/therealmcsparrow/mcharbor/core/apispec"
	pushc "github.com/therealmcsparrow/mcharbor/core/contracts/push"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// Mount registers the approvals API and installs the gate on the protected
// router. Rules are empty on a fresh install, so the gate changes nothing until
// an admin adds one. push notifies the approvers of a held request; nil sends nothing. It returns
// the handler so the module can provide the subject Proposer over the same service.
func Mount(app *router.AppDeps, push pushc.Notifier) *Handler {
	h := NewHandler(app)
	h.push = push
	// Both chains: a plugin action a rule names (plugin:<permission key>) is held like a host one.
	if err := app.UseProtected(router.ProtectedGate{
		Name:       "approval",
		Phase:      router.PhaseBeforeAudit,
		Middleware: NewGate(h.svc, pluginAwareChecker{PermissionChecker: app.RBACService, PluginRouteDecider: router.RBACPluginDecider{RBAC: app.RBACService}}, app.AuditLog, app.Logger, h.notifyApprovers).Middleware,
	}); err != nil {
		panic(err) // panic-ok: boot-time wiring; a security gate that cannot register must stop the boot
	}

	app.RegisterProtectedRoutes(func(r *apispec.Router) {
		r.Route("/approvals", func(r *apispec.Router) {
			read := rbac.RequireAnyGlobalPermission(app.RBACService, PermApprovalsView, PermApprovalsDecide)
			rules := rbac.RequireAnyGlobalPermission(app.RBACService, PermApprovalsView, PermApprovalsManage)
			manage := rbac.RequireGlobalPermission(app.RBACService, PermApprovalsManage)
			decide := rbac.RequireGlobalPermission(app.RBACService, PermApprovalsDecide)

			r.With(read).Get("/", h.HandleList, apispec.Paginated(), apispec.Query("status", "pending, approved, denied, expired, cancelled, executing or executed."))
			r.Get("/mine", h.HandleListMine, apispec.Paginated(), apispec.Query("status", ""))
			r.With(rules).Get("/categories", h.HandleCategories, apispec.Response([]CategoryInfo{}))
			r.With(rules).Get("/rules", h.HandleListRules, apispec.Response([]Rule{}))
			r.With(manage).Post("/rules", h.HandleCreateRule, apispec.Request(RuleInput{}), apispec.Response(Rule{}))
			r.With(manage).Put("/rules/{id}", h.HandleUpdateRule, apispec.Request(RuleInput{}), apispec.Response(Rule{}))
			r.With(manage).Delete("/rules/{id}", h.HandleDeleteRule)

			r.Get("/{id}", h.HandleGet, apispec.Response(Request{}))
			r.With(decide).Post("/{id}/decide", h.HandleDecide, apispec.Request(DecideInput{}), apispec.Response(Request{}))
			// An API key needs account.self.manage or the narrower approvals.run; the service
			// then limits both routes to the request's own requester (ErrNotRequester).
			own := rbac.RequireSelfServiceOr(app.RBACService, PermApprovalsRun)
			r.With(own).Post("/{id}/execute", h.HandleExecute, apispec.Response(ExecuteResult{}))
			r.With(own).Post("/{id}/cancel", h.HandleCancel, apispec.Response(Request{}))
		})
	})
	return h
}
