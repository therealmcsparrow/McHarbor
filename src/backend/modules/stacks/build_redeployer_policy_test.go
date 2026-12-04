// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package stacks

import (
	"context"
	"path/filepath"
	"testing"

	stacksc "github.com/therealmcsparrow/mcharbor/core/contracts/stacks"
	coredb "github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
)

// TestBuildRedeployerRecheckHonoursPolicies: the creator re-check a build makes before a
// redeploy is unattended, so a deny policy binds it and one reading request.* fails closed,
// while a stack-scoped role still grants exactly as it did.
func TestBuildRedeployerRecheckHonoursPolicies(t *testing.T) {
	database, err := coredb.OpenSQLite(filepath.Join(t.TempDir(), "redeploy-abac.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := database.Close(); err != nil {
			t.Logf("closing database: %v", err)
		}
	})
	if err := coredb.Migrate(database, coredb.DriverSQLite); err != nil {
		t.Fatal(err)
	}
	if err := rbac.UpsertCatalog(database); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO users (id, username, password_hash) VALUES ('u-live', 'live', 'x')`,
		`INSERT INTO environments (id, name) VALUES ('env-a', 'a')`,
		`INSERT INTO roles (id, name, permissions) VALUES ('r_stack', 'r_stack', '["stacks.manage"]')`,
		`INSERT INTO user_roles (id, user_id, role_id, environment_id, stack_name) VALUES ('ur1', 'u-live', 'r_stack', 'env-a', 'web')`,
		`UPDATE settings SET value = 'true' WHERE key = 'rbac_v3_enabled'`,
	} {
		if _, err := database.Exec(q); err != nil {
			t.Fatalf("seed %q: %v", q, err)
		}
	}
	svc := rbac.NewService(database)
	policies := rbac.NewPolicyService(database)
	svc.SetPolicyService(policies)
	svc.SetAttributeBundle(rbac.NewAttributeBundle(nil, nil))
	svc.SetExecutor(rbac.NewABACExecutor(nil))
	svc.SetRolloutV3(rbac.NewRolloutV3(database))
	r := NewBuildRedeployer(database, nil, svc)
	ctx := context.Background()
	web := stacksc.Ref{EnvironmentID: "env-a", Name: "web"}

	if ok, err := r.CanRedeploy(ctx, "u-live", web); !ok || err != nil {
		t.Fatalf("a stack-scoped stacks.manage must still grant: ok %v err %v", ok, err)
	}
	if ok, err := r.CanRedeploy(ctx, "u-live", stacksc.Ref{EnvironmentID: "env-a", Name: "api"}); ok || err != nil {
		t.Fatalf("another stack: ok %v err %v, want false", ok, err)
	}
	for _, expr := range []string{`user.username == "live"`, `request.ip == "203.0.113.9"`} {
		p, err := policies.Create(ctx, rbac.CreateInput{Name: "deny", Effect: "deny", Expression: expr, Priority: 1,
			Enabled: true, Permissions: []string{"stacks.manage"}, CreatedBy: "u-live"})
		if err != nil {
			t.Fatal(err)
		}
		if ok, err := r.CanRedeploy(ctx, "u-live", web); ok || err != nil {
			t.Fatalf("deny %q: ok %v err %v, want refused", expr, ok, err)
		}
		if err := policies.Delete(ctx, p.ID, "u-live"); err != nil {
			t.Fatal(err)
		}
	}
}
