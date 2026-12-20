// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package rbac

import "net/http"

// ExplicitlyDenied reports whether perm is refused to userID by something an admin wrote
// against that key: a per-user deny override, or a deny policy that matches (policies count
// only while rbac v3 is on). It does not look at roles, so "not granted" is not "denied".
// An open break-glass session sets the per-user deny aside (audited), never a policy deny.
//
// A narrower key that sits under a broader one, such as alerts.acknowledge under alerts.manage,
// asks this about the broader key, so a deny written for it after the narrower key existed
// still holds. Every envID is tried (the gate's ?env= and the one a body names); any hit denies.
func (s *Service) ExplicitlyDenied(r *http.Request, userID string, perm Permission, envIDs ...string) (bool, error) {
	if s == nil || userID == "" || userID == "system" || userID == "__legacy_owner__" {
		return false, nil
	}
	if len(envIDs) == 0 {
		envIDs = []string{""}
	}
	resType, resID := ResourceFromRoute(r)
	seen := make(map[string]bool, len(envIDs))
	for _, envID := range envIDs {
		if seen[envID] {
			continue
		}
		seen[envID] = true
		req := AuthzRequest{
			UserID: userID, Permission: perm, EnvironmentID: envID,
			ResourceType: resType, ResourceID: resID, Request: RequestFromHTTP(r),
			APIKey: APIKeyFromContext(r.Context()),
		}
		if denied, err := s.explicitlyDenied(r, req); err != nil || denied {
			return denied, err
		}
	}
	return false, nil
}

func (s *Service) explicitlyDenied(r *http.Request, req AuthzRequest) (bool, error) {
	denied, err := s.overrideDeniedFor(r.Context(), r, req, true)
	if err != nil || denied {
		return denied, err
	}
	matched, allow := s.PolicyDecision(r.Context(), req)
	return matched && !allow, nil
}
