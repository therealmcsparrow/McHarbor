// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package rbac

import "context"

// VisibleStackNames returns the names among names that userID may see in envID with perm: all of
// them under an environment-wide grant, else those a stack-scoped grant names, less any a live deny
// refuses. A list and a count built on it always agree. The built-in system user sees everything.
func (s *Service) VisibleStackNames(ctx context.Context, userID, envID string, perm Permission, names []string) ([]string, error) {
	if s == nil || userID == "system" || len(names) == 0 {
		return names, nil
	}
	all, err := s.HasPermission(ctx, userID, envID, perm)
	if err != nil {
		return nil, err
	}
	granted := map[string]bool{}
	if !all {
		allowed, err := s.AllowedStackNames(ctx, userID, envID, perm)
		if err != nil {
			return nil, err
		}
		for _, n := range allowed {
			granted[n] = true
		}
	}
	denied, err := s.DeniedStackNames(ctx, userID, envID, perm, names)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(names))
	for _, n := range names {
		if (all || granted[n]) && !denied[n] {
			out = append(out, n)
		}
	}
	return out, nil
}
