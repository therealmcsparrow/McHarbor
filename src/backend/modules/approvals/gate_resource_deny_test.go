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
	"sync/atomic"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
)

// TestGateRefusesWhatAResourceScopedDenyCovers: a deny written for one resource (resource_type
// and resource_id, as the access-review editor writes it) refuses that resource at the route.
// The gate runs before chi has matched the route, so it must resolve the resource itself and
// refuse up front: nothing is queued that the replay would refuse. Another resource of the same
// type is still held, so the deny is not read as covering the whole key.
func TestGateRefusesWhatAResourceScopedDenyCovers(t *testing.T) {
	database, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "resdeny.db")+"?_pragma=foreign_keys(1)")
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
	rbac.RegisterHostResourceTypes(database, nil, slog.Default())
	execSQL(t, database, `INSERT INTO users (id, username, password_hash) VALUES ('u1', 'u1', 'x')`)
	execSQL(t, database, `INSERT INTO roles (id, name, permissions) VALUES ('r-del', 'r-del', '["stacks.delete","containers.delete"]')`)
	execSQL(t, database, `INSERT INTO user_roles (id, user_id, role_id, environment_id) VALUES ('ur-1', 'u1', 'r-del', NULL)`)
	execSQL(t, database, `INSERT INTO user_permissions (id, user_id, permission_key, effect, resource_type, resource_id, granted_by)
		VALUES ('d-stack', 'u1', 'stacks.delete', 'deny', 'stack', 'web', 'admin')`)
	execSQL(t, database, `INSERT INTO user_permissions (id, user_id, permission_key, effect, resource_type, resource_id, granted_by)
		VALUES ('d-ctr', 'u1', 'containers.delete', 'deny', 'container', 'c1', 'admin')`)

	rbacSvc := rbac.NewService(database)
	svc := NewService(database, fakeEnc{})
	var notified, ran atomic.Int32
	gate := NewGate(svc, rbacSvc, audit.NewLogger(database, "s"), slog.Default(), func(*Request) { notified.Add(1) })
	handler := func(w http.ResponseWriter, _ *http.Request) {
		ran.Add(1)
		w.WriteHeader(http.StatusNoContent)
	}
	r := chi.NewRouter()
	r.Route("/api", func(r chi.Router) {
		r.Use(func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				req = req.WithContext(context.WithValue(req.Context(), auth.UserContextKey, &auth.User{ID: "u1", Username: "u1"}))
				next.ServeHTTP(w, req)
			})
		})
		r.Use(gate.Middleware)
		r.With(rbac.RequireStackPermission(rbacSvc, rbac.PermStacksDelete, "name")).Delete("/stacks/{name}", handler)
		r.With(rbac.RequirePermission(rbacSvc, rbac.PermContainersDelete)).Delete("/containers/{id}", handler)
	})
	for _, c := range []RuleInput{
		{Category: CategoryStackRemove, RequiredApprovers: 1, ExpiryMinutes: 60},
		{Category: CategoryContainerRemove, RequiredApprovers: 1, ExpiryMinutes: 60},
	} {
		if _, err := svc.CreateRule(context.Background(), c, "admin"); err != nil {
			t.Fatal(err)
		}
	}
	queued := func() int {
		items, _, err := svc.List(context.Background(), "", "", 1, 25)
		if err != nil {
			t.Fatal(err)
		}
		return len(items)
	}

	for _, tc := range []struct {
		name, path string
		want       int
		wantQueued int
	}{
		{"the denied stack", "/api/stacks/web?env=e1", http.StatusForbidden, 0},
		{"the denied container", "/api/containers/c1?env=e1", http.StatusForbidden, 0},
		{"another stack", "/api/stacks/api?env=e1", http.StatusAccepted, 1},
		{"another container", "/api/containers/c2?env=e1", http.StatusAccepted, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			execSQL(t, database, `DELETE FROM approval_requests`)
			notified.Store(0)
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, tc.path, nil))
			if rec.Code != tc.want {
				t.Fatalf("DELETE %s: %d %s, want %d", tc.path, rec.Code, rec.Body.String(), tc.want)
			}
			if n := queued(); n != tc.wantQueued || int(notified.Load()) != tc.wantQueued {
				t.Fatalf("DELETE %s: queued=%d notified=%d, want %d", tc.path, n, notified.Load(), tc.wantQueued)
			}
		})
	}
	if ran.Load() != 0 {
		t.Fatalf("a guarded handler ran %d times under an enabled rule", ran.Load())
	}
}
