// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package rbac

import "context"

// HasPermissionUnattended is the check for background work that acts as a user (a scheduled
// drain, a build's registry logins, a push delivery): a live per-user deny refuses, and no
// break-glass session sets it aside, because there is no session behind the work.
func (s *Service) HasPermissionUnattended(ctx context.Context, userID, envID string, perm Permission) (bool, error) {
	denied, err := s.overrideDenied(ctx, AuthzRequest{
		UserID: userID, Permission: perm, EnvironmentID: envID, Unattended: true,
	})
	if err != nil || denied {
		return false, err
	}
	return s.HasPermission(ctx, userID, envID, perm)
}

// HasStackPermissionUnattended is HasPermissionUnattended for one stack: a deny written for that
// stack (by name or as the stack resource), for its environment or for everything refuses.
func (s *Service) HasStackPermissionUnattended(ctx context.Context, userID, envID, stackName string, perm Permission) (bool, error) {
	denied, err := s.overrideDenied(ctx, AuthzRequest{
		UserID: userID, Permission: perm, EnvironmentID: envID, StackName: stackName,
		ResourceType: "stack", ResourceID: stackName, Unattended: true,
	})
	if err != nil || denied {
		return false, err
	}
	return s.HasStackPermission(ctx, userID, envID, stackName, perm)
}

// UnattendedChecker adapts the service to the narrow HasPermission interfaces modules take, for
// a check made by background work on a user's behalf; DenyAware is its request-time sibling.
type UnattendedChecker struct{ svc *Service }

// UnattendedChecker returns the background-work adapter for s.
func (s *Service) UnattendedChecker() UnattendedChecker { return UnattendedChecker{svc: s} }

// HasPermission is Service.HasPermissionUnattended.
func (u UnattendedChecker) HasPermission(ctx context.Context, userID, envID string, perm Permission) (bool, error) {
	return u.svc.HasPermissionUnattended(ctx, userID, envID, perm)
}

// HasStackPermission is Service.HasStackPermissionUnattended.
func (u UnattendedChecker) HasStackPermission(ctx context.Context, userID, envID, stackName string, perm Permission) (bool, error) {
	return u.svc.HasStackPermissionUnattended(ctx, userID, envID, stackName, perm)
}
