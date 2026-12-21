// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package rbac

import (
	"context"
	"testing"
	"time"
)

// TestBackgroundChecksHonourADenyBreakGlassCannotSetAside: work that acts as a user with no
// session behind it (a scheduled drain, a build, a push delivery, an unattended Authorize) is
// refused by a live per-user deny, and the user's open break-glass session does not set it aside,
// while the request-time check under that same session does.
func TestBackgroundChecksHonourADenyBreakGlassCannotSetAside(t *testing.T) {
	svc, db := overrideGateFixture(t)
	overrides := captureOverrides(svc)
	ctx := context.Background()
	unattended := svc.UnattendedChecker()

	if ok, err := unattended.HasPermission(ctx, "user-1", "env-1", PermContainersDelete); err != nil || !ok {
		t.Fatalf("before a deny: %v %v, want true", ok, err)
	}
	addOverride(t, db, "o1", PermContainersDelete, "deny", "", "", "")
	openSession(t, db, "bg-1", "user-1", time.Now().Add(30*time.Minute))

	if ok, err := svc.HasPermissionUnlessDenied(ctx, "user-1", "env-1", PermContainersDelete); err != nil || !ok {
		t.Fatalf("request-time check under break-glass: %v %v, want true", ok, err)
	}
	if ok, err := unattended.HasPermission(ctx, "user-1", "env-1", PermContainersDelete); err != nil || ok {
		t.Fatalf("HasPermissionUnattended under the user's break-glass: %v %v, want false", ok, err)
	}
	if ok, err := unattended.HasStackPermission(ctx, "user-1", "env-1", "web", PermContainersDelete); err != nil || ok {
		t.Fatalf("HasStackPermissionUnattended under the user's break-glass: %v %v, want false", ok, err)
	}
	if ok, err := svc.AuthorizeContext(ctx, AuthzRequest{UserID: "user-1", Permission: PermContainersDelete, EnvironmentID: "env-1", Unattended: true}); err != nil || ok {
		t.Fatalf("unattended Authorize under the user's break-glass: %v %v, want false", ok, err)
	}
	if len(*overrides) != 1 {
		t.Fatalf("break-glass overrides recorded: %d, want 1 (the request-time check only)", len(*overrides))
	}
}

// TestStackChecksReadAStackResourceDeny: a deny written for the stack resource (resource_type
// stack, resource_id = its name) is what a stack route reads; the handler and background stack
// checks and the stack list must read it too, and only for that stack.
func TestStackChecksReadAStackResourceDeny(t *testing.T) {
	svc, db := overrideGateFixture(t)
	ctx := context.Background()
	if _, err := db.Exec(`INSERT INTO user_permissions (id, user_id, permission_key, effect, resource_type, resource_id)
		VALUES ('o1', 'user-1', 'containers.delete', 'deny', 'stack', 'web')`); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name  string
		check func(stack string) (bool, error)
	}{
		{"HasStackPermissionUnlessDenied", func(s string) (bool, error) {
			return svc.HasStackPermissionUnlessDenied(ctx, "user-1", "env-1", s, PermContainersDelete)
		}},
		{"HasStackPermissionUnattended", func(s string) (bool, error) {
			return svc.HasStackPermissionUnattended(ctx, "user-1", "env-1", s, PermContainersDelete)
		}},
	} {
		if ok, err := c.check("web"); err != nil || ok {
			t.Fatalf("%s on the denied stack: %v %v, want false", c.name, ok, err)
		}
		if ok, err := c.check("api"); err != nil || !ok {
			t.Fatalf("%s on another stack: %v %v, want true", c.name, ok, err)
		}
	}
	denied, err := svc.DeniedStackNames(ctx, "user-1", "env-1", PermContainersDelete, []string{"web", "api"})
	if err != nil || len(denied) != 1 || !denied["web"] {
		t.Fatalf("DeniedStackNames = %v, %v, want only web", denied, err)
	}
	if denied, err := svc.DeniedStackNames(ctx, "user-1", "env-1", PermContainersView, []string{"web", "api"}); err != nil || len(denied) != 0 {
		t.Fatalf("DeniedStackNames on a key with no deny = %v, %v, want none", denied, err)
	}
}
