// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package stacksleep

import (
	"github.com/therealmcsparrow/mcharbor/core/apispec"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// Mount registers the sleep API and the public wake route. Reading a stack's policy needs stacks.view;
// changing it or waking the stack by hand needs stacks.sleep.manage on the stack.
func Mount(app *router.AppDeps, h *Handler, wake *WakeHandler) {
	app.RegisterProtectedRoutes(func(r *apispec.Router) {
		r.Route("/stack-sleep/stacks/{name}", func(r *apispec.Router) {
			view := rbac.RequireStackPermission(app.RBACService, rbac.PermStacksView, "name")
			manage := rbac.RequireStackPermission(app.RBACService, PermStacksSleepManage, "name")
			r.With(view).Get("/", h.HandleGet, apispec.Response(View{}),
				apispec.Describe("The stack's sleep policy, whether it is awake, asleep or waking, when it last had a request, and the hostnames that front it."))
			r.With(manage).Put("/", h.HandleSet, apispec.Request(Policy{}), apispec.Response(Record{}),
				apispec.Describe("Sets the stack's sleep policy. Turning it on is refused for McHarbor's own stack, without an ingress plugin that can park routes, without a route that fronts the stack and without a wake address."))
			r.With(manage).Post("/wake", h.HandleWake,
				apispec.Describe("Starts a sleeping stack and gives its routes back, answering once it is up."))
		})
	})
	// The proxy carries no McHarbor session, so the wake route is public; the route's own token is the
	// credential, and it is only valid while that route is parked.
	app.RegisterPublicRoutes(func(r *apispec.Router) {
		r.Get("/stack-wake", wake.HandleWake,
			apispec.Exempt("inbound webhook: the ingress proxy's forward_auth for a parked route, authenticated by the X-McHarbor-Wake token minted for that route when its stack went to sleep and retired once it woke (stored as a SHA-256 hash); it can only start that one stack, an unknown token gets a bare 404, and both outcomes are rate-limited"))
	})
}
