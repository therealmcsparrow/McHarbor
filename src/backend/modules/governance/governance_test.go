// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package governance

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"github.com/therealmcsparrow/mcharbor/core/apispec"
	"github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
)

func openDB(t *testing.T) *sql.DB {
	t.Helper()
	database, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "g.db")+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := database.Close(); err != nil {
			t.Errorf("closing the test database: %v", err)
		}
	})
	if err := db.Migrate(database, db.DriverSQLite); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO users (id, username, password_hash) VALUES ('dev', 'dev', 'x')`,
		`INSERT INTO environments (id, name) VALUES ('env-1', 'prod')`,
		`INSERT INTO roles (id, name, description, permissions, created_at, updated_at) VALUES ('r_stack', 'Stack deleter', '', '["stacks.delete"]', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`,
		`INSERT INTO user_roles (id, user_id, role_id, environment_id, stack_name, created_at, updated_at) VALUES ('ur', 'dev', 'r_stack', 'env-1', 'web', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`,
	} {
		if _, err := database.Exec(q); err != nil {
			t.Fatalf("seed %s: %v", q, err)
		}
	}
	return database
}

func routes() []apispec.Operation {
	return []apispec.Operation{
		{Method: "DELETE", Path: "/api/stacks/{name}/", Perms: []rbac.PermRequirement{{Keys: []rbac.Permission{rbac.PermStacksDelete}, Scope: rbac.ScopeStack}}},
		{Method: "POST", Path: "/api/stacks/adopt", Perms: []rbac.PermRequirement{{Keys: []rbac.Permission{rbac.PermStacksManage}, Scope: rbac.ScopeEnvironment}}},
		{Method: "POST", Path: "/api/stacks/{name}", Perms: []rbac.PermRequirement{{Keys: []rbac.Permission{rbac.PermStacksDelete}, Scope: rbac.ScopeStack}}},
	}
}

// TestSimulateReadsTheRouteGateAndTheRealDecision covers the stack-scoped case
// the simulator exists for: a grant on one stack allows that stack only.
func TestSimulateReadsTheRouteGateAndTheRealDecision(t *testing.T) {
	database := openDB(t)
	svc := NewService(database, rbac.NewService(database), routes)
	ctx := context.Background()

	got, err := svc.Simulate(ctx, SimulateInput{UserID: "dev", EnvironmentID: "env-1", Method: "DELETE", Path: "/api/stacks/web"})
	if err != nil {
		t.Fatal(err)
	}
	if !got.Allowed || got.Route != "/api/stacks/{name}/" || len(got.Gates) != 1 || got.Gates[0].Decisions[0].Reasons[0].ID != "r_stack" {
		t.Fatalf("stack web: %+v", got)
	}
	other, err := svc.Simulate(ctx, SimulateInput{UserID: "dev", EnvironmentID: "env-1", Method: "DELETE", Path: "/api/stacks/db"})
	if err != nil || other.Allowed {
		t.Fatalf("a grant on one stack must not reach another: %+v %v", other, err)
	}
	adopt, err := svc.Simulate(ctx, SimulateInput{UserID: "dev", EnvironmentID: "env-1", Method: "POST", Path: "/api/stacks/adopt"})
	if err != nil || adopt.Route != "/api/stacks/adopt" {
		t.Fatalf("a static segment must beat a parameter: %+v %v", adopt, err)
	}
	perm, err := svc.Simulate(ctx, SimulateInput{UserID: "dev", EnvironmentID: "env-1", Permission: "stacks.delete"})
	if err != nil || perm.Allowed {
		t.Fatalf("a stack-scoped grant is not an environment grant: %+v %v", perm, err)
	}
	if _, err := svc.Simulate(ctx, SimulateInput{UserID: "dev", Method: "GET", Path: "/api/nowhere"}); !errors.Is(err, ErrRouteNotFound) {
		t.Fatalf("unknown route: %v", err)
	}
	if _, err := svc.Simulate(ctx, SimulateInput{UserID: "dev"}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("empty simulation: %v", err)
	}
}

func TestConflictsReadsRolesAndPolicies(t *testing.T) {
	database := openDB(t)
	svc := NewService(database, rbac.NewService(database), routes)
	out, err := svc.Conflicts(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, w := range out {
		if w.SubjectID == "role_admin" && w.Kind == rbac.ConflictWildcardGrant && w.Severity == "info" {
			found = true
		}
	}
	if !found {
		t.Fatalf("the built-in admin wildcard should be reported as info: %+v", out)
	}
}

// TestSimulateAnyOfGateClosedByADenyOnAnyListedKey: the simulator answers an any-of
// route the way the live gate does: a deny on one listed key refuses although another
// listed key is held, and an open break-glass session sets that deny aside.
func TestSimulateAnyOfGateClosedByADenyOnAnyListedKey(t *testing.T) {
	database := openDB(t)
	for _, q := range []string{
		`INSERT INTO roles (id, name, description, permissions, created_at, updated_at) VALUES ('r_f16_view', 'F16 container reader', '', '["containers.view","containers.manage"]', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`,
		`INSERT INTO user_roles (id, user_id, role_id, environment_id, created_at, updated_at) VALUES ('ur-v', 'dev', 'r_f16_view', 'env-1', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`,
	} {
		if _, err := database.Exec(q); err != nil {
			t.Fatalf("seed %s: %v", q, err)
		}
	}
	anyRoute := func() []apispec.Operation {
		return []apispec.Operation{{Method: "GET", Path: "/api/containers/list", Perms: []rbac.PermRequirement{{
			Keys: []rbac.Permission{rbac.PermContainersManage, rbac.PermContainersView}, Scope: rbac.ScopeEnvironment, Any: true}}}}
	}
	svc := NewService(database, rbac.NewService(database), anyRoute)
	simulate := func() bool {
		t.Helper()
		got, err := svc.Simulate(context.Background(), SimulateInput{UserID: "dev", EnvironmentID: "env-1", Method: "GET", Path: "/api/containers/list"})
		if err != nil {
			t.Fatal(err)
		}
		return got.Allowed
	}
	if !simulate() {
		t.Fatal("both keys held, no deny: want allowed")
	}
	if _, err := database.Exec(`INSERT INTO user_permissions (id, user_id, permission_key, effect, granted_by) VALUES ('d1', 'dev', 'containers.manage', 'deny', 'dev')`); err != nil {
		t.Fatal(err)
	}
	if simulate() {
		t.Fatal("a deny on containers.manage must close the any-of gate although containers.view is held")
	}
	if _, err := database.Exec(`INSERT INTO break_glass_sessions (id, user_id, reason, started_at, expires_at) VALUES ('bg', 'dev', 'outage', ?, ?)`,
		time.Now().UTC().Format(time.RFC3339), time.Now().Add(time.Hour).UTC().Format(time.RFC3339)); err != nil {
		t.Fatal(err)
	}
	if !simulate() {
		t.Fatal("break-glass sets the deny aside")
	}
}
