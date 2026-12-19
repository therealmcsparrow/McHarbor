// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package router

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/auth"
	coredb "github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/internal/closeutil"
)

// TestPluginRouteDeciderHonoursPerUserDenies: a plugin route is gated on the plugin's own key
// like a host route, so a deny override on that key must refuse it, whether or not a role
// grants it and whether or not a policy would allow it. The system principals pass.
func TestPluginRouteDeciderHonoursPerUserDenies(t *testing.T) {
	database, err := coredb.OpenSQLite(filepath.Join(t.TempDir(), "plugin-deny.db"))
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
	svc := rbac.NewService(database)
	decider := RBACPluginDecider{RBAC: svc}
	const perm = "containers.manage"
	decide := func(user string) bool {
		req := httptest.NewRequest(http.MethodPost, "/api/plugins/x/run", nil)
		req = req.WithContext(context.WithValue(req.Context(), auth.UserContextKey, &auth.User{ID: user, Username: user}))
		ok, err := decider.DecidePluginRoute(req, user, "", perm, "/api/plugins/x/run")
		if err != nil {
			t.Fatal(err)
		}
		return ok
	}

	if !decide("op") {
		t.Fatal("before any deny, a role holding the key must pass")
	}
	if _, err := database.Exec(`INSERT INTO user_permissions (id, user_id, permission_key, effect, granted_by) VALUES ('d1', 'op', ?, 'deny', 'admin')`, perm); err != nil {
		t.Fatal(err)
	}
	if decide("op") {
		t.Fatal("a user denied the key still passed the plugin route")
	}
}
