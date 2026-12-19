// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package ai_tools

import (
	"context"
	"database/sql"
	"encoding/json"
	"path/filepath"
	"testing"

	coredb "github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/internal/closeutil"
)

// denyFixture installs tool deps over a migrated database with user "op" holding the
// users.* and containers.manage keys, and returns a func that writes a deny override.
func denyFixture(t *testing.T) (deny func(perm string)) {
	t.Helper()
	database, err := coredb.OpenSQLite(filepath.Join(t.TempDir(), "tools-deny.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { closeutil.Report(database.Close(), "database") })
	if err := coredb.Migrate(database, coredb.DriverSQLite); err != nil {
		t.Fatal(err)
	}
	if err := rbac.UpsertCatalog(database); err != nil {
		t.Fatal(err)
	}
	exec(t, database, `INSERT INTO users (id, username, password_hash) VALUES ('op', 'op', 'x')`)
	exec(t, database, `INSERT INTO roles (id, name, permissions) VALUES ('r', 'r', '["users.view","users.manage","containers.manage"]')`)
	exec(t, database, `INSERT INTO user_roles (id, user_id, role_id, environment_id) VALUES ('ur', 'op', 'r', NULL)`)
	prev := GetDeps()
	SetDeps(&Deps{DB: database, RBAC: rbac.NewService(database), UserList: fakeUsers{}})
	t.Cleanup(func() { SetDeps(prev) })
	n := 0
	return func(perm string) {
		n++
		exec(t, database, `INSERT INTO user_permissions (id, user_id, permission_key, effect, granted_by) VALUES (?, 'op', ?, 'deny', 'admin')`, string(rune('a'+n)), perm)
	}
}

func exec(t *testing.T, database *sql.DB, q string, args ...any) {
	t.Helper()
	if _, err := database.Exec(q, args...); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
}

type fakeUsers struct{}

func (fakeUsers) List(context.Context) ([]map[string]any, error) {
	return []map[string]any{{"username": "op", "email": "op@example.test", "lastLoginAt": "2026-12-01"}}, nil
}

// TestToolPermissionChecksHonourPerUserDenies: the assistant's tool gate and its dynamic
// plugin-permission check decide on a user's request, so a deny override must refuse them.
func TestToolPermissionChecksHonourPerUserDenies(t *testing.T) {
	deny := denyFixture(t)
	ctx := context.Background()
	tool := &Tool{Name: "container.restart", Required: []rbac.Permission{rbac.PermContainersManage}}

	if err := tool.Authorize(ctx, depsAuthorizer{}, "op", "envA"); err != nil {
		t.Fatalf("Authorize before any deny: %v", err)
	}
	if err := requireDynamicPermission(ctx, "op", "envA", "containers.manage"); err != nil {
		t.Fatalf("requireDynamicPermission before any deny: %v", err)
	}
	deny("containers.manage")
	if err := tool.Authorize(ctx, depsAuthorizer{}, "op", "envA"); err == nil || err.Code != ErrForbidden {
		t.Fatalf("Authorize with a deny on containers.manage: %v, want ErrForbidden", err)
	}
	if err := requireDynamicPermission(ctx, "op", "envA", "containers.manage"); err == nil {
		t.Fatal("requireDynamicPermission with a deny: want an error")
	}
}

// TestUsersListRedactionHonoursADenyOnUsersManage: the email and last login are shown only to a
// requester holding users.manage, so a deny on it must redact them.
func TestUsersListRedactionHonoursADenyOnUsersManage(t *testing.T) {
	deny := denyFixture(t)
	tool, ok := Get("users.list")
	if !ok {
		t.Fatal("users.list is not registered")
	}
	call := func() map[string]any {
		out, err := tool.Handler(context.Background(), Scope{UserID: "op", EnvID: "envA"}, json.RawMessage(`{}`))
		if err != nil {
			t.Fatal(err)
		}
		items := out.(map[string]any)["items"].([]map[string]any)
		return items[0]
	}
	if _, has := call()["email"]; !has {
		t.Fatal("a users.manage holder did not get the email")
	}
	deny("users.manage")
	if _, has := call()["email"]; has {
		t.Fatal("a user denied users.manage still got the email")
	}
}
