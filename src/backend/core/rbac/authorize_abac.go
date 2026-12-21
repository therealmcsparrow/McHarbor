// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package rbac

import (
	"context"
	"net/http"

	"github.com/therealmcsparrow/mcharbor/core/httpx"
)

// AuthorizeWithAttributes is the ABAC engine entry point. It is called
// from Authorize() when both a policy service and an attribute bundle
// are configured and the v3 rollout flag is on.
//
// Flow:
//  1. If any ABAC component is nil or v3 is off → fall through to
//     legacy HasPermission.
//  2. Lazy-hydrate Attributes (user, env, resource) — fail-soft on
//     provider errors so a misbehaving Docker pool doesn't lock admins
//     out.
//  3. Load active policies for the candidate permission.
//  4. For each policy (priority ascending):
//     a. Skip if resource_type filter does not match.
//     b. Evaluate the expression via the JS executor.
//     c. On match with effect=deny → RecordABACDenied + return
//     (false, nil).
//     d. On match with effect=allow → return (true, nil).
//     e. On expression error or non-match → skip.
//  5. No policy matched → fall through to legacy HasPermission.
func (s *Service) AuthorizeWithAttributes(ctx context.Context, req AuthzRequest, attrs *Attributes) (bool, error) {
	return s.authorizeWithAttributes(ctx, req, attrs, true)
}

// authorizeWithAttributes is AuthorizeWithAttributes with the ABAC-denied audit under
// record, so Explain reaches the same answer without writing audit rows.
func (s *Service) authorizeWithAttributes(ctx context.Context, req AuthzRequest, attrs *Attributes, record bool) (bool, error) {
	// Short-circuit when ABAC isn't wired or the v3 gate is off.
	if s.policies == nil || s.attributes == nil || s.abacExec == nil {
		return s.HasPermission(ctx, req.UserID, req.EnvironmentID, req.Permission)
	}
	if s.rolloutV3 != nil && !s.rolloutV3.isEnabled(ctx) {
		return s.HasPermission(ctx, req.UserID, req.EnvironmentID, req.Permission)
	}
	if req.UserID == "" {
		return false, nil
	}

	// Lazy-hydrate attributes. Failures are non-fatal — we evaluate
	// against whatever we have.
	if attrs == nil {
		attrs = &Attributes{}
	}
	if attrs.User == nil {
		if u, err := FetchUserAttributes(ctx, s.db, req.UserID); err == nil {
			attrs.User = u
		}
	}
	if attrs.Env == nil && req.EnvironmentID != "" {
		attrs.Env, attrs.envUnresolved = s.envAttributes(ctx, req.EnvironmentID)
	}
	if attrs.Resource == nil && req.ResourceType != "" && req.ResourceID != "" {
		if r := s.attributes.Resolve(ctx, req); r != nil {
			attrs.Resource = r
		}
	}

	policies, err := s.policies.LoadActiveForPermission(ctx, string(req.Permission))
	if err != nil {
		// DB read failed — never let ABAC block traffic; fall through
		// to the role-based check.
		return s.HasPermission(ctx, req.UserID, req.EnvironmentID, req.Permission)
	}

	// A deny records itself inside evalPolicies when record is set; any other
	// effect allows, as the "allow" branch always did.
	if p := s.evalPolicies(ctx, policies, req, attrs, record); p != nil {
		return p.Effect != "deny", nil
	}

	// No policy matched — fall through to the role-based check.
	return s.HasPermission(ctx, req.UserID, req.EnvironmentID, req.Permission)
}

// PolicyDecision evaluates only the ABAC policies for req. matched is false when no
// enabled policy applies, and the caller then keeps its role-based answer unchanged.
func (s *Service) PolicyDecision(ctx context.Context, req AuthzRequest) (matched, allow bool) {
	return s.policyDecision(ctx, req, true)
}

// policyDecision is PolicyDecision with the audit side effects under record, so
// Explain can replay the route gate's policy answer without writing denies.
func (s *Service) policyDecision(ctx context.Context, req AuthzRequest, record bool) (matched, allow bool) {
	if s == nil || s.policies == nil || s.attributes == nil || s.abacExec == nil || !s.abacEnabled(ctx) || req.UserID == "" {
		return false, false
	}
	policies, err := s.policies.LoadActiveForPermission(ctx, string(req.Permission))
	if err != nil || len(policies) == 0 {
		return false, false
	}
	attrs := s.decisionAttributes(ctx, req)
	p := s.evalPolicies(ctx, policies, req, attrs, record)
	if p == nil {
		return false, false
	}
	return true, p.Effect != "deny"
}

// routeOverrideDenied reports whether a live per-user deny override refuses perm
// for this request. Only deny rows count: a grant override never opens a route, and
// an open break-glass session sets the deny aside (audited, see overrideDeniedFor).
// The request facts are built as ExplicitlyDenied builds them. stackName is empty
// for gates that are not stack-scoped; the system users bypass, as everywhere.
func (s *Service) routeOverrideDenied(r *http.Request, userID, envID, stackName string, perm Permission) (bool, error) {
	resType, resID := ResourceFromRoute(r)
	return s.overrideDeniedFor(r.Context(), r, AuthzRequest{
		UserID: userID, Permission: perm, EnvironmentID: envID, StackName: stackName,
		ResourceType: resType, ResourceID: resID, Request: RequestFromHTTP(r),
		APIKey: APIKeyFromContext(r.Context()),
	}, true)
}

// overrideDenied is the deny lookup behind the handler helpers, which hold only a
// context: overrideDeniedFor with no request, recording a deny break-glass sets aside.
func (s *Service) overrideDenied(ctx context.Context, req AuthzRequest) (bool, error) {
	return s.overrideDeniedFor(ctx, nil, req, true)
}

// HasPermissionUnlessDenied is HasPermission for a handler or service that decides on a
// user's request: a live per-user deny override refuses, a grant override never opens
// anything. HasPermission alone reads roles, groups and elevations only, so a caller
// that needs a deny to hold uses this, or AllowedOn when it has the request.
func (s *Service) HasPermissionUnlessDenied(ctx context.Context, userID, envID string, perm Permission) (bool, error) {
	denied, err := s.overrideDenied(ctx, AuthzRequest{
		UserID: userID, Permission: perm, EnvironmentID: envID, APIKey: APIKeyFromContext(ctx),
	})
	if err != nil || denied {
		return false, err
	}
	return s.HasPermission(ctx, userID, envID, perm)
}

// HasAnyPermissionUnlessDenied is HasPermissionUnlessDenied for a check that any one of
// perms satisfies: a live per-user deny on any listed key refuses outright, even when
// another listed key is held, so a deny closes the whole check, as it does an any-of gate.
func (s *Service) HasAnyPermissionUnlessDenied(ctx context.Context, userID, envID string, perms ...Permission) (bool, error) {
	for _, perm := range perms {
		denied, err := s.overrideDenied(ctx, AuthzRequest{
			UserID: userID, Permission: perm, EnvironmentID: envID, APIKey: APIKeyFromContext(ctx),
		})
		if err != nil || denied {
			return false, err
		}
	}
	for _, perm := range perms {
		allowed, err := s.HasPermission(ctx, userID, envID, perm)
		if err != nil || allowed {
			return allowed, err
		}
	}
	return false, nil
}

// anyOfRouteDenied returns the first of perms that a live per-user deny refuses on this
// request, or "" when none is. An any-of gate refuses on any hit: a deny closes the gate.
func (s *Service) anyOfRouteDenied(r *http.Request, userID, envID string, perms []Permission) (Permission, error) {
	for _, perm := range perms {
		denied, err := s.routeOverrideDenied(r, userID, envID, "", perm)
		if err != nil {
			return "", err
		}
		if denied {
			return perm, nil
		}
	}
	return "", nil
}

// HasStackPermissionUnlessDenied is HasPermissionUnlessDenied for one stack, so a deny
// written for that stack (by name or as the stack resource, as a stack route reads it), for its
// environment or for everything refuses.
func (s *Service) HasStackPermissionUnlessDenied(ctx context.Context, userID, envID, stackName string, perm Permission) (bool, error) {
	denied, err := s.overrideDenied(ctx, AuthzRequest{
		UserID: userID, Permission: perm, EnvironmentID: envID, StackName: stackName,
		ResourceType: "stack", ResourceID: stackName, APIKey: APIKeyFromContext(ctx),
	})
	if err != nil || denied {
		return false, err
	}
	return s.HasStackPermission(ctx, userID, envID, stackName, perm)
}

// RouteDenied reports whether a live per-user deny override refuses perm on this request, for
// a gate outside this package (plugin routes) that decides with its own policy lookup. The
// system principals are never denied.
func (s *Service) RouteDenied(r *http.Request, userID, envID, perm string) (bool, error) {
	return s.routeOverrideDenied(r, userID, envID, "", Permission(perm))
}

// DenyAware adapts the service to the narrow HasPermission interfaces that modules take
// (Authorizer, PermissionChecker), so a module wired with it decides on a user's request
// with per-user deny overrides honoured and needs no change beyond its wiring.
type DenyAware struct{ svc *Service }

// DenyAware returns the adapter for s.
func (s *Service) DenyAware() DenyAware { return DenyAware{svc: s} }

// HasPermission is Service.HasPermissionUnlessDenied.
func (d DenyAware) HasPermission(ctx context.Context, userID, envID string, perm Permission) (bool, error) {
	return d.svc.HasPermissionUnlessDenied(ctx, userID, envID, perm)
}

// HasStackPermission is Service.HasStackPermissionUnlessDenied.
func (d DenyAware) HasStackPermission(ctx context.Context, userID, envID, stackName string, perm Permission) (bool, error) {
	return d.svc.HasStackPermissionUnlessDenied(ctx, userID, envID, stackName, perm)
}

// decideRoute is the route gate: a per-user deny override refuses first, then a
// matching policy decides, otherwise the role-based answer stands exactly as it
// did before policies were consulted here.
func (s *Service) decideRoute(r *http.Request, userID, envID string, perm Permission) (bool, error) {
	if denied, err := s.routeOverrideDenied(r, userID, envID, "", perm); err != nil || denied {
		return false, err
	}
	return s.decideRouteGrant(r, userID, envID, perm)
}

// decideRouteGrant is decideRoute after the deny check: a matching policy decides,
// otherwise roles do. An any-of gate calls it once it has checked every key's deny.
func (s *Service) decideRouteGrant(r *http.Request, userID, envID string, perm Permission) (bool, error) {
	if s.abacEnabled(r.Context()) {
		resType, resID := ResourceFromRoute(r)
		matched, allow := s.PolicyDecision(r.Context(), AuthzRequest{
			UserID: userID, Permission: perm, EnvironmentID: envID,
			ResourceType: resType, ResourceID: resID, Request: RequestFromHTTP(r),
			APIKey: APIKeyFromContext(r.Context()),
		})
		if matched {
			return allow, nil
		}
	}
	return s.HasPermission(r.Context(), userID, envID, perm)
}

// RequestFromHTTP captures the request facts a policy may read.
func RequestFromHTTP(r *http.Request) *RequestAttributes {
	method := r.Method
	return &RequestAttributes{
		Method:   method,
		Path:     r.URL.Path,
		IP:       httpx.ClientIP(r),
		APIKey:   APIKeyFromContext(r.Context()) != nil,
		ReadOnly: method == http.MethodGet || method == http.MethodHead || method == http.MethodOptions,
	}
}
