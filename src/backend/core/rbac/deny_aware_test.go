// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package rbac

import (
	"context"
	"testing"
)

// TestHasPermissionIgnoresDenyOverrides records why handlers must not use it for a decision:
// HasPermission reads roles, groups and elevations only, so a deny override changes nothing.
func TestHasPermissionIgnoresDenyOverrides(t *testing.T) {
	svc, db := overrideGateFixture(t)
	addOverride(t, db, "o1", PermContainersDelete, "deny", "", "", "")
	ok, err := svc.HasPermission(context.Background(), "user-1", "env-1", PermContainersDelete)
	if err != nil || !ok {
		t.Fatalf("HasPermission = %v, %v; want true, nil (it does not read overrides)", ok, err)
	}
}

func TestHasPermissionUnlessDenied(t *testing.T) {
	ctx := context.Background()

	t.Run("no override allows", func(t *testing.T) {
		svc, _ := overrideGateFixture(t)
		if ok, err := svc.HasPermissionUnlessDenied(ctx, "user-1", "env-1", PermContainersDelete); err != nil || !ok {
			t.Fatalf("got %v, %v; want true", ok, err)
		}
	})
	t.Run("a live deny refuses", func(t *testing.T) {
		svc, db := overrideGateFixture(t)
		addOverride(t, db, "o1", PermContainersDelete, "deny", "", "", "")
		if ok, err := svc.HasPermissionUnlessDenied(ctx, "user-1", "env-1", PermContainersDelete); err != nil || ok {
			t.Fatalf("got %v, %v; want false", ok, err)
		}
	})
	t.Run("a deny for this environment refuses, for another does not", func(t *testing.T) {
		svc, db := overrideGateFixture(t)
		addOverride(t, db, "o1", PermContainersDelete, "deny", "env-2", "", "")
		if ok, err := svc.HasPermissionUnlessDenied(ctx, "user-1", "env-1", PermContainersDelete); err != nil {
			t.Fatal(err)
		} else if !ok {
			t.Fatal("a deny for env-2 refused env-1")
		}
		if ok, err := svc.HasPermissionUnlessDenied(ctx, "user-1", "env-2", PermContainersDelete); err != nil {
			t.Fatal(err)
		} else if ok {
			t.Fatal("a deny for env-2 did not refuse env-2")
		}
	})
	t.Run("a deny on another key does not refuse", func(t *testing.T) {
		svc, db := overrideGateFixture(t)
		addOverride(t, db, "o1", PermContainersView, "deny", "", "", "")
		if ok, err := svc.HasPermissionUnlessDenied(ctx, "user-1", "env-1", PermContainersDelete); err != nil {
			t.Fatal(err)
		} else if !ok {
			t.Fatal("a deny on containers.view refused containers.delete")
		}
	})
	t.Run("a grant opens nothing", func(t *testing.T) {
		svc, db := overrideGateFixture(t)
		addOverride(t, db, "g1", PermUsersManage, "grant", "", "", "")
		if ok, err := svc.HasPermissionUnlessDenied(ctx, "user-1", "env-1", PermUsersManage); err != nil {
			t.Fatal(err)
		} else if ok {
			t.Fatal("a grant override opened users.manage")
		}
	})
	t.Run("a failed lookup fails closed", func(t *testing.T) {
		svc, db := overrideGateFixture(t)
		if _, err := db.Exec(`DROP TABLE user_permissions`); err != nil {
			t.Fatal(err)
		}
		if ok, err := svc.HasPermissionUnlessDenied(ctx, "user-1", "env-1", PermContainersDelete); err == nil || ok {
			t.Fatalf("got %v, %v; want false and an error", ok, err)
		}
	})
}

// TestDenyAwareAdapterRefusesADeny: the adapter modules are wired with answers like the
// UnlessDenied helpers, for the plain and the stack-scoped question.
func TestDenyAwareAdapterRefusesADeny(t *testing.T) {
	ctx := context.Background()
	svc, db := overrideGateFixture(t)
	checker := svc.DenyAware()
	if ok, err := checker.HasPermission(ctx, "user-1", "env-1", PermContainersDelete); err != nil || !ok {
		t.Fatalf("before a deny: %v, %v; want true", ok, err)
	}
	addOverride(t, db, "o1", PermContainersDelete, "deny", "", "", "")
	if ok, err := checker.HasPermission(ctx, "user-1", "env-1", PermContainersDelete); err != nil || ok {
		t.Fatalf("HasPermission with a deny: %v, %v; want false", ok, err)
	}
	if ok, err := checker.HasStackPermission(ctx, "user-1", "env-1", "web", PermContainersDelete); err != nil || ok {
		t.Fatalf("HasStackPermission with a deny: %v, %v; want false", ok, err)
	}
}

func TestHasStackPermissionUnlessDenied(t *testing.T) {
	ctx := context.Background()
	t.Run("a deny for this stack refuses, for another stack does not", func(t *testing.T) {
		svc, db := overrideGateFixture(t)
		addOverride(t, db, "o1", PermContainersDelete, "deny", "", "web", "")
		if ok, err := svc.HasStackPermissionUnlessDenied(ctx, "user-1", "env-1", "web", PermContainersDelete); err != nil || ok {
			t.Fatalf("web: got %v, %v; want false", ok, err)
		}
		if ok, err := svc.HasStackPermissionUnlessDenied(ctx, "user-1", "env-1", "api", PermContainersDelete); err != nil || !ok {
			t.Fatalf("api: got %v, %v; want true", ok, err)
		}
	})
	t.Run("an unscoped deny refuses every stack", func(t *testing.T) {
		svc, db := overrideGateFixture(t)
		addOverride(t, db, "o1", PermContainersDelete, "deny", "", "", "")
		if ok, err := svc.HasStackPermissionUnlessDenied(ctx, "user-1", "env-1", "web", PermContainersDelete); err != nil {
			t.Fatal(err)
		} else if ok {
			t.Fatal("an unscoped deny did not refuse the stack")
		}
	})
}

// TestDenyAwareHelpersSkipTheSystemPrincipals: a stray deny row against a system principal
// refuses nothing, because the helper has no gate in front of it to let them through.
func TestDenyAwareHelpersSkipTheSystemPrincipals(t *testing.T) {
	svc, db := overrideGateFixture(t)
	for _, id := range []string{"system", "__legacy_owner__"} {
		if _, err := db.Exec(`INSERT INTO user_permissions (id, user_id, permission_key, effect) VALUES (?, ?, 'containers.delete', 'deny')`, "d-"+id, id); err != nil {
			t.Fatal(err)
		}
		denied, err := svc.overrideDenied(context.Background(), AuthzRequest{UserID: id, Permission: PermContainersDelete})
		if err != nil || denied {
			t.Fatalf("%s: denied=%v err=%v, want not denied", id, denied, err)
		}
	}
}
