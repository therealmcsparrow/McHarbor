// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package terminal

import (
	"context"
	"database/sql"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/config"
	"github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// TestShellWebSocketHonoursPerUserDenies: /api/terminal/ws decides in the handler, so a deny
// override on terminal.access (or on containers.debug_shell for a debug session) must refuse
// it. HasPermission read roles only, so a denied user kept their shell.
func TestShellWebSocketHonoursPerUserDenies(t *testing.T) {
	database, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "term-deny.db")+"?_pragma=foreign_keys(0)")
	if err != nil {
		t.Fatal(err)
	}
	database.SetMaxOpenConns(1)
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
	for _, q := range []string{
		`INSERT INTO users (id, username, password_hash) VALUES ('ops', 'ops', 'x')`,
		`INSERT INTO roles (id, name, permissions) VALUES ('r-ops', 'r-ops', '["terminal.access","containers.debug_shell"]')`,
		`INSERT INTO user_roles (id, user_id, role_id, environment_id) VALUES ('u1', 'ops', 'r-ops', NULL)`,
	} {
		if _, err := database.Exec(q); err != nil {
			t.Fatalf("seed %q: %v", q, err)
		}
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	h := NewHandler(&router.AppDeps{
		DB: database, Config: &config.Config{}, RBACService: rbac.NewService(database),
		AuditLog: audit.NewLogger(database, ""), Logger: logger,
	})
	r := chi.NewRouter()
	r.Get("/terminal/ws", h.HandleWS)
	open := func(query string) int {
		req := httptest.NewRequest(http.MethodGet, "/terminal/ws?env=envA"+query, nil)
		req = req.WithContext(context.WithValue(req.Context(), auth.UserContextKey, &auth.User{ID: "ops", Username: "ops"}))
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec.Code
	}
	deny := func(id, perm string) {
		t.Helper()
		if _, err := database.Exec(`INSERT INTO user_permissions (id, user_id, permission_key, effect, granted_by) VALUES (?, 'ops', ?, 'deny', 'admin')`, id, perm); err != nil {
			t.Fatal(err)
		}
	}

	// No container named: a request the permission check lets through answers 400, not 403.
	if got := open(""); got != http.StatusBadRequest {
		t.Fatalf("shell before any deny: HTTP %d, want 400 (past the permission check)", got)
	}
	if got := open("&debugSession=dbg1"); got != http.StatusBadRequest {
		t.Fatalf("debug shell before any deny: HTTP %d, want 400 (past the permission check)", got)
	}
	deny("d1", "terminal.access")
	if got := open(""); got != http.StatusForbidden {
		t.Fatalf("shell with a deny on terminal.access: HTTP %d, want 403", got)
	}
	deny("d2", "containers.debug_shell")
	if got := open("&debugSession=dbg1"); got != http.StatusForbidden {
		t.Fatalf("debug shell with a deny on containers.debug_shell: HTTP %d, want 403", got)
	}
}

// TestShellWebSocketAnyOfClosedByADenyOnEitherKey: terminal.access or containers.manage
// opens a shell, but a live deny on either closes it, even on the key the user does not use.
func TestShellWebSocketAnyOfClosedByADenyOnEitherKey(t *testing.T) {
	database, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "term-anyof.db")+"?_pragma=foreign_keys(0)")
	if err != nil {
		t.Fatal(err)
	}
	database.SetMaxOpenConns(1)
	t.Cleanup(func() {
		if err := database.Close(); err != nil {
			t.Errorf("closing test database: %v", err)
		}
	})
	if err := db.Migrate(database, db.DriverSQLite); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO users (id, username, password_hash) VALUES ('ops', 'ops', 'x')`,
		`INSERT INTO roles (id, name, permissions) VALUES ('r-ops', 'r-ops', '["terminal.access"]')`,
		`INSERT INTO user_roles (id, user_id, role_id, environment_id) VALUES ('u1', 'ops', 'r-ops', NULL)`,
	} {
		if _, err := database.Exec(q); err != nil {
			t.Fatalf("seed %q: %v", q, err)
		}
	}
	h := NewHandler(&router.AppDeps{
		DB: database, Config: &config.Config{}, RBACService: rbac.NewService(database),
		AuditLog: audit.NewLogger(database, ""), Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	r := chi.NewRouter()
	r.Get("/terminal/ws", h.HandleWS)
	open := func() int {
		req := httptest.NewRequest(http.MethodGet, "/terminal/ws?env=envA", nil)
		req = req.WithContext(context.WithValue(req.Context(), auth.UserContextKey, &auth.User{ID: "ops", Username: "ops"}))
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec.Code
	}
	if got := open(); got != http.StatusBadRequest {
		t.Fatalf("shell before any deny: HTTP %d, want 400 (past the permission check)", got)
	}
	if _, err := database.Exec(`INSERT INTO user_permissions (id, user_id, permission_key, effect, granted_by) VALUES ('d1', 'ops', 'containers.manage', 'deny', 'admin')`); err != nil {
		t.Fatal(err)
	}
	if got := open(); got != http.StatusForbidden {
		t.Fatalf("shell with a deny on containers.manage, terminal.access held: HTTP %d, want 403", got)
	}
}
