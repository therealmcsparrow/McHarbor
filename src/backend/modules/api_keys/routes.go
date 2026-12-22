// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package apikeys

import (
	"github.com/therealmcsparrow/mcharbor/core/apispec"
	"github.com/therealmcsparrow/mcharbor/core/middleware"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// exchangesPerMinute caps key exchanges per client address; a CI job needs one or two.
const exchangesPerMinute = 30

// workloadExchangesPerMinute caps CI token exchanges per client address. The route is
// unauthenticated, so this and the issuer allow-list (only issuers a policy names are fetched)
// are what keep it from being a free signature-verification or key-fetch service.
const workloadExchangesPerMinute = 30

// Mount registers API key management module routes.
//
// Reads accept either api_keys.view or api_keys.manage: a holder of only
// manage still sees their own keys (the handler narrows the list). Every
// mutation requires api_keys.manage; the handler adds the ownership rule.
//
// Clearing usage history is the one exception. It is gated by
// settings.manage, because deciding how long telemetry is kept — and
// destroying it early — is a retention decision about the whole install
// rather than an action on any one key.
//
// No new permission key was needed for any of this: detail and history are
// reads of an API key, and the existing view/manage pair already describes
// exactly that.
func Mount(app *router.AppDeps) {
	h := NewHandler(app)
	app.RegisterProtectedRoutes(func(r *apispec.Router) { mountRoutes(r, app, h) })
	app.RegisterPublicRoutes(func(r *apispec.Router) { mountPublicRoutes(r, app, h) })
}

// mountRoutes registers the routes on r, so a test can mount them behind the real gates.
func mountRoutes(r *apispec.Router, app *router.AppDeps, h *Handler) {
	// Keys of a service principal, managed by an administrator rather than by the owner.
	// Both permissions are required: users.manage says the caller may administer that
	// account, api_keys.manage says they may mint credentials at all. Both gates are global
	// on purpose: RequirePermission lets an ABAC allow policy decide without the key-scope
	// limits HasPermission applies, and a policy must never grant minting credentials for
	// another principal.
	// The /api-keys routes cannot serve this: a service principal never signs in, and
	// another owner's keys are reachable there only with api_keys.view.
	usersManage := rbac.RequireGlobalPermission(app.RBACService, rbac.PermUsersManage)  // global-gate: an ABAC allow must not grant credential minting
	keysManage := rbac.RequireGlobalPermission(app.RBACService, rbac.PermAPIKeysManage) // global-gate: an ABAC allow must not grant credential minting
	// Allowing on-behalf keys, or minting one, hands out a vote on approvals: only someone who may
	// decide approvals may do it. Stopping them needs no such right.
	decide := rbac.RequireGlobalPermission(app.RBACService, permApprovalsDecide) // global-gate: an ABAC allow must not grant credential minting
	// Creating one works only for a principal flagged for on-behalf approval keys (approvals.view
	// and approvals.decide only); for any other it answers 410, since such a key could never
	// authenticate. Listing and revoking stay, so older keys can be found and removed.
	r.With(usersManage, keysManage, decide).Post("/users/{id}/api-keys", h.HandleCreateForPrincipal,
		apispec.Request(CreateAPIKeyInput{}), apispec.Response(CreateAPIKeyResult{}))
	// The flag itself: same two global grants, plus a session with a step-up window to change it.
	r.With(usersManage, keysManage).Get("/users/{id}/api-keys/on-behalf", h.HandleOnBehalfStatus, apispec.Response(OnBehalfStatus{}))
	r.With(usersManage, keysManage, decide).Put("/users/{id}/api-keys/on-behalf", h.HandleEnableOnBehalf, apispec.Response(OnBehalfStatus{}))
	r.With(usersManage, keysManage).Delete("/users/{id}/api-keys/on-behalf", h.HandleDisableOnBehalf, apispec.Response(OnBehalfStatus{}))
	r.With(usersManage, keysManage).Get("/users/{id}/api-keys", h.HandleListForPrincipal, apispec.Response([]APIKey{}))
	r.With(usersManage, keysManage).Delete("/users/{id}/api-keys/{keyId}", h.HandleRevokeForPrincipal)

	r.Route("/api-keys", func(r *apispec.Router) {
		read := rbac.RequireAnyPermission(app.RBACService, PermAPIKeysView, rbac.PermAPIKeysManage)
		manage := rbac.RequirePermission(app.RBACService, rbac.PermAPIKeysManage)
		settings := rbac.RequireGlobalPermission(app.RBACService, rbac.PermSettingsManage)

		r.With(read).Get("/", h.HandleList, apispec.Response([]APIKey{}),
			apispec.Query("rotateAfterDays", "Flag active keys older than this many days as due for rotation; 90 when empty."),
			apispec.Query("expiringWithinDays", "Flag active keys expiring within this many days; 14 when empty."))
		r.With(manage).Get("/options", h.HandleGrantOptions)
		// Declared before /{id} so the static segment reads first, even
		// though chi would prefer it regardless of order.
		r.With(settings).Delete("/usage", h.HandleClearUsage)
		r.With(read).Get("/{id}", h.HandleDetail, apispec.Response(APIKeyDetail{}))
		r.With(read).Get("/{id}/usage", h.HandleUsageSeries, apispec.Query("from", ""), apispec.Query("range", ""), apispec.Query("to", ""))
		r.With(read).Get("/{id}/usage/events", h.HandleUsageEvents, apispec.Paginated(), apispec.Query("auth_outcome", ""), apispec.Query("environment_id", ""), apispec.Query("from", ""), apispec.Query("method", ""), apispec.Query("status_class", ""), apispec.Query("to", ""))
		r.With(manage).Post("/", h.HandleCreate, apispec.Request(CreateAPIKeyInput{}), apispec.Response(CreateAPIKeyResult{}))
		r.With(manage).Patch("/{id}", h.HandleUpdate, apispec.Request(UpdateAPIKeyInput{}), apispec.Response(UpdateAPIKeyResult{}),
			apispec.Describe("Needs api_keys.manage. A session also needs a live step-up window for scope api_keys.edit (POST /api/auth/sudo; 403 err.auth.sudo_required otherwise). An API key cannot step up: it may edit only when it signs its own requests (403 err.api_key.signing_needs_signed_caller otherwise) and never change requireSignedRequests (403 err.api_key.signing_needs_session). Turning signing on returns signingSecret once; a concurrent toggle answers 409 err.api_key.signing_state_changed."))
		r.With(manage).Delete("/{id}", h.HandleRevoke)
		// Rotation revokes the old secret and issues a new one with the same
		// grants; it is a change to the key, so manage is the right key.
		r.With(manage).Post("/{id}/rotate", h.HandleRotate, apispec.Response(CreateAPIKeyResult{}))
		// Workload identity trust policies. Reading one needs either key; changing one needs
		// api_keys.workload.manage, globally: a policy mints credentials, and an ABAC allow on some
		// narrower scope must never be enough for that.
		workloadRead := rbac.RequireAnyPermission(app.RBACService, PermAPIKeysView, PermAPIKeysWorkloadManage)
		workload := rbac.RequireGlobalPermission(app.RBACService, PermAPIKeysWorkloadManage) // global-gate: an ABAC allow must not grant credential minting
		r.With(workloadRead).Get("/workload-policies", h.HandleListPolicies, apispec.Response([]TrustPolicy{}))
		r.With(workload).Get("/workload-policies/options", h.HandlePolicyOptions, apispec.Response(PolicyOptions{}))
		r.With(workload).Post("/workload-policies", h.HandleCreatePolicy, apispec.Request(TrustPolicyInput{}), apispec.Response(TrustPolicy{}))
		r.With(workload).Put("/workload-policies/{policyId}", h.HandleUpdatePolicy, apispec.Request(TrustPolicyInput{}), apispec.Response(TrustPolicy{}))
		r.With(workload).Delete("/workload-policies/{policyId}", h.HandleDeletePolicy)
		// Exchange needs no permission key: a CI key rarely holds api_keys.manage, and the
		// child it mints can never exceed the calling key. Throttled per client address.
		r.With(middleware.RateLimit(exchangesPerMinute, app.ClientKey)).Post("/exchange", h.HandleExchange,
			apispec.Request(ExchangeAPIKeyInput{}), apispec.Response(CreateAPIKeyResult{}),
			apispec.Exempt("self-service: mints a short-lived child of the calling API key, never wider than it"))
	})
}

// mountPublicRoutes registers the workload exchange, which runs before authentication because
// the CI token in its body is the credential. It sits outside the shared sign-in throttle so a
// CI fleet cannot lock operators out of signing in, and carries its own per-address limit.
func mountPublicRoutes(r *apispec.Router, app *router.AppDeps, h *Handler) {
	r.With(middleware.RateLimit(workloadExchangesPerMinute, app.ClientKey)).Post("/auth/workload/exchange", h.HandleWorkloadExchange,
		apispec.Request(WorkloadExchangeInput{}), apispec.Response(WorkloadExchangeResult{}),
		apispec.Exempt("pre-auth: the CI system's OIDC token in the body is the credential, verified against its issuer's published keys"))
}
