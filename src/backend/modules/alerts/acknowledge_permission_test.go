// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package alerts

import (
	"context"
	"database/sql"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	coredb "github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

const (
	ackMigrationFile = "migrations/001_alerts_acknowledge.sql"
	ackBody          = `{"environmentId":"e1","subjectId":"c1"}`
)

func migratedAlertsDB(t *testing.T) *sql.DB {
	t.Helper()
	database, err := coredb.OpenSQLite(filepath.Join(t.TempDir(), "alerts-ack.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := database.Close(); err != nil {
			t.Log(err)
		}
	})
	if err := coredb.Migrate(database, coredb.DriverSQLite); err != nil {
		t.Fatal(err)
	}
	// The server upserts the catalog after migrations; the route gates read it, so do the same.
	if err := rbac.UpsertCatalog(database); err != nil {
		t.Fatal(err)
	}
	return database
}

func mustExec(t *testing.T, database *sql.DB, q string, args ...any) {
	t.Helper()
	if _, err := database.Exec(q, args...); err != nil {
		t.Fatalf("exec %q: %v", q, err)
	}
}

type ackFixture struct {
	router http.Handler
	db     *sql.DB
	rbac   *rbac.Service
}

func newAckFixture(t *testing.T) *ackFixture {
	t.Helper()
	database := migratedAlertsDB(t)
	mustExec(t, database, `INSERT INTO roles (id, name, permissions) VALUES ('ack-only', 'ack-only', '["alerts.view","alerts.acknowledge"]')`)
	mustExec(t, database, `INSERT INTO roles (id, name, permissions) VALUES ('manager', 'manager', '["alerts.view","alerts.manage"]')`)
	mustExec(t, database, `INSERT INTO roles (id, name, permissions) VALUES ('viewer', 'viewer', '["alerts.view"]')`)
	for _, u := range []struct{ id, role string }{{"acker", "ack-only"}, {"mgr", "manager"}, {"viewer", "viewer"}} {
		mustExec(t, database, `INSERT INTO users (id, username, password_hash) VALUES (?, ?, 'x')`, u.id, u.id)
		mustExec(t, database, `INSERT INTO user_roles (id, user_id, role_id, environment_id) VALUES (?, ?, ?, NULL)`, "ur-"+u.id, u.id, u.role)
	}
	mustExec(t, database, `INSERT INTO alert_states (state_key, alert_id, active, last_seen) VALUES (?, 'a1', 1, 'now')`, stateKey("a1", "e1", "c1"))

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	app := &router.AppDeps{DB: database, Logger: logger, RBACService: rbac.NewService(database), AuditLog: audit.NewLogger(database, "")}
	Mount(app, nil)
	root := chi.NewRouter()
	root.Route("/api", func(r chi.Router) { app.MountProtectedRoutes(r) })
	return &ackFixture{router: root, db: database, rbac: app.RBACService}
}

// enableABAC turns policy evaluation on, as an admin who opted into rbac v3 has it.
func (f *ackFixture) enableABAC(t *testing.T) {
	t.Helper()
	mustExec(t, f.db, `UPDATE settings SET value = 'true' WHERE key = 'rbac_v3_enabled'`)
	f.rbac.SetPolicyService(rbac.NewPolicyService(f.db))
	f.rbac.SetAttributeBundle(rbac.NewAttributeBundle(nil, nil))
	f.rbac.SetExecutor(rbac.NewABACExecutor(nil))
	f.rbac.SetRolloutV3(rbac.NewRolloutV3(f.db))
}

func (f *ackFixture) call(user, method, target, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, "/api/alerts"+target, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req = req.WithContext(context.WithValue(req.Context(), auth.UserContextKey, &auth.User{ID: user, Username: user}))
	rec := httptest.NewRecorder()
	f.router.ServeHTTP(rec, req)
	return rec
}

func TestAckWithOnlyAcknowledge(t *testing.T) {
	f := newAckFixture(t)

	if rec := f.call("acker", http.MethodPost, "/a1/acknowledge", ackBody); rec.Code != http.StatusOK {
		t.Fatalf("alerts.view + alerts.acknowledge on ack: HTTP %d %s, want 200", rec.Code, rec.Body)
	}
	if rec := f.call("acker", http.MethodPost, "/", `{}`); rec.Code != http.StatusForbidden {
		t.Errorf("alerts.acknowledge must not create a rule: HTTP %d, want 403", rec.Code)
	}
	if rec := f.call("acker", http.MethodPost, "/a1/test", `{}`); rec.Code != http.StatusForbidden {
		t.Errorf("alerts.acknowledge must not test-fire a rule: HTTP %d, want 403", rec.Code)
	}
	if rec := f.call("viewer", http.MethodPost, "/a1/acknowledge", ackBody); rec.Code != http.StatusForbidden {
		t.Errorf("alerts.view alone must not acknowledge: HTTP %d, want 403", rec.Code)
	}
}

func TestAckWithManageStillWorks(t *testing.T) {
	f := newAckFixture(t)

	if rec := f.call("mgr", http.MethodPost, "/a1/acknowledge", ackBody); rec.Code != http.StatusOK {
		t.Fatalf("alerts.manage on ack: HTTP %d %s, want 200", rec.Code, rec.Body)
	}
	if rec := f.call("mgr", http.MethodPost, "/", `{}`); rec.Code == http.StatusForbidden {
		t.Errorf("alerts.manage must still reach rule create: HTTP %d", rec.Code)
	}
}

// A deny policy binds to one permission key, and the ack route checks alerts.acknowledge first, so
// a policy written for alerts.manage must follow the grant to the new key or it stops covering acks.
func TestMigrationCopiesManagePolicyBindingsToAcknowledge(t *testing.T) {
	f := newAckFixture(t)
	f.enableABAC(t)
	sqlText, err := os.ReadFile(ackMigrationFile)
	if err != nil {
		t.Fatalf("the module migration is missing: %v", err)
	}

	mustExec(t, f.db, `INSERT INTO rbac_policies (id, name, description, effect, resource_type, expression, priority, enabled, created_by)
		VALUES ('deny-manage', 'deny-manage', '', 'deny', '', 'true', 10, 1, 'mgr')`)
	mustExec(t, f.db, `INSERT INTO rbac_policy_bindings (id, policy_id, permission_key) VALUES ('b-manage', 'deny-manage', 'alerts.manage')`)
	mustExec(t, f.db, `INSERT INTO rbac_policy_bindings (id, policy_id, permission_key) VALUES ('b-view', 'deny-manage', 'alerts.view')`)
	mustExec(t, f.db, `INSERT INTO rbac_policies (id, name, description, effect, resource_type, expression, priority, enabled, created_by)
		VALUES ('off-manage', 'off-manage', '', 'deny', '', 'true', 20, 0, 'mgr')`)
	mustExec(t, f.db, `INSERT INTO rbac_policy_bindings (id, policy_id, permission_key) VALUES ('b-off', 'off-manage', 'alerts.manage')`)

	if rec := f.call("mgr", http.MethodPost, "/", `{}`); rec.Code != http.StatusForbidden {
		t.Fatalf("the deny policy is not live on alerts.manage: HTTP %d, want 403", rec.Code)
	}

	// Twice: a module migration must be safe to replay.
	mustExec(t, f.db, string(sqlText))
	mustExec(t, f.db, string(sqlText))

	if rec := f.call("mgr", http.MethodPost, "/a1/acknowledge", ackBody); rec.Code != http.StatusForbidden {
		t.Fatalf("manager denied by a policy on alerts.manage still acknowledged: HTTP %d %s, want 403", rec.Code, rec.Body)
	}
	bound := func(policy string) int {
		t.Helper()
		var n int
		if err := f.db.QueryRow(`SELECT COUNT(*) FROM rbac_policy_bindings WHERE policy_id = ? AND permission_key = 'alerts.acknowledge'`, policy).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if n := bound("deny-manage"); n != 1 {
		t.Errorf("deny-manage bound to alerts.acknowledge %d times after a replay, want 1", n)
	}
	if n := bound("off-manage"); n != 1 {
		t.Errorf("a disabled policy keeps its binding when it is switched on later: bound %d times, want 1", n)
	}
	var views int
	if err := f.db.QueryRow(`SELECT COUNT(*) FROM rbac_policy_bindings WHERE permission_key = 'alerts.view'`).Scan(&views); err != nil || views != 1 {
		t.Errorf("alerts.view bindings = %d (%v), want the one that was seeded and no copy", views, err)
	}
}

// ackAs posts an acknowledge for the fixture alert as user, with the request environment in the query.
func (f *ackFixture) ackAs(user, env string) *httptest.ResponseRecorder {
	target := "/a1/acknowledge"
	if env != "" {
		target += "?env=" + env
	}
	return f.call(user, http.MethodPost, target, ackBody)
}

// Policies written after the upgrade are never copied by the migration, so the ack route has to
// honour a deny on alerts.manage by itself: whoever may not manage alerts may not acknowledge them.
func TestLaterDenyPolicyOnManageBlocksAck(t *testing.T) {
	f := newAckFixture(t)
	f.enableABAC(t)
	// Ack-only users are denied too: the safer reading of a deny on the broader key.
	for _, user := range []string{"mgr", "acker"} {
		if rec := f.ackAs(user, ""); rec.Code != http.StatusOK {
			t.Fatalf("%s before any policy: HTTP %d %s, want 200", user, rec.Code, rec.Body)
		}
	}

	mustExec(t, f.db, `INSERT INTO rbac_policies (id, name, description, effect, resource_type, expression, priority, enabled, created_by)
		VALUES ('later-deny', 'later-deny', '', 'deny', '', 'true', 10, 1, 'mgr')`)
	mustExec(t, f.db, `INSERT INTO rbac_policy_bindings (id, policy_id, permission_key) VALUES ('b-later', 'later-deny', 'alerts.manage')`)
	mustExec(t, f.db, `INSERT INTO rbac_policies (id, name, description, effect, resource_type, expression, priority, enabled, created_by)
		VALUES ('later-off', 'later-off', '', 'deny', '', 'true', 20, 0, 'mgr')`)
	mustExec(t, f.db, `INSERT INTO rbac_policy_bindings (id, policy_id, permission_key) VALUES ('b-later-off', 'later-off', 'alerts.manage')`)

	for _, user := range []string{"mgr", "acker"} {
		if rec := f.ackAs(user, ""); rec.Code != http.StatusForbidden {
			t.Errorf("%s under a deny policy bound only to alerts.manage: HTTP %d %s, want 403", user, rec.Code, rec.Body)
		}
	}
	if rec := f.ackAs("viewer", ""); rec.Code != http.StatusForbidden {
		t.Errorf("viewer: HTTP %d, want 403", rec.Code)
	}

	// A policy that does not match this user leaves the ack alone.
	mustExec(t, f.db, `UPDATE rbac_policies SET expression = 'user.id == "someone-else"' WHERE id = 'later-deny'`)
	for _, user := range []string{"mgr", "acker"} {
		if rec := f.ackAs(user, ""); rec.Code != http.StatusOK {
			t.Errorf("%s with a non-matching deny policy: HTTP %d %s, want 200", user, rec.Code, rec.Body)
		}
	}
}

func TestLaterDenyPolicyOnManageIgnoredWhileABACIsOff(t *testing.T) {
	f := newAckFixture(t)
	mustExec(t, f.db, `INSERT INTO rbac_policies (id, name, description, effect, resource_type, expression, priority, enabled, created_by)
		VALUES ('later-deny', 'later-deny', '', 'deny', '', 'true', 10, 1, 'mgr')`)
	mustExec(t, f.db, `INSERT INTO rbac_policy_bindings (id, policy_id, permission_key) VALUES ('b-later', 'later-deny', 'alerts.manage')`)

	// Policies are inert until an admin opts into rbac v3, for alerts.manage itself as much as for ack.
	if rec := f.ackAs("mgr", ""); rec.Code != http.StatusOK {
		t.Errorf("deny policy with policy evaluation off: HTTP %d %s, want 200", rec.Code, rec.Body)
	}
}

func TestLaterDenyOverrideOnManageBlocksAck(t *testing.T) {
	f := newAckFixture(t)
	deny := func(id, user string, env, expires any) {
		t.Helper()
		mustExec(t, f.db, `INSERT INTO user_permissions (id, user_id, permission_key, effect, environment_id, granted_by, expires_at)
			VALUES (?, ?, 'alerts.manage', 'deny', ?, 'admin', ?)`, id, user, env, expires)
	}

	// An ack-only user is denied by an override on the broader key too.
	deny("d-acker", "acker", nil, nil)
	if rec := f.ackAs("acker", ""); rec.Code != http.StatusForbidden {
		t.Errorf("acker with a deny override on alerts.manage: HTTP %d %s, want 403", rec.Code, rec.Body)
	}
	deny("d-mgr", "mgr", nil, nil)
	if rec := f.ackAs("mgr", ""); rec.Code != http.StatusForbidden {
		t.Errorf("manager with a deny override on alerts.manage: HTTP %d %s, want 403", rec.Code, rec.Body)
	}

	// Scope and expiry follow the override rules everywhere else.
	mustExec(t, f.db, `UPDATE user_permissions SET expires_at = '2000-01-01T00:00:00Z' WHERE id = 'd-mgr'`)
	if rec := f.ackAs("mgr", ""); rec.Code != http.StatusOK {
		t.Errorf("an expired deny override must not block: HTTP %d %s, want 200", rec.Code, rec.Body)
	}
	mustExec(t, f.db, `UPDATE user_permissions SET expires_at = NULL, environment_id = 'other-env' WHERE id = 'd-mgr'`)
	if rec := f.ackAs("mgr", "e1"); rec.Code != http.StatusOK {
		t.Errorf("a deny override on another environment must not block: HTTP %d %s, want 200", rec.Code, rec.Body)
	}
	mustExec(t, f.db, `UPDATE user_permissions SET environment_id = 'e1' WHERE id = 'd-mgr'`)
	if rec := f.ackAs("mgr", "e1"); rec.Code != http.StatusForbidden {
		t.Errorf("a deny override on the request environment: HTTP %d, want 403", rec.Code)
	}
	// The environment the body names is the one acknowledged, so a deny on it holds without ?env=.
	if rec := f.ackAs("mgr", ""); rec.Code != http.StatusForbidden {
		t.Errorf("a deny override on the alert's environment, no ?env=: HTTP %d, want 403", rec.Code)
	}

	// Someone else's deny, and a grant, change nothing for this user.
	mustExec(t, f.db, `DELETE FROM user_permissions WHERE id = 'd-mgr'`)
	mustExec(t, f.db, `INSERT INTO user_permissions (id, user_id, permission_key, effect, granted_by) VALUES ('g-mgr', 'mgr', 'alerts.manage', 'grant', 'admin')`)
	if rec := f.ackAs("mgr", ""); rec.Code != http.StatusOK {
		t.Errorf("manager with only a grant override: HTTP %d %s, want 200", rec.Code, rec.Body)
	}
	if rec := f.ackAs("viewer", ""); rec.Code != http.StatusForbidden {
		t.Errorf("viewer: HTTP %d, want 403", rec.Code)
	}
}

func TestMigrationCopiesManageToAcknowledge(t *testing.T) {
	database := migratedAlertsDB(t)
	sqlText, err := os.ReadFile(ackMigrationFile)
	if err != nil {
		t.Fatalf("the module migration is missing: %v", err)
	}

	// Rows as an upgrading install holds them: manage everywhere, the new key nowhere, and no catalog row yet.
	mustExec(t, database, `DELETE FROM permission_catalog WHERE key = 'alerts.acknowledge'`)
	mustExec(t, database, `INSERT INTO roles (id, name, permissions) VALUES ('mgr', 'mgr', '["alerts.view","alerts.manage"]')`)
	mustExec(t, database, `INSERT INTO roles (id, name, permissions) VALUES ('ro', 'ro', '["alerts.view"]')`)
	mustExec(t, database, `INSERT INTO role_presets (id, key, name, permissions) VALUES ('p-mgr', 'p-mgr', 'p-mgr', '["alerts.view","alerts.manage"]')`)
	mustExec(t, database, `INSERT INTO role_presets (id, key, name, permissions) VALUES ('p-ro', 'p-ro', 'p-ro', '["alerts.view"]')`)
	mustExec(t, database, `INSERT INTO users (id, username, password_hash) VALUES ('u1', 'u1', 'x')`)
	mustExec(t, database, `INSERT INTO api_keys (id, user_id, name, key_hash, key_prefix, scopes) VALUES ('k-mgr', 'u1', 'k', 'h1', 'p1', '["containers.view","alerts.manage"]')`)
	mustExec(t, database, `INSERT INTO api_keys (id, user_id, name, key_hash, key_prefix, scopes) VALUES ('k-ro', 'u1', 'k', 'h2', 'p2', '["alerts.view"]')`)
	mustExec(t, database, `INSERT INTO api_keys (id, user_id, name, key_hash, key_prefix, scopes) VALUES ('k-none', 'u1', 'k', 'h3', 'p3', '[]')`)
	mustExec(t, database, `INSERT INTO user_permissions (id, user_id, permission_key, effect, environment_id, stack_name, resource_type, resource_id, granted_by, expires_at, reason)
		VALUES ('up-deny', 'u1', 'alerts.manage', 'deny', 'env-a', 'web', 'container', 'c1', 'admin', '2099-01-01T00:00:00Z', 'no alerts')`)
	mustExec(t, database, `INSERT INTO user_permissions (id, user_id, permission_key, effect, granted_by)
		VALUES ('up-grant', 'u1', 'alerts.manage', 'grant', 'admin')`)
	mustExec(t, database, `INSERT INTO user_permissions (id, user_id, permission_key, effect, granted_by)
		VALUES ('up-view', 'u1', 'alerts.view', 'grant', 'admin')`)

	// Twice: a module migration must be safe to replay.
	mustExec(t, database, string(sqlText))
	mustExec(t, database, string(sqlText))

	holds := func(q, id, key string) bool {
		t.Helper()
		var perms string
		if err := database.QueryRow(q, id).Scan(&perms); err != nil {
			t.Fatal(err)
		}
		return strings.Count(perms, `"`+key+`"`) == 1
	}
	const ack = "alerts.acknowledge"
	if !holds(`SELECT permissions FROM roles WHERE id = ?`, "mgr", ack) {
		t.Error("a role holding alerts.manage did not gain alerts.acknowledge exactly once")
	}
	if holds(`SELECT permissions FROM roles WHERE id = ?`, "ro", ack) {
		t.Error("a read-only role gained alerts.acknowledge")
	}
	if !holds(`SELECT permissions FROM role_presets WHERE key = ?`, "p-mgr", ack) {
		t.Error("a preset holding alerts.manage did not gain alerts.acknowledge exactly once")
	}
	if holds(`SELECT permissions FROM role_presets WHERE key = ?`, "p-ro", ack) {
		t.Error("a read-only preset gained alerts.acknowledge")
	}
	if !holds(`SELECT scopes FROM api_keys WHERE id = ?`, "k-mgr", ack) {
		t.Error("an API key scoped to alerts.manage did not gain alerts.acknowledge exactly once")
	}
	if !holds(`SELECT scopes FROM api_keys WHERE id = ?`, "k-mgr", "containers.view") {
		t.Error("the key lost a scope it already held")
	}
	for _, id := range []string{"k-ro", "k-none"} {
		if holds(`SELECT scopes FROM api_keys WHERE id = ?`, id, ack) {
			t.Errorf("API key %s gained alerts.acknowledge without holding manage", id)
		}
	}

	type override struct {
		user, effect, env, stack, resType, resID, grantedBy, expires, reason sql.NullString
	}
	read := func(id string) (override, bool) {
		var o override
		err := database.QueryRow(`SELECT user_id, effect, environment_id, stack_name, resource_type, resource_id, granted_by, expires_at, reason
			FROM user_permissions WHERE id = ?`, id).Scan(&o.user, &o.effect, &o.env, &o.stack, &o.resType, &o.resID, &o.grantedBy, &o.expires, &o.reason)
		if err == sql.ErrNoRows {
			return o, false
		}
		if err != nil {
			t.Fatal(err)
		}
		return o, true
	}
	for _, id := range []string{"up-deny", "up-grant"} {
		src, _ := read(id)
		dst, ok := read(id + ":ack")
		if !ok {
			t.Fatalf("%s was not copied to %s:ack", id, id)
		}
		if src != dst {
			t.Errorf("%s copy differs: source %+v, copy %+v (same effect, scope and expires_at expected)", id, src, dst)
		}
	}
	if dst, _ := read("up-deny:ack"); dst.effect.String != "deny" || dst.expires.String != "2099-01-01T00:00:00Z" || dst.env.String != "env-a" {
		t.Errorf("the deny copy lost its effect, scope or expiry: %+v", dst)
	}
	if _, ok := read("up-view:ack"); ok {
		t.Error("an override on another key was copied")
	}
	var n int
	if err := database.QueryRow(`SELECT COUNT(*) FROM user_permissions WHERE permission_key = ?`, ack).Scan(&n); err != nil || n != 2 {
		t.Errorf("alerts.acknowledge overrides = %d (%v), want 2 after a replay", n, err)
	}
	if err := database.QueryRow(`SELECT COUNT(*) FROM permission_catalog WHERE key = ?`, ack).Scan(&n); err != nil || n != 1 {
		t.Errorf("catalog rows for alerts.acknowledge = %d (%v), want the migration to insert one", n, err)
	}
}
