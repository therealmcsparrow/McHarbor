// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package rbac

import "net/http"

// RouteDecision answers exactly what RequirePermission would for r, so a
// middleware ahead of the route (the approval gate) queues only callers the route
// itself would let through.
func (s *Service) RouteDecision(r *http.Request, userID, envID string, perm Permission) (bool, error) {
	return s.decideRoute(r, userID, envID, perm)
}

// RouteDecisionAny answers exactly what RequireAnyPermission would for r: a live per-user
// deny on any of perms refuses, otherwise one key the route gate allows is enough.
func (s *Service) RouteDecisionAny(r *http.Request, userID, envID string, perms ...Permission) (bool, error) {
	if denied, err := s.anyOfRouteDenied(r, userID, envID, perms); err != nil || denied != "" {
		return false, err
	}
	for _, perm := range perms {
		if ok, err := s.decideRouteGrant(r, userID, envID, perm); err != nil || ok {
			return ok, err
		}
	}
	return false, nil
}

// StackRouteDecision answers exactly what RequireStackPermission would for r: a per-user deny
// written for the stack, its environment or the resource the route names refuses, then the
// stack-scoped role answer decides.
func (s *Service) StackRouteDecision(r *http.Request, userID, envID, stackName string, perm Permission) (bool, error) {
	return s.stackAllowed(r, userID, envID, stackName, perm)
}
