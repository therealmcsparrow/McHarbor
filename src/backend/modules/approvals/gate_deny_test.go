// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package approvals

import (
	"context"
	"database/sql"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
)

func execSQL(t *testing.T, database *sql.DB, q string, args ...any) {
	t.Helper()
	if _, err := database.Exec(q, args...); err != nil {
		t.Fatalf("exec %q: %v", q, err)
	}
}

// TestGateRefusesWhatAUserDenyWouldRefuse mounts the gate in front of the stack route's own
// permission gate, over the real RBAC service, as the module wires it. A user whose role holds
// stacks.delete but who has a deny override on it sends DELETE /stacks/web under a rule: the route
// gate's 403 is what they get, nothing is queued and no approver is told. Without the deny the
// same request is held.
func TestGateRefusesWhatAUserDenyWouldRefuse(t *testing.T) {
	database, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "deny.db")+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := database.Close(); err != nil {
			t.Errorf("closing test database: %v", err)
		}
	})
	if err := db.Migrate(database, db.DriverSQLite); err != nil {
		t.Fatal(err)
	}
	if err := rbac.UpsertCatalog(database); err != nil {
		t.Fatal(err)
	}
	execSQL(t, database, `INSERT INTO users (id, username, password_hash) VALUES ('u1', 'u1', 'x')`)
	execSQL(t, database, `INSERT INTO roles (id, name, permissions) VALUES ('r-del', 'r-del', '["stacks.delete"]')`)
	execSQL(t, database, `INSERT INTO user_roles (id, user_id, role_id, environment_id) VALUES ('ur-1', 'u1', 'r-del', NULL)`)

	rbacSvc := rbac.NewService(database)
	svc := NewService(database, fakeEnc{})
	var notified, ran atomic.Int32
	gate := NewGate(svc, rbacSvc, audit.NewLogger(database, "s"), slog.Default(), func(*Request) { notified.Add(1) })

	r := chi.NewRouter()
	r.Route("/api", func(r chi.Router) {
		r.Use(func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				req = req.WithContext(context.WithValue(req.Context(), auth.UserContextKey, &auth.User{ID: "u1", Username: "u1"}))
				next.ServeHTTP(w, req)
			})
		})
		r.Use(gate.Middleware)
		r.With(rbac.RequireStackPermission(rbacSvc, rbac.PermStacksDelete, "name")).Delete("/stacks/{name}", func(w http.ResponseWriter, _ *http.Request) {
			ran.Add(1)
			w.WriteHeader(http.StatusNoContent)
		})
	})
	send := func() *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, "/api/stacks/web?env=e1", nil))
		return rec
	}
	queued := func() int {
		items, _, err := svc.List(context.Background(), "", "", 1, 25)
		if err != nil {
			t.Fatal(err)
		}
		return len(items)
	}

	if _, err := svc.CreateRule(context.Background(), RuleInput{Category: CategoryStackRemove, RequiredApprovers: 1, ExpiryMinutes: 60}, "admin"); err != nil {
		t.Fatal(err)
	}
	if rec := send(); rec.Code != http.StatusAccepted || queued() != 1 || notified.Load() != 1 {
		t.Fatalf("without a deny: %d queued=%d notified=%d, want 202, 1 and 1", rec.Code, queued(), notified.Load())
	}
	execSQL(t, database, `DELETE FROM approval_requests`)
	notified.Store(0)

	execSQL(t, database, `INSERT INTO user_permissions (id, user_id, permission_key, effect, granted_by)
		VALUES ('d1', 'u1', 'stacks.delete', 'deny', 'admin')`)
	rec := send()
	if rec.Code != http.StatusForbidden {
		t.Fatalf("a user denied stacks.delete: %d %s, want 403", rec.Code, rec.Body.String())
	}
	if n := queued(); n != 0 {
		t.Fatalf("a refused request was queued: %d", n)
	}
	if notified.Load() != 0 || ran.Load() != 0 {
		t.Fatalf("notified=%d ran=%d, want 0 and 0", notified.Load(), ran.Load())
	}
}

// TestGateRefusesAnAnyOfRouteADenyOnOneKeyCloses: plugin uninstall accepts plugins.manage or
// plugins.delete. A user who holds plugins.manage but is denied plugins.delete is refused by the
// route, so the gate refuses too instead of queueing a request the replay would refuse.
func TestGateRefusesAnAnyOfRouteADenyOnOneKeyCloses(t *testing.T) {
	database, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "anyof.db")+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := database.Close(); err != nil {
			t.Errorf("closing test database: %v", err)
		}
	})
	if err := db.Migrate(database, db.DriverSQLite); err != nil {
		t.Fatal(err)
	}
	if err := rbac.UpsertCatalog(database); err != nil {
		t.Fatal(err)
	}
	execSQL(t, database, `INSERT INTO users (id, username, password_hash) VALUES ('u1', 'u1', 'x')`)
	execSQL(t, database, `INSERT INTO roles (id, name, permissions) VALUES ('r-pl', 'r-pl', '["plugins.manage"]')`)
	execSQL(t, database, `INSERT INTO user_roles (id, user_id, role_id, environment_id) VALUES ('ur-1', 'u1', 'r-pl', NULL)`)

	rbacSvc := rbac.NewService(database)
	svc := NewService(database, fakeEnc{})
	var notified atomic.Int32
	gate := NewGate(svc, rbacSvc, audit.NewLogger(database, "s"), slog.Default(), func(*Request) { notified.Add(1) })
	r := chi.NewRouter()
	r.Route("/api", func(r chi.Router) {
		r.Use(func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				req = req.WithContext(context.WithValue(req.Context(), auth.UserContextKey, &auth.User{ID: "u1", Username: "u1"}))
				next.ServeHTTP(w, req)
			})
		})
		r.Use(gate.Middleware)
		r.With(rbac.RequireAnyPermission(rbacSvc, rbac.PermPluginsManage, rbac.PermPluginsDelete)).Post("/appstore/plugins/uninstall",
			func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	})
	send := func() int {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/appstore/plugins/uninstall", strings.NewReader(`{"slug":"addon-x"}`)))
		return rec.Code
	}
	if _, err := svc.CreateRule(context.Background(), RuleInput{Category: CategoryPluginUninstall, RequiredApprovers: 1, ExpiryMinutes: 60}, "admin"); err != nil {
		t.Fatal(err)
	}
	if got := send(); got != http.StatusAccepted || notified.Load() != 1 {
		t.Fatalf("without a deny: %d notified=%d, want 202 and 1", got, notified.Load())
	}
	execSQL(t, database, `DELETE FROM approval_requests`)
	notified.Store(0)
	execSQL(t, database, `INSERT INTO user_permissions (id, user_id, permission_key, effect, granted_by) VALUES ('d1', 'u1', 'plugins.delete', 'deny', 'admin')`)
	if got := send(); got != http.StatusForbidden {
		t.Fatalf("denied plugins.delete, holding plugins.manage: %d, want 403", got)
	}
	if notified.Load() != 0 {
		t.Fatalf("a request the route refuses notified %d approvers", notified.Load())
	}
}
