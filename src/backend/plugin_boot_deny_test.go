// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"path/filepath"
	"testing"

	coredb "github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/internal/closeutil"
)

// TestPluginHostPermissionChecksHonourPerUserDenies: the checks the plugin runtime and
// PluginPermissionMiddleware ask the host (HasPermission, HasPermissionInContext) must refuse
// a user with a deny override on the key even when a role grants it.
func TestPluginHostPermissionChecksHonourPerUserDenies(t *testing.T) {
	database, err := coredb.OpenSQLite(filepath.Join(t.TempDir(), "boot-deny.db"))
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
	for _, q := range []string{
		`INSERT INTO users (id, username, password_hash) VALUES ('op', 'op', 'x')`,
		`INSERT INTO roles (id, name, permissions) VALUES ('r', 'r', '["*"]')`,
		`INSERT INTO user_roles (id, user_id, role_id, environment_id) VALUES ('ur', 'op', 'r', NULL)`,
	} {
		if _, err := database.Exec(q); err != nil {
			t.Fatalf("seed %q: %v", q, err)
		}
	}
	d := &pluginRouterDeps{rbac: rbac.NewService(database)}
	ctx := context.Background()
	const key = "containers.manage"

	if ok, err := d.HasPermissionInContext(ctx, "op", "", key); err != nil || !ok {
		t.Fatalf("before a deny: ok=%v err=%v, want true", ok, err)
	}
	if _, err := database.Exec(`INSERT INTO user_permissions (id, user_id, permission_key, effect, granted_by) VALUES ('d1', 'op', ?, 'deny', 'admin')`, key); err != nil {
		t.Fatal(err)
	}
	if ok, err := d.HasPermissionInContext(ctx, "op", "", key); err != nil || ok {
		t.Fatalf("HasPermissionInContext with a deny: ok=%v err=%v, want false", ok, err)
	}
	if ok, err := d.HasPermission("op", "", key); err != nil || ok {
		t.Fatalf("HasPermission with a deny: ok=%v err=%v, want false", ok, err)
	}
}
